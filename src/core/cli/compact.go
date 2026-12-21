package cli

import (
	"fmt"
	"io"
	"os"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

// compactRecordMaxAge is how old the latest request may be for a compaction
// to say anything about the size limit: after a longer gap Claude Code
// compacts a session for being idle, not for being large.
const compactRecordMaxAge = 55 * time.Minute

// rotationOff reports whether .sdd.yaml turns rotation off (or cannot be
// read, which means the same: do nothing).
func rotationOff(cfg qrtx.RepoConfig) bool {
	return cfg.RotateCeiling(qrtx.DefaultCompactPoint) <= 0
}

// runCompact is `sync compact --hook`, run by Claude Code before a
// compaction. It records the context size of an automatic compaction, writes
// the handoff facts of the picked change and prints what the summary should
// keep. It never blocks a compaction and prints nothing in any other case.
func runCompact(root string, hook hookInput, who qrtx.SessionInfo, now time.Time, stdout io.Writer) {
	cfg, err := qrtx.LoadRepoConfig(root)
	if err != nil || rotationOff(cfg) {
		return
	}
	recordCompactSize(root, hook, now)
	slug, err := qrtx.PickChange(root, "")
	if err != nil {
		return
	}
	h, err := qrtx.WriteHandoff(root, slug, who.ID, now)
	if err != nil {
		return
	}
	fmt.Fprintf(stdout, "This conversation works on the qrtx change %s. Its current facts are in %s: keep that path, the change, the task in hand and every decision made outside the plan in the summary, because the plan files do not hold them. After the compaction the agent reads that file and the open phase again.\n", slug, h.Path)
}

// recordCompactSize stores the context size of an automatic compaction for
// the model of the transcript's latest request (S3).
func recordCompactSize(root string, hook hookInput, now time.Time) {
	if hook.Trigger != "auto" || hook.TranscriptPath == "" {
		return
	}
	u, ok := contextTokens(hook.TranscriptPath)
	if !ok || u.Tokens <= 0 || u.Model == "<synthetic>" || u.Time.IsZero() || now.Sub(u.Time) >= compactRecordMaxAge {
		return
	}
	model := u.Model
	if model == "" {
		model = "unknown"
	}
	_ = qrtx.RecordCompactPoint(root, model, u.Tokens)
}

// compactedLine is the line `sync begin --hook` prints when the session
// starts from a compaction and works on a change, or "" otherwise.
func compactedLine(root string, hook hookInput, who qrtx.SessionInfo) string {
	if hook.Source != "compact" {
		return ""
	}
	cfg, err := qrtx.LoadRepoConfig(root)
	if err != nil || rotationOff(cfg) {
		return ""
	}
	slug, err := qrtx.PickChange(root, "")
	if err != nil {
		return ""
	}
	_ = os.Remove(rotationMarker(root, who.ID)) // the prepare line may come again
	open := qrtx.RotationBoundary(root, slug).OpenFile
	if open == "" {
		open = fmt.Sprintf("sdd/changes/%s/change.sdd.md", slug)
	}
	return fmt.Sprintf("qrtx: this conversation was compacted. Before you continue, read sdd/changes/%s/handoff.md and %s again, and do not take task state from the summary: the summary may have lost or invented it.", slug, open)
}
