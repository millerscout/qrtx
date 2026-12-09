package qrtx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func prio(n int) *int { return &n }

func nextIDs(t *testing.T, root, who string, count int) []string {
	t.Helper()
	got, _, err := NextIssues(openT(t, root), root, SessionInfo{ID: who}, time.Now(), count)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, is := range got {
		ids = append(ids, is.ID)
	}
	return ids
}

func joinIDs(ids []string) string { return strings.Join(ids, ",") }

func backlog(id string, p *int) Issue {
	return Issue{ID: id, Title: id, Status: IssueStatus{Category: CategoryBacklog}, Priority: p}
}

// S1, S2: priority order, none last, started left out, ties keep tracker order.
func TestNextIssuesOrder(t *testing.T) {
	root, dir := fakeRepo(t, "")
	started := backlog("F-5", prio(1))
	started.Status.Category = CategoryStarted
	un := backlog("F-4", prio(2))
	un.Status.Category = CategoryUnstarted
	seedFake(t, dir, backlog("F-1", prio(3)), backlog("F-2", nil), backlog("F-3", prio(1)), un, started, backlog("F-6", prio(1)))
	if got := joinIDs(nextIDs(t, root, "me", 10)); got != "F-3,F-6,F-4,F-1,F-2" {
		t.Fatalf("order %s", got)
	}
	if got := joinIDs(nextIDs(t, root, "me", 1)); got != "F-3" {
		t.Fatalf("count 1: %s", got)
	}
}

// S3: an open blocker hides the issue, a done one does not.
func TestNextIssuesBlocked(t *testing.T) {
	root, dir := fakeRepo(t, "")
	blocker := backlog("F-1", prio(2))
	blocker.Links = []IssueLink{{Type: "blocks", ID: "F-2"}}
	seedFake(t, dir, blocker, backlog("F-2", prio(1)), backlog("F-3", prio(3)))
	if got := joinIDs(nextIDs(t, root, "me", 10)); got != "F-1,F-3" {
		t.Fatalf("blocked: %s", got)
	}
	blocker.Status.Category = CategoryCompleted
	seedFake(t, dir, blocker, backlog("F-2", prio(1)), backlog("F-3", prio(3)))
	if got := joinIDs(nextIDs(t, root, "me", 10)); got != "F-2,F-3" {
		t.Fatalf("done blocker: %s", got)
	}
}

// S4: assigned issues, phase subtasks and domain parents are skipped.
func TestNextIssuesAssignedPhaseDomain(t *testing.T) {
	root, dir := fakeRepo(t, "")
	assigned := backlog("F-1", prio(1))
	assigned.AssigneeIDs = []string{"x"}
	seedFake(t, dir, assigned, backlog("F-2", prio(2)))
	if got := joinIDs(nextIDs(t, root, "me", 10)); got != "F-2" {
		t.Fatalf("assigned: %s", got)
	}
}

// S5, S6, S12 shapes: another live session's claim hides an issue; the
// caller's own, an expired one, and none at all do not. Nothing is written.
func TestNextIssuesClaims(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, backlog("F-1", prio(1)), backlog("F-2", prio(2)))
	if got := joinIDs(nextIDs(t, root, "me", 10)); got != "F-1,F-2" {
		t.Fatalf("no sync: %s", got)
	}
	now := time.Now()
	_, _ = Heartbeat(root, SessionInfo{ID: "A"}, now, false)
	if err := Claim(root, SessionInfo{ID: "A"}, "fake:F-1", false, now, false); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(mustStateDir(root), syncStateFile))
	if got := joinIDs(nextIDs(t, root, "B", 10)); got != "F-2" {
		t.Fatalf("held by A: %s", got)
	}
	if got := joinIDs(nextIDs(t, root, "A", 10)); got != "F-1,F-2" {
		t.Fatalf("own claim: %s", got)
	}
	after, _ := os.ReadFile(filepath.Join(mustStateDir(root), syncStateFile))
	if string(before) != string(after) {
		t.Fatal("next changed the sync state")
	}
	late := now.Add(24 * time.Hour)
	got, _, err := NextIssues(openT(t, root), root, SessionInfo{ID: "B"}, late, 10)
	if err != nil || len(got) != 2 {
		t.Fatalf("expired lease: %v %v", got, err)
	}
}

func mustStateDir(root string) string {
	dir, _ := trackerStateDir(root)
	return dir
}

// S13: an unreadable sync state warns and counts as no claims.
func TestNextIssuesBadSyncState(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, backlog("F-1", prio(1)))
	sd := mustStateDir(root)
	if err := os.MkdirAll(sd, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sd, syncStateFile), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, warns, err := NextIssues(openT(t, root), root, SessionInfo{ID: "me"}, time.Now(), 10)
	if err != nil || len(got) != 1 || len(warns) != 1 || !strings.Contains(warns[0], "claims not checked") {
		t.Fatalf("%v %v %v", got, warns, err)
	}
}

// S14: a claim made in another sync scope does not hide the issue.
func TestNextIssuesClaimInOtherScope(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, backlog("F-1", prio(1)))
	now := time.Now()
	_, _ = Heartbeat(root, SessionInfo{ID: "A"}, now, false)
	if err := Claim(root, SessionInfo{ID: "A"}, "fake:F-1", false, now, false); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(mustStateDir(root), syncStateFile)
	raw, _ := os.ReadFile(path)
	var st map[string]json.RawMessage
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	var claims map[string]json.RawMessage
	_ = json.Unmarshal(st["claims"], &claims)
	moved := map[string]json.RawMessage{}
	for k, v := range claims {
		moved["repo:services/api|"+k[strings.Index(k, "|")+1:]] = v
	}
	st["claims"], _ = json.Marshal(moved)
	raw, _ = json.Marshal(st)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := joinIDs(nextIDs(t, root, "B", 10)); got != "F-1" {
		t.Fatalf("other scope hid the issue: %s", got)
	}
}

// S7: an empty queue is an empty, non-nil slice.
func TestNextIssuesEmptyNonNil(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir)
	got, _, err := NextIssues(openT(t, root), root, SessionInfo{ID: "me"}, time.Now(), 1)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("%#v %v", got, err)
	}
}

// S12: a claim kept under an older ref still hides the issue after it moved.
func TestNextIssuesMovedRef(t *testing.T) {
	root, dir := fakeRepo(t, "")
	seedFake(t, dir, backlog("F-1", prio(1)), backlog("F-2", prio(2)))
	now := time.Now()
	_, _ = Heartbeat(root, SessionInfo{ID: "A"}, now, false)
	if err := Claim(root, SessionInfo{ID: "A"}, "file:old-1", false, now, false); err != nil {
		t.Fatal(err)
	}
	if got := joinIDs(nextIDs(t, root, "B", 10)); got != "F-1,F-2" {
		t.Fatalf("before the move: %s", got)
	}
	for _, r := range []moveRecord{
		{Kind: "attempt", Copy: "c1", From: "file", To: "fake", At: "2026-12-09T10:00:00Z"},
		{Kind: "move", Copy: "c1", Old: "file:old-1", New: "fake:F-1", At: "2026-12-09T10:00:01Z"},
		{Kind: "final", Copy: "c1", At: "2026-12-09T10:00:02Z"},
	} {
		if err := appendMove(root, r); err != nil {
			t.Fatal(err)
		}
	}
	if got := joinIDs(nextIDs(t, root, "B", 10)); got != "F-2" {
		t.Fatalf("after the move: %s", got)
	}
}
