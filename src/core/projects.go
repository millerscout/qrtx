package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/millerscout/qrtx/src/core/skills"
)

// ProjectsFile is the list of projects qrtx has set up or refreshed, which
// `qrtx update --all` walks: $QRTX_PROJECTS_FILE, else projects.json in the
// qrtx user config directory. Empty when no location can be found.
func ProjectsFile() string {
	if p := strings.TrimSpace(os.Getenv("QRTX_PROJECTS_FILE")); p != "" {
		return p
	}
	dir := qrtxConfigDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "projects.json")
}

type projectsDoc struct {
	Projects []string `json:"projects"`
}

// ErrProjectsInvalid means the list file exists but is not valid JSON of the
// expected shape. It is never overwritten.
var ErrProjectsInvalid = errors.New("projects list is not valid JSON")

// Projects returns the remembered project roots, sorted. A missing file is an
// empty list; an invalid one returns ErrProjectsInvalid.
func Projects() ([]string, error) {
	path := ProjectsFile()
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc projectsDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%w: %s", ErrProjectsInvalid, path)
	}
	sort.Strings(doc.Projects)
	return doc.Projects, nil
}

func writeProjects(list []string) error {
	path := ProjectsFile()
	if path == "" {
		return errors.New("no user config directory; set QRTX_PROJECTS_FILE")
	}
	sort.Strings(list)
	out, err := json.MarshalIndent(projectsDoc{Projects: list}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".projects-*.json")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(append(out, '\n'))
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp.Name())
		return errors.Join(werr, cerr)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

// CanonicalPath is root as an absolute path with symlinks resolved, so one
// project reached by two paths (a link, /tmp against /private/tmp) is one
// entry. It falls back to the absolute path when the path cannot be resolved.
func CanonicalPath(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		return root
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

// RememberProject adds root to the list once, by its canonical path. A linked
// git worktree counts like any other project. An invalid list file is left as
// it was and ErrProjectsInvalid is returned.
func RememberProject(root string) error {
	abs := CanonicalPath(root)
	list, err := Projects()
	if err != nil {
		return err
	}
	for _, p := range list {
		if p == abs {
			return nil
		}
	}
	return writeProjects(append(list, abs))
}

// StampBehind reports whether skills stamped with version stamp are behind the
// running qrtx. A build that is not a release counts nothing as behind; an
// empty or non-release stamp is behind a release; a newer stamp is not.
func StampBehind(stamp, running string) bool {
	if !IsReleaseVersion(running) {
		return false
	}
	if !IsReleaseVersion(stamp) {
		return true
	}
	return versionNewer(stamp, running)
}

// ProjectStamp is the qrtx version that last wrote the sdd skills in root, and
// whether that is behind the running version.
func ProjectStamp(root, running string) (stamp string, behind bool) {
	stamp = skills.StampVersion(filepath.Join(root, ".claude", "skills"))
	return stamp, StampBehind(stamp, running)
}

// ProjectsBehind counts the remembered projects, other than except, that still
// exist, hold sdd skills and are behind running. An unreadable list counts none.
func ProjectsBehind(except, running string) int {
	list, err := Projects()
	if err != nil {
		return 0
	}
	if except != "" {
		except = CanonicalPath(except)
	}
	n := 0
	for _, p := range list {
		if p == except || CanonicalPath(p) == except {
			continue
		}
		if !skills.Installed(filepath.Join(p, ".claude", "skills")) {
			continue
		}
		if _, behind := ProjectStamp(p, running); behind {
			n++
		}
	}
	return n
}

// ForgetProjects removes the given roots from the list.
func ForgetProjects(roots ...string) error {
	if len(roots) == 0 {
		return nil
	}
	drop := map[string]bool{}
	for _, r := range roots {
		drop[r] = true
	}
	list, err := Projects()
	if err != nil {
		return err
	}
	kept := list[:0:0]
	for _, p := range list {
		if !drop[p] {
			kept = append(kept, p)
		}
	}
	if len(kept) == len(list) {
		return nil
	}
	return writeProjects(kept)
}
