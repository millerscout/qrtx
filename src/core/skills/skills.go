// Package skills embeds the agent skills for the spec-driven development workflow
// (sdd-propose, sdd-apply, sdd-archive), one directory each: SKILL.md and the
// references/*.md files it reads when their condition holds.
package skills

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

//go:embed sdd-*/SKILL.md sdd-*/references/*.md
var files embed.FS

// bundle is what gets installed; tests swap it to stand in for another release.
var bundle fs.FS = files

// Names lists the embedded skills in workflow order.
var Names = []string{"sdd-propose", "sdd-apply", "sdd-archive"}

const (
	coreFile = "SKILL.md"
	refsDir  = "references"
)

// Read returns the SKILL.md for name.
func Read(name string) ([]byte, error) {
	return ReadFile(name, coreFile)
}

// ReadFile returns one bundled file of a skill; rel is slash-separated and
// relative to the skill folder, as Files lists it.
func ReadFile(name, rel string) ([]byte, error) {
	return fs.ReadFile(bundle, name+"/"+rel)
}

// Files lists the bundled files of a skill: SKILL.md first, then its
// references in name order.
func Files(name string) ([]string, error) {
	refs, err := fs.Glob(bundle, name+"/"+refsDir+"/*.md")
	if err != nil {
		return nil, err
	}
	out := []string{coreFile}
	for _, r := range refs {
		out = append(out, refsDir+"/"+path.Base(r))
	}
	return out, nil
}

// stampKey is a file's key in the stamp: the skill's name for SKILL.md, the
// path under the skills folder for a reference.
func stampKey(name, rel string) string {
	if rel == coreFile {
		return name
	}
	return name + "/" + rel
}

// filePath is where a bundled file of a skill lives under dir.
func filePath(dir, name, rel string) string {
	return filepath.Join(dir, name, filepath.FromSlash(rel))
}

// isSymlink reports whether p itself is a symlink.
func isSymlink(p string) bool {
	info, err := os.Lstat(p)
	return err == nil && info.Mode()&fs.ModeSymlink != 0
}

// linkedPart returns the first of the skill folder, its references folder and
// the file that is a symlink, empty when none is.
func linkedPart(dir, name, rel string) string {
	p := filepath.Join(dir, name)
	if isSymlink(p) {
		return p
	}
	if rel != coreFile {
		if refs := filepath.Join(p, refsDir); isSymlink(refs) {
			return refs
		}
	}
	if f := filePath(dir, name, rel); isSymlink(f) {
		return f
	}
	return ""
}

// Result says what Install did for one skill.
type Result struct {
	Name   string
	Path   string
	Action string // "created", "updated", "unchanged" or "skipped"
}

type planned struct {
	path   string
	want   []byte
	exists bool
	same   bool
}

// plan reads what each bundled file of a skill would change under dir.
func plan(dir, name string) ([]planned, error) {
	rels, err := Files(name)
	if err != nil {
		return nil, err
	}
	var out []planned
	for _, rel := range rels {
		want, err := ReadFile(name, rel)
		if err != nil {
			return nil, err
		}
		p := planned{path: filePath(dir, name, rel), want: want}
		have, err := os.ReadFile(p.path)
		switch {
		case err == nil:
			p.exists, p.same = true, bytes.Equal(have, want)
		case !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func writeFile(p string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

// Install writes the files of each skill under dir/<name>. A differing file is
// replaced only when force is set. A skill or references directory that is a
// symlink is never written through.
func Install(dir string, force bool) ([]Result, error) {
	var out []Result
	for _, name := range Names {
		skillDir := filepath.Join(dir, name)
		for _, d := range []string{skillDir, filepath.Join(skillDir, refsDir)} {
			if isSymlink(d) {
				return out, fmt.Errorf("%s is a symlink; remove it or pass another --dir", d)
			}
		}
		todo, err := plan(dir, name)
		if err != nil {
			return out, err
		}
		for _, p := range todo {
			if p.exists && !p.same && !force {
				return out, fmt.Errorf("%s differs from the bundled skill; pass --force to replace it", p.path)
			}
		}
		res := Result{name, todo[0].path, "unchanged"}
		for _, p := range todo {
			if p.same {
				continue
			}
			if err := writeFile(p.path, p.want); err != nil {
				return out, err
			}
			res.Action = "updated"
		}
		if !todo[0].exists {
			res.Action = "created"
		}
		out = append(out, res)
	}
	return out, nil
}

// InstallKeep installs the files that are absent and leaves every other one as
// it is. A skill with a local copy that differs is reported "skipped", with the
// path of that copy, and the others still install.
func InstallKeep(dir string) ([]Result, error) {
	var out []Result
	for _, name := range Names {
		skillDir := filepath.Join(dir, name)
		if isSymlink(skillDir) {
			out = append(out, Result{name, skillDir, "skipped"})
			continue
		}
		todo, err := plan(dir, name)
		if err != nil {
			return out, err
		}
		res := Result{name, todo[0].path, "unchanged"}
		skipped := ""
		for i, p := range todo {
			linked := i > 0 && isSymlink(filepath.Join(skillDir, refsDir))
			switch {
			case p.same:
			case p.exists || linked:
				if skipped == "" {
					skipped = p.path
				}
			default:
				if err := writeFile(p.path, p.want); err != nil {
					return out, err
				}
				res.Action = "created"
			}
		}
		if skipped != "" {
			res.Path, res.Action = skipped, "skipped"
		}
		out = append(out, res)
	}
	return out, nil
}
