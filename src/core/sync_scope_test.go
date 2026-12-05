package qrtx

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Tests for who receives sync notices and what they carry (change
// sync-notice-scope).

const scopeConfig = "sync:\n  interval: 1ms\n"

// scopeTree is one repository: a main worktree, a second worktree for
// receivers, a third where the events happen, and a subproject in each.
type scopeTree struct{ main, wt, actor string }

func scopeGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func scopeWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func scopeManifest(root string) string {
	return filepath.Join(root, "sdd", "changes", "demo", "change.sdd.md")
}

// newScopeTree makes root (which already holds .sdd.yaml) a git repository
// with a demo change, a subproject and two more worktrees.
func newScopeTree(t *testing.T, root, manifest string) scopeTree {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git")
	}
	scopeWrite(t, filepath.Join(root, "svc", RepoConfigFile), scopeConfig)
	scopeWrite(t, scopeManifest(root), manifest)
	scopeGit(t, root, "init", "-q", "-b", "main")
	scopeGit(t, root, "add", "-A")
	scopeGit(t, root, "commit", "-q", "-m", "demo")
	base := t.TempDir()
	tree := scopeTree{main: root, wt: filepath.Join(base, "wt"), actor: filepath.Join(base, "actor")}
	scopeGit(t, root, "worktree", "add", "-q", "-b", "feature", tree.wt)
	scopeGit(t, root, "worktree", "add", "-q", "-b", "actor", tree.actor)
	return tree
}

// scopeReceiver is a session whose inbox a test reads from root.
type scopeReceiver struct {
	root string
	who  SessionInfo
}

func scopeBegin(t *testing.T, root, id string) scopeReceiver {
	t.Helper()
	r := scopeReceiver{root, ResolveSession(root, id, "")}
	if _, err := Heartbeat(root, r.who, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r scopeReceiver) inbox(t *testing.T) []SyncEvent {
	t.Helper()
	evs, err := Inbox(r.root, r.who, time.Now(), 0)
	if err != nil {
		t.Fatalf("%s inbox: %v", r.who.ID, err)
	}
	return evs
}

// scopeLines names each event by kind, session and subject.
func scopeLines(evs []SyncEvent) []string {
	out := []string{}
	for _, e := range evs {
		out = append(out, strings.Join([]string{e.Kind, e.Session, e.Key, e.Change, e.Task}, "|"))
	}
	return out
}

func scopeClaim(t *testing.T, root string, who SessionInfo, key string, release bool, at time.Time) {
	t.Helper()
	if err := Claim(root, who, key, release, at, false); err != nil {
		t.Fatal(err)
	}
}

// scopeAllKinds causes one notice of every kind in tree. The task tick and
// the sessions are in the actor worktree, where no receiver works, so no
// receiver's inbox hides the tick as its own.
func scopeAllKinds(t *testing.T, tree scopeTree, fake string) {
	t.Helper()
	now := time.Now()
	e := scopeBegin(t, tree.actor, "E").who
	scopeClaim(t, tree.actor, e, "demo/1.1", false, now)
	scopeClaim(t, tree.actor, e, "demo/1.1", true, now)

	var log strings.Builder
	watchRoot(tree.main, &log)
	path := scopeManifest(tree.actor)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	scopeWrite(t, path, strings.Replace(string(raw), "- [ ]", "- [x]", 1))
	later := now.Add(time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
	watchRoot(tree.main, &log)

	issue := Issue{ID: "F-1", Title: "VISIBLE-TITLE", Description: "SENTINELBODY", Status: IssueStatus{Category: CategoryUnstarted}, UpdatedAt: "1"}
	seedFake(t, fake, issue)
	pollRoot(tree.main, &log)
	issue.UpdatedAt = "2"
	seedFake(t, fake, issue)
	time.Sleep(5 * time.Millisecond)
	pollRoot(tree.main, &log)

	if err := EndSession(tree.actor, e, time.Now()); err != nil {
		t.Fatal(err)
	}
	// X's lease is already over when it claims; the next transaction
	// expires it.
	svc := filepath.Join(tree.actor, "svc")
	x := ResolveSession(svc, "X", "")
	scopeClaim(t, svc, x, "demo/2.2", false, time.Now().Add(-48*time.Hour))
	scopeBegin(t, svc, "Z")
	if log.Len() > 0 {
		t.Fatalf("watch or poll: %s", log.String())
	}
}

// S1: every worktree and subproject of one repository gets every notice.
func TestScopeSharedNotices(t *testing.T) {
	root, fake := fakeRepo(t, scopeConfig)
	tree := newScopeTree(t, root, "## Tasks\n\n- [ ] 1.1 First task\n")
	dir, _ := trackerStateDir(tree.main)
	var receivers []scopeReceiver
	for id, at := range map[string]string{
		"main": tree.main, "main-svc": filepath.Join(tree.main, "svc"),
		"wt": tree.wt, "wt-svc": filepath.Join(tree.wt, "svc"),
	} {
		got, _ := trackerStateDir(at)
		a, errA := os.Stat(filepath.Dir(got))
		b, errB := os.Stat(filepath.Dir(dir))
		if errA != nil || errB != nil || !os.SameFile(a, b) {
			t.Fatalf("%s keeps its state in %s, main in %s", id, got, dir)
		}
		receivers = append(receivers, scopeBegin(t, at, id))
	}
	scopeAllKinds(t, tree, fake)
	want := []string{
		"claim|E|demo/1.1||",
		"release|E|demo/1.1||",
		"task_progress|||demo|1.1",
		"remote_change||fake:F-1||",
		"session_end|E|||",
		"claim|X|demo/2.2||",
		"claim_expired|X|demo/2.2||",
	}
	for _, r := range receivers {
		if got := scopeLines(r.inbox(t)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", r.who.ID, got, want)
		}
	}
}

// S3: a session in another repository gets none of them, however close the
// two repositories are.
func TestScopeUnrelatedRepos(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: runs in CI and nightly")
	}
	for _, kind := range []string{"second repository", "separate clone", "nested repository"} {
		t.Run(kind, func(t *testing.T) {
			root, fake := fakeRepo(t, scopeConfig)
			tree := newScopeTree(t, root, "## Tasks\n\n- [ ] 1.1 First task\n")
			var other string
			switch kind {
			case "second repository":
				other = t.TempDir()
				scopeWrite(t, filepath.Join(other, RepoConfigFile), scopeConfig)
				scopeGit(t, other, "init", "-q", "-b", "main")
			case "separate clone":
				other = filepath.Join(t.TempDir(), "clone")
				scopeGit(t, root, "clone", "-q", root, other)
			case "nested repository":
				other = filepath.Join(root, "vendor", "nested")
				scopeWrite(t, filepath.Join(other, RepoConfigFile), scopeConfig)
				scopeGit(t, other, "init", "-q", "-b", "main")
			}
			source := scopeBegin(t, tree.main, "source")
			outsider := scopeBegin(t, other, "outsider")
			scopeClaim(t, other, scopeBegin(t, other, "peer").who, "other/9.9", false, time.Now())
			scopeAllKinds(t, tree, fake)

			if got, want := scopeLines(outsider.inbox(t)), []string{"claim|peer|other/9.9||"}; !reflect.DeepEqual(got, want) {
				t.Errorf("outsider got %q, want %q", got, want)
			}
			got := scopeLines(source.inbox(t))
			if len(got) != 7 || strings.Contains(strings.Join(got, " "), "peer") {
				t.Errorf("source got %q, want its repository's 7 events", got)
			}
		})
	}
}

// S5: a notice names things; it carries no task text, plan prose or issue
// body. The issue title is meant to show.
func TestScopeNoticeContent(t *testing.T) {
	root, fake := fakeRepo(t, scopeConfig)
	tree := newScopeTree(t, root, "## Why\n\nSENTINELPROSE explains it.\n\n## Tasks\n\n- [ ] SENTINELTASK write it\n")
	receiver := scopeBegin(t, tree.main, "reader")
	scopeAllKinds(t, tree, fake)

	evs := receiver.inbox(t)
	var seen strings.Builder
	var tasks, remotes int
	for _, e := range evs {
		b, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		seen.WriteString(e.Summary() + "\n" + string(b) + "\n")
		switch e.Kind {
		case EventTaskProgress:
			tasks++
			if !regexp.MustCompile(`^h[0-9a-f]{8}$`).MatchString(e.Task) {
				t.Errorf("unnumbered task id %q, want a hash", e.Task)
			}
		case EventRemoteChange:
			remotes++
			if e.Detail != "VISIBLE-TITLE [unstarted]" {
				t.Errorf("remote detail %q", e.Detail)
			}
		}
	}
	if tasks != 1 || remotes != 1 {
		t.Fatalf("got %d task and %d remote notices: %s", tasks, remotes, seen.String())
	}
	dir, _ := trackerStateDir(tree.main)
	for _, name := range []string{syncEventsFile, syncStateFile} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		seen.Write(b)
	}
	if i := strings.Index(seen.String(), "SENTINEL"); i >= 0 {
		t.Errorf("plan or issue text leaked: …%.120s", seen.String()[i:])
	}
}
