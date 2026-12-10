package qrtx

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core/testroot"
)

var lockNow = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

// headedLock builds a lock file whose header hash matches its body.
func headedLock(name string, fetched time.Time, body string) string {
	sum := sha256.Sum256([]byte(body))
	return fmt.Sprintf("%s name=%s hub=example.com/hub commit=abc123 sha256=%s fetched=%s -->\n%s", workspaceLockMarker, name, hex.EncodeToString(sum[:]), fetched.Format(time.RFC3339), body)
}

func workspaceRepo(t *testing.T, cfg, lock string) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, RepoConfigFile, cfg)
	if lock != "" {
		writeFile(t, root, DefaultWorkspaceLockFile, lock)
	}
	return root
}

func TestWorkspaceLockConfig(t *testing.T) {
	root := t.TempDir()
	cfg, err := LoadRepoConfig(root)
	if err != nil || cfg.Workspace != nil {
		t.Fatalf("no file: %+v %v", cfg.Workspace, err)
	}
	writeFile(t, root, RepoConfigFile, "workspace: {}\n")
	cfg, err = LoadRepoConfig(root)
	if err != nil || cfg.Workspace == nil || cfg.Workspace.Name != "W" || cfg.Workspace.Lock != DefaultWorkspaceLockFile || cfg.Workspace.MaxAge != "720h0m0s" {
		t.Fatalf("defaults: %+v %v", cfg.Workspace, err)
	}
	writeFile(t, root, RepoConfigFile, "workspace:\n  name: acme-1\n  lock: rules/ws.md\n  max_age: 48h\n")
	cfg, err = LoadRepoConfig(root)
	if err != nil || cfg.Workspace.Name != "acme-1" || cfg.Workspace.Lock != "rules/ws.md" || cfg.Workspace.MaxAge != "48h" {
		t.Fatalf("set: %+v %v", cfg.Workspace, err)
	}
	for _, bad := range []string{"a b", "a/b", "a:b"} {
		writeFile(t, root, RepoConfigFile, fmt.Sprintf("workspace:\n  name: %q\n", bad))
		if _, err := LoadRepoConfig(root); err == nil || !strings.Contains(err.Error(), "workspace.name") {
			t.Errorf("name %q: want an error naming workspace.name, got %v", bad, err)
		}
	}
	for _, bad := range []string{"lock: ../x.md", "lock: /etc/x.md", "max_age: soon", "max_age: -1h"} {
		writeFile(t, root, RepoConfigFile, "workspace:\n  "+bad+"\n")
		if _, err := LoadRepoConfig(root); err == nil || !strings.Contains(err.Error(), "workspace.") {
			t.Errorf("%s: want a workspace error, got %v", bad, err)
		}
	}
}

func TestWorkspaceLockParseAndStatus(t *testing.T) {
	body := "# Shared\n\n## Rule 1: Safe\n"
	lock := ParseWorkspaceLock(headedLock("acme", lockNow, body))
	if !lock.HasHeader || lock.Name != "acme" || lock.Hub != "example.com/hub" || lock.Commit != "abc123" || !lock.Fetched.Equal(lockNow) || lock.Body != body {
		t.Fatalf("parse: %+v", lock)
	}
	if plain := ParseWorkspaceLock(body); plain.HasHeader || plain.Body != body {
		t.Fatalf("headerless: %+v", plain)
	}

	status := func(lockText string) WorkspaceLockInfo {
		t.Helper()
		root := workspaceRepo(t, "workspace: {name: acme}\n", lockText)
		info, declared, err := WorkspaceLockStatus(root, lockNow)
		if err != nil || !declared {
			t.Fatalf("status: %v %v", declared, err)
		}
		return info
	}
	if info := status(""); info.State != LockMissing || !strings.Contains(info.Message, DefaultWorkspaceLockFile) {
		t.Fatalf("missing: %+v", info)
	}
	if info := status(headedLock("acme", lockNow.Add(-29*24*time.Hour), body)); info.State != LockOK || info.Message != "" {
		t.Fatalf("29 days old is healthy: %+v", info)
	}
	if info := status(headedLock("acme", lockNow.Add(-31*24*time.Hour), body)); info.State != LockStale || !strings.Contains(info.Message, "stale") {
		t.Fatalf("31 days old is stale: %+v", info)
	}
	edited := strings.Replace(headedLock("acme", lockNow, body), "Safe", "Unsafe", 1)
	if info := status(edited); info.State != LockModified || !strings.Contains(info.Message, "edited by hand") {
		t.Fatalf("edited: %+v", info)
	}
	if info := status(body); info.State != LockUnchecked || info.Message != "" {
		t.Fatalf("hand-kept lock is never checked: %+v", info)
	}
	if got := WorkspaceLockWarnings(t.TempDir(), lockNow); got != nil {
		t.Fatalf("no workspace, no warning: %v", got)
	}
}

func TestWorkspaceConstitutionLoad(t *testing.T) {
	repoRules := "# C\n\n## Rule 1: Tests first\n"
	lock := headedLock("acme", lockNow, "# Shared\n\n## Rule 1: Safe\n\n## Rule 3: Reviewed\n")
	root := workspaceRepo(t, "workspace: {name: acme}\n", lock)
	writeFile(t, root, DefaultConstitutionFile, repoRules)

	docs, err := LoadConstitution(root)
	if err != nil || len(docs) != 2 {
		t.Fatalf("docs: %+v %v", docs, err)
	}
	if docs[0].Path != DefaultConstitutionFile || docs[0].Scope != "" || docs[1].Path != DefaultWorkspaceLockFile || docs[1].Scope != "workspace" {
		t.Fatalf("order and scope: %+v", docs)
	}
	if got := strings.Join(docs[1].Rules, "|"); got != "acme/Rule 1: Safe|acme/Rule 3: Reviewed" {
		t.Fatalf("prefixed rules: %s", got)
	}
	raw, _ := json.Marshal(docs)
	if !strings.Contains(string(raw), `"scope":"workspace"`) || strings.Count(string(raw), `"scope"`) != 1 {
		t.Fatalf("scope only on the workspace document: %s", raw)
	}

	// A lock the repo has no constitution of its own for still loads.
	only := workspaceRepo(t, "workspace: {name: acme}\n", lock)
	if docs, err := LoadConstitution(only); err != nil || len(docs) != 1 || docs[0].Scope != "workspace" {
		t.Fatalf("lock alone: %+v %v", docs, err)
	}
	// A hand-kept lock with no header loads silently.
	plain := workspaceRepo(t, "workspace: {name: acme}\n", "## Rule 9: Mine\n")
	if docs, err := LoadConstitution(plain); err != nil || len(docs) != 1 || docs[0].Rules[0] != "acme/Rule 9: Mine" {
		t.Fatalf("headerless: %+v %v", docs, err)
	}
	// No workspace key: exactly the old output.
	none := t.TempDir()
	writeFile(t, none, DefaultConstitutionFile, repoRules)
	docs, err = LoadConstitution(none)
	raw, _ = json.Marshal(docs)
	if err != nil || strings.Contains(string(raw), "scope") {
		t.Fatalf("no workspace: %s %v", raw, err)
	}
	// A missing lock does not fail the loader.
	missing := workspaceRepo(t, "workspace: {name: acme}\n", "")
	writeFile(t, missing, DefaultConstitutionFile, repoRules)
	if docs, err := LoadConstitution(missing); err != nil || len(docs) != 1 {
		t.Fatalf("missing lock: %+v %v", docs, err)
	}
}

func TestWorkspaceConstitutionCite(t *testing.T) {
	docs := []ConstitutionDoc{
		{Path: "sdd/constitution.md", Rules: []string{"Rule 1: Tests first"}},
		{Path: DefaultWorkspaceLockFile, Scope: "workspace", Rules: []string{"acme/Rule 1: Safe", "acme/Rule 3: Reviewed"}},
	}
	cases := map[string]string{
		"C1 acme/Rule 1 → safe":      "acme/Rule 1: Safe",
		"C2 Rule 1 → tests":          "Rule 1: Tests first",
		"C3 acme/Rule 3 → reviewed":  "acme/Rule 3: Reviewed",
		"C4 Rule 3 → only in a lock": "",
	}
	for line, want := range cases {
		if got := citedRule(line, docs); got != want {
			t.Errorf("%q cited %q, want %q", line, got, want)
		}
	}

	// finish-propose's own check agrees: both cited forms pass, a bare rule
	// that only the lock holds does not.
	root := workspaceRepo(t, "workspace: {name: acme}\n", headedLock("acme", lockNow, "## Rule 1: Safe\n\n## Rule 3: Reviewed\n"))
	writeFile(t, root, DefaultConstitutionFile, "# C\n\n## Rule 1: Tests first\n")
	plan := func(lines string) string {
		return "## Why\n\nx\n\n## Constitution\n\n" + lines + "\n## Review\n\n- None: x\n"
	}
	if err := validateConstitutionSection(root, "s", plan("- C1 acme/Rule 1 → safe\n- C2 Rule 1 → tests\n")); err != nil {
		t.Fatalf("both forms: %v", err)
	}
	if err := validateConstitutionSection(root, "s", plan("- C1 Rule 3 → reviewed\n")); err == nil || !strings.Contains(err.Error(), "names no rule") {
		t.Fatalf("bare rule only the lock holds: %v", err)
	}
}

func TestWorkspaceConstitutionAccept(t *testing.T) {
	lock := headedLock("acme", lockNow, "## Rule 1: Shared one\n")
	root := queueRepo(t)
	writeFile(t, root, RepoConfigFile, "workspace: {name: acme}\n")
	writeFile(t, root, DefaultWorkspaceLockFile, lock)
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	p, err := ProposeRule(root, "Alpha", "body", "ev", now)
	if err != nil {
		t.Fatal(err)
	}
	res, err := AcceptProposal(root, p.ID, "yes", now)
	if err != nil || res.Path != DefaultConstitutionFile {
		t.Fatalf("accept: %+v %v", res, err)
	}
	repoRaw, _ := os.ReadFile(filepath.Join(root, DefaultConstitutionFile))
	if !strings.Contains(string(repoRaw), "## Rule 3: Alpha") {
		t.Fatalf("numbered from the repo file alone (rules 1 and 2): %s", repoRaw)
	}
	lockRaw, _ := os.ReadFile(filepath.Join(root, DefaultWorkspaceLockFile))
	if string(lockRaw) != lock {
		t.Fatalf("lock changed:\n%s", lockRaw)
	}
}

func TestWorkspaceConstitutionPropose(t *testing.T) {
	root := workspaceRepo(t, "workspace: {name: acme}\n", headedLock("acme", lockNow, "## Rule 4: No force pushes\n"))
	if err := os.MkdirAll(filepath.Join(root, "sdd"), 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	_, err := ProposeRule(root, "No force pushes", "body", "ev", now)
	if err == nil || !strings.Contains(err.Error(), "Rule 4") || !strings.Contains(err.Error(), DefaultWorkspaceLockFile) {
		t.Fatalf("want the existing shared rule and its lock path, got %v", err)
	}
	if list, err := ListProposals(root, false); err != nil || len(list) != 0 {
		t.Fatalf("queue must be unchanged: %v %v", list, err)
	}
}

// ticTacToePlan copies the finish-propose example into root and returns its text.
func ticTacToePlan(t *testing.T, root string) string {
	t.Helper()
	src := filepath.Join(testroot.Dir(t), "examples", "tic-tac-toe", "sdd", "changes", "tic-tac-toe", "change.sdd.md")
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "sdd/changes/tic-tac-toe/change.sdd.md", string(raw))
	return string(raw)
}

func TestWorkspaceGateFinish(t *testing.T) {
	// Missing lock, and the repo has no constitution of its own: still fails.
	root := t.TempDir()
	ticTacToePlan(t, root)
	writeFile(t, root, RepoConfigFile, "workspace: {name: acme}\n")
	err := FinishPropose(root, "tic-tac-toe", io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), DefaultWorkspaceLockFile) {
		t.Fatalf("missing lock must fail and name the path, got %v", err)
	}

	// A lock that is edited by hand or stale only warns.
	plan := ticTacToePlan(t, root)
	withSection := strings.Replace(plan, "## Review\n", "## Constitution\n\n- C1 acme/Rule 1 → V1.1 checks it\n\n## Review\n", 1)
	writeFile(t, root, "sdd/changes/tic-tac-toe/change.sdd.md", withSection)
	body := "## Rule 1: Safe\n"
	edited := strings.Replace(headedLock("acme", time.Now(), body), "Safe", "Unsafe", 1)
	for name, tc := range map[string]struct{ lock, want string }{
		"edited":     {edited, "edited by hand"},
		"stale":      {headedLock("acme", time.Now().Add(-31*24*time.Hour), body), "stale"},
		"fresh":      {headedLock("acme", time.Now().Add(-29*24*time.Hour), body), ""},
		"headerless": {body, ""},
	} {
		writeFile(t, root, DefaultWorkspaceLockFile, tc.lock)
		var out, errOut bytes.Buffer
		if err := FinishPropose(root, "tic-tac-toe", &out, &errOut); err != nil {
			t.Fatalf("%s: a lock that is present must not fail finish-propose: %v", name, err)
		}
		if tc.want == "" && strings.Contains(errOut.String(), "workspace lock") {
			t.Errorf("%s: want no workspace warning, got %q", name, errOut.String())
		}
		if tc.want != "" && !strings.Contains(errOut.String(), "warning: workspace lock") || !strings.Contains(errOut.String(), tc.want) {
			t.Errorf("%s: want a %q warning, got %q", name, tc.want, errOut.String())
		}
	}
}
