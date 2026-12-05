package qrtx

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// DocsState is what `qrtx docs status` remembers between runs. It lives in
// trackerStateDir, so no generated file carries a time.
type DocsState struct {
	LastGenerated string `json:"last_generated"`
	Packages      int    `json:"packages"`
	WithContract  int    `json:"with_contract"`
	Scenarios     int    `json:"scenarios"`
	Unmapped      int    `json:"unmapped_scenarios"`
	DroppedFlows  int    `json:"dropped_flows"`
	// The last run of the type-checked call finder, ok or failed; a failed run
	// counts toward the window. The next due date is derived, never stored.
	CallgraphTypesAt     string `json:"callgraph_types_at,omitempty"`
	CallgraphTypesResult string `json:"callgraph_types_result,omitempty"`
}

func docsStatePath(repoRoot string) string {
	dir, _ := trackerStateDir(repoRoot)
	return filepath.Join(dir, "docs-state.json")
}

// RecordDocsState stores the numbers of the last generation.
func RecordDocsState(repoRoot string, out DocsOutput) error {
	if _, err := ensureTrackerStateDir(repoRoot); err != nil {
		return err
	}
	prev, _, _ := LoadDocsState(repoRoot)
	st := DocsState{
		LastGenerated: time.Now().UTC().Format(time.RFC3339),
		Packages:      out.Arch.Packages, WithContract: out.Arch.WithContract,
		Scenarios: out.Scenarios, Unmapped: out.Unmapped, DroppedFlows: out.Arch.DroppedFlows,
		CallgraphTypesAt: prev.CallgraphTypesAt, CallgraphTypesResult: prev.CallgraphTypesResult,
	}
	raw, _ := json.MarshalIndent(st, "", "  ")
	tmp := docsStatePath(repoRoot) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, docsStatePath(repoRoot))
}

// LoadDocsState reads the state; ok is false when docs were never generated.
func LoadDocsState(repoRoot string) (DocsState, bool, error) {
	raw, err := os.ReadFile(docsStatePath(repoRoot))
	if errors.Is(err, os.ErrNotExist) {
		return DocsState{}, false, nil
	}
	if err != nil {
		return DocsState{}, false, err
	}
	var st DocsState
	if err := json.Unmarshal(raw, &st); err != nil {
		return DocsState{}, false, err
	}
	return st, true, nil
}

// RecordTypesRun stores a run of the type-checked call finder, keeping the
// rest of the state.
func RecordTypesRun(repoRoot string, ok bool, now time.Time) error {
	if _, err := ensureTrackerStateDir(repoRoot); err != nil {
		return err
	}
	st, _, err := LoadDocsState(repoRoot)
	if err != nil {
		return err
	}
	st.CallgraphTypesAt = now.UTC().Format(time.RFC3339)
	st.CallgraphTypesResult = "failed"
	if ok {
		st.CallgraphTypesResult = "ok"
	}
	raw, _ := json.MarshalIndent(st, "", "  ")
	tmp := docsStatePath(repoRoot) + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, docsStatePath(repoRoot))
}

// TypesDue reports whether the automatic type-checked run is due: it never
// ran, or its last run (a failed one included) is older than window. next is
// the time it becomes due; the zero time when it never ran.
func TypesDue(st DocsState, window time.Duration, now time.Time) (due bool, next time.Time) {
	at, err := time.Parse(time.RFC3339, st.CallgraphTypesAt)
	if err != nil {
		return true, time.Time{}
	}
	next = at.Add(window)
	if at.After(now) {
		// the clock moved back: a run dated in the future is not a recent run
		return true, next
	}
	return !now.Before(next), next
}
