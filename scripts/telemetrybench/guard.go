package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

func userSettings() (string, error) {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "settings.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "settings.json"), nil
}

func readSettings(path string) (env map[string]any, all map[string]any, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	env, _ = all["env"].(map[string]any)
	return env, all, nil
}

// checkSettings refuses an extra settings file that could move or stop the
// export, or the session hook that starts the receiver.
func checkSettings(path string) error {
	if path == "" {
		return nil
	}
	env, all, err := readSettings(path)
	if err != nil {
		return fmt.Errorf("--settings: %w", err)
	}
	if off, _ := all["disableAllHooks"].(bool); off {
		return errors.New("--settings disables hooks; remove disableAllHooks")
	}
	for k := range env {
		if strings.HasPrefix(k, "OTEL_") || k == "CLAUDE_CODE_ENABLE_TELEMETRY" || k == telemetry.EnvDir {
			return fmt.Errorf("--settings sets the telemetry variable %s", k)
		}
	}
	return nil
}

// settingsStore names the store the user settings point at, and the settings
// file, without starting anything.
func settingsStore() (store, path string, err error) {
	path, err = userSettings()
	if err != nil {
		return "", "", err
	}
	env, _, err := readSettings(path)
	if err != nil {
		return "", "", fmt.Errorf("telemetry is not enabled: %w", err)
	}
	store, _ = env[telemetry.EnvDir].(string)
	if !filepath.IsAbs(store) {
		return "", "", fmt.Errorf("telemetry is not enabled: %s names no store in %s", path, telemetry.EnvDir)
	}
	return store, path, nil
}

// preconditions finds the store named in the user settings, makes sure its
// receiver runs and returns a check to repeat around each run.
func preconditions() (string, func() error, error) {
	store, path, err := settingsStore()
	if err != nil {
		return "", nil, err
	}
	check := func() error {
		st, err := telemetry.Status(store, path)
		switch {
		case err != nil:
			return err
		case !st.Enabled:
			return errors.New("telemetry is not enabled")
		case st.Receiver != telemetry.Running:
			return fmt.Errorf("the receiver is %s", st.Receiver)
		case len(st.Conflicts) > 0:
			return fmt.Errorf("conflicting telemetry settings: %s", strings.Join(st.Conflicts, ", "))
		}
		for k, v := range st.Keys {
			if v != "present" {
				return fmt.Errorf("telemetry setting %s is %s", k, v)
			}
		}
		return nil
	}
	if _, err := telemetry.Start(store); err != nil {
		return "", nil, fmt.Errorf("cannot start the receiver: %w", err)
	}
	if err := check(); err != nil {
		return "", nil, err
	}
	return store, check, nil
}

// newDir creates the output directory, which must be new and outside any git
// repository. An empty path means a new temporary directory.
func newDir(path string) (string, error) {
	parent := os.TempDir()
	if path != "" {
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		if _, err := os.Lstat(abs); err == nil {
			return "", fmt.Errorf("%s already exists", abs)
		}
		path, parent = abs, filepath.Dir(abs)
	}
	if _, err := os.Stat(parent); err != nil {
		return "", err
	}
	cmd := exec.Command("git", "-C", parent, "rev-parse", "--git-dir")
	cmd.Env = cleanEnv(os.Environ(), "GIT_DIR", "GIT_WORK_TREE")
	if cmd.Run() == nil {
		return "", fmt.Errorf("%s is inside a git repository", parent)
	}
	var err error
	if path == "" {
		path, err = os.MkdirTemp("", "telemetrybench-")
	} else {
		err = os.Mkdir(path, 0o700)
	}
	if err != nil {
		return "", err
	}
	// qrtx names a project by its resolved path, so use that everywhere
	// (macOS temporary folders are behind a symlink).
	return filepath.EvalSymlinks(path)
}
