package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fileRepo is a repo on the file backend (no tracker block) with a fake
// plugin installed for the target.
func fileRepo(t *testing.T) (root, dir string) {
	t.Helper()
	root = t.TempDir()
	dir = t.TempDir()
	t.Setenv("QRTX_FAKE_DIR", dir)
	installHelper(t, "qrtx-tracker-fake", "sdd-child")
	return root, dir
}

func fileIssue(t *testing.T, root, title, cat string, labels ...string) Issue {
	t.Helper()
	is, err := newFileTracker(root).CreateIssue(CreateIssueInput{Title: title, Category: cat, Labels: labels, ClientRef: NewClientRef("", "", title, NewNonce())})
	if err != nil {
		t.Fatal(err)
	}
	return is
}

func writePlan(t *testing.T, root, slug string, refs ...string) {
	t.Helper()
	dir := filepath.Join(root, "sdd", "changes", slug)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	q := make([]string, len(refs))
	for i, r := range refs {
		q[i] = `"` + r + `"`
	}
	body := "```change\nname: " + slug + "\nstatus: planning\nissues: [" + strings.Join(q, ", ") + "]\n```\n\n## Why\n\nx\n"
	if err := os.WriteFile(filepath.Join(dir, changeFileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func planRefs(t *testing.T, root, slug string) []string {
	t.Helper()
	man, err := readChangeManifest(root, slug)
	if err != nil {
		t.Fatal(err)
	}
	return man.Issues
}

// snapshot maps every file under dir to its content.
func snapshot(t *testing.T, dirs ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, d := range dirs {
		_ = filepath.Walk(d, func(p string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				b, _ := os.ReadFile(p)
				out[p] = string(b)
			}
			return nil
		})
	}
	return out
}

func sameSnapshot(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

var fakeNext = TrackerConfig{Backend: "fake", Timeout: 5}

func TestMigrateDetect(t *testing.T) {
	t.Run("no block and no issues is not a switch", func(t *testing.T) {
		root, _ := fileRepo(t)
		rep, err := DetectSwitch(root, fakeNext)
		if err != nil || rep.Switch {
			t.Fatalf("%+v %v", rep, err)
		}
	})
	t.Run("same backend is not a switch", func(t *testing.T) {
		root, dir := fakeRepo(t, "")
		seedFake(t, dir, Issue{ID: "F-1", Title: "x", Status: IssueStatus{Category: CategoryBacklog}})
		rep, err := DetectSwitch(root, TrackerConfig{Backend: "fake", Config: map[string]any{"other": "place"}})
		if err != nil || rep.Switch {
			t.Fatalf("%+v %v", rep, err)
		}
	})
	t.Run("file with issues counts and writes nothing", func(t *testing.T) {
		root, dir := fileRepo(t)
		for i := 0; i < 8; i++ {
			fileIssue(t, root, "open "+string(rune('a'+i)), CategoryUnstarted)
		}
		for i := 0; i < 4; i++ {
			fileIssue(t, root, "done "+string(rune('a'+i)), CategoryCompleted)
		}
		before := snapshot(t, root, dir)
		rep, err := DetectSwitch(root, fakeNext)
		if err != nil || !rep.Switch || rep.Total != 12 || rep.Open != 8 || rep.FromBackend() != "file" {
			t.Fatalf("%+v %v", rep, err)
		}
		if !sameSnapshot(before, snapshot(t, root, dir)) {
			t.Fatal("detection wrote files")
		}
		if log := fakeLog(dir); len(log) != 0 {
			t.Fatalf("detection called the target: %v", log)
		}
	})
	t.Run("unreachable and auth", func(t *testing.T) {
		root, dir := fakeRepo(t, "")
		setFakeMode(t, dir, "down")
		rep, err := DetectSwitch(root, TrackerConfig{Backend: "file"})
		if err != nil || rep.Unreachable == nil || rep.Switch {
			t.Fatalf("unreachable with nothing local should only warn: %+v %v", rep, err)
		}
		writePlan(t, root, "uses-fake", "fake:F-1")
		if rep, _ := DetectSwitch(root, TrackerConfig{Backend: "file"}); !rep.Switch || rep.Unreachable == nil {
			t.Fatalf("a plan ref makes it a switch: %+v", rep)
		}
		setFakeMode(t, dir, "auth")
		if rep, _ := DetectSwitch(root, TrackerConfig{Backend: "file"}); rep.Auth == nil || !rep.Switch {
			t.Fatalf("auth: %+v", rep)
		}
	})
	t.Run("host tracker", func(t *testing.T) {
		root, _ := fileRepo(t)
		fileIssue(t, root, "x", CategoryUnstarted)
		SetIssueTracker(newFileTracker(root))
		defer SetIssueTracker(nil)
		if rep, _ := DetectSwitch(root, fakeNext); !rep.Host || rep.Switch {
			t.Fatalf("%+v", rep)
		}
	})
}

func TestMigrateCopy(t *testing.T) {
	root, dir := fileRepo(t)
	two := 2
	a := fileIssue(t, root, "A", CategoryStarted, "bug")
	b := fileIssue(t, root, "B", CategoryBacklog)
	c := fileIssue(t, root, "C", CategoryCompleted)
	ft := newFileTracker(root)
	if _, err := ft.UpdateIssue(a.ID, UpdateIssueInput{Priority: &two, AddLinks: []IssueLink{{Type: "blocks", ID: b.ID}, {Type: "relates", ID: c.ID}}}); err != nil {
		t.Fatal(err)
	}
	writePlan(t, root, "p1", "file:"+a.ID, "file:"+c.ID)

	// Queued writes for the old backend block a copy.
	e, _ := queueEntry(root, "k1", OpTransitionIssue, "file", "", c.ID, outboxTransitionArgs{Category: CategoryCompleted})
	if _, err := appendOutbox(root, []OutboxEntry{e}); err != nil {
		t.Fatal(err)
	}
	rep, err := DetectSwitch(root, fakeNext)
	if err != nil || rep.Queued != 1 {
		t.Fatalf("%+v %v", rep, err)
	}
	if _, err := Migrate(root, rep, MigrateOptions{Next: fakeNext, Mode: MigrateCopy}); err == nil || !strings.Contains(err.Error(), "outbox") {
		t.Fatalf("want outbox refusal, got %v", err)
	}
	if cfg, _ := LoadRepoConfig(root); cfg.Tracker.Backend != "" {
		t.Fatal("refused copy switched the backend")
	}
	entries, _ := ListOutbox(root)
	for _, e := range entries {
		_ = DropOutboxEntry(root, e.Seq)
	}

	rep, _ = DetectSwitch(root, fakeNext)
	res, err := Migrate(root, rep, MigrateOptions{Next: fakeNext, Mode: MigrateCopy, Scope: MigrateScopeOpen})
	if err != nil {
		t.Fatal(err)
	}
	if res.Copied != 2 || len(res.DroppedLinks) != 1 || !strings.Contains(res.DroppedLinks[0], "relates file:"+c.ID) {
		t.Fatalf("%+v", res)
	}
	got := loadFake().Issues
	byTitle := map[string]Issue{}
	for _, is := range got {
		byTitle[is.Title] = is
	}
	na, nb := byTitle["A"], byTitle["B"]
	if len(got) != 2 || na.Status.Category != CategoryStarted || nb.Status.Category != CategoryBacklog {
		t.Fatalf("copied: %+v", got)
	}
	if len(na.Labels) != 1 || na.Labels[0] != "bug" || na.Priority == nil || *na.Priority != 2 {
		t.Fatalf("labels/priority: %+v", na)
	}
	if len(na.Links) != 1 || na.Links[0].ID != nb.ID || na.Links[0].Type != "blocks" {
		t.Fatalf("links: %+v", na.Links)
	}
	if refs := planRefs(t, root, "p1"); refs[0] != "fake:"+na.ID || refs[1] != "file:"+c.ID {
		t.Fatalf("plan refs %v", refs)
	}
	cfg, _ := LoadRepoConfig(root)
	if cfg.Tracker.Backend != "fake" || len(cfg.Tracker.Previous) != 1 || cfg.Tracker.Previous[0].Mode != MigrateCopy {
		t.Fatalf("tracker block %+v", cfg.Tracker)
	}
	if got := ResolveMovedRef(root, "file:"+a.ID, "fake"); got != "fake:"+na.ID {
		t.Fatalf("resolve %s", got)
	}
	recs, _ := readMoves(root)
	kinds := map[string]int{}
	for _, r := range recs {
		kinds[r.Kind]++
	}
	if kinds["attempt"] != 2 || kinds["move"] != 2 || kinds["final"] != 1 {
		t.Fatalf("records %v", kinds)
	}
	ga, _ := os.ReadFile(filepath.Join(root, ".gitattributes"))
	if !strings.Contains(string(ga), MovesFile+" merge=union") {
		t.Fatalf(".gitattributes: %q", ga)
	}
	tr, err := OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := tr.ResolveRef("file:" + a.ID); err != nil || r.Backend != "fake" || r.ID != na.ID {
		t.Fatalf("ResolveRef %+v %v", r, err)
	}
	if r, _ := tr.ResolveRef("file:" + c.ID); r.Backend != "file" {
		t.Fatal("uncopied issue should stay on file")
	}
	if got := claimKey(root, "file:"+a.ID); got != "fake:"+na.ID {
		t.Fatalf("claim key %s", got)
	}
	if got := claimKey(root, "p1/1.1"); got != "p1/1.1" {
		t.Fatalf("task claim key %s", got)
	}
	_ = dir
}

// A copy of 120 issues loses the answer to the 104th create; the re-run
// resumes, re-sending only that one with Fresh false, and ends with 120.
func TestMigrateCopyResume(t *testing.T) {
	skipUnderRace(t)
	if testing.Short() {
		t.Skip("slow: runs in CI and nightly")
	}
	root, dir := fileRepo(t)
	for i := 0; i < 120; i++ {
		fileIssue(t, root, "issue "+string(rune('A'+i/26))+string(rune('a'+i%26)), CategoryUnstarted)
	}
	if err := os.WriteFile(filepath.Join(dir, "honorfresh"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lose"), []byte("104"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, _ := DetectSwitch(root, fakeNext)
	if _, err := Migrate(root, rep, MigrateOptions{Next: fakeNext, Mode: MigrateCopy}); err == nil {
		t.Fatal("copy should fail at 104")
	}
	if cfg, _ := LoadRepoConfig(root); cfg.Tracker.Backend != "" {
		t.Fatal("failed copy switched the backend")
	}
	recs, _ := readMoves(root)
	first := ""
	for _, r := range recs {
		if r.Kind == "move" && first == "" {
			first = r.Old
		}
	}
	if got := ResolveMovedRef(root, first, "file"); got != first {
		t.Fatalf("pending move redirected %s to %s", first, got)
	}
	_ = os.Remove(filepath.Join(dir, "lose"))
	rep, _ = DetectSwitch(root, fakeNext)
	if rep.Resume == "" {
		t.Fatal("no resume offered")
	}
	res, err := Migrate(root, rep, MigrateOptions{Next: fakeNext, Mode: MigrateCopy, Resume: true})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(loadFake().Issues); n != 120 {
		t.Fatalf("fake holds %d issues, want 120 (copied %d, skipped %d)", n, res.Copied, res.Skipped)
	}
	if res.Skipped != 103 {
		t.Fatalf("skipped %d, want 103", res.Skipped)
	}
	if got := ResolveMovedRef(root, first, "fake"); !strings.HasPrefix(got, "fake:") {
		t.Fatalf("final move not followed: %s", got)
	}
}

func TestMigrateKeep(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, Issue{ID: "F-3", Title: "old", Status: IssueStatus{Category: CategoryUnstarted}})
	e, _ := queueEntry(root, "k3", OpTransitionIssue, "fake", "", "F-3", outboxTransitionArgs{Category: CategoryStarted})
	if _, err := appendOutbox(root, []OutboxEntry{e}); err != nil {
		t.Fatal(err)
	}
	next := TrackerConfig{Backend: "file"}
	rep, _ := DetectSwitch(root, next)
	if !rep.Switch || rep.Queued != 1 {
		t.Fatalf("%+v", rep)
	}
	if _, err := Migrate(root, rep, MigrateOptions{Next: next, Mode: MigrateKeep}); err != nil {
		t.Fatal(err)
	}
	cfg, _ := LoadRepoConfig(root)
	if cfg.Tracker.Backend != "file" || len(cfg.Tracker.Previous) != 1 || cfg.Tracker.Previous[0].Backend != "fake" || cfg.Tracker.Previous[0].Timeout != 2 {
		t.Fatalf("%+v", cfg.Tracker)
	}
	tr, err := OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	r, err := tr.ResolveRef("fake:F-3")
	if err != nil {
		t.Fatal(err)
	}
	impl, err := tr.For(r.Backend, r.Scope)
	if err != nil {
		t.Fatal(err)
	}
	if is, err := impl.GetIssue(r.ID); err != nil || is.Title != "old" {
		t.Fatalf("get: %+v %v", is, err)
	}
	if rep := DrainOutbox(root, tr); rep.Pending != 0 {
		t.Fatalf("drain: %+v", rep)
	}
	if loadFake().Issues[0].Status.Category != CategoryStarted {
		t.Fatal("queued write not sent to the kept backend")
	}
	changed, err := SetTrackerConfig(root, next)
	if err != nil || changed {
		t.Fatalf("re-run changed the block: %v %v", changed, err)
	}
	if cfg, _ := LoadRepoConfig(root); len(cfg.Tracker.Previous) != 1 {
		t.Fatal("previous lost on re-run")
	}
}

func TestMigrateNone(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, Issue{ID: "F-7", Title: "seven", Status: IssueStatus{Category: CategoryUnstarted}})
	writePlan(t, root, "bare", "F-7")
	next := TrackerConfig{Backend: "file"}
	rep, _ := DetectSwitch(root, next)
	res, err := Migrate(root, rep, MigrateOptions{Next: next, Mode: MigrateNone})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.LeftBehind) != 1 || res.LeftBehind[0].ID != "F-7" {
		t.Fatalf("%+v", res)
	}
	if refs := planRefs(t, root, "bare"); refs[0] != "fake:F-7" {
		t.Fatalf("bare ref not qualified: %v", refs)
	}
	tr, _ := OpenTracker(root)
	if _, err := tr.For("fake", ""); err == nil || !strings.Contains(err.Error(), "left behind") {
		t.Fatalf("want left-behind error, got %v", err)
	}
}

func TestMigrateBareRef(t *testing.T) {
	root, _ := fakeRepo(t, "")
	writePlan(t, root, "bare", "F-7")
	err := checkBareRefs(root, "bare", mustRead(t, changeFilePath(root, "bare")), changeFilePath(root, "bare"))
	if err == nil || !strings.Contains(err.Error(), `"fake:F-7"`) {
		t.Fatalf("want bare-ref error naming fake:F-7, got %v", err)
	}
	writePlan(t, root, "ok", "fake:F-7")
	if err := checkBareRefs(root, "ok", mustRead(t, changeFilePath(root, "ok")), changeFilePath(root, "ok")); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateResolve(t *testing.T) {
	root := t.TempDir()
	add := func(r moveRecord) {
		t.Helper()
		if err := appendMove(root, r); err != nil {
			t.Fatal(err)
		}
	}
	add(moveRecord{Kind: "move", Copy: "c1", From: "file", To: "fake", Old: "file:a", New: "fake:F-1"})
	if got := ResolveMovedRef(root, "file:a", "fake"); got != "file:a" {
		t.Fatalf("pending move resolved: %s", got)
	}
	add(moveRecord{Kind: "final", Copy: "c1", From: "file", To: "fake"})
	if got := ResolveMovedRef(root, "file:a", "fake"); got != "fake:F-1" {
		t.Fatalf("final move: %s", got)
	}
	if got := ResolveMovedRef(root, "file:a", "file"); got != "file:a" {
		t.Fatalf("switched back to file, still redirected: %s", got)
	}
	// Back again, then a cycle: fake:F-1 -> file:b -> (file:b is not moved).
	add(moveRecord{Kind: "move", Copy: "c2", From: "fake", To: "file", Old: "fake:F-1", New: "file:a"})
	add(moveRecord{Kind: "final", Copy: "c2", From: "fake", To: "file"})
	if got := ResolveMovedRef(root, "file:a", "jira"); got == "" {
		t.Fatal("cycle not stopped")
	}
	add(moveRecord{Kind: "move", Copy: "c3", From: "file", To: "fake", Old: "file:z", New: "fake:F-9"})
	add(moveRecord{Kind: "abandon", Copy: "c3", From: "file", To: "fake"})
	add(moveRecord{Kind: "final", Copy: "c3", From: "file", To: "fake"})
	if got := ResolveMovedRef(root, "file:z", "fake"); got != "file:z" {
		t.Fatalf("abandoned move resolved: %s", got)
	}
	// Duplicate lines (from a union merge) are harmless.
	raw := mustRead(t, movesPath(root))
	_ = os.WriteFile(movesPath(root), []byte(raw+raw), 0o644)
	if got := ResolveMovedRef(root, "file:a", "fake"); got != "fake:F-1" {
		t.Fatalf("after duplicate lines: %s", got)
	}
}

// A crash between writing the new block and the final record still counts
// as a finished copy: the block names the target and previous ends with the
// source in mode copy.
func TestMigrateResolveHealsLostFinal(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte("tracker:\n  backend: fake\n  previous:\n    - {backend: file, mode: copy}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := appendMove(root, moveRecord{Kind: "move", Copy: "c1", From: "file", To: "fake", Old: "file:a", New: "fake:F-1"}); err != nil {
		t.Fatal(err)
	}
	if got := ResolveMovedRef(root, "file:a", "fake"); got != "fake:F-1" {
		t.Fatalf("lost final not healed: %s", got)
	}
	if got := ResolveMovedRef(root, "file:a", "jira"); got != "file:a" {
		t.Fatalf("healed for the wrong backend: %s", got)
	}
}

// Leaving the file backend behind keeps its local store readable.
func TestMigrateNoneKeepsFileReadable(t *testing.T) {
	root, dir := fileRepo(t)
	a := fileIssue(t, root, "a", CategoryUnstarted)
	t.Setenv("QRTX_FAKE_DIR", dir)
	rep, err := DetectSwitch(root, fakeNext)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Migrate(root, rep, MigrateOptions{Next: fakeNext, Mode: MigrateNone}); err != nil {
		t.Fatal(err)
	}
	impl, err := openT(t, root).For("file", "")
	if err != nil {
		t.Fatal(err)
	}
	if is, err := impl.GetIssue(a.ID); err != nil || is.Title != "a" {
		t.Fatalf("%+v %v", is, err)
	}
}
