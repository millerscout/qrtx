package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed testdata/task
var shipped embed.FS

// task is what two versions are asked to do: a directory holding task.json,
// the prompt, the starting files and the files that judge the result.
//
//	task.json  name, prompt, tools, allowed, check, timeout_seconds
//	start/     copied into the run's working directory
//	hidden/    copied over a copy of that directory before the check runs
//
// A file name ending ".in" loses that ending when copied.
type task struct {
	Name    string   `json:"name"`
	Prompt  string   `json:"prompt"`
	Tools   []string `json:"tools"`
	Allowed []string `json:"allowed"`
	// Check is run in the judged copy; the run passes when it exits 0.
	Check   []string `json:"check"`
	Timeout int      `json:"timeout_seconds"`

	files  fs.FS
	prompt string
}

// loadTask reads the task in dir, or the shipped one.
func loadTask(dir string) (task, error) {
	var t task
	if dir == "" {
		sub, err := fs.Sub(shipped, "testdata/task")
		if err != nil {
			return t, err
		}
		t.files = sub
	} else {
		t.files = os.DirFS(dir)
	}
	raw, err := fs.ReadFile(t.files, "task.json")
	if err != nil {
		return t, fmt.Errorf("task: %w", err)
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return t, fmt.Errorf("task.json: %w", err)
	}
	if t.Name == "" || t.Prompt == "" || len(t.Check) == 0 {
		return t, errors.New("task.json needs name, prompt and check")
	}
	text, err := fs.ReadFile(t.files, t.Prompt)
	if err != nil {
		return t, fmt.Errorf("task prompt: %w", err)
	}
	if t.prompt = strings.TrimSpace(string(text)); t.prompt == "" {
		return t, errors.New("task prompt is empty")
	}
	if _, err := fs.Stat(t.files, "start"); err != nil {
		return t, fmt.Errorf("task: %w", err)
	}
	return t, nil
}

func (t task) timeout() time.Duration {
	if t.Timeout > 0 {
		return time.Duration(t.Timeout) * time.Second
	}
	return runTimeout
}

// copyTree writes the files of sub under dir, replacing existing ones. A
// missing sub copies nothing.
func (t task) copyTree(sub, dir string) error {
	if _, err := fs.Stat(t.files, sub); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return fs.WalkDir(t.files, sub, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		to := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(strings.TrimPrefix(path, sub), "/")))
		if d.IsDir() {
			return os.MkdirAll(to, 0o700)
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("task: %s is not a regular file", path)
		}
		raw, err := fs.ReadFile(t.files, path)
		if err != nil {
			return err
		}
		to = strings.TrimSuffix(to, ".in")
		// Never write through a link the run may have left behind.
		if err := os.Remove(to); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return os.WriteFile(to, raw, 0o700)
	})
}

// judge copies the run's work, adds the hidden files and runs the check. The
// check's output goes to check.log beside the copy.
func (t task) judge(ctx context.Context, work, out string) (bool, error) {
	copyDir := filepath.Join(out, "judge")
	if err := os.CopyFS(copyDir, os.DirFS(work)); err != nil {
		return false, nil // work that cannot be copied does not pass
	}
	if err := t.copyTree("hidden", copyDir); err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, t.timeout())
	defer cancel()
	cmd := exec.CommandContext(ctx, t.Check[0], t.Check[1:]...)
	cmd.Dir = copyDir
	cmd.Env = append(cleanEnv(os.Environ(), inherited...), "PWD="+copyDir)
	ownGroup(cmd)
	log, err := cmd.CombinedOutput()
	if werr := os.WriteFile(filepath.Join(out, "check.log"), log, 0o600); werr != nil {
		return false, werr
	}
	if errors.Is(err, exec.ErrNotFound) {
		return false, fmt.Errorf("task check: %w", err)
	}
	return err == nil, nil
}

// checkOverlay refuses a folder that is missing, is not a folder, or holds
// anything but folders and regular files, links included.
func checkOverlay(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("not a directory")
	}
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && !d.Type().IsRegular() {
			return fmt.Errorf("%s is not a regular file", path)
		}
		return nil
	})
}

// copyOverlay writes every file under src into dst with the same relative
// name, dot names included, replacing what is there. It checks again, so a
// link added after the flag was read still stops the run.
func copyOverlay(src, dst string) error {
	if err := checkOverlay(src); err != nil {
		return err
	}
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(to, 0o700)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// Never write through a link the run may have left behind.
		if err := os.Remove(to); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return os.WriteFile(to, raw, 0o700)
	})
}
