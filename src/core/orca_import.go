package qrtx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// OrcaTaskFile is the file Orca keeps in a multi-repo task folder.
const OrcaTaskFile = ".orca-task-folder.json"

// OrcaMember is one repository of a task folder, with nothing that belongs to
// one machine: no absolute path, no id, no inode, no branch.
type OrcaMember struct {
	Name   string `yaml:"name"`
	Path   string `yaml:"path"`
	Kind   string `yaml:"kind"`
	Remote string `yaml:"remote"`
}

// OrcaImport is the portable member list of an Orca task folder.
type OrcaImport struct {
	Repos []OrcaMember `yaml:"repos"`

	// guarded holds the folders an output file must stay out of: the task
	// folder and each member's source and checkout path.
	guarded []string
}

// orcaTaskJSON is the part of .orca-task-folder.json this reads. Fields it does
// not name are ignored, as the file belongs to Orca and may grow.
type orcaTaskJSON struct {
	TaskRootPath string `json:"taskRootPath"`
	Members      *[]struct {
		DisplayName  string `json:"displayName"`
		Kind         string `json:"kind"`
		SourcePath   string `json:"sourcePath"`
		CheckoutPath string `json:"checkoutPath"`
		RelativePath string `json:"relativePath"`
	} `json:"members"`
}

// ImportOrcaTaskFolder reads the .orca-task-folder.json in dir or the nearest
// folder above it, and returns its members as a portable list. The remote of a
// git member comes from `git remote get-url origin` in the member's source
// repository, with user information removed. A member whose remote cannot be
// had is listed with an empty remote and a warning. It only reads.
func ImportOrcaTaskFolder(dir string) (*OrcaImport, []string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, nil, err
	}
	file := ""
	for d := abs; ; {
		cand := filepath.Join(d, OrcaTaskFile)
		if _, err := os.Stat(cand); err == nil {
			file = cand
			break
		}
		parent := filepath.Dir(d)
		if parent == d {
			return nil, nil, fmt.Errorf("no %s in %s or a folder above it", OrcaTaskFile, abs)
		}
		d = parent
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", file, err)
	}
	var doc orcaTaskJSON
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", file, err)
	}
	if doc.Members == nil {
		return nil, nil, fmt.Errorf("%s: no members list", file)
	}
	imp := &OrcaImport{guarded: []string{filepath.Dir(file)}}
	if doc.TaskRootPath != "" {
		imp.guarded = append(imp.guarded, doc.TaskRootPath)
	}
	var warns []string
	for _, m := range *doc.Members {
		name := m.DisplayName
		if name == "" && m.RelativePath != "" && !strings.HasPrefix(m.RelativePath, "/") {
			name = filepath.Base(m.RelativePath)
		}
		member := OrcaMember{Name: name, Path: m.RelativePath, Kind: m.Kind}
		if m.RelativePath == "" || filepath.IsAbs(m.RelativePath) || strings.HasPrefix(m.RelativePath, "/") {
			member.Path = ""
			warns = append(warns, fmt.Sprintf("member %s: relativePath is missing or absolute, path left empty", name))
		}
		for _, p := range []string{m.SourcePath, m.CheckoutPath} {
			if p != "" {
				imp.guarded = append(imp.guarded, p)
			}
		}
		if m.Kind == "git" {
			remote, warn := orcaRemote(m.SourcePath)
			member.Remote = remote
			if warn != "" {
				warns = append(warns, fmt.Sprintf("member %s: %s", name, warn))
			}
		}
		imp.Repos = append(imp.Repos, member)
	}
	return imp, warns, nil
}

// orcaRemote returns the origin of the repository at src, cleaned, or a
// warning saying why there is none.
func orcaRemote(src string) (remote, warn string) {
	if src == "" {
		return "", "no source path, remote left empty"
	}
	if _, err := os.Stat(src); err != nil {
		return "", "source repository is gone, remote left empty"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", src, "remote", "get-url", "origin")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", "could not read origin (no origin, or git is not available), remote left empty"
	}
	raw := strings.TrimSpace(out.String())
	if raw == "" {
		return "", "origin is empty, remote left empty"
	}
	if strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "file:") {
		return "", "origin is a local path, remote left empty"
	}
	if strings.Contains(raw, "://") {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || strings.Contains(u.Host, "@") {
			return "", "origin is not a plain URL, remote left empty"
		}
		if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return "", "origin has a query or fragment that could hold a credential, remote left empty"
		}
		u.User = nil
		return u.String(), ""
	}
	// scp-style user@host:path. A login name (git@) is no secret; a colon before
	// the @ makes it user:password.
	if i := strings.LastIndex(raw, "@"); i >= 0 && strings.Contains(raw[:i], ":") {
		return "", "origin holds a credential, remote left empty"
	}
	return raw, ""
}

// YAML renders the list in member order.
func (o *OrcaImport) YAML() ([]byte, error) {
	body, err := yaml.Marshal(o)
	if err != nil {
		return nil, err
	}
	head := "# Repositories of an Orca task folder, from " + OrcaTaskFile + ".\n" +
		"# Portable: no absolute path, id or branch. Generated by qrtx workspace import-orca.\n"
	return append([]byte(head), body...), nil
}

// OutsideOrcaFolder returns an error when out lies inside the task folder or
// inside a member's source or checkout path, links followed.
func OutsideOrcaFolder(imp *OrcaImport, out string) error {
	target, err := resolveForCompare(filepath.Dir(out))
	if err != nil {
		return err
	}
	for _, g := range imp.guarded {
		guard, err := resolveForCompare(g)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(guard, target)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("%s is inside %s: write the list outside the Orca folder and the member repositories", out, g)
		}
	}
	return nil
}

// resolveForCompare makes p absolute and follows links through the longest
// part of it that exists.
func resolveForCompare(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	rest := ""
	for cur := abs; ; {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest), nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// WriteOrcaImport writes data to out through a temporary file in the same
// folder, so a failure leaves no partial file. It refuses an existing out
// unless force is set.
func WriteOrcaImport(out string, data []byte, force bool) error {
	dir := filepath.Dir(out)
	tmp, err := os.CreateTemp(dir, ".qrtx-import-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		return err
	}
	if force {
		return os.Rename(name, out)
	}
	err = os.Link(name, out)
	if err == nil {
		return nil
	}
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s exists: use --force to replace it", out)
	}
	// No hard links here (exFAT, some network mounts): create the file exclusively.
	f, ferr := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if ferr != nil {
		if errors.Is(ferr, os.ErrExist) {
			return fmt.Errorf("%s exists: use --force to replace it", out)
		}
		return ferr
	}
	if _, werr := f.Write(data); werr != nil {
		f.Close()
		os.Remove(out)
		return werr
	}
	if cerr := f.Close(); cerr != nil {
		os.Remove(out)
		return cerr
	}
	return nil
}
