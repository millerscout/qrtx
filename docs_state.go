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
	st := DocsState{
		LastGenerated: time.Now().UTC().Format(time.RFC3339),
		Packages:      out.Arch.Packages, WithContract: out.Arch.WithContract,
		Scenarios: out.Scenarios, Unmapped: out.Unmapped, DroppedFlows: out.Arch.DroppedFlows,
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
