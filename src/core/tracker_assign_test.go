package qrtx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// assignRepo is a fake-plugin repo whose plugin declares assign and whose
// user is "a". F-1 and F-2 are the issues; held is the assignee ids of F-2.
func assignRepo(t *testing.T, held ...string) (root, dir string) {
	t.Helper()
	root, dir = fakeRepo(t, "")
	t.Setenv("QRTX_IDENTITY", filepath.Join(t.TempDir(), "none.yaml"))
	t.Setenv("QRTX_ASSIGNEE_FAKE", "a")
	if err := os.WriteFile(filepath.Join(dir, "assign"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	is := Issue{ID: "F-2", Title: "b", Status: IssueStatus{Category: CategoryBacklog}, AssigneeIDs: held}
	if len(held) > 0 {
		is.Assignee = "Name " + held[0]
	}
	seedFake(t, dir, Issue{ID: "F-1", Title: "a", Status: IssueStatus{Category: CategoryBacklog}}, is)
	return root, dir
}

func assigneesOf(t *testing.T, id string) []string {
	t.Helper()
	return fakeIssue(t, id).AssigneeIDs
}

func noChange(t *testing.T, root, slug string) {
	t.Helper()
	if _, err := os.Stat(changeDir(root, slug)); err == nil {
		t.Fatal("a refused start created the change")
	}
	if entries, _ := ListOutbox(root); len(entries) != 0 {
		t.Fatalf("a refused start queued writes: %v", entries)
	}
}

// S3: a refusal names the holder and both flags and leaves nothing behind;
// --force leaves the holder, --take replaces them once the outbox drains.
func TestAssigneeStartRefusedForceTake(t *testing.T) {
	root, _ := assignRepo(t, "b")
	tr := openT(t, root)
	_, err := StartFromIssue(root, tr, "fake:F-2", "s")
	var ae *AssignedError
	if !asError(err, &ae) || !strings.Contains(err.Error(), "b") || !strings.Contains(err.Error(), "--force") || !strings.Contains(err.Error(), "--take") {
		t.Fatalf("want an AssignedError naming b and both flags: %v", err)
	}
	noChange(t, root, "s")

	res, err := StartFromIssueWith(root, tr, "fake:F-2", "s", StartOptions{Force: true})
	if err != nil || res.LeftAssigned == "" || res.AssignQueued {
		t.Fatalf("force: %+v %v", res, err)
	}
	DrainOutbox(root, openT(t, root))
	if got := assigneesOf(t, "F-2"); len(got) != 1 || got[0] != "b" {
		t.Fatalf("force changed the assignee: %v", got)
	}

	root, _ = assignRepo(t, "b")
	res, err = StartFromIssueWith(root, openT(t, root), "fake:F-2", "s", StartOptions{Take: true})
	if err != nil || !res.Taken || !res.AssignQueued {
		t.Fatalf("take: %+v %v", res, err)
	}
	DrainOutbox(root, openT(t, root))
	if got := assigneesOf(t, "F-2"); len(got) != 1 || got[0] != "a" {
		t.Fatalf("take: %v", got)
	}
}

// S13: --take does not skip blockers, --force skips both, --take needs an
// identity and the capability before anything is created.
func TestAssigneeStartTakeBlockedAndUnsupported(t *testing.T) {
	root, dir := assignRepo(t, "b")
	seedFake(t, dir,
		Issue{ID: "F-1", Title: "a", Status: IssueStatus{Category: CategoryStarted}, Links: []IssueLink{{Type: "blocks", ID: "F-2"}}},
		Issue{ID: "F-2", Title: "b", Status: IssueStatus{Category: CategoryBacklog}, Assignee: "Name b", AssigneeIDs: []string{"b"}})
	tr := openT(t, root)
	if _, err := StartFromIssueWith(root, tr, "fake:F-2", "s", StartOptions{Take: true}); err == nil || !strings.Contains(err.Error(), "blocked by") {
		t.Fatalf("take alone must still refuse for blockers: %v", err)
	}
	noChange(t, root, "s")
	res, err := StartFromIssueWith(root, tr, "fake:F-2", "s", StartOptions{Force: true})
	if err != nil || !res.Forced || res.LeftAssigned == "" {
		t.Fatalf("force skips both: %+v %v", res, err)
	}
	DrainOutbox(root, openT(t, root))
	if got := assigneesOf(t, "F-2"); len(got) != 1 || got[0] != "b" {
		t.Fatalf("%v", got)
	}

	root, dir = assignRepo(t, "b")
	t.Setenv("QRTX_ASSIGNEE_FAKE", "")
	if _, err := StartFromIssueWith(root, openT(t, root), "fake:F-2", "s", StartOptions{Take: true}); err == nil || !strings.Contains(err.Error(), "no identity") {
		t.Fatalf("take without identity: %v", err)
	}
	noChange(t, root, "s")
	t.Setenv("QRTX_ASSIGNEE_FAKE", "a")
	_ = os.Remove(filepath.Join(dir, "assign"))
	if _, err := StartFromIssueWith(root, openT(t, root), "fake:F-2", "s", StartOptions{Take: true}); err == nil || !strings.Contains(err.Error(), "assign support") {
		t.Fatalf("take without the capability: %v", err)
	}
	noChange(t, root, "s")
}

// S4, S12: an unassigned issue is assigned last; one the user holds queues
// nothing; someone who took it meanwhile keeps it.
func TestAssigneeStartQueuesAssign(t *testing.T) {
	root, _ := assignRepo(t)
	res, err := StartFromIssue(root, openT(t, root), "fake:F-2", "s")
	if err != nil || !res.AssignQueued {
		t.Fatalf("%+v %v", res, err)
	}
	list, _ := ListOutbox(root)
	if len(list) != 3 || list[0].Op != OpUpdateIssue || list[1].Op != OpTransitionIssue || list[2].Op != OpUpdateIssue {
		t.Fatalf("order: %+v", list)
	}
	if rep := DrainOutbox(root, openT(t, root)); rep.Pending != 0 || len(rep.Warnings) != 0 {
		t.Fatalf("%+v", rep)
	}
	if got := assigneesOf(t, "F-2"); len(got) != 1 || got[0] != "a" {
		t.Fatalf("%v", got)
	}

	// The user already holds it, in a second change: no refusal, no write.
	res, err = StartFromIssue(root, openT(t, root), "fake:F-2", "s2")
	if err != nil || res.AssignQueued {
		t.Fatalf("restart: %+v %v", res, err)
	}
	if list, _ = ListOutbox(root); len(list) != 2 {
		t.Fatalf("holding: %+v", list)
	}

	// Someone else took it between the start and the send.
	root, dir := assignRepo(t)
	if _, err := StartFromIssue(root, openT(t, root), "fake:F-2", "s"); err != nil {
		t.Fatal(err)
	}
	seedFake(t, dir, Issue{ID: "F-1", Title: "a", Status: IssueStatus{Category: CategoryBacklog}},
		Issue{ID: "F-2", Title: "b", Status: IssueStatus{Category: CategoryBacklog}, Assignee: "Name c", AssigneeIDs: []string{"c"}})
	rep := DrainOutbox(root, openT(t, root))
	if rep.Pending != 0 || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "Name c") {
		t.Fatalf("want one warning naming c: %+v", rep)
	}
	if got := assigneesOf(t, "F-2"); len(got) != 1 || got[0] != "c" {
		t.Fatalf("overwrote: %v", got)
	}
}

// S5, S11: warnings only when something could not be checked or written.
func TestAssigneeStartNoIdentityWarnings(t *testing.T) {
	root, _ := assignRepo(t, "b")
	t.Setenv("QRTX_ASSIGNEE_FAKE", "")
	res, err := StartFromIssue(root, openT(t, root), "fake:F-2", "s")
	if err != nil || res.AssignQueued || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "no identity") || !strings.Contains(res.Warnings[0], "b") {
		t.Fatalf("held, no identity: %+v %v", res, err)
	}

	root, _ = assignRepo(t)
	t.Setenv("QRTX_ASSIGNEE_FAKE", "")
	res, err = StartFromIssue(root, openT(t, root), "fake:F-2", "s")
	if err != nil || len(res.Warnings) != 0 || res.AssignQueued {
		t.Fatalf("free, no identity must print nothing new: %+v %v", res, err)
	}
	if list, _ := ListOutbox(root); len(list) != 2 {
		t.Fatalf("queued as before: %+v", list)
	}

	root, dir := assignRepo(t)
	_ = os.Remove(filepath.Join(dir, "assign"))
	t.Setenv("QRTX_ASSIGNEE_FAKE", "a")
	res, err = StartFromIssue(root, openT(t, root), "fake:F-2", "s")
	if err != nil || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "assign support") {
		t.Fatalf("no capability: %+v %v", res, err)
	}

	// A plugin that fills only the name: a warning, never a refusal.
	root, dir = assignRepo(t)
	seedFake(t, dir, Issue{ID: "F-2", Title: "b", Status: IssueStatus{Category: CategoryBacklog}, Assignee: "Bea"})
	res, err = StartFromIssue(root, openT(t, root), "fake:F-2", "s")
	if err != nil || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "Bea") || res.AssignQueued {
		t.Fatalf("names only: %+v %v", res, err)
	}
}

// S6: a refused assignment is dropped and never blocks the transition; a
// retryable failure stays queued.
func TestAssigneeOutboxRefusals(t *testing.T) {
	root, dir := assignRepo(t)
	if _, err := StartFromIssue(root, openT(t, root), "fake:F-2", "s"); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "assign-error"), []byte(ErrCodeInvalid), 0o644)
	rep := DrainOutbox(root, openT(t, root))
	if rep.Pending != 0 || len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "refused") {
		t.Fatalf("invalid: %+v", rep)
	}
	if got := fakeIssue(t, "F-2"); got.Status.Category != CategoryStarted || len(got.AssigneeIDs) != 0 {
		t.Fatalf("transition must stand, assignee not set: %+v", got)
	}

	root, dir = assignRepo(t)
	if _, err := StartFromIssue(root, openT(t, root), "fake:F-2", "s"); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "assign-error"), []byte(ErrCodeUnavailable), 0o644)
	if rep = DrainOutbox(root, openT(t, root)); rep.Pending != 1 {
		t.Fatalf("unavailable stays queued: %+v", rep)
	}
	_ = os.Remove(filepath.Join(dir, "assign-error"))
	if rep = DrainOutbox(root, openT(t, root)); rep.Pending != 0 {
		t.Fatalf("%+v", rep)
	}
	if got := assigneesOf(t, "F-2"); len(got) != 1 || got[0] != "a" {
		t.Fatalf("%v", got)
	}
}

// S7: assign and unassign are direct writes checked by the returned issue.
func TestAssigneeSetAndClear(t *testing.T) {
	root, dir := assignRepo(t)
	tr := openT(t, root)
	got, err := SetAssignee(tr, "fake:F-2", true, false)
	if err != nil || !got.HoldsAssignee("a") {
		t.Fatalf("assign: %+v %v", got, err)
	}
	if got, err = SetAssignee(tr, "fake:F-2", false, false); err != nil || len(got.AssigneeIDs) != 0 {
		t.Fatalf("unassign own: %+v %v", got, err)
	}

	root, dir = assignRepo(t, "b")
	tr = openT(t, root)
	if _, err = SetAssignee(tr, "fake:F-2", true, false); !asError(err, new(*AssignedError)) || !strings.Contains(err.Error(), "--take") {
		t.Fatalf("assign over b: %v", err)
	}
	if _, err = SetAssignee(tr, "fake:F-2", false, false); !asError(err, new(*AssignedError)) || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("unassign b: %v", err)
	}
	if got, err = SetAssignee(tr, "fake:F-2", true, true); err != nil || len(got.AssigneeIDs) != 1 || got.AssigneeIDs[0] != "a" {
		t.Fatalf("take: %+v %v", got, err)
	}
	seedFake(t, dir, Issue{ID: "F-2", Title: "b", Status: IssueStatus{Category: CategoryBacklog}, AssigneeIDs: []string{"b"}})
	if got, err = SetAssignee(tr, "fake:F-2", false, true); err != nil || len(got.AssigneeIDs) != 0 {
		t.Fatalf("force clear: %+v %v", got, err)
	}

	_ = os.WriteFile(filepath.Join(dir, "assign-ignore"), nil, 0o644)
	if _, err = SetAssignee(tr, "fake:F-2", true, false); err == nil || !strings.Contains(err.Error(), "did not store") {
		t.Fatalf("a backend that ignored the write must be reported: %v", err)
	}
	t.Setenv("QRTX_ASSIGNEE_FAKE", "")
	if _, err = SetAssignee(tr, "fake:F-2", true, false); err == nil || !strings.Contains(err.Error(), "no identity") {
		t.Fatalf("missing identity: %v", err)
	}
	_ = os.Remove(filepath.Join(dir, "assign"))
	if _, err = SetAssignee(openT(t, root), "fake:F-2", true, false); err == nil || !strings.Contains(err.Error(), "assign support") {
		t.Fatalf("missing capability: %v", err)
	}
}

// S10: archiving and claiming leave the assignee alone and call no tracker.
func TestAssigneeArchiveKeepsAssignee(t *testing.T) {
	root, dir := assignRepo(t, "b")
	readyChange(t, root, "demo", []string{"fake:F-2"})
	if err := ArchiveChange(root, "demo"); err != nil {
		t.Fatal(err)
	}
	list, _ := ListOutbox(root)
	for _, e := range list {
		if strings.Contains(string(e.Args), "set_assignee") {
			t.Fatalf("archive queued an assignee write: %s", e.Args)
		}
	}
	DrainOutbox(root, openT(t, root))
	if got := assigneesOf(t, "F-2"); len(got) != 1 || got[0] != "b" {
		t.Fatalf("archive changed the assignee: %v", got)
	}
	_ = os.Remove(filepath.Join(dir, "log"))
	_ = Claim(root, SessionInfo{ID: "s1"}, "fake:F-2", false, time.Now(), false)
	_ = Claim(root, SessionInfo{ID: "s1"}, "fake:F-2", true, time.Now(), false)
	if log := fakeLog(dir); len(log) != 0 {
		t.Fatalf("claim called the tracker: %v", log)
	}
}

func asError[T error](err error, target *T) bool { return errors.As(err, target) }
