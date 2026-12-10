package qrtx

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // registers the GIF decoder for imageHeaderOK
	_ "image/jpeg" // registers the JPEG decoder
	_ "image/png"  // registers the PNG decoder
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
)

// Evidence is what a scenario's check left behind: one small JSON file per
// scenario under sdd/changes/<slug>/evidence/, plus the screenshots attached to
// it. The file never holds command output or a time, so recording the same
// result twice leaves it byte-identical and git has nothing to commit.

// EvidenceDir is the folder, inside a change, that holds its evidence.
const EvidenceDir = "evidence"

// EvidenceSchema names the file format; EvidenceVersion is its version. A file
// with a newer version is left alone by this binary.
const (
	EvidenceSchema  = "qrtx.evidence"
	EvidenceVersion = 1
)

// DefaultEvidenceMaxBytes is the size cap of one attached screenshot when
// .sdd.yaml does not set evidence_max_bytes.
const DefaultEvidenceMaxBytes = 2 << 20

// EvidenceListSchema names the JSON that `evidence list --json` prints.
const EvidenceListSchema = "qrtx.evidence.list"

var (
	evidenceScenarioRE = regexp.MustCompile(`^S\d+$`)
	evidenceLineRE     = regexp.MustCompile(`^V\d+(?:\.\d+)*`)
	evidenceLineIDRE   = regexp.MustCompile(`^V\d+(?:\.\d+)*$`)
)

// EvidenceTest is the recorded result of one command.
type EvidenceTest struct {
	Command string `json:"command"`
	Exit    int    `json:"exit"`
	Result  string `json:"result"` // pass or fail
	Base    string `json:"base"`   // HEAD when the command ran; "" outside git
	Dirty   bool   `json:"dirty"`  // uncommitted changes outside the change folder
	Line    string `json:"line,omitempty"`
}

// EvidenceAttachment is one screenshot kept with a scenario.
type EvidenceAttachment struct {
	File   string `json:"file"` // relative to the evidence folder
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
	Note   string `json:"note,omitempty"`
}

// EvidenceFile is the content of evidence/S<n>.json.
type EvidenceFile struct {
	Schema       string               `json:"schema"`
	Version      int                  `json:"version"`
	Change       string               `json:"change"`
	Scenario     string               `json:"scenario"`
	Requirements []string             `json:"requirements"`
	ScenarioSHA  string               `json:"scenario_sha"`
	Test         *EvidenceTest        `json:"test,omitempty"`
	Attachments  []EvidenceAttachment `json:"attachments,omitempty"`
}

// errEvidenceUnreadable marks a file that is not valid evidence or comes from a
// newer version; callers leave such a file unchanged.
var errEvidenceUnreadable = errors.New("evidence file is unreadable or from a newer version")

func evidenceDir(changeDirPath string) string {
	return filepath.Join(changeDirPath, EvidenceDir)
}

func evidenceFilePath(changeDirPath, scenario string) string {
	return filepath.Join(evidenceDir(changeDirPath), scenario+".json")
}

// scenarioHash is the sha256 of a scenario's WHEN and THEN text. A change to
// either makes the recorded evidence stale.
func scenarioHash(sc BDDScenario) string {
	sum := sha256.Sum256([]byte(sc.When + "\n" + sc.Then))
	return hex.EncodeToString(sum[:])
}

func evidenceRequirements(sc BDDScenario) []string {
	var out []string
	for _, q := range strings.Split(sc.Req, ",") {
		if q = strings.TrimSpace(q); q != "" {
			out = append(out, q)
		}
	}
	return out
}

// ReadEvidenceFile reads one evidence file. A missing file returns
// os.ErrNotExist; a file that is not valid JSON, has another schema or has a
// newer version returns an error wrapping errEvidenceUnreadable.
func ReadEvidenceFile(path string) (EvidenceFile, error) {
	var ef EvidenceFile
	raw, err := os.ReadFile(path)
	if err != nil {
		return ef, err
	}
	if err := json.Unmarshal(raw, &ef); err != nil {
		return EvidenceFile{}, fmt.Errorf("%w: %s: %v", errEvidenceUnreadable, filepath.Base(path), err)
	}
	if ef.Schema != EvidenceSchema || ef.Version < 1 || ef.Version > EvidenceVersion {
		return EvidenceFile{}, fmt.Errorf("%w: %s: schema %q version %d", errEvidenceUnreadable, filepath.Base(path), ef.Schema, ef.Version)
	}
	return ef, nil
}

// writeEvidenceFile renders ef as indented JSON with a trailing newline and
// writes it atomically, but only when the bytes differ from the file on disk.
func writeEvidenceFile(path string, ef EvidenceFile) error {
	ef.Schema, ef.Version = EvidenceSchema, EvidenceVersion
	sort.Slice(ef.Attachments, func(i, j int) bool { return ef.Attachments[i].File < ef.Attachments[j].File })
	// No HTML escaping: the stored command reads `TOKEN=<value> go test`, not
	// `<value>`, and the encoder ends the document with a newline.
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(ef); err != nil {
		return err
	}
	text := buf.Bytes()
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, text) {
		return nil
	}
	return writeFileAtomic(path, text)
}

// activeChangeScenarios reads the scenarios of an active change (not an
// archived one) by id.
func activeChangeScenarios(repoRoot, slug string) (string, map[string]BDDScenario, error) {
	slug = strings.TrimSpace(slug)
	if !ValidChangeSlug(slug) {
		return "", nil, fmt.Errorf("invalid change slug %q", slug)
	}
	raw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if os.IsNotExist(err) {
		return "", nil, fmt.Errorf("no active change named %q", slug)
	}
	if err != nil {
		return "", nil, err
	}
	byID := map[string]BDDScenario{}
	for _, sc := range ParseScenarios(string(raw)) {
		if _, dup := byID[sc.ID]; !dup {
			byID[sc.ID] = sc
		}
	}
	return slug, byID, nil
}

// parseScenarioList splits "S1,S2" into ids and rejects anything else.
func parseScenarioList(list string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, id := range strings.Split(list, ",") {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if !evidenceScenarioRE.MatchString(id) {
			return nil, fmt.Errorf("%q is not a scenario id (want S<n>)", id)
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("name at least one scenario, for example S1")
	}
	return out, nil
}

// redactAssignments replaces the value of each leading NAME=value word of a
// shell command with <value>, so a credential passed that way is never stored.
// Quotes are honoured: X="a b" is one word.
func redactAssignments(cmd string) string {
	rest := strings.TrimLeft(cmd, " \t")
	var out strings.Builder
	for {
		eq := strings.IndexByte(rest, '=')
		if eq <= 0 || !validEnvName(rest[:eq]) {
			break
		}
		end := eq + 1
		var quote byte
		for end < len(rest) {
			c := rest[end]
			if quote != 0 {
				if c == '\\' && quote == '"' && end+1 < len(rest) {
					end += 2
					continue
				}
				if c == quote {
					quote = 0
				}
			} else if c == '\'' || c == '"' {
				quote = c
			} else if c == ' ' || c == '\t' {
				break
			}
			end++
		}
		out.WriteString(rest[:eq+1] + "<value>")
		rest = rest[end:]
		ws := len(rest) - len(strings.TrimLeft(rest, " \t"))
		out.WriteString(rest[:ws])
		rest = rest[ws:]
	}
	out.WriteString(rest)
	return out.String()
}

func validEnvName(s string) bool {
	for i, r := range s {
		switch {
		case r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z'):
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return s != ""
}

// evidenceBase returns HEAD and whether the tree has uncommitted changes
// outside the folder of the change. Outside a git repository it returns "" and
// false.
func evidenceBase(repoRoot, slug string) (string, bool) {
	head, err := gitOut(repoRoot, "rev-parse", "HEAD")
	if err != nil {
		return "", false
	}
	st, err := gitOut(repoRoot, "status", "--porcelain", "--", ".", ":(exclude)"+changesDirName+"/"+slug)
	return strings.TrimSpace(head), err == nil && strings.TrimSpace(st) != ""
}

// checkEvidenceWritable fails when an existing evidence file for one of the
// scenarios is unreadable or from a newer version, so nothing is run or
// written that would replace it.
func checkEvidenceWritable(repoRoot, slug string, scenarios []string) error {
	for _, id := range scenarios {
		if _, err := ReadEvidenceFile(evidenceFilePath(changeDir(repoRoot, slug), id)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// writeEvidence stores the result of a command that has run for each scenario,
// keeping the screenshots already attached. It is the one writer behind both
// `evidence record` and run-validate.
func writeEvidence(repoRoot, slug string, byID map[string]BDDScenario, scenarios []string, cmd, line string, exit int) error {
	base, dirty := evidenceBase(repoRoot, slug)
	result := "pass"
	if exit != 0 {
		result = "fail"
	}
	test := EvidenceTest{Command: redactAssignments(strings.TrimSpace(cmd)), Exit: exit, Result: result, Base: base, Dirty: dirty, Line: line}
	for _, id := range scenarios {
		sc := byID[id]
		path := evidenceFilePath(changeDir(repoRoot, slug), id)
		ef, err := ReadEvidenceFile(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		ef.Change, ef.Scenario, ef.Requirements, ef.ScenarioSHA = slug, id, evidenceRequirements(sc), scenarioHash(sc)
		t := test
		ef.Test = &t
		if err := writeEvidenceFile(path, ef); err != nil {
			return err
		}
	}
	return nil
}

// RecordEvidence runs cmd in the repository root, streaming its output and
// storing none of it, and writes the result for each scenario of the active
// change. It returns the command's exit status; the error is for a refusal
// (unknown change or scenario, empty or disallowed command, an evidence file it
// must not overwrite) or a command that could not start, and then nothing is
// written.
func RecordEvidence(repoRoot, slug, scenarioList, cmd, line string, stdout, stderr io.Writer) (int, error) {
	slug, byID, err := activeChangeScenarios(repoRoot, slug)
	if err != nil {
		return 0, err
	}
	scenarios, err := parseScenarioList(scenarioList)
	if err != nil {
		return 0, err
	}
	for _, id := range scenarios {
		if _, ok := byID[id]; !ok {
			return 0, fmt.Errorf("change %q has no scenario %s", slug, id)
		}
	}
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return 0, fmt.Errorf("pass the command to run after --")
	}
	if line != "" && !evidenceLineIDRE.MatchString(line) {
		return 0, fmt.Errorf("--line %q is not a Validate id (want V<n>.<n>)", line)
	}
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return 0, err
	}
	if !allowedValidateCommand(cmd, firstEnv(RunValidateEnv) == "1", cfg.ValidateAllow) {
		return 0, fmt.Errorf("command not allowlisted (set %s=1 to override): %s", EnvRunValidate, cmd)
	}
	if err := checkEvidenceWritable(repoRoot, slug, scenarios); err != nil {
		return 0, err
	}
	c := exec.Command("bash", "-lc", cmd)
	c.Dir = repoRoot
	c.Stdout, c.Stderr, c.Env = stdout, stderr, os.Environ()
	exit := 0
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return 0, fmt.Errorf("run command: %w", err)
		}
		exit = commandExitStatus(ee)
	}
	return exit, writeEvidence(repoRoot, slug, byID, scenarios, cmd, line, exit)
}

// commandExitStatus is the exit status of a command that ran and failed. A
// command killed by a signal has no exit code (ExitCode is -1); it is reported
// the way a shell does, as 128 plus the signal number.
func commandExitStatus(ee *exec.ExitError) int {
	if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	if code := ee.ExitCode(); code >= 0 {
		return code
	}
	return 255
}

// recordValidateEvidence stores the result of a Validate line that
// run-validate has run, for the scenarios the line covers. A problem is
// reported on stderr and never fails the run.
func recordValidateEvidence(repoRoot, slug, lineText, cmd string, exit int, stderr io.Writer) {
	var ids []string
	for _, m := range coversRE.FindAllStringSubmatch(lineText, -1) {
		ids = append(ids, sidRE.FindAllString(m[1], -1)...)
	}
	if len(ids) == 0 {
		return
	}
	slug, byID, err := activeChangeScenarios(repoRoot, slug)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "evidence: not recorded: %v\n", err)
		return
	}
	var known []string
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, ok := byID[id]; !ok {
			_, _ = fmt.Fprintf(stderr, "evidence: %s is not a scenario of %s; not recorded\n", id, slug)
			continue
		}
		known = append(known, id)
	}
	if len(known) == 0 {
		return
	}
	if err := checkEvidenceWritable(repoRoot, slug, known); err != nil {
		_, _ = fmt.Fprintf(stderr, "evidence: not recorded: %v\n", err)
		return
	}
	line := evidenceLineRE.FindString(strings.TrimSpace(lineText))
	if err := writeEvidence(repoRoot, slug, byID, known, cmd, line, exit); err != nil {
		_, _ = fmt.Fprintf(stderr, "evidence: not recorded: %v\n", err)
	}
}

// AttachEvidence copies a screenshot into the evidence folder of a scenario of
// the active change and lists it in the scenario's file. It returns the
// relative path stored. The image is refused when it is over the cap or when
// its content, not its name, is not PNG, JPEG, GIF or WebP. Attaching the same
// bytes again changes nothing.
func AttachEvidence(repoRoot, slug, scenario, file, note string) (string, error) {
	slug, byID, err := activeChangeScenarios(repoRoot, slug)
	if err != nil {
		return "", err
	}
	ids, err := parseScenarioList(scenario)
	if err != nil || len(ids) != 1 {
		return "", fmt.Errorf("attach takes exactly one scenario, for example S1")
	}
	id := ids[0]
	sc, ok := byID[id]
	if !ok {
		return "", fmt.Errorf("change %q has no scenario %s", slug, id)
	}
	cfg, err := LoadRepoConfig(repoRoot)
	if err != nil {
		return "", err
	}
	limit := cfg.EvidenceMaxBytes
	if limit <= 0 {
		limit = DefaultEvidenceMaxBytes
	}
	info, err := os.Stat(file)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", file)
	}
	if info.Size() > int64(limit) {
		return "", fmt.Errorf("%s is %d bytes, over the cap of %d (evidence_max_bytes in %s)", file, info.Size(), limit, RepoConfigFile)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	if len(data) > limit {
		return "", fmt.Errorf("%s is %d bytes, over the cap of %d (evidence_max_bytes in %s)", file, len(data), limit, RepoConfigFile)
	}
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	ctype := http.DetectContentType(head)
	ext := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp"}[ctype]
	if ext == "" {
		return "", fmt.Errorf("%s is %s, not a PNG, JPEG, GIF or WebP image", file, ctype)
	}
	if !imageHeaderOK(ctype, data) {
		return "", fmt.Errorf("%s starts like a %s image but its header is truncated or damaged", file, strings.TrimPrefix(ctype, "image/"))
	}
	sum := sha256.Sum256(data)
	hexSum := hex.EncodeToString(sum[:])
	rel := id + "/" + hexSum[:12] + ext
	dir := changeDir(repoRoot, slug)
	path := evidenceFilePath(dir, id)
	ef, err := ReadEvidenceFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if os.IsNotExist(err) {
		ef.Change, ef.Scenario, ef.Requirements, ef.ScenarioSHA = slug, id, evidenceRequirements(sc), scenarioHash(sc)
	}
	for _, a := range ef.Attachments {
		if a.File == rel {
			return rel, nil
		}
	}
	if err := writeFileAtomic(filepath.Join(evidenceDir(dir), filepath.FromSlash(rel)), data); err != nil {
		return "", err
	}
	ef.Attachments = append(ef.Attachments, EvidenceAttachment{File: rel, SHA256: hexSum, Bytes: len(data), Note: strings.TrimSpace(note)})
	return rel, writeEvidenceFile(path, ef)
}

// imageHeaderOK reports whether data has a readable image header for its
// detected type: the PNG, JPEG or GIF decoder reads its dimensions, or the WebP
// container's length fits the file. A file that only begins with the right
// signature fails.
func imageHeaderOK(ctype string, data []byte) bool {
	if ctype == "image/webp" {
		return len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" &&
			int(binary.LittleEndian.Uint32(data[4:8]))+8 <= len(data)
	}
	_, _, err := image.DecodeConfig(bytes.NewReader(data))
	return err == nil
}

// EvidenceStatus is one scenario's evidence as `evidence list` reports it.
type EvidenceStatus struct {
	Key          string   `json:"key"` // <slug>/S<n>
	Change       string   `json:"change"`
	Scenario     string   `json:"scenario"`
	Requirements []string `json:"requirements"`
	Result       string   `json:"result"` // pass, fail or none
	Stale        bool     `json:"stale"`
	Command      string   `json:"command,omitempty"`
	Base         string   `json:"base,omitempty"`
	Dirty        bool     `json:"dirty,omitempty"`
	Attachments  []string `json:"attachments"`
	Unreadable   string   `json:"unreadable,omitempty"`
}

// EvidenceList is the JSON `evidence list --json` prints.
type EvidenceList struct {
	Schema   string           `json:"schema"`
	Version  int              `json:"version"`
	Evidence []EvidenceStatus `json:"evidence"`
}

// ListEvidence reports the evidence of every scenario of one change, active or
// archived, in the order the scenarios appear.
func ListEvidence(repoRoot, slug string) ([]EvidenceStatus, error) {
	if !ValidChangeSlug(slug) {
		return nil, fmt.Errorf("invalid change slug %q", slug)
	}
	dir, err := findChangeDir(repoRoot, slug)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("no change named %q", slug)
		}
		return nil, err
	}
	manifest, _, err := readChangeText(repoRoot, slug)
	if err != nil {
		return nil, err
	}
	var out []EvidenceStatus
	seen := map[string]bool{}
	for _, sc := range ParseScenarios(manifest) {
		if seen[sc.ID] {
			continue
		}
		seen[sc.ID] = true
		st := EvidenceStatus{Key: slug + "/" + sc.ID, Change: slug, Scenario: sc.ID, Requirements: evidenceRequirements(sc), Result: "none", Attachments: []string{}}
		ef, err := ReadEvidenceFile(evidenceFilePath(dir, sc.ID))
		switch {
		case os.IsNotExist(err):
		case err != nil:
			st.Unreadable = err.Error()
		default:
			st.Stale = ef.ScenarioSHA != scenarioHash(sc)
			if ef.Test != nil {
				st.Result, st.Command, st.Base, st.Dirty = ef.Test.Result, ef.Test.Command, ef.Test.Base, ef.Test.Dirty
			}
			for _, a := range ef.Attachments {
				st.Attachments = append(st.Attachments, a.File)
			}
		}
		out = append(out, st)
	}
	return out, nil
}
