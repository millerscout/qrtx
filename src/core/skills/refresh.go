package skills

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// StampFile records, next to the installed skills, the qrtx version that wrote
// them and the hash of each file as written. A file whose hash still matches
// is an untouched copy of an older bundle, so Refresh may replace it; any
// other difference is a local edit.
const StampFile = ".qrtx-skills.json"

type stamp struct {
	Version string            `json:"version"`
	Skills  map[string]string `json:"skills"`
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
	return os.WriteFile(filepath.Join(dir, StampFile), append(out, '\n'), 0o644)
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

// Refresh brings the skills already installed under dir up to the bundled
// text and records the stamp. It never creates a skill that is absent, never
// writes through a symlink, and never replaces a file that differs from what
// the stamp says qrtx wrote ("skipped"). A copy with no stamp entry that
// differs from the bundle (installed before stamps existed) is replaced only
// when ask returns Replace; Keep records the choice so it is not asked again;
// NoAnswer (input ended) and a nil ask skip it without recording anything.
func Refresh(dir, version string, ask func(name, path string) Answer) ([]Result, error) {
	st := readStamp(dir)
	var out []Result
	for _, name := range Names {
		want, err := Read(name)
		if err != nil {
			return out, err
		}
		skillDir := filepath.Join(dir, name)
		info, err := os.Lstat(skillDir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return out, err
		}
		path := filepath.Join(skillDir, "SKILL.md")
		if info.Mode()&fs.ModeSymlink != 0 {
			out = append(out, Result{name, skillDir, "skipped"})
			continue
		}
		if fi, err := os.Lstat(path); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
			out = append(out, Result{name, path, "skipped"})
			continue
		}
		have, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return out, err
		}
		recorded, stamped := st.Skills[name]
		switch {
		case bytes.Equal(have, want):
			out = append(out, Result{name, path, "unchanged"})
			continue
		case stamped && (recorded == keptMark || recorded != hashOf(have)):
			out = append(out, Result{name, path, "skipped"})
			continue
		case !stamped && ask == nil:
			out = append(out, Result{name, path, "skipped"})
			continue
		case !stamped:
			switch ask(name, path) {
			case Replace:
			case Keep:
				st.Skills[name] = keptMark
				out = append(out, Result{name, path, "skipped"})
				continue
			default:
				out = append(out, Result{name, path, "skipped"})
				continue
			}
		}
		if err := os.WriteFile(path, want, 0o644); err != nil {
			return out, err
		}
		out = append(out, Result{name, path, "updated"})
	}
	return out, writeStamp(dir, version, st)
}
