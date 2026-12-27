package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetConfigOptionKeepsFileAndAsksOnce(t *testing.T) {
	root := t.TempDir()
	orig := "# repo settings\nproject: x   # name\ntracker:\n  backend: file\n"
	path := filepath.Join(root, RepoConfigFile)
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	miss, err := MissingConfigOptions(root)
	if err != nil || len(miss) != 2 || miss[0].Key != "pr_mode" || miss[1].Key != "pr_sync" {
		t.Fatalf("missing %v %v", miss, err)
	}
	if err := SetConfigOption(root, "pr_mode", "phase"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(got), orig) || !strings.HasSuffix(string(got), "pr_mode: phase\n") {
		t.Fatalf("file %q", got)
	}
	if miss, _ := MissingConfigOptions(root); len(miss) != 1 || miss[0].Key != "pr_sync" {
		t.Fatalf("pr_sync should be the one still missing: %v", miss)
	}
	// S1: pr_sync is appended after every earlier byte.
	if err := SetConfigOption(root, "pr_sync", "merge"); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	if !strings.HasPrefix(string(got), orig) || !strings.HasSuffix(string(got), "pr_mode: phase\npr_sync: merge\n") {
		t.Fatalf("file %q", got)
	}
	if miss, _ := MissingConfigOptions(root); len(miss) != 0 {
		t.Fatalf("still missing %v", miss)
	}
	// S4: a key that is already present is not asked or changed.
	if err := SetConfigOption(root, "pr_mode", "change"); err == nil {
		t.Fatal("set a key that is already present")
	}
	if err := SetConfigOption(root, "pr_sync", "off"); err == nil {
		t.Fatal("set pr_sync that is already present")
	}
	if cfg, _ := LoadRepoConfig(root); cfg.PRMode != "phase" || cfg.PRSync != "merge" {
		t.Fatalf("cfg %+v", cfg)
	}
}

// A file with only comments is empty, not malformed; a trailing `...` gets the
// key before it so the first document holds it; a flow-style top level and a
// second document are refused so the answer is never written where it is not
// read.
func TestSetConfigOptionFileShapes(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
		refused        bool
	}{
		{"comments only", "# just a comment\n", "# just a comment\npr_mode: phase\n", false},
		{"end marker", "project: x\n...\n", "project: x\npr_mode: phase\n...\n", false},
		{"flow style", "{project: x}\n", "", true},
		{"two documents", "project: x\n---\nother: y\n", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, RepoConfigFile)
			if err := os.WriteFile(path, []byte(tc.in), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := MissingConfigOptions(root); err != nil {
				t.Fatalf("missing: %v", err)
			}
			err := SetConfigOption(root, "pr_mode", "phase")
			got, _ := os.ReadFile(path)
			if tc.refused {
				if err == nil || ConfigAppendable(root) == nil || string(got) != tc.in {
					t.Fatalf("not refused: err=%v file=%q", err, got)
				}
				return
			}
			if err != nil || string(got) != tc.want {
				t.Fatalf("err=%v file=%q, want %q", err, got, tc.want)
			}
			if cfg, _ := LoadRepoConfig(root); cfg.PRMode != "phase" {
				t.Fatalf("the written key is not read back: %+v", cfg)
			}
			if miss, _ := MissingConfigOptions(root); len(miss) != 1 || miss[0].Key != "pr_sync" {
				t.Fatalf("pr_sync should be the one still missing: %v", miss)
			}
		})
	}
}

func TestSetConfigOptionRejects(t *testing.T) {
	root := t.TempDir()
	if err := SetConfigOption(root, "pr_mode", "per-phase"); err == nil {
		t.Fatal("accepted a bad value")
	}
	// S3: pr_sync takes off, rebase or merge only.
	if err := SetConfigOption(root, "pr_sync", "squash"); err == nil || !strings.Contains(err.Error(), "pr_sync must be off or rebase or merge") {
		t.Fatalf("pr_sync accepted squash: %v", err)
	}
	if err := SetConfigOption(root, "nope", "x"); err == nil {
		t.Fatal("accepted an unknown key")
	}
	if _, err := os.Stat(filepath.Join(root, RepoConfigFile)); err == nil {
		t.Fatal("wrote a file for a refused option")
	}
	// No file, no trailing newline: both are handled.
	if err := SetConfigOption(root, "pr_mode", "change"); err != nil {
		t.Fatal(err)
	}
}

// A tracker block, even one holding only mirror, turns a rule off, so setting
// tracker.mirror while a rule is in force is refused and writes nothing.
func TestSetConfigValueMirrorRefusedUnderRule(t *testing.T) {
	writeRules(t, twoRules)
	root := originRepoT(t, "https://github.com/millerscout/foo")
	err := SetConfigValue(root, "tracker.mirror", "phases")
	if err == nil || !strings.Contains(err.Error(), "set mirror in that rule instead") {
		t.Fatalf("accepted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, RepoConfigFile)); err == nil {
		t.Fatal("wrote .sdd.yaml")
	}
	// A repository no rule matches still takes it.
	other := originRepoT(t, "https://github.com/z/z")
	if err := SetConfigValue(other, "tracker.mirror", "phases"); err != nil {
		t.Fatal(err)
	}
}
