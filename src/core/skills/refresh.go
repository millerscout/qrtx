package skills

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// StampFile records, next to the installed skills, the qrtx version that wrote
// them and the hash of each file as written. A file whose hash still matches
// is an untouched copy of an older bundle, so Refresh may replace it; any
// other difference is a local edit.
const StampFile = ".qrtx-skills.json"

type stamp struct {
	Version string            `json:"version"`
	Skills  map[string]string `json:"skills"`
	// Agents is the same record for the agent file (see agent.go).
	Agents map[string]string `json:"agents,omitempty"`
}

func hashOf(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func readStamp(dir string) stamp {
	var st stamp
	if raw, err := os.ReadFile(filepath.Join(dir, StampFile)); err == nil {
		_ = json.Unmarshal(raw, &st)
	}
	if st.Skills == nil {
		st.Skills = map[string]string{}
	}
	return st
}

// RecordStamp stores the hash of each installed skill that equals the bundled
// one, and the qrtx version. Skills that differ keep their earlier entry. It
// writes nothing when no skill directory exists under dir.
func RecordStamp(dir, version string) error { return writeStamp(dir, version, readStamp(dir)) }

// writeStamp rewrites the stamp only when its content changes, so a run that
// changes nothing leaves the file's modification time alone.
func writeStamp(dir, version string, st stamp) error {
	any := false
	for _, name := range Names {
		want, err := Read(name)
		if err != nil {
			return err
		}
		have, err := os.ReadFile(filepath.Join(dir, name, "SKILL.md"))
		if err != nil {
			continue
		}
		any = true
		if bytes.Equal(have, want) {
			st.Skills[name] = hashOf(want)
		}
	}
	if !any {
		return nil
	}
	st.Version = version
	out, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	path := filepath.Join(dir, StampFile)
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, out) {
		return nil
	}
	return os.WriteFile(path, out, 0o644)
}

// StampVersion is the qrtx version that last installed or refreshed the skills
// under dir, empty when there is no stamp.
func StampVersion(dir string) string { return readStamp(dir).Version }

// Answer is what the user said about replacing an unstamped skill.
type Answer int

const (
	NoAnswer Answer = iota // input ended: skip, record nothing
	Replace                // replace it with the bundled skill
	Keep                   // keep it and do not ask again
)

// keptMark is stored for a skill the user chose to keep, so refresh stops
// asking about it. It never equals a file hash.
const keptMark = "kept"

// Installed reports whether dir holds at least one bundled skill.
func Installed(dir string) bool {
	for _, name := range Names {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

// RefreshResult is a Result with the reason a skill was skipped or kept.
type RefreshResult struct {
	Result
	Note string
}

// RefreshOptions tune RefreshWith.
type RefreshOptions struct {
	// Root is the project root. With it, a skill reached through a symlink is
	// written when SKILL.md resolves to a regular file under Root; without it
	// every symlinked skill is skipped.
	Root string
	// DryRun reports what would happen and writes nothing, not even the stamp.
	// Actions are "would update" and "would keep" in place of "updated" and
	// "skipped" for local edits.
	DryRun bool
	// Version is recorded in the stamp.
	Version string
	// Ask decides an unstamped, differing skill (see Answer). Nil skips it.
	Ask func(name, path string) Answer
}

// Refresh is RefreshWith with no project root: it never writes through a
// symlink.
func Refresh(dir, version string, ask func(name, path string) Answer) ([]Result, error) {
	rr, err := RefreshWith(dir, RefreshOptions{Version: version, Ask: ask})
	out := make([]Result, len(rr))
	for i, r := range rr {
		out[i] = r.Result
	}
	return out, err
}

// within reports whether path is root or lies under it. Both must be resolved.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// RefreshWith brings the skills already installed under dir up to the bundled
// text and records the stamp. It never creates a skill that is absent and
// never replaces a file that differs from what the stamp says qrtx wrote
// ("skipped"). A copy with no stamp entry that differs from the bundle
// (installed before stamps existed) is replaced only when Ask returns Replace;
// Keep records the choice so it is not asked again; NoAnswer (input ended) and
// a nil Ask skip it without recording anything.
func RefreshWith(dir string, opt RefreshOptions) ([]RefreshResult, error) {
	st := readStamp(dir)
	var out []RefreshResult
	rootReal := ""
	if opt.Root != "" {
		if r, err := filepath.EvalSymlinks(opt.Root); err == nil {
			rootReal = r
		}
	}
	for _, name := range Names {
		want, err := Read(name)
		if err != nil {
			return out, err
		}
		skillDir := filepath.Join(dir, name)
		dirInfo, err := os.Lstat(skillDir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return out, err
		}
		path := filepath.Join(skillDir, "SKILL.md")
		target := path
		linked := dirInfo.Mode()&fs.ModeSymlink != 0
		if fi, err := os.Lstat(path); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			linked = true
		}
		if linked {
			skip := func(note string) {
				out = append(out, RefreshResult{Result{name, path, "skipped"}, note})
			}
			resolved, err := filepath.EvalSymlinks(path)
			switch {
			case rootReal == "":
				if err != nil {
					skip("dangling symlink")
				} else {
					skip("a symlink; not written through")
				}
				continue
			case err != nil:
				skip("dangling symlink")
				continue
			case !within(rootReal, resolved):
				skip(fmt.Sprintf("symlink to %s, outside the project", resolved))
				continue
			}
			if fi, err := os.Stat(resolved); err != nil || !fi.Mode().IsRegular() {
				skip(fmt.Sprintf("symlink to %s, not a regular file", resolved))
				continue
			}
			target = resolved
		}
		have, err := os.ReadFile(target)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return out, err
		}
		add := func(action, note string) {
			out = append(out, RefreshResult{Result{name, path, action}, note})
		}
		kept := func(note string) {
			if opt.DryRun {
				add("would keep", note)
			} else {
				add("skipped", note)
			}
		}
		recorded, stamped := st.Skills[name]
		switch {
		case bytes.Equal(have, want):
			add("unchanged", "")
			continue
		case stamped && (recorded == keptMark || recorded != hashOf(have)):
			kept("local edits")
			continue
		case !stamped && (opt.Ask == nil || opt.DryRun):
			kept("local edits")
			continue
		case !stamped:
			switch opt.Ask(name, path) {
			case Replace:
			case Keep:
				st.Skills[name] = keptMark
				kept("local edits")
				continue
			default:
				kept("local edits")
				continue
			}
		}
		if opt.DryRun {
			add("would update", "")
			continue
		}
		if err := os.WriteFile(target, want, 0o644); err != nil {
			return out, err
		}
		add("updated", "")
	}
	if opt.DryRun {
		return out, nil
	}
	return out, writeStamp(dir, opt.Version, st)
}
