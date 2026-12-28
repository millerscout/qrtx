package qrtx

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type landEnv struct {
	t *testing.T
	// root is the local project, top its repository, other a second clone that
	// stands for the merged pull request.
	root, top, bare, other, fake, rel string
}

const landYAML = "tracker:\n  backend: fake\n  timeout: 5\n  review_status: In Review\n"

// newLandEnv is a repository with a bare origin and the fake tracker, with the
// daemon switches cleared so that a pass really runs.
func newLandEnv(t *testing.T, rel, yaml string) *landEnv {
	t.Helper()
	e := newLandTracker(t, rel)
	e.top = t.TempDir()
	e.root = filepath.Join(e.top, rel)
	e.bare = filepath.Join(t.TempDir(), "origin.git")
	e.other = filepath.Join(t.TempDir(), "other")
	e.buildRepos(yaml)
	return e
}

// newLandTracker is the part of a landEnv that is not a repository: the fake
// tracker and the daemon switches.
func newLandTracker(t *testing.T, rel string) *landEnv {
	t.Helper()
	e := &landEnv{t: t, rel: rel, fake: t.TempDir()}
	t.Setenv("QRTX_FAKE_DIR", e.fake)
	installHelper(t, "qrtx-tracker-fake")
	// A heartbeat must not start the test binary as a daemon.
	saved := DaemonCommand
	DaemonCommand = func() (string, []string, error) { return "git", []string{"--version"}, nil }
	t.Cleanup(func() { DaemonCommand = saved })
	t.Setenv("QRTX_NO_DAEMON", "")
	t.Setenv("CI", "")
	return e
}

// buildRepos makes the repository at top, its bare origin and the other clone.
func (e *landEnv) buildRepos(yaml string) {
	t := e.t
	t.Helper()
	if err := os.MkdirAll(e.top, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepoT(t, e.top)
	writeT(t, e.root, RepoConfigFile, yaml)
	gitT(t, e.top, "add", ".")
	gitT(t, e.top, "commit", "-q", "-m", "cfg")
	gitT(t, e.top, "init", "-q", "--bare", "-b", "main", e.bare)
	gitT(t, e.top, "remote", "add", "origin", e.bare)
	gitT(t, e.top, "push", "-q", "-u", "origin", "main")
	gitT(t, e.top, "clone", "-q", e.bare, e.other)
}

// orca-workspace-cleanup S12: auto-land lands cards and leaves workspaces.
func TestAutoLandNoOrca(t *testing.T) {
	e := newMergedCleanupEnv(t, "", "demo", "squash")
	e.orcaLists()
	e.wantDone(e.run(), "F-1")
	if got := e.orca.calls(); len(got) != 0 {
		t.Errorf("Orca was called: %v", got)
	}
	if !exists(e.wtTop) {
		t.Error("the workspace was removed")
	}
}

func manifest(slug string, issues ...string) string {
	out := "```change\nname: " + slug + "\nstatus: planning\n"
	if len(issues) > 0 {
		out += "issues: [\"" + strings.Join(issues, "\", \"") + "\"]\n"
	}
	return out + "```\n"
}

func writeArchive(t *testing.T, root, date, slug string) {
	t.Helper()
	writeT(t, root, "sdd/changes/archive/"+date+"-"+slug+"/change.sdd.md", manifest(slug))
}

// merge puts the archive of slug on origin's main without the local checkout.
func (e *landEnv) merge(date, slug string) {
	e.t.Helper()
	gitT(e.t, e.other, "pull", "-q")
	writeArchive(e.t, filepath.Join(e.other, e.rel), date, slug)
	gitT(e.t, e.other, "add", ".")
	gitT(e.t, e.other, "commit", "-q", "-m", "squash "+slug)
	gitT(e.t, e.other, "push", "-q")
}

// link is a change link of this repository.
func (e *landEnv) link(change string) SDDRef {
	return SDDRef{Repo: RepoName(e.root), Change: change}
}

func inReviewCard(id string, refs ...SDDRef) Issue {
	return Issue{ID: id, Title: "Card " + id, Status: IssueStatus{Name: "In Review", Category: CategoryStarted}, Refs: refs}
}

// expire forgets the last-run stamp, as the passing of an interval would.
func expireAutoLand(t *testing.T, root string) {
	t.Helper()
	dir := StateDir(root)
	st, err := readAutoLandState(dir)
	if err != nil {
		t.Fatal(err)
	}
	st.Run = map[string]time.Time{}
	if exists(filepath.Join(dir, autoLandFile)) {
		if err := writeAutoLandState(dir, st); err != nil {
			t.Fatal(err)
		}
	}
}

// pass runs one due pass from root and returns its log.
func (e *landEnv) pass(root string) (string, error) {
	e.t.Helper()
	expireAutoLand(e.t, root)
	log := &lockedBuffer{}
	err := autoLand(root, log)
	return log.String(), err
}

func (e *landEnv) run() string {
	e.t.Helper()
	log, err := e.pass(e.root)
	if err != nil {
		e.t.Fatalf("pass: %v\n%s", err, log)
	}
	return log
}

func (e *landEnv) wantDone(log string, ids ...string) {
	e.t.Helper()
	for _, id := range ids {
		if is := fakeIssue(e.t, id); is.Status.Category != CategoryCompleted {
			e.t.Errorf("%s not closed: %+v\n%s", id, is.Status, log)
		}
	}
}

func (e *landEnv) wantInReview(log string, ids ...string) {
	e.t.Helper()
	for _, id := range ids {
		if is := fakeIssue(e.t, id); is.Status.Category != CategoryStarted {
			e.t.Errorf("%s moved: %+v\n%s", id, is.Status, log)
		}
	}
}

func (e *landEnv) calls(op string) int {
	n := 0
	for _, l := range fakeLog(e.fake) {
		if l == op {
			n++
		}
	}
	return n
}

func (e *landEnv) worktree(name string) string {
	e.t.Helper()
	p := filepath.Join(e.t.TempDir(), name)
	gitT(e.t, e.top, "worktree", "add", "-q", "-b", name, p, "main")
	return filepath.Join(p, e.rel)
}

func TestAutoLandSquashMergeNotPulled(t *testing.T) {
	// S1, S2: the local checkout still holds the change as active, and the
	// card's id is not the one any manifest names.
	e := newLandEnv(t, "", landYAML)
	writeT(t, e.root, "sdd/changes/demo/change.sdd.md", manifest("demo", "fake:OLD-1", "fake:F-9"))
	e.merge("2026-01-02", "demo")
	seedFake(t, e.fake, inReviewCard("F-9", e.link("demo")), inReviewCard("F-2", e.link("unmerged")))
	log := e.run()
	e.wantDone(log, "F-9")
	e.wantInReview(log, "F-2")
	if exists(filepath.Join(e.root, "sdd", "changes", "archive")) {
		t.Fatal("the checkout was pulled")
	}
}

func TestAutoLandBranchArchiveOnly(t *testing.T) {
	// S3: an archive on this branch, even on a local main, is not a merge.
	e := newLandEnv(t, "", landYAML)
	writeArchive(t, e.root, "2026-01-02", "demo")
	gitT(t, e.top, "add", ".")
	gitT(t, e.top, "commit", "-q", "-m", "archive")
	e.merge("2026-01-01", "older")
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.wantInReview(e.run(), "F-1")
	gitT(t, e.top, "pull", "-q", "--rebase")
	gitT(t, e.top, "push", "-q")
	e.wantDone(e.run(), "F-1")
}

func TestAutoLandEveryLink(t *testing.T) {
	// S4
	e := newLandEnv(t, "", landYAML)
	e.merge("2026-01-02", "demo")
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo"), e.link("second")))
	e.wantInReview(e.run(), "F-1")
	e.merge("2026-01-03", "second")
	e.wantDone(e.run(), "F-1")
}

func TestAutoLandLinksThatHold(t *testing.T) {
	// S5
	e := newLandEnv(t, "", landYAML+"project: mine\n")
	e.merge("2026-01-02", "demo")
	mine := func(change, role string) SDDRef {
		return SDDRef{Repo: RepoName(e.root), Project: "mine", Change: change, Role: role}
	}
	seedFake(t, e.fake,
		inReviewCard("F-1", mine("demo", ""), mine("later", "deferred")),
		inReviewCard("F-2", mine("demo", ""), SDDRef{Repo: "github.com/o/r", Project: "mine", Change: "demo"}),
		inReviewCard("F-3", mine("demo", ""), SDDRef{Repo: RepoName(e.root), Project: "theirs", Change: "demo"}),
		inReviewCard("F-4"),
		inReviewCard("F-5", mine("demo", "phase"), mine("demo", "deferred"), mine("demo", "domain")),
	)
	log := e.run()
	e.wantDone(log, "F-1")
	e.wantInReview(log, "F-2", "F-3", "F-4", "F-5")
}

func TestAutoLandSubproject(t *testing.T) {
	// S5: below the git top level the link's project has to match.
	e := newLandEnv(t, "api", landYAML)
	e.merge("2026-01-02", "demo")
	link := func(project string) SDDRef { return SDDRef{Repo: RepoName(e.root), Project: project, Change: "demo"} }
	seedFake(t, e.fake, inReviewCard("F-1", link("api")), inReviewCard("F-2", link("web")))
	log := e.run()
	e.wantDone(log, "F-1")
	e.wantInReview(log, "F-2")
}

func TestAutoLandReusedSlug(t *testing.T) {
	// S6: the checkout holds the archive and a new change of the same slug.
	e := newLandEnv(t, "", landYAML)
	e.merge("2026-01-02", "demo")
	gitT(t, e.top, "pull", "-q")
	writeT(t, e.root, "sdd/changes/demo/change.sdd.md", manifest("demo"))
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.wantInReview(e.run(), "F-1")
	if err := os.RemoveAll(filepath.Join(e.root, "sdd", "changes", "demo")); err != nil {
		t.Fatal(err)
	}
	e.wantDone(e.run(), "F-1")
}

func TestAutoLandActiveManifestHolds(t *testing.T) {
	// S13: another worktree's active change links the card.
	e := newLandEnv(t, "", landYAML)
	e.merge("2026-01-02", "demo")
	wt := e.worktree("next")
	writeT(t, wt, "sdd/changes/follow-up/change.sdd.md", manifest("follow-up", "fake:F-1"))
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.wantInReview(e.run(), "F-1")
	// A manifest that cannot be read may link any card.
	writeT(t, wt, "sdd/changes/follow-up/change.sdd.md", "half written")
	log, err := e.pass(e.root)
	if err == nil || !strings.Contains(err.Error(), "follow-up") {
		t.Fatalf("broken manifest: %v", err)
	}
	e.wantInReview(log, "F-1")
	if err := os.RemoveAll(filepath.Join(wt, "sdd")); err != nil {
		t.Fatal(err)
	}
	e.wantDone(e.run(), "F-1")
}

func TestAutoLandLaterArchiveHolds(t *testing.T) {
	// S14
	e := newLandEnv(t, "", landYAML)
	e.merge("2026-01-02", "demo")
	wt := e.worktree("again")
	writeArchive(t, wt, "2026-02-02", "demo")
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.wantInReview(e.run(), "F-1")
	if err := os.RemoveAll(filepath.Join(wt, "sdd")); err != nil {
		t.Fatal(err)
	}
	e.wantDone(e.run(), "F-1")
}

func TestAutoLandUnmergedArchiveLinksHold(t *testing.T) {
	// S13: a change archived on a branch still links its card.
	e := newLandEnv(t, "", landYAML)
	e.merge("2026-01-02", "demo")
	wt := e.worktree("next")
	writeT(t, wt, "sdd/changes/archive/2026-02-02-follow-up/change.sdd.md", manifest("follow-up", "fake:F-1"))
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.wantInReview(e.run(), "F-1")
	if err := os.RemoveAll(filepath.Join(wt, "sdd")); err != nil {
		t.Fatal(err)
	}
	e.wantDone(e.run(), "F-1")
}

func TestAutoLandSameDayReuseHolds(t *testing.T) {
	// S14: the folder name matches origin's, the text does not.
	e := newLandEnv(t, "api", landYAML)
	e.merge("2026-01-02", "demo")
	wt := e.worktree("again")
	path := "sdd/changes/archive/2026-01-02-demo/change.sdd.md"
	writeT(t, wt, path, manifest("demo")+"\nMore work.\n")
	seedFake(t, e.fake, inReviewCard("F-1", SDDRef{Repo: RepoName(e.root), Project: "api", Change: "demo"}))
	e.wantInReview(e.run(), "F-1")
	// The same text checked out with CRLF line endings is the merged archive.
	gitT(t, e.top, "config", "core.autocrlf", "true")
	writeT(t, wt, path, strings.ReplaceAll(manifest("demo"), "\n", "\r\n"))
	e.wantDone(e.run(), "F-1")
}

func TestAutoLandUnstartedReviewColumn(t *testing.T) {
	// A review column the board files as not started (Planka, custom Kaneo).
	e := newLandEnv(t, "", landYAML)
	card := inReviewCard("F-1", e.link("demo"))
	card.Status.Category = CategoryUnstarted
	seedFake(t, e.fake, card)
	if err := os.WriteFile(filepath.Join(e.fake, "by-category"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	e.merge("2026-01-02", "demo")
	log := e.run()
	e.wantDone(log, "F-1")
}

// holdsFromCheckout checks that the active change in the checkout at main holds
// a card when the pass runs from root.
func (e *landEnv) holdsFromCheckout(root, main string) {
	e.t.Helper()
	writeT(e.t, main, "sdd/changes/follow-up/change.sdd.md", manifest("follow-up", "fake:F-1"))
	log, err := e.pass(root)
	if err != nil {
		e.t.Fatalf("pass: %v\n%s", err, log)
	}
	e.wantInReview(log, "F-1")
	if err := os.RemoveAll(filepath.Join(main, "sdd", "changes", "follow-up")); err != nil {
		e.t.Fatal(err)
	}
	if log, err = e.pass(root); err != nil {
		e.t.Fatalf("pass: %v\n%s", err, log)
	}
	e.wantDone(log, "F-1")
}

func TestAutoLandSeparateGitDir(t *testing.T) {
	e := newLandEnv(t, "", landYAML)
	e.merge("2026-01-02", "demo")
	gitT(t, e.top, "init", "-q", "--separate-git-dir", filepath.Join(t.TempDir(), "repo.git"))
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.holdsFromCheckout(e.root, e.root)
}

func TestAutoLandSubmodule(t *testing.T) {
	e := newLandEnv(t, "", landYAML)
	e.merge("2026-01-02", "demo")
	super := newGitRepoT(t)
	gitT(t, super, "-c", "protocol.file.allow=always", "submodule", "add", "-q", e.bare, "sub")
	sub := filepath.Join(super, "sub")
	e.root, e.top = sub, sub
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.holdsFromCheckout(sub, sub)
	// From a linked worktree the submodule's checkout is found too.
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	if err := os.Remove(filepath.Join(StateDir(sub), autoLandFile)); err != nil {
		t.Fatal(err)
	}
	e.holdsFromCheckout(e.worktree("linked"), sub)
}

func TestAutoLandSlowPassLeavesTickRunning(t *testing.T) {
	root := t.TempDir()
	writeT(t, root, RepoConfigFile, "sync:\n  tick: 50ms\n")
	if _, err := Heartbeat(root, SessionInfo{ID: "A"}, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	var ticks, slow atomic.Int32
	savedRoot, savedSlow := daemonRootWork, daemonSlowWork
	t.Cleanup(func() { daemonRootWork, daemonSlowWork = savedRoot, savedSlow })
	daemonRootWork = []daemonWork{func(string, io.Writer) { ticks.Add(1) }}
	daemonSlowWork = []daemonWork{func(string, io.Writer) { slow.Add(1); <-release }}
	d := startTestDaemon(t, root, root)
	t.Cleanup(unblock)
	if !pollT(10*time.Second, func() bool { return slow.Load() == 1 && ticks.Load() > 3 }) {
		t.Fatalf("ticks %d slow %d:\n%s", ticks.Load(), slow.Load(), d.log)
	}
	// A stop waits for the running slow step.
	stopped := make(chan error, 1)
	go func() {
		_, err := StopDaemon(root, 20*time.Second)
		stopped <- err
	}()
	if !pollT(10*time.Second, func() bool { return strings.Contains(d.log.String(), "waiting for the running step") }) {
		t.Fatalf("no wait:\n%s", d.log)
	}
	if !d.running() {
		t.Fatal("the daemon left a step running")
	}
	unblock()
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if n := slow.Load(); n != 1 {
		t.Fatalf("slow work ran %d times", n)
	}
}

func TestAutoLandOff(t *testing.T) {
	// S7: nothing is fetched, listed or moved.
	cases := map[string]func(t *testing.T, e *landEnv){
		"CI":             func(t *testing.T, e *landEnv) { t.Setenv("CI", "1") },
		"QRTX_NO_DAEMON": func(t *testing.T, e *landEnv) { t.Setenv("QRTX_NO_DAEMON", "1") },
		"--no-daemon": func(t *testing.T, e *landEnv) {
			NoDaemon = true
			t.Cleanup(func() { NoDaemon = false })
		},
		"no origin": func(t *testing.T, e *landEnv) { gitT(t, e.top, "remote", "rename", "origin", "upstream") },
		"file backend": func(t *testing.T, e *landEnv) {
			writeT(t, e.root, RepoConfigFile, "tracker:\n  backend: file\n  review_status: In Review\n")
		},
		"no review_status": func(t *testing.T, e *landEnv) {
			writeT(t, e.root, RepoConfigFile, "tracker:\n  backend: fake\n")
		},
	}
	for name, off := range cases {
		t.Run(name, func(t *testing.T) {
			e := newLandEnv(t, "", landYAML)
			seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
			e.merge("2026-01-02", "demo")
			before, _ := gitOut(e.top, "for-each-ref", "--format=%(objectname)", "refs/remotes")
			off(t, e)
			log := e.run()
			e.wantInReview(log, "F-1")
			after, _ := gitOut(e.top, "for-each-ref", "--format=%(objectname)", "refs/remotes")
			if before != after || len(fakeLog(e.fake)) != 0 {
				t.Fatalf("fetched or called the tracker: %q %q %v", before, after, fakeLog(e.fake))
			}
		})
	}
}

func TestAutoLandFetchFails(t *testing.T) {
	// S8: the last known origin ref is used.
	e := newLandEnv(t, "", landYAML)
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.merge("2026-01-02", "demo")
	gitT(t, e.top, "fetch", "-q")
	if err := os.Rename(e.bare, e.bare+".away"); err != nil {
		t.Fatal(err)
	}
	log := e.run()
	e.wantDone(log, "F-1")
	if !strings.Contains(log, "using the last known origin") {
		t.Fatalf("log: %s", log)
	}
}

func TestAutoLandTrackerDownRetries(t *testing.T) {
	// S8: a failed pass is stamped and tried again at the next interval.
	e := newLandEnv(t, "", landYAML)
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.merge("2026-01-02", "demo")
	setFakeMode(t, e.fake, "down")
	if _, err := e.pass(e.root); err == nil {
		t.Fatal("an unreachable tracker reported no error")
	}
	setFakeMode(t, e.fake, "")
	calls := len(fakeLog(e.fake))
	if err := autoLand(e.root, &lockedBuffer{}); err != nil {
		t.Fatal(err)
	}
	if len(fakeLog(e.fake)) != calls {
		t.Fatalf("tried again within the interval: %v", fakeLog(e.fake))
	}
	e.wantDone(e.run(), "F-1")
}

func TestAutoLandReopenedCardStays(t *testing.T) {
	// S9
	e := newLandEnv(t, "", landYAML)
	card := inReviewCard("F-1", e.link("demo"))
	seedFake(t, e.fake, card)
	e.merge("2026-01-02", "demo")
	e.wantDone(e.run(), "F-1")
	seedFake(t, e.fake, card)
	e.wantInReview(e.run(), "F-1")
	if n := e.calls(OpTransitionIssue); n != 1 {
		t.Fatalf("%d transitions", n)
	}
	// A later archive of the slug is other work, and closes it again.
	e.merge("2026-02-02", "demo")
	e.wantDone(e.run(), "F-1")
}

func TestAutoLandTwoWorktreesOnce(t *testing.T) {
	// S10
	e := newLandEnv(t, "", landYAML)
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.merge("2026-01-02", "demo")
	wt := e.worktree("second")
	var wg sync.WaitGroup
	for _, root := range []string{e.root, wt} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := autoLand(root, &lockedBuffer{}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	e.wantDone("", "F-1")
	// The record is the project's: a later due pass from either sends nothing.
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	if _, err := e.pass(wt); err != nil {
		t.Fatal(err)
	}
	if n := e.calls(OpTransitionIssue); n != 1 {
		t.Fatalf("%d transitions: %v", n, fakeLog(e.fake))
	}
}

func TestAutoLandInbox(t *testing.T) {
	// S11
	e := newLandEnv(t, "", landYAML)
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	who := SessionInfo{ID: "s1"}
	if _, err := Heartbeat(e.root, who, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	e.merge("2026-01-02", "demo")
	log := e.run()
	evs, err := Inbox(e.root, who, time.Now(), 0)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, ev := range evs {
		lines = append(lines, ev.Summary())
	}
	got := strings.Join(lines, "\n")
	if !strings.Contains(got, "auto_land fake:F-1") || !strings.Contains(got, "demo merged") {
		t.Fatalf("inbox %q\n%s", got, log)
	}
	if !strings.Contains(log, "closed fake:F-1") {
		t.Fatalf("log %q", log)
	}
}

func TestAutoLandSwitch(t *testing.T) {
	// S12
	e := newLandEnv(t, "", landYAML)
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.merge("2026-01-02", "demo")
	wt := e.worktree("older")
	writeT(t, wt, RepoConfigFile, landYAML+"  auto_land: false\n")
	log := e.run()
	e.wantInReview(log, "F-1")
	if len(fakeLog(e.fake)) != 0 {
		t.Fatalf("tracker called: %v", fakeLog(e.fake))
	}
	// Manual land is not affected.
	writeArchive(t, e.root, "2026-01-02", "demo")
	writeT(t, e.root, "sdd/changes/archive/2026-01-02-demo/change.sdd.md", manifest("demo", "fake:F-1"))
	writeT(t, e.root, RepoConfigFile, landYAML+"  auto_land: false\n")
	if res, err := QueueLand(e.root, "demo"); err != nil || len(res.Refs) != 1 {
		t.Fatalf("land: %+v %v", res, err)
	}
	writeT(t, e.root, RepoConfigFile, landYAML)
	writeT(t, wt, RepoConfigFile, landYAML)
	// The hand-written archive differs from origin's, which would hold the card.
	if err := os.RemoveAll(filepath.Join(e.root, "sdd")); err != nil {
		t.Fatal(err)
	}
	e.wantDone(e.run(), "F-1")
}

func TestAutoLandTrackerConfigKept(t *testing.T) {
	// S12: setup and migration write the block without naming auto_land.
	root, _ := fakeRepo(t, "  auto_land: false\n")
	for _, next := range []TrackerConfig{
		{Backend: "fake", ReviewStatus: "In Review"},
		{Backend: "file", Previous: []PreviousTracker{{Backend: "fake", Mode: MigrateNone}}},
	} {
		if _, err := SetTrackerConfig(root, next); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadRepoConfig(root)
		if err != nil {
			t.Fatal(err)
		}
		if v := cfg.Tracker.AutoLand; v == nil || *v {
			t.Fatalf("auto_land lost writing %s", next.Backend)
		}
		if s, _, err := loadTrackerSettings(root); err != nil || s.AutoLand {
			t.Fatalf("settings: %v %v", s.AutoLand, err)
		}
	}
	off := false
	rule := trackerRule{Backend: "fake", AutoLand: &off}
	if s, err := validateTrackerConfig(rule.block()); err != nil || s.AutoLand || !trackerRuleKeys["auto_land"] {
		t.Fatalf("rule: %v %v", s.AutoLand, err)
	}
	block := TrackerConfig{Backend: "file", AutoLand: &off, Applied: &AppliedTracker{Backend: "fake"}}
	if c := appliedConfig(block); c.AutoLand == nil || *c.AutoLand {
		t.Fatal("applied config drops auto_land")
	}
}

func TestAutoLandCardMovedOrWriteFails(t *testing.T) {
	// S15
	e := newLandEnv(t, "", landYAML)
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.merge("2026-01-02", "demo")
	if _, err := Heartbeat(e.root, SessionInfo{ID: "s1"}, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(e.fake, "get-status")
	if err := os.WriteFile(moved, []byte("In Progress"), 0o644); err != nil {
		t.Fatal(err)
	}
	e.run()
	if n := e.calls(OpTransitionIssue); n != 0 {
		t.Fatalf("a card that left review was written %d times", n)
	}
	down := filepath.Join(e.fake, "transition-down")
	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(down, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	log := e.run()
	e.wantInReview(log, "F-1")
	evs, err := Inbox(e.root, SessionInfo{ID: "s1"}, time.Now(), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range evs {
		if ev.Kind == EventAutoLand {
			t.Fatalf("a failed write was announced: %+v", ev)
		}
	}
	if err := os.Remove(down); err != nil {
		t.Fatal(err)
	}
	e.wantDone(e.run(), "F-1")
}

func TestAutoLandFollowsCursor(t *testing.T) {
	// D9
	e := newLandEnv(t, "", landYAML)
	seedFake(t, e.fake, inReviewCard("F-1", e.link("unmerged")), inReviewCard("F-2", e.link("demo")))
	e.merge("2026-01-02", "demo")
	if err := os.WriteFile(filepath.Join(e.fake, "paged"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	log := e.run()
	e.wantDone(log, "F-2")
	e.wantInReview(log, "F-1")
}

func TestAutoLandDaemonTick(t *testing.T) {
	// The daemon's first tick runs the pass for a live session.
	e := newLandEnv(t, "", landYAML+"sync:\n  tick: 100ms\n")
	seedFake(t, e.fake, inReviewCard("F-1", e.link("demo")))
	e.merge("2026-01-02", "demo")
	before, _ := gitOut(e.top, "rev-parse", "refs/remotes/origin/main")
	if _, err := Heartbeat(e.root, SessionInfo{ID: "s1"}, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	// S8: what a session start runs neither fetches nor calls the tracker.
	if after, _ := gitOut(e.top, "rev-parse", "refs/remotes/origin/main"); after != before || len(fakeLog(e.fake)) != 0 {
		t.Fatalf("heartbeat fetched or called the tracker: %q %q %v", before, after, fakeLog(e.fake))
	}
	d := startTestDaemon(t, e.root, e.root)
	if !pollT(20*time.Second, func() bool { return strings.Contains(d.log.String(), "closed fake:F-1") }) {
		t.Fatalf("not closed:\n%s", d.log)
	}
}
