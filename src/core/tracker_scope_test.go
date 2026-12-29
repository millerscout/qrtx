package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// placeCfg is the fake backend pointing at one place.
func placeCfg(scope string, extra ...string) TrackerConfig {
	c := map[string]any{"scope": scope}
	for _, k := range extra {
		c[k] = true
	}
	return TrackerConfig{Backend: "fake", Config: c}
}

// placeRepo is a repo setup applied to the fake plugin's place scope.
func placeRepo(t *testing.T, scope string, extra ...string) (root, dir string) {
	t.Helper()
	root, dir = fakeRepo(t, "")
	if err := os.Remove(filepath.Join(root, RepoConfigFile)); err != nil {
		t.Fatal(err)
	}
	if _, err := SetTrackerConfig(root, placeCfg(scope, extra...)); err != nil {
		t.Fatal(err)
	}
	return root, dir
}

// seedPlace stores issues in one place of the fake plugin.
func seedPlace(t *testing.T, scope string, issues ...Issue) {
	t.Helper()
	fakePlace = scope
	defer func() { fakePlace = "" }()
	saveFake(fakeState{Issues: issues})
}

func placeIssues(t *testing.T, scope string) []Issue {
	t.Helper()
	fakePlace = scope
	defer func() { fakePlace = "" }()
	return loadFake().Issues
}

func openIssue(id, title string) Issue {
	return Issue{ID: id, Title: title, Status: IssueStatus{Category: CategoryUnstarted}, UpdatedAt: "1"}
}

// move runs the switch to next as setup does.
func move(t *testing.T, root string, next TrackerConfig, mode string) (SwitchReport, MigrateResult) {
	t.Helper()
	rep, err := DetectSwitch(root, next)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Switch {
		t.Fatalf("not a switch: %+v", rep)
	}
	res, err := Migrate(root, rep, MigrateOptions{Next: next, Mode: mode, Scope: MigrateScopeOpen, Resume: rep.Resume != ""})
	if err != nil {
		t.Fatal(err)
	}
	return rep, res
}

func fakeGet(t *testing.T, root, ref string) (Issue, error) {
	t.Helper()
	tr := openT(t, root)
	r, err := tr.ResolveRef(ref)
	if err != nil {
		return Issue{}, err
	}
	impl, err := tr.For(r.Backend, r.Scope)
	if err != nil {
		return Issue{}, err
	}
	return impl.GetIssue(r.ID)
}

// S2: scoped, unscoped, plain and unknown refs.
func TestScopedRefParse(t *testing.T) {
	root, _ := fakeRepo(t, "  config: {scope: o/other}\n  previous:\n    - {backend: fake, scope: o/r, config: {scope: o/r}, mode: keep}\n    - {backend: fake, scope: \"localhost:3000/12\", config: {scope: \"localhost:3000/12\"}, mode: keep}\n")
	tr := openT(t, root)
	for ref, want := range map[string]IssueRef{
		"fake:15":                    {Backend: "fake", ID: "15"},
		"15":                         {Backend: "fake", ID: "15"},
		"fake@o/other:15":            {Backend: "fake", ID: "15"},
		"fake@o/r:15":                {Backend: "fake", Scope: "o/r", ID: "15"},
		"fake@localhost:3000/12:a:b": {Backend: "fake", Scope: "localhost:3000/12", ID: "a:b"},
		"plug:a:b":                   {Backend: "plug", ID: "a:b"},
	} {
		if got, err := tr.ResolveRef(ref); err != nil || got != want {
			t.Errorf("%s: %+v %v, want %+v", ref, got, err, want)
		}
	}
	_, err := tr.ResolveRef("fake@nope:15")
	if err == nil || !strings.Contains(err.Error(), `"o/other"`) || !strings.Contains(err.Error(), `"o/r"`) {
		t.Fatalf("unknown scope: %v", err)
	}
	if got := tr.Ref("fake", "o/r", "15"); got != "fake@o/r:15" {
		t.Fatalf("Ref %s", got)
	}
	if got := tr.Ref("fake", "o/other", "15"); got != "fake:15" {
		t.Fatalf("Ref of the current place %s", got)
	}
}

// A plan holding a scoped ref verifies, and neither qualifying bare refs nor
// starting another issue rewrites it.
func TestScopedRefInPlans(t *testing.T) {
	root, _ := placeRepo(t, "o/r")
	seedPlace(t, "o/r", openIssue("15", "old"))
	move(t, root, placeCfg("o/other"), MigrateKeep)
	seedPlace(t, "o/other", openIssue("2", "new"))
	writePlan(t, root, "p1", "fake@o/r:15")
	raw, err := os.ReadFile(changeFilePath(root, "p1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := checkBareRefs(root, "p1", string(raw), changeFilePath(root, "p1")); err != nil {
		t.Fatal(err)
	}
	if _, err := QualifyBareRefs(root, "fake"); err != nil {
		t.Fatal(err)
	}
	res, err := StartFromIssue(root, openT(t, root), "fake:2", "p1")
	if err != nil {
		t.Fatal(err)
	}
	if got := planRefs(t, root, "p1"); strings.Join(got, " ") != "fake@o/r:15 fake:2" || res.Ref != "fake:2" {
		t.Fatalf("refs %v, %s", got, res.Ref)
	}
}

// D9: a previous entry without a scope is placed by what its plugin reports.
func TestScopedRefPrevious(t *testing.T) {
	root, _ := fakeRepo(t, "  config: {scope: o/other}\n  previous:\n    - {backend: fake, config: {scope: o/r}, mode: keep}\n")
	seedPlace(t, "o/r", openIssue("15", "old"))
	if is, err := fakeGet(t, root, "fake@o/r:15"); err != nil || is.Title != "old" {
		t.Fatalf("%+v %v", is, err)
	}
}

// S13: opening a tracker and reading an unscoped ref ask no plugin for a
// scope, and a plugin that cannot report one fails no unscoped read.
func TestScopedRefLazy(t *testing.T) {
	root, dir := placeRepo(t, "o/r")
	seedPlace(t, "o/r", openIssue("15", "x"))
	_ = os.Remove(filepath.Join(dir, "log"))
	tr := openT(t, root)
	if r, err := tr.ResolveRef("fake:15"); err != nil || r.ID != "15" {
		t.Fatalf("%+v %v", r, err)
	}
	if tr.Ref("", "", "15") != "fake:15" || len(fakeLog(dir)) != 0 {
		t.Fatalf("plugin started: %v", fakeLog(dir))
	}
	if _, _, w := proposeBacklog(root, ""); w != "" {
		t.Fatal(w)
	}
	if got := strings.Join(fakeLog(dir), " "); got != "capabilities list_issues" {
		t.Fatalf("propose backlog ran %q", got)
	}
}

// S3: after a keep, every use of a scoped ref reaches the old place.
func TestScopedRefAfterKeep(t *testing.T) {
	root, _ := placeRepo(t, "o/r")
	seedPlace(t, "o/r", openIssue("15", "a"), openIssue("16", "b"))
	before := openT(t, root)
	RecordCreated(root, "fake", before.Scope(), openIssue("15", "a"))
	move(t, root, placeCfg("o/other"), MigrateKeep)
	seedPlace(t, "o/other", openIssue("15", "new"))
	tr := openT(t, root)
	if is, err := SetLink(tr, "fake@o/r:15", "blocks", "fake@o/r:16", false); err != nil || len(is.Links) != 1 {
		t.Fatalf("link: %+v %v", is, err)
	}
	if got := placeIssues(t, "o/other")[0]; len(got.Links) != 0 {
		t.Fatalf("new place linked: %+v", got)
	}
	if _, err := SetLink(tr, "fake@o/r:15", "blocks", "fake:15", false); err == nil || !strings.Contains(err.Error(), "different places") {
		t.Fatalf("cross-place link: %v", err)
	}
	if is, err := fakeGet(t, root, "fake@o/r:15"); err != nil || is.Title != "a" {
		t.Fatalf("get old: %+v %v", is, err)
	}
	if is, err := fakeGet(t, root, "fake:15"); err != nil || is.Title != "new" {
		t.Fatalf("get new: %+v %v", is, err)
	}
	writePlan(t, root, "mine", "fake@o/r:16")
	writePlan(t, root, "theirs", "fake@o/r:15")
	overlaps := []PackageOverlap{{OtherSlug: "theirs"}}
	if w := orderOverlaps(root, "mine", []string{"fake@o/r:16"}, overlaps); w != "" || !strings.Contains(overlaps[0].GoesFirst, "fake@o/r:15 blocks fake@o/r:16") {
		t.Fatalf("overlaps %q %q", w, overlaps[0].GoesFirst)
	}
	if a, b := claimKey(root, "fake@o/r:15"), claimKey(root, "fake:15"); a != "fake@o/r:15" || b != "fake:15" {
		t.Fatalf("claim keys %q %q", a, b)
	}
	if got := claimKey(root, "fake@o/other:15"); got != "fake:15" {
		t.Fatalf("claim key of the current place %q", got)
	}
	if got := claimKey(root, "p1/1.1"); got != "p1/1.1" {
		t.Fatalf("task key %q", got)
	}
	cur := openT(t, root)
	if got := WithRecentCreates(root, "fake", cur.Scope(), IssueFilter{}, nil, cur.GetIssue); len(got) != 0 {
		t.Fatalf("old create listed: %+v", got)
	}
}

// S6: an interrupted copy resumes, copies each issue once, and a copy back
// uses new client refs.
func TestMigrateScopedCopy(t *testing.T) {
	root, dir := placeRepo(t, "o/r")
	closed := openIssue("17", "done")
	closed.Status.Category = CategoryCompleted
	seedPlace(t, "o/r", openIssue("15", "a"), openIssue("16", "b"), closed)
	writePlan(t, root, "p1", "fake:15", "fake:17")
	_ = os.WriteFile(filepath.Join(dir, "lose"), []byte("2"), 0o644)
	next := placeCfg("o/other")
	rep, err := DetectSwitch(root, next)
	if err != nil || !rep.Switch || rep.FromPlace() != "fake@o/r" {
		t.Fatalf("%+v %v", rep, err)
	}
	if _, err := Migrate(root, rep, MigrateOptions{Next: next, Mode: MigrateCopy}); err == nil {
		t.Fatal("the lost create did not stop the copy")
	}
	if got := planRefs(t, root, "p1"); got[0] != "fake:15" {
		t.Fatalf("interrupted copy rewrote plans: %v", got)
	}
	_ = os.Remove(filepath.Join(dir, "lose"))
	rep, _ = move(t, root, next, MigrateCopy)
	if rep.Resume == "" {
		t.Fatal("resume not offered")
	}
	made := placeIssues(t, "o/other")
	if len(made) != 2 || made[0].ClientRef != "migrate:fake@o/r:15" {
		t.Fatalf("copies %+v", made)
	}
	if is, err := fakeGet(t, root, "fake@o/r:15"); err != nil || is.ID != made[0].ID || is.Title != "a" {
		t.Fatalf("old ref: %+v %v", is, err)
	}
	if got := strings.Join(planRefs(t, root, "p1"), " "); got != "fake:"+made[0].ID+" fake@o/r:17" {
		t.Fatalf("plan refs %s", got)
	}
	move(t, root, placeCfg("o/r"), MigrateCopy)
	back := placeIssues(t, "o/r")
	if len(back) != 5 || back[3].ClientRef != "migrate:fake@o/other:"+made[0].ID {
		t.Fatalf("copy back %+v", back)
	}
	if is, err := fakeGet(t, root, "fake@o/other:"+made[0].ID); err != nil || is.ID != back[3].ID {
		t.Fatalf("followed back: %+v %v", is, err)
	}
	if got := strings.Join(planRefs(t, root, "p1"), " "); got != "fake:"+back[3].ID+" fake:17" && got != "fake:"+back[3].ID+" fake@o/r:17" {
		t.Fatalf("plan refs after copy back %s", got)
	}
}

// S16: a copy interrupted after the block was written is offered for resume
// and finished without a second previous entry.
func TestMigrateScopedResumeAfterBlock(t *testing.T) {
	root, _ := placeRepo(t, "o/r")
	seedPlace(t, "o/r", openIssue("15", "a"))
	next := placeCfg("o/other")
	move(t, root, next, MigrateCopy)
	moves, err := os.ReadFile(movesPath(root))
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, l := range strings.Split(strings.TrimSpace(string(moves)), "\n") {
		if !strings.Contains(l, `"kind":"final"`) {
			kept = append(kept, l)
		}
	}
	_ = os.WriteFile(movesPath(root), []byte(strings.Join(kept, "\n")+"\n"), 0o644)
	writePlan(t, root, "p1", "fake@o/r:15")
	rep, res := move(t, root, next, MigrateCopy)
	if rep.Resume == "" || res.Copied != 0 || res.Skipped != 1 {
		t.Fatalf("resume %+v %+v", rep, res)
	}
	cfg, _ := LoadRepoConfig(root)
	if len(cfg.Tracker.Previous) != 1 || len(placeIssues(t, "o/other")) != 1 {
		t.Fatalf("previous %+v", cfg.Tracker.Previous)
	}
	if again, err := DetectSwitch(root, next); err != nil || again.Switch {
		t.Fatalf("still unfinished: %+v %v", again, err)
	}
}

// S7 and keep: refs to the old place are scoped; after none they are left
// behind.
func TestMigrateScopedKeepAndNone(t *testing.T) {
	for _, mode := range []string{MigrateKeep, MigrateNone} {
		t.Run(mode, func(t *testing.T) {
			root, _ := placeRepo(t, "o/r")
			seedPlace(t, "o/r", openIssue("15", "a"))
			writePlan(t, root, "p1", "fake:15")
			move(t, root, placeCfg("o/other"), mode)
			seedPlace(t, "o/other", openIssue("15", "new"))
			cfg, _ := LoadRepoConfig(root)
			p := cfg.Tracker.Previous
			if len(p) != 1 || p[0].Scope != "o/r" || p[0].Mode != mode || cfg.Tracker.Applied.Scope != "o/other" || cfg.Tracker.Applied.PreviousCount != 1 {
				t.Fatalf("%+v %+v", p, cfg.Tracker.Applied)
			}
			if got := planRefs(t, root, "p1"); got[0] != "fake@o/r:15" {
				t.Fatalf("plan refs %v", got)
			}
			is, err := fakeGet(t, root, "fake@o/r:15")
			if mode == MigrateKeep && (err != nil || is.Title != "a") {
				t.Fatalf("keep: %+v %v", is, err)
			}
			if mode == MigrateNone && (err == nil || !strings.Contains(err.Error(), "left behind")) {
				t.Fatalf("none: %+v %v", is, err)
			}
			if is, err := fakeGet(t, root, "fake:15"); err != nil || is.Title != "new" {
				t.Fatalf("current: %+v %v", is, err)
			}
		})
	}
}

// S8: a queued write goes to the place it was queued for.
func TestMigrateScopedOutbox(t *testing.T) {
	root, dir := placeRepo(t, "o/r")
	seedPlace(t, "o/r", openIssue("15", "a"))
	// An entry written before the upgrade names no scope.
	old, err := queueEntry(root, "old", OpComment, "fake", "", "15", outboxCommentArgs{Markdown: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	tr := openT(t, root)
	closing, err := queueEntry(root, "close", OpTransitionIssue, "fake", tr.stampScope("fake", ""), "15", outboxTransitionArgs{Category: CategoryCompleted})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appendOutbox(root, []OutboxEntry{old, closing}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(outboxPath(root))
	if first := strings.Split(string(raw), "\n")[0]; strings.Contains(first, `"scope"`) {
		t.Fatalf("fixture has a scope: %s", first)
	}
	setFakeMode(t, dir, "down")
	if rep := DrainOutbox(root, openT(t, root)); rep.Sent != 0 || rep.Pending != 2 {
		t.Fatalf("down: %+v", rep)
	}
	setFakeMode(t, dir, "")
	move(t, root, placeCfg("o/other"), MigrateKeep)
	list, _ := ListOutbox(root)
	if len(list) != 2 || list[0].Scope != "o/r" || list[1].Scope != "o/r" {
		t.Fatalf("stamped %+v", list)
	}
	// A write for the new place with the same id is not held up by the old one.
	seedPlace(t, "o/other", openIssue("15", "new"))
	seedPlace(t, "o/r")
	other, err := queueEntry(root, "other", OpTransitionIssue, "fake", "o/other", "15", outboxTransitionArgs{Category: CategoryStarted})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appendOutbox(root, []OutboxEntry{other}); err != nil {
		t.Fatal(err)
	}
	rep := DrainOutbox(root, openT(t, root))
	// The old place's comment goes out, its close fails, and the other place's
	// close is not held up behind it.
	if rep.Sent != 2 || rep.Pending != 1 || placeIssues(t, "o/other")[0].Status.Category != CategoryStarted {
		t.Fatalf("blocked across places: %+v", rep)
	}
	for _, e := range mustOutbox(t, root) {
		if err := DropOutboxEntry(root, e.Seq); err != nil {
			t.Fatal(err)
		}
	}
	seedPlace(t, "o/r", openIssue("15", "a"))
	if _, err := appendOutbox(root, []OutboxEntry{closing}); err != nil {
		t.Fatal(err)
	}
	if rep := DrainOutbox(root, openT(t, root)); rep.Sent != 1 || rep.Pending != 0 {
		t.Fatalf("drain: %+v", rep)
	}
	if placeIssues(t, "o/r")[0].Status.Category != CategoryCompleted || placeIssues(t, "o/other")[0].Status.Category != CategoryStarted {
		t.Fatalf("wrong place changed: %+v %+v", placeIssues(t, "o/r"), placeIssues(t, "o/other"))
	}
}

func mustOutbox(t *testing.T, root string) []OutboxEntry {
	t.Helper()
	list, err := ListOutbox(root)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// keptMirror is a change whose first issue stays in the place kept by a move,
// mirrored there, with its phase since checked off.
func keptMirror(t *testing.T) string {
	t.Helper()
	root, _ := placeRepo(t, "o/r", "parent")
	seedPlace(t, "o/r", openIssue("15", "change"), openIssue("16", "other"))
	move(t, root, placeCfg("o/other", "parent"), MigrateKeep)
	seedPlace(t, "o/other", openIssue("15", "new"))
	cfg, err := LoadRepoConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	next := cfg.Tracker
	next.Mirror = mirrorPhases
	if _, err := SetTrackerConfig(root, next); err != nil {
		t.Fatal(err)
	}
	mirrorChangeFixture(t, root, "m1", "fake@o/r:15")
	res, err := MirrorChange(root, "m1")
	if err != nil || res.Created != 1 {
		t.Fatalf("mirror: %+v %v", res, err)
	}
	made := placeIssues(t, "o/r")
	if len(made) != 3 || made[2].Parent != "15" || len(placeIssues(t, "o/other")) != 1 {
		t.Fatalf("subtask placed wrong: %+v", made)
	}
	checkOffMirrorFixture(t, root, "m1")
	return root
}

// S20: parents stay within a place and mirroring follows the first issue's.
func TestScopedRefParent(t *testing.T) {
	root := keptMirror(t)
	tr := openT(t, root)
	if _, err := SetParent(tr, "fake@o/r:16", "fake:15"); err == nil || !strings.Contains(err.Error(), "different places") {
		t.Fatalf("cross-place parent: %v", err)
	}
	if _, err := ParentForCreate(tr, "fake@o/r:15", ""); err == nil {
		t.Fatal("a new issue took a parent in another place")
	}
	if placeIssues(t, "o/r")[1].Parent != "" {
		t.Fatal("refusal wrote")
	}
	res, err := MirrorChange(root, "m1")
	if err != nil || res.Updated != 1 || placeIssues(t, "o/r")[2].Status.Category != CategoryCompleted {
		t.Fatalf("update: %+v %v", res, err)
	}
}

// S20: archiving queues the subtasks' and the issue's writes for the kept
// place.
func TestMigrateScopedOutboxArchive(t *testing.T) {
	root := keptMirror(t)
	man, err := readChangeManifest(root, "m1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queueArchiveTracker(root, "m1", man, "x", 0); err != nil {
		t.Fatal(err)
	}
	subtask := false
	for _, e := range mustOutbox(t, root) {
		if e.Scope != "o/r" {
			t.Fatalf("queued for %q: %+v", e.Scope, e)
		}
		subtask = subtask || strings.Contains(e.Key, ":subtask:fake@o/r:")
	}
	if !subtask {
		t.Fatalf("no subtask entry: %+v", mustOutbox(t, root))
	}
	if rep := DrainOutbox(root, openT(t, root)); rep.Pending != 0 || len(placeIssues(t, "o/other")) != 1 {
		t.Fatalf("drain: %+v", rep)
	}
	if got := placeIssues(t, "o/r"); got[0].Status.Category != CategoryCompleted || got[2].Status.Category != CategoryCompleted {
		t.Fatalf("kept place %+v", got)
	}
}

// S20: a copy sets parents between the copies.
func TestMigrateScopedParents(t *testing.T) {
	root, _ := placeRepo(t, "a/b", "parent")
	child := openIssue("2", "child")
	child.Parent = "1"
	seedPlace(t, "a/b", openIssue("1", "top"), child)
	move(t, root, placeCfg("a/c", "parent"), MigrateCopy)
	got := placeIssues(t, "a/c")
	if len(got) != 2 || got[1].Parent != got[0].ID {
		t.Fatalf("copied parents %+v", got)
	}
}

func mirrorChangeFixture(t *testing.T, root, slug, ref string) {
	t.Helper()
	writePlan(t, root, slug, ref)
	path := changeFilePath(root, slug)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := replaceSection(string(raw), "Tasks", "### Phase one\n{: id=\"phase-01\" status=\"accepted\" file=\"phases/01.md\"}")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	phase := filepath.Join(changeDir(root, slug), "phases", "01.md")
	if err := os.MkdirAll(filepath.Dir(phase), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(phase, []byte("# Phase one\n\n- [ ] 1.1 do it\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func checkOffMirrorFixture(t *testing.T, root, slug string) {
	t.Helper()
	phase := filepath.Join(changeDir(root, slug), "phases", "01.md")
	if err := os.WriteFile(phase, []byte("# Phase one\n\n- [x] 1.1 do it\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// D19: a move whose old place cannot be read is refused in every mode while
// plans or queued writes refer to it, and allowed with neither.
func TestMigrateScopedOldUnreadable(t *testing.T) {
	unreadable := func(t *testing.T) (root string, next TrackerConfig) {
		t.Helper()
		root, dir := placeRepo(t, "o/r")
		seedPlace(t, "o/r", openIssue("15", "a"))
		// Set up before places were recorded: no applied scope to fall back on.
		raw, err := os.ReadFile(filepath.Join(root, RepoConfigFile))
		if err != nil {
			t.Fatal(err)
		}
		block, _, _ := strings.Cut(string(raw), "  applied:")
		if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(block), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "bound"), []byte("o/other"), 0o644); err != nil {
			t.Fatal(err)
		}
		return root, placeCfg("o/other")
	}
	refer := map[string]func(t *testing.T, root string){
		"plans": func(t *testing.T, root string) { writePlan(t, root, "p1", "fake:15") },
		"queued write": func(t *testing.T, root string) {
			e, err := queueEntry(root, "k", OpComment, "fake", "", "15", outboxCommentArgs{Markdown: "x"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := appendOutbox(root, []OutboxEntry{e}); err != nil {
				t.Fatal(err)
			}
		},
		"nothing": func(*testing.T, string) {},
	}
	for what, add := range refer {
		for _, mode := range []string{MigrateKeep, MigrateNone, MigrateCopy} {
			t.Run(what+"/"+mode, func(t *testing.T) {
				root, next := unreadable(t)
				add(t, root)
				rep, err := DetectSwitch(root, next)
				if err != nil || rep.ScopeErr == nil {
					t.Fatalf("%+v %v", rep, err)
				}
				if what == "nothing" {
					// With nothing referring to it there is no switch to make, or
					// none is refused for the unread place.
					if err := rep.Refuse(root); err != nil {
						t.Fatal(err)
					}
					return
				}
				if !rep.Switch {
					t.Fatalf("not a switch: %+v", rep)
				}
				before := snapshot(t, root)
				_, err = Migrate(root, rep, MigrateOptions{Next: next, Mode: mode})
				// A copy is refused earlier, because the old place cannot be listed.
				want := "cannot be read"
				if mode == MigrateCopy {
					want = "could not be read"
				}
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("%v", err)
				}
				if !sameSnapshot(before, snapshot(t, root)) {
					t.Fatal("refusal wrote")
				}
			})
		}
	}
}
