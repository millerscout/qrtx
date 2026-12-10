package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A citation of a shared rule that does not exist must not pass because the
// repo holds a rule with the same bare name.
func TestWorkspaceConstitutionCiteMissingShared(t *testing.T) {
	root := workspaceRepo(t, "workspace: {name: acme}\n", headedLock("acme", lockNow, "## Rule 3: Reviewed\n"))
	writeFile(t, root, DefaultConstitutionFile, "# C\n\n## Rule 1: Tests first\n")
	plan := func(line string) string {
		return "## Why\n\nx\n\n## Constitution\n\n" + line + "\n\n## Review\n\n- None: x\n"
	}
	for _, line := range []string{"- C1 acme/Rule 1 → x", "- C1 acme/Rule 9 → x"} {
		if err := validateConstitutionSection(root, "s", plan(line)); err == nil || !strings.Contains(err.Error(), "names no rule") {
			t.Errorf("%q: want names-no-rule, got %v", line, err)
		}
	}
	for _, line := range []string{"- C1 Rule 1 → x", "- C1 acme/Rule 3 → x"} {
		if err := validateConstitutionSection(root, "s", plan(line)); err != nil {
			t.Errorf("%q: %v", line, err)
		}
	}
}

// A lock that cannot be read is reported like a missing one and never aborts
// a command that only reads the constitution.
func TestWorkspaceLockUnreadable(t *testing.T) {
	root := workspaceRepo(t, "workspace: {name: acme}\n", "")
	if err := os.MkdirAll(filepath.Join(root, DefaultWorkspaceLockFile), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, DefaultConstitutionFile, "# C\n\n## Rule 1: Tests first\n")
	info, declared, err := WorkspaceLockStatus(root, lockNow)
	if err != nil || !declared || info.State != LockUnreadable || info.Message == "" {
		t.Fatalf("directory lock: %+v %v %v", info, declared, err)
	}
	if docs, err := LoadConstitution(root); err != nil || len(docs) != 1 {
		t.Fatalf("the loader must carry on without the lock: %+v %v", docs, err)
	}
	plan := "## Why\n\nx\n\n## Constitution\n\n- None: x\n\n## Review\n\n- None: x\n"
	if err := validateConstitutionSection(root, "s", plan); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Fatalf("finish-propose must fail on an unreadable lock: %v", err)
	}

	// A link that leaves the repository is refused, not followed.
	out := t.TempDir()
	writeFile(t, out, "x.md", "## Rule 7: Outside\n")
	link := workspaceRepo(t, "workspace: {name: acme}\n", "")
	if err := os.MkdirAll(filepath.Join(link, "sdd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(out, "x.md"), filepath.Join(link, DefaultWorkspaceLockFile)); err != nil {
		t.Skipf("no symlinks: %v", err)
	}
	if info, _, _ := WorkspaceLockStatus(link, lockNow); info.State != LockUnreadable {
		t.Fatalf("outside link: %+v", info)
	}
	if docs, err := LoadConstitution(link); err != nil || len(docs) != 0 {
		t.Fatalf("outside link must add no rules: %+v %v", docs, err)
	}
}

// A lock file name that merely starts with two dots is inside the repository,
// and the lock cannot also be listed as a repo constitution file.
func TestWorkspaceLockConfigPaths(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, RepoConfigFile, "workspace:\n  lock: ..notes.md\n")
	if _, err := LoadRepoConfig(root); err != nil {
		t.Fatalf("..notes.md is inside the repo: %v", err)
	}
	for _, lock := range []string{"..", "../x.md"} {
		writeFile(t, root, RepoConfigFile, "workspace:\n  lock: "+lock+"\n")
		if _, err := LoadRepoConfig(root); err == nil {
			t.Errorf("lock %q must be refused", lock)
		}
	}
	writeFile(t, root, RepoConfigFile, "workspace: {name: acme}\nconstitution:\n  - sdd/workspace-constitution.lock.md\n")
	if _, err := LoadRepoConfig(root); err == nil || !strings.Contains(err.Error(), "workspace lock") {
		t.Fatalf("lock listed as a constitution file: %v", err)
	}
}
