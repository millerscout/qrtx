package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// handEdit rewrites the block's config text, as a person would.
func handEdit(t *testing.T, root, old, new string) {
	t.Helper()
	path := filepath.Join(root, RepoConfigFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	block, applied, found := strings.Cut(string(raw), "  applied:")
	if !strings.Contains(block, old) {
		t.Fatalf("no %q in\n%s", old, block)
	}
	block = strings.Replace(block, old, new, 1)
	if found {
		block += "  applied:" + applied
	}
	if err := os.WriteFile(path, []byte(block), 0o644); err != nil {
		t.Fatal(err)
	}
}

// S9, S11, S12, S15 and D13.
func TestHandEdit(t *testing.T) {
	t.Run("another place", func(t *testing.T) {
		root, _ := placeRepo(t, "o/r")
		handEdit(t, root, "scope: o/r", "scope: o/other")
		err := detectHandEdit(root)
		if err == nil || !strings.Contains(err.Error(), "fake@o/r") || !strings.Contains(err.Error(), "fake@o/other") || !strings.Contains(err.Error(), "tracker setup") {
			t.Fatalf("%v", err)
		}
		if adapterCode(err) != "" {
			t.Fatal("the refusal carries an adapter code")
		}
	})
	t.Run("equal block starts no plugin", func(t *testing.T) {
		root, dir := placeRepo(t, "12")
		_ = os.Remove(filepath.Join(dir, "log"))
		if err := detectHandEdit(root); err != nil {
			t.Fatal(err)
		}
		handEdit(t, root, `scope: "12"`, "scope: 12")
		if err := detectHandEdit(root); err != nil || len(fakeLog(dir)) != 0 {
			t.Fatalf("%v %v", err, fakeLog(dir))
		}
	})
	t.Run("non-place key", func(t *testing.T) {
		root, _ := placeRepo(t, "o/r")
		handEdit(t, root, "scope: o/r", "scope: o/r\n    lists: x")
		if err := detectHandEdit(root); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("plugin cannot start", func(t *testing.T) {
		root, _ := placeRepo(t, "o/r")
		handEdit(t, root, "scope: o/r", "scope: o/r\n    broken: true")
		if err := detectHandEdit(root); err == nil || !strings.Contains(err.Error(), "fake invalid") {
			t.Fatalf("%v", err)
		}
	})
	t.Run("another backend", func(t *testing.T) {
		root, _ := placeRepo(t, "o/r")
		handEdit(t, root, "backend: fake", "backend: file")
		if detectHandEdit(root) == nil {
			t.Fatal("backend change passed")
		}
	})
	t.Run("plugin without places", func(t *testing.T) {
		root, _ := placeRepo(t, "")
		handEdit(t, root, `scope: ""`, "other: place")
		if err := detectHandEdit(root); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("no applied", func(t *testing.T) {
		root, _ := fakeRepo(t, "  config: {scope: o/other}\n")
		if err := detectHandEdit(root); err != nil {
			t.Fatal(err)
		}
		if changed, err := SetTrackerConfig(root, placeCfg("o/other")); err != nil || !changed {
			t.Fatalf("setup did not add applied: %v %v", changed, err)
		}
		handEdit(t, root, "scope: o/other", "scope: o/third")
		if detectHandEdit(root) == nil {
			t.Fatal("later edit passed")
		}
	})
}

// S16: an older qrtx records the place it leaves and keeps applied, once or
// twice. S18: after a move away and back, a hand edit is still found.
func TestHandEditOlderMovesAndBack(t *testing.T) {
	root, _ := placeRepo(t, "o/r")
	write := func(body string) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, RepoConfigFile))
		if err != nil {
			t.Fatal(err)
		}
		_, applied, _ := strings.Cut(string(raw), "  applied:")
		_ = os.WriteFile(filepath.Join(root, RepoConfigFile), []byte("tracker:\n"+body+"  applied:"+applied), 0o644)
	}
	write("  backend: fake\n  config: {scope: o/b}\n  previous:\n    - {backend: fake, config: {scope: o/r}, mode: keep}\n")
	if err := detectHandEdit(root); err != nil {
		t.Fatalf("one older move: %v", err)
	}
	write("  backend: fake\n  config: {scope: o/c}\n  previous:\n    - {backend: fake, config: {scope: o/r}, mode: keep}\n    - {backend: fake, config: {scope: o/b}, mode: keep}\n")
	if err := detectHandEdit(root); err != nil {
		t.Fatalf("two older moves: %v", err)
	}

	back, _ := placeRepo(t, "o/r")
	seedPlace(t, "o/r", openIssue("1", "a"))
	move(t, back, placeCfg("o/other"), MigrateKeep)
	seedPlace(t, "o/other", openIssue("1", "b"))
	move(t, back, placeCfg("o/r"), MigrateKeep)
	if _, err := SetTrackerConfig(back, placeCfg("o/r")); err != nil {
		t.Fatal(err)
	}
	if err := detectHandEdit(back); err != nil {
		t.Fatal(err)
	}
	handEdit(t, back, "scope: o/r", "scope: o/third")
	if detectHandEdit(back) == nil {
		t.Fatal("a move away and back hid a hand edit")
	}
}

// S9, S10, S13 and S17: every write is refused, reads work, and a queued write
// stays queued.
func TestHandEditRefuses(t *testing.T) {
	root, dir := placeRepo(t, "o/r", "parent")
	seedPlace(t, "o/r", openIssue("1", "a"))
	tr := openT(t, root)
	e, err := queueEntry(root, "k", OpTransitionIssue, "fake", tr.Scope(), "1", outboxTransitionArgs{Category: CategoryCompleted})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appendOutbox(root, []OutboxEntry{e}); err != nil {
		t.Fatal(err)
	}
	writePlan(t, root, "p1", "fake:1")
	handEdit(t, root, "scope: o/r", "scope: o/other")
	seedPlace(t, "o/other", openIssue("1", "x"), openIssue("2", "y"))
	tr = openT(t, root)
	refused := func(what string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), "edited by hand") {
			t.Errorf("%s: %v", what, err)
		}
	}
	_, err = tr.CreateIssue(CreateIssueInput{Title: "n"})
	refused("add", err)
	_, err = tr.TransitionIssue("1", CategoryCompleted, "")
	refused("close", err)
	refused("comment", tr.Comment("1", "x", "c"))
	_, err = SetLink(tr, "fake:1", "blocks", "fake:2", false)
	refused("link", err)
	_, err = SetPriority(tr, "fake:1", 1)
	refused("priority", err)
	_, err = SetLabels(tr, "fake:1", []string{"x"}, nil)
	refused("label", err)
	_, err = SetParent(tr, "fake:1", "fake:2")
	refused("parent", err)
	_, err = Relink(tr, RelinkOptions{})
	if err == nil {
		t.Error("relink passed")
	}
	_, err = StartFromIssue(root, tr, "fake:1", "p2")
	refused("start", err)
	if _, err := os.Stat(changeDir(root, "p2")); !os.IsNotExist(err) {
		t.Error("a refused start created the change")
	}
	man, err := readChangeManifest(root, "p1")
	if err != nil {
		t.Fatal(err)
	}
	_, err = queueArchiveTracker(root, "p1", man, "x", 0)
	refused("archive", err)
	_, err = CheckTracker(root, "", true)
	refused("check --allow-writes", err)
	rep := DrainOutbox(root, openT(t, root))
	list := mustOutbox(t, root)
	if rep.Sent != 0 || rep.Pending != 1 || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "edited by hand") || list[0].Failed || list[0].Attempts != 0 {
		t.Fatalf("drain: %+v %+v", rep, list)
	}
	if got := placeIssues(t, "o/other"); len(got) != 2 || got[0].Status.Category != CategoryUnstarted || len(got[0].Links) != 0 {
		t.Fatalf("something was written: %+v", got)
	}
	// S13: the backlog read for propose-context starts no plugin for a scope.
	_ = os.Remove(filepath.Join(dir, "log"))
	if _, _, w := proposeBacklog(root, ""); w != "" || strings.Join(fakeLog(dir), " ") != "capabilities list_issues" {
		t.Fatalf("propose backlog: %q %v", w, fakeLog(dir))
	}
	// Reads work.
	if l, err := tr.ListIssues(IssueFilter{}); err != nil || len(l) != 2 {
		t.Fatalf("list: %v %v", l, err)
	}
	if _, err := tr.GetIssue("1"); err != nil {
		t.Fatal(err)
	}
	// File-store warnings and the check delay still see the concrete types.
	if _, ok := tr.IssueTracker.(*execTracker); !ok {
		t.Fatal("tracker wrapped")
	}
	// S10: setup switches from the applied place.
	next := placeCfg("o/other", "parent")
	sw, err := DetectSwitch(root, next)
	if err != nil || !sw.Switch || sw.FromPlace() != "fake@o/r" {
		t.Fatalf("%+v %v", sw, err)
	}
	if _, err := Migrate(root, sw, MigrateOptions{Next: next, Mode: MigrateKeep}); err != nil {
		t.Fatal(err)
	}
	cfg, _ := LoadRepoConfig(root)
	if cfg.Tracker.Previous[0].Config["scope"] != "o/r" || cfg.Tracker.Applied.Scope != "o/other" {
		t.Fatalf("%+v", cfg.Tracker)
	}
	// The same tracker, which cached the refusal, writes again.
	if _, err := tr.TransitionIssue("1", CategoryStarted, ""); err != nil {
		t.Fatal(err)
	}
}

// S17: a host tracker owns its configuration.
func TestHandEditHostTracker(t *testing.T) {
	root, _ := placeRepo(t, "o/r")
	handEdit(t, root, "scope: o/r", "scope: o/other")
	SetIssueTracker(newFileTracker(root))
	defer SetIssueTracker(nil)
	if err := detectHandEdit(root); err != nil {
		t.Fatal(err)
	}
	if _, err := openT(t, root).CreateIssue(CreateIssueInput{Title: "n"}); err != nil {
		t.Fatal(err)
	}
}

// S9: with mirror: phases, a hand-edited block turns mirroring into a warning
// and creates nothing.
func TestHandEditMirror(t *testing.T) {
	root, _ := placeRepo(t, "o/r", "parent")
	cfg, err := LoadRepoConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	next := cfg.Tracker
	next.Mirror = mirrorPhases
	if _, err := SetTrackerConfig(root, next); err != nil {
		t.Fatal(err)
	}
	mirrorChangeFixture(t, root, "m1", "fake:1")
	handEdit(t, root, "scope: o/r", "scope: o/other")
	seedPlace(t, "o/other", openIssue("1", "x"))
	var out strings.Builder
	MirrorAfterChange(root, "m1", &out)
	if !strings.Contains(out.String(), "warning: tracker mirror:") || !strings.Contains(out.String(), "edited by hand") {
		t.Fatalf("%q", out.String())
	}
	if got := placeIssues(t, "o/other"); len(got) != 1 {
		t.Fatalf("created %+v", got)
	}
}
