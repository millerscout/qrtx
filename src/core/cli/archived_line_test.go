package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

const archivedMark = "This session archived x"

func markArchived(root, session string) {
	writeRotationState(root, session, qrtx.RotationState{Prepare: true, Archived: "x"}, time.Now())
}

// audit-token-trims S1, S16: the prompt hook gives the line once, and keeps
// the mark while it cannot read the context size.
func TestSyncInboxArchived(t *testing.T) {
	root := rotationProject(t)
	markArchived(root, "A")
	if out := inboxHook(t, root, "A", ""); strings.Contains(out, archivedMark) || readRotationState(root, "A").Archived != "x" {
		t.Fatalf("no transcript: out %q, state %+v", out, readRotationState(root, "A"))
	}
	if line := promptLine(t, root, "A", 50000); !strings.HasPrefix(line, qrtx.RotationPrefix+" 50k tokens (") || !strings.Contains(line, archivedMark+": finish its push, PR and CI here") {
		t.Fatalf("line = %q", line)
	}
	if line := promptLine(t, root, "A", 51000); line != "" {
		t.Fatalf("second line = %q", line)
	}
}

// audit-token-trims S17: a compaction keeps the mark and drops the rest.
func TestSyncInboxArchivedAfterCompact(t *testing.T) {
	root := rotationProject(t)
	markArchived(root, "A")
	if out := beginHook(t, root, "A", "compact"); !strings.HasPrefix(out, "qrtx: this conversation was compacted") {
		t.Fatalf("the marker was not reset by the compaction: %q", out)
	}
	if got := readRotationState(root, "A"); got != (qrtx.RotationState{Archived: "x"}) {
		t.Fatalf("state = %+v", got)
	}
	if line := promptLine(t, root, "A", 50000); !strings.Contains(line, archivedMark) {
		t.Fatalf("line = %q", line)
	}
}

// audit-token-trims S1, S3: archive marks the session that ran it.
func TestChangeArchiveMarksSession(t *testing.T) {
	archive := func(t *testing.T, session string) (string, qrtx.RotationState, bool) {
		t.Helper()
		root, _ := docsArchiveRepo(t, false)
		gitInit(t, root)
		t.Setenv("QRTX_SESSION", session)
		out, _ := mustRun(t, "change", "archive", "demo")
		return out, readRotationState(root, "sess-1"), exists(rotationMarker(root, "sess-1"))
	}
	marked, state, _ := archive(t, "sess-1")
	if state.Archived != "demo" {
		t.Fatalf("state = %+v", state)
	}
	plain, _, wrote := archive(t, "")
	if wrote || plain != marked {
		t.Fatalf("no session: marker %v, stdout %q, with a session %q", wrote, plain, marked)
	}
}
