package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

// version is one side of a comparison.
type version struct{ name, model, effort, path, settings, files string }

// versions collects repeated --version flags.
type versions []version

func (v *versions) String() string { return "" }

// Set reads name=<n>[,model=<m>][,effort=<e>][,path=<dir>][,settings=<file>][,files=<dir>].
func (v *versions) Set(spec string) error {
	n := version{model: "haiku", effort: "medium"}
	fields := map[string]*string{"name": &n.name, "model": &n.model, "effort": &n.effort, "path": &n.path, "settings": &n.settings, "files": &n.files}
	for _, part := range strings.Split(spec, ",") {
		key, value, ok := strings.Cut(part, "=")
		field := fields[key]
		if !ok || field == nil || value == "" {
			return fmt.Errorf("%q: use name=,model=,effort=,path=,settings=,files=", part)
		}
		*field = value
	}
	if n.name == "" {
		return errors.New("a version needs name=")
	}
	for _, other := range *v {
		if other.name == n.name {
			return fmt.Errorf("version %s is given twice", n.name)
		}
	}
	if n.path != "" {
		abs, err := filepath.Abs(n.path)
		if err != nil {
			return err
		}
		if info, err := os.Stat(abs); err != nil || !info.IsDir() {
			return fmt.Errorf("path %s is not a directory", n.path)
		}
		n.path = abs
	}
	if n.settings != "" {
		if err := checkSettings(n.settings); err != nil {
			return err
		}
		abs, err := filepath.Abs(n.settings)
		if err != nil {
			return err
		}
		n.settings = abs
	}
	if n.files != "" {
		abs, err := filepath.Abs(n.files)
		if err != nil {
			return err
		}
		if err := checkOverlay(abs); err != nil {
			return fmt.Errorf("files=%s: %w", n.files, err)
		}
		n.files = abs
	}
	*v = append(*v, n)
	return nil
}

func newSessionID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

// claudeVersion asks the program for its version, the first word it prints.
func claudeVersion(ctx context.Context, program string) (string, error) {
	cmd := exec.CommandContext(ctx, program, "--version")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s --version: %w", program, err)
	}
	words := strings.Fields(string(out))
	if len(words) == 0 {
		return "", fmt.Errorf("%s --version printed nothing", program)
	}
	return words[0], nil
}

// compareRuns runs the task `times` times for each version, alternating, and
// appends one line to runs.jsonl as each run finishes.
func (b *bench) compareRuns(ctx context.Context, t task, list versions, times int, out io.Writer) error {
	claude, err := claudeVersion(ctx, b.claude)
	if err != nil {
		return err
	}
	file := filepath.Join(b.dir, "runs.jsonl")
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Fprintf(out, "task: %s\nruns: %d\nruns file: %s\n", t.Name, times*len(list), file)
	for i := 1; i <= times; i++ {
		for _, v := range list {
			name := fmt.Sprintf("%s-%d", v.name, i)
			id, err := newSessionID()
			if err != nil {
				return err
			}
			work := filepath.Join(b.dir, name, "work")
			r := request{name: name, session: id, prompt: t.prompt, model: v.model, effort: v.effort, path: v.path, settings: v.settings,
				tools: strings.Join(t.Tools, ","), allowed: t.Allowed, permission: "acceptEdits",
				timeout: t.timeout(), prepare: func() error { return prepareWork(t, v.files, work) }}
			results, batchErr := b.batch(ctx, r)
			if ctx.Err() != nil {
				return errors.New("interrupted; finished runs are in " + file)
			}
			if results == nil {
				return fmt.Errorf("%s not run: %w", name, batchErr)
			}
			res := results[0]
			line := telemetry.Run{Format: telemetry.RunsFormat, Run: name, Version: v.name, Task: t.Name, SessionID: id,
				Model: v.model, Effort: v.effort, ClaudeVersion: claude, Ended: res.ended, Models: res.models, Utilization: res.utilization}
			if batchErr != nil {
				// The receiver was gone afterwards, so the usage cannot be trusted.
				line.Ended = "error"
			}
			if res.session != "" && res.session != id {
				line.Ended, line.SessionID = "error", res.session
			}
			note := ""
			if line.Ended == telemetry.RunEnded {
				if line.Passed, err = t.judge(ctx, work, filepath.Join(b.dir, name)); err != nil {
					return err
				}
				if err := b.match(ctx, results); err != nil {
					note = " (usage does not match: " + err.Error() + ")"
				}
				if ctx.Err() != nil {
					return errors.New("interrupted; finished runs are in " + file)
				}
			}
			raw, err := json.Marshal(line)
			if err != nil {
				return err
			}
			if _, err := f.Write(append(raw, '\n')); err != nil {
				return err
			}
			fmt.Fprintf(out, "%s: ended %s, passed %t%s\n", name, line.Ended, line.Passed, note)
			if batchErr != nil {
				return batchErr
			}
		}
	}
	fmt.Fprintf(out, "cost reported by the runs: %.4f USD (estimate at API prices)\n", b.costUSD)
	return nil
}

// prepareWork fills a run's working directory: the task's start files, then
// the version's own files over them.
func prepareWork(t task, files, work string) error {
	if err := t.copyTree("start", work); err != nil {
		return err
	}
	if files == "" {
		return nil
	}
	return copyOverlay(files, work)
}
