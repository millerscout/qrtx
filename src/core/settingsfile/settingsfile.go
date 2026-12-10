// Package settingsfile edits a settings file (Claude Code's settings.json, its
// CLAUDE.md) without losing what it does not own: it follows a symlink, keeps
// the file mode, refuses invalid JSON, refuses to overwrite a file that changed
// while it was edited, and can keep a capped number of backups.
//
// It imports nothing from qrtx, so skills and install can both use it.
package settingsfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// DefaultKeepBackups is how many backups are kept when Options.Backup is on and
// KeepBackups is zero.
const DefaultKeepBackups = 5

// backupInfix names a backup: <file>.qrtx-bak-<UTC timestamp>.
const backupInfix = ".qrtx-bak-"

// ErrChanged reports that the file changed between the read and the write.
var ErrChanged = errors.New("changed while it was being edited")

// Options says how a file is written.
type Options struct {
	// Backup copies the file to a timestamped sibling before the write, when
	// the file already exists and is about to change.
	Backup bool
	// KeepBackups caps the backups kept for the file; zero means
	// DefaultKeepBackups. Older ones are deleted after a new one is made.
	KeepBackups int
	// DryRun runs the edit and reports whether the file would change, and
	// writes nothing, not even a backup.
	DryRun bool
}

// Update parses the settings file at path (a missing or empty file is an empty
// object), calls fn on it, and writes it back when fn reports a change. The
// file's keys come out sorted, as encoding/json writes a map; every key and
// value fn left alone is kept. A symlink is followed, so the link stays a link
// and its target is edited. Invalid JSON, or a file that changed after it was
// read, returns an error naming the file and writes nothing.
func Update(path string, opt Options, fn func(settings map[string]any) (bool, error)) (bool, error) {
	return UpdateText(path, opt, func(raw []byte) ([]byte, bool, error) {
		settings := map[string]any{}
		if len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, &settings); err != nil {
				return nil, false, fmt.Errorf("%s: %v", path, err)
			}
		}
		changed, err := fn(settings)
		if err != nil || !changed {
			return nil, false, err
		}
		out, err := json.MarshalIndent(settings, "", "  ")
		if err != nil {
			return nil, false, err
		}
		return append(out, '\n'), true, nil
	})
}

// UpdateText reads the file at path (missing means empty), passes its bytes to
// fn, and writes what fn returns when it reports a change. It follows a
// symlink, keeps the mode, and refuses to write when the file changed after the
// read.
func UpdateText(path string, opt Options, fn func(raw []byte) ([]byte, bool, error)) (bool, error) {
	target := path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		target = resolved
	}
	raw, err := os.ReadFile(target)
	existed := err == nil
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	out, changed, err := fn(raw)
	if err != nil || !changed {
		return false, err
	}
	if opt.DryRun {
		return true, nil
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(target); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return false, err
	}
	// Another writer (Orca, the user) may have saved since the read.
	now, err := os.ReadFile(target)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if sha256.Sum256(now) != sha256.Sum256(raw) {
		return false, fmt.Errorf("%s: %w", path, ErrChanged)
	}
	if opt.Backup && existed {
		if err := backup(target, raw, mode, opt.KeepBackups); err != nil {
			return false, err
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), filepath.Base(target)+".tmp-*")
	if err != nil {
		return false, err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(out); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return false, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return false, err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		_ = os.Remove(tmpName)
		return false, err
	}
	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return false, err
	}
	return true, nil
}

// backup writes raw next to target and deletes the oldest backups beyond keep.
func backup(target string, raw []byte, mode os.FileMode, keep int) error {
	if keep <= 0 {
		keep = DefaultKeepBackups
	}
	name := target + backupInfix + time.Now().UTC().Format("20060102T150405.000000000Z")
	if err := os.WriteFile(name, raw, mode); err != nil {
		return err
	}
	matches, err := filepath.Glob(target + backupInfix + "*")
	if err != nil {
		return err
	}
	sort.Strings(matches)
	for len(matches) > keep {
		if err := os.Remove(matches[0]); err != nil && !os.IsNotExist(err) {
			return err
		}
		matches = matches[1:]
	}
	return nil
}

// IsBackup reports whether name is a backup this package made.
func IsBackup(name string) bool { return strings.Contains(filepath.Base(name), backupInfix) }
