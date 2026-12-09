package qrtx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComputeOverlaps(t *testing.T) {
	all := map[string][]string{
		"draft": {"internal/sdd", "internal/foo"},
		"other": {"internal/sdd"},
		"alone": {"internal/bar"},
	}
	over, warn := computeOverlaps("draft", all["draft"], all)
	if len(over) != 1 || over[0].OtherSlug != "other" {
		t.Fatalf("over=%v", over)
	}
	if len(warn) != 1 || !strings.Contains(warn[0], "other") {
		t.Fatalf("warn=%v", warn)
	}
}

func TestProposeContextOverlapFixture(t *testing.T) {
	root := filepath.Join("testdata", "fixtures", "sdd_propose_context")
	if _, err := os.Stat(root); err != nil {
		t.Fatal(err)
	}
	rep, err := ProposeContext(root, "overlap-a", ProposeContextOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Overlaps) != 1 || rep.Overlaps[0].OtherSlug != "overlap-b" {
		t.Fatalf("overlaps=%v warnings=%v", rep.Overlaps, rep.Warnings)
	}
	if !strings.Contains(rep.Warnings[0], "internal/sdd") {
		t.Fatalf("warnings=%v", rep.Warnings)
	}
}

func TestProposeContextOverlapGoldenJSONL(t *testing.T) {
	path := filepath.Join("testdata", "fixtures", "sdd_propose_overlap_golden.jsonl")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fixtureRoot := filepath.Join("testdata", "fixtures", "sdd_propose_context")
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var row struct {
			ID           string `json:"id"`
			DraftSlug    string `json:"draft_slug"`
			ExpectOther  string `json:"expect_overlap_with"`
			ExpectShared string `json:"expect_shared_package"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		t.Run(row.ID, func(t *testing.T) {
			rep, err := ProposeContext(fixtureRoot, row.DraftSlug, ProposeContextOpts{})
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, o := range rep.Overlaps {
				if o.OtherSlug == row.ExpectOther {
					for _, s := range o.Shared {
						if s == row.ExpectShared {
							found = true
						}
					}
				}
			}
			if !found {
				t.Fatalf("overlaps=%v", rep.Overlaps)
			}
		})
	}
}

// pr_mode reaches the report: unset and "change" give change, "phase" gives
// phase, and another value is a warning that names it, with no mode set.
func TestProposeContextPRMode(t *testing.T) {
	for _, tc := range []struct {
		name, yaml, want, warn string
	}{
		{"unset", "", PRModeChange, ""},
		{"change", "pr_mode: change\n", PRModeChange, ""},
		{"phase", "pr_mode: phase\n", PRModePhase, ""},
		{"bad", "pr_mode: per-phase\n", "", "per-phase"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS(filepath.Join("testdata", "fixtures", "sdd_propose_context"))); err != nil {
				t.Fatal(err)
			}
			if tc.yaml != "" {
				if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(tc.yaml), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			rep, err := ProposeContext(root, "overlap-a", ProposeContextOpts{})
			if err != nil {
				t.Fatal(err)
			}
			if rep.PRMode != tc.want {
				t.Fatalf("PRMode %q, want %q", rep.PRMode, tc.want)
			}
			warned := false
			for _, w := range rep.Warnings {
				warned = warned || (tc.warn != "" && strings.Contains(w, tc.warn))
			}
			if warned != (tc.warn != "") {
				t.Fatalf("warnings %v, want one naming %q", rep.Warnings, tc.warn)
			}
			var text strings.Builder
			if err := WriteProposeContextHuman(&text, rep); err != nil {
				t.Fatal(err)
			}
			if has := strings.Contains(text.String(), "pr_mode:"); has != (tc.want != "") {
				t.Fatalf("pr_mode line present=%v for %q:\n%s", has, tc.want, text.String())
			}
			raw, _ := json.Marshal(rep)
			if has := strings.Contains(string(raw), `"pr_mode":"`+tc.want+`"`); tc.want != "" && !has {
				t.Fatalf("json lacks pr_mode %q: %s", tc.want, raw)
			}
		})
	}
}
