// Package telemetry collects Claude Code and qrtx telemetry on this machine.
// It never sends anything: the receiver listens on loopback and writes files.
package telemetry

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	// EnvDir names the variable that overrides the store directory.
	EnvDir = "QRTX_TELEMETRY_DIR"
	// DefaultPort is not 4318, where a forwarding collector may already listen.
	DefaultPort = 14318

	stateFile      = "state.json"
	startErrorFile = "start-error.txt"
	logFile        = "serve.log"

	sourceMetrics = "metrics"
	sourceEvents  = "events"
	sourceQrtx    = "qrtx"
	// sourceRouting holds `qrtx change route-log` lines. report and status do
	// not read it; purge deletes it.
	sourceRouting = "routing"
)

// ownedPrefixes name the daily telemetry files; with sourceRouting's files and
// the three files above they are everything qrtx creates in the store.
var ownedPrefixes = []string{sourceMetrics, sourceEvents, sourceQrtx}

// Record is one stored line.
type Record struct {
	At    time.Time      `json:"at"`
	Name  string         `json:"name"`
	Value *float64       `json:"value,omitempty"`
	Attrs map[string]any `json:"attrs,omitempty"`
}

// Install is what enable added to one settings file.
type Install struct {
	Added map[string]string `json:"added"`
	Hook  string            `json:"hook"`
}

// State is state.json.
type State struct {
	Port int `json:"port"`
	// Token authorizes the receiver's shutdown request.
	Token    string             `json:"token"`
	Installs map[string]Install `json:"installs"`
}

// Dir is $QRTX_TELEMETRY_DIR, else qrtx/telemetry under $XDG_CONFIG_HOME or
// ~/.config (%AppData% on Windows).
func Dir() (string, error) {
	if d := strings.TrimSpace(os.Getenv(EnvDir)); d != "" {
		return filepath.Abs(d)
	}
	var base string
	switch x := os.Getenv("XDG_CONFIG_HOME"); {
	case runtime.GOOS == "windows":
		d, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		base = d
	case x != "":
		base = x
	default:
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Abs(filepath.Join(base, "qrtx", "telemetry"))
}

// LoadState reads dir's state. A missing file is an empty state, and reading
// creates nothing.
func LoadState(dir string) (State, error) {
	st := State{Installs: map[string]Install{}}
	raw, err := os.ReadFile(filepath.Join(dir, stateFile))
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return st, err
	}
	if st.Installs == nil {
		st.Installs = map[string]Install{}
	}
	return st, nil
}

// Enabled reports whether any settings file has telemetry enabled for dir.
func Enabled(dir string) bool {
	st, err := LoadState(dir)
	return err == nil && len(st.Installs) > 0
}

func saveState(dir string, st State) error {
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, stateFile), append(raw, '\n'), 0o600)
}

// writeFile replaces path atomically.
func writeFile(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, werr := f.Write(data)
	if err := errors.Join(werr, chmod(f, mode), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func chmod(f *os.File, mode os.FileMode) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	return f.Chmod(mode)
}

func newToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Append adds records to today's file for source. Only enable creates the
// store, so appending to a missing directory fails.
func Append(dir, source string, now time.Time, records []Record) error {
	if len(records) == 0 {
		return nil
	}
	var buf bytes.Buffer
	for _, r := range records {
		line, err := json.Marshal(r)
		if err != nil {
			return err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	return appendDaily(dir, source, now, buf.Bytes())
}

// AppendRouting adds one JSON line to today's routing file. It creates the
// store directory, for the owner only, when it is missing: routing records do
// not depend on telemetry being enabled.
func AppendRouting(dir string, now time.Time, line any) error {
	raw, err := json.Marshal(line)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return appendDaily(dir, sourceRouting, now, append(raw, '\n'))
}

// appendDaily appends data, whole lines, to today's file for source.
func appendDaily(dir, source string, now time.Time, data []byte) error {
	path := filepath.Join(dir, source+"-"+now.UTC().Format("2006-01-02")+".jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	// A writer killed midway leaves a line without a newline: start a new one.
	if info, err := f.Stat(); err == nil && info.Size() > 0 {
		last := make([]byte, 1)
		if _, err := f.ReadAt(last, info.Size()-1); err == nil && last[0] != '\n' {
			data = append([]byte{'\n'}, data...)
		}
	}
	_, werr := f.Write(data)
	return errors.Join(werr, f.Close())
}

func sourceFiles(dir, source string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, source+"-????-??-??.jsonl"))
	sort.Strings(files)
	return files
}

// Read returns every record of source, oldest file first, and the number of
// lines that could not be read.
func Read(dir, source string) ([]Record, int, error) {
	var out []Record
	broken := 0
	for _, path := range sourceFiles(dir, source) {
		f, err := os.Open(path)
		if err != nil {
			return nil, 0, err
		}
		r := bufio.NewReader(f)
		for {
			line, err := r.ReadBytes('\n')
			if len(bytes.TrimSpace(line)) > 0 {
				var rec Record
				if json.Unmarshal(line, &rec) != nil || rec.Name == "" {
					broken++
				} else {
					out = append(out, rec)
				}
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				f.Close()
				return nil, 0, err
			}
		}
		f.Close()
	}
	return out, broken, nil
}

// purge deletes the files qrtx created, then the directory if that left it
// empty.
func purge(dir string) error {
	var files []string
	for _, p := range append([]string{sourceRouting}, ownedPrefixes...) {
		files = append(files, sourceFiles(dir, p)...)
	}
	for _, name := range []string{stateFile, startErrorFile, logFile} {
		files = append(files, filepath.Join(dir, name))
	}
	for _, f := range files {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if left, err := os.ReadDir(dir); err == nil && len(left) == 0 {
		return os.Remove(dir)
	}
	return nil
}
