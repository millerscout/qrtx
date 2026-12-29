package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

// rotationOff reports whether .sdd.yaml turns rotation off (or cannot be
// read, which means the same: do nothing).
func rotationOff(cfg qrtx.RepoConfig) bool {
	return cfg.RotateCeiling(qrtx.DefaultCompactPoint) <= 0
}

// runCompact is `sync compact --hook`, run by Claude Code before a
// compaction. It writes the handoff facts of the picked change and prints what
// the summary should keep. It never blocks a compaction and prints nothing in any other case.
func runCompact(root string, hook hookInput, who qrtx.SessionInfo, now time.Time, stdout io.Writer) {
	cfg, err := qrtx.LoadRepoConfig(root)
	if err != nil || rotationOff(cfg) {
		return
	}
	changeRoot, slug, ok := qrtx.SessionChange(root, who)
	if !ok {
		return
	}
	h, err := qrtx.WriteHandoff(changeRoot, slug, who.ID, now)
	if err != nil {
		return
	}
	fmt.Fprintf(stdout, "This conversation works on the qrtx change %s. Its current facts are in %s: keep that path, the change, the task in hand and every decision made outside the plan in the summary, because the plan files do not hold them. After the compaction the agent reads that file and the open phase again.\n", slug, pathFrom(root, changeRoot, h.Path))
}

// pathFrom names path, relative to changeRoot, for a session in root: as it is
// when they are the same project, else in full.
func pathFrom(root, changeRoot, path string) string {
	if changeRoot == root {
		return path
	}
	return filepath.Join(changeRoot, filepath.FromSlash(path))
}

// compactedLine is the line `sync begin --hook` prints when the session
// starts from a compaction and works on a change, or "" otherwise. It first
// rewrites that change's handoff.md, which the PreCompact hook may have
// written well before the conversation was swapped for the summary.
func compactedLine(root string, hook hookInput, who qrtx.SessionInfo, now time.Time) string {
	if hook.Source != "compact" {
		return ""
	}
	cfg, err := qrtx.LoadRepoConfig(root)
	if err != nil || rotationOff(cfg) {
		return ""
	}
	markCompaction(root, who) // the next hook records the size
	changeRoot, slug, ok := qrtx.SessionChange(root, who)
	if !ok {
		return ""
	}
	// The prepare line may come again; an archived change stays archived.
	if slug := readRotationState(root, who.ID).Archived; slug != "" {
		writeRotationState(root, who.ID, qrtx.RotationState{Archived: slug}, now)
	} else {
		_ = os.Remove(rotationMarker(root, who.ID))
	}
	open := qrtx.RotationBoundary(changeRoot, slug).OpenFile
	if open == "" {
		open = fmt.Sprintf("sdd/changes/%s/change.sdd.md", slug)
	}
	handoff := fmt.Sprintf("sdd/changes/%s/handoff.md", slug)
	stale := ""
	if _, err := qrtx.WriteHandoff(changeRoot, slug, who.ID, now); err != nil {
		stale = " handoff.md could not be refreshed, so its facts may be out of date."
	}
	return fmt.Sprintf("qrtx: this conversation was compacted. Before you continue, read %s and %s again, and do not take task state from the summary: the summary may have lost or invented it.%s", pathFrom(root, changeRoot, handoff), pathFrom(root, changeRoot, open), stale)
}
