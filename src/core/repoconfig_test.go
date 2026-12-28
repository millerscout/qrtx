package qrtx

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// rotation-phase-boundary S1, S9: every value of session_rotate_at and
// session_rotate_at_phase loads; 1 to 100 is that share of the compaction
// point, a larger number is used as is, an off word gives 0, and anything else
// gives the default share.
func TestRepoConfigSessionRotate(t *testing.T) {
	const point = DefaultCompactPoint
	ceil, phase := point*85/100, point*55/100
	if ceil != 311950 {
		t.Fatalf("default ceiling %d, want 311950", ceil)
	}
	for body, want := range map[string][2]int{
		"":                                       {ceil, phase},
		"pr_mode: change\n":                      {ceil, phase},
		"session_rotate_at: 150000\n":            {150000, phase},
		"session_rotate_at: 120000\n":            {120000, phase},
		"session_rotate_at: off\n":               {0, phase},
		"session_rotate_at: \"off\"\n":           {0, phase},
		"session_rotate_at: false\n":             {0, phase},
		"session_rotate_at: 0\n":                 {0, phase},
		"session_rotate_at: -5\n":                {ceil, phase},
		"session_rotate_at: soon\n":              {ceil, phase},
		"session_rotate_at: 1.5\n":               {ceil, phase},
		"session_rotate_at:\n":                   {ceil, phase},
		"session_rotate_at: [1, 2]\n":            {ceil, phase},
		"session_rotate_at:\n  a: 1\n":           {ceil, phase},
		"session_rotate_at: 5\npr_mode: phase\n": {point * 5 / 100, phase},
		// propose-read-rule S3: 1 to 100 is a share, with or without %.
		"session_rotate_at: 78\n":            {286260, phase},
		"session_rotate_at: 78%\n":           {286260, phase},
		"session_rotate_at_phase: 78\n":      {ceil, 286260},
		"session_rotate_at_phase: \"78%\"\n": {ceil, 286260},
		"session_rotate_at: 100\n":           {point, phase},
		"session_rotate_at_phase: 100%\n":    {ceil, point},
		// propose-read-rule S4.
		"session_rotate_at: 101\n":          {101, phase},
		"session_rotate_at: 0%\n":           {0, phase},
		"session_rotate_at_phase: 0%\n":     {ceil, 0},
		"session_rotate_at: 101%\n":         {ceil, phase},
		"session_rotate_at_phase: 101%\n":   {ceil, phase},
		"session_rotate_at_phase: 101\n":    {ceil, 101},
		"session_rotate_at_phase: -5\n":     {ceil, phase},
		"session_rotate_at_phase: off\n":    {ceil, 0},
		"session_rotate_at_phase: 0\n":      {ceil, 0},
		"session_rotate_at_phase: no\n":     {ceil, 0},
		"session_rotate_at_phase: 150000\n": {ceil, 150000},
		"session_rotate_at_phase: -1\n":     {ceil, phase},
		"session_rotate_at_phase: [1]\n":    {ceil, phase},
		"session_rotate_at_phase: soon\n":   {ceil, phase},
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadRepoConfig(root)
		if err != nil {
			t.Fatalf("%q does not load: %v", body, err)
		}
		if got := cfg.RotateCeiling(point); got != want[0] {
			t.Errorf("%q: ceiling %d, want %d", body, got, want[0])
		}
		if got := cfg.RotatePhaseLimit(point); got != want[1] {
			t.Errorf("%q: phase limit %d, want %d", body, got, want[1])
		}
	}
	cfg := RepoConfig{}
	if got := cfg.RotateCeiling(355000); got != 301750 {
		t.Errorf("ceiling of 355000 is %d, want 301750", got)
	}
}

// handoff-toggle S5: only true, yes and on switch the in-app handoff on; every
// other value loads and reads as off.
func TestRepoConfigHandoffInApp(t *testing.T) {
	for body, want := range map[string]bool{
		"":                           false,
		"handoff_in_app: true\n":     true,
		"handoff_in_app: True\n":     true,
		"handoff_in_app: yes\n":      true,
		"handoff_in_app: on\n":       true,
		"handoff_in_app: false\n":    false,
		"handoff_in_app: no\n":       false,
		"handoff_in_app: off\n":      false,
		"handoff_in_app: 0\n":        false,
		"handoff_in_app: maybe\n":    false,
		"handoff_in_app:\n":          false,
		"handoff_in_app: [true]\n":   false,
		"handoff_in_app: \"true\"\n": false,
		"handoff_in_app: 'yes'\n":    false,
		"handoff_in_app:\n  a: 1\n":  false,
		"pr_mode: phase\n":           false,
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadRepoConfig(root)
		if err != nil {
			t.Fatalf("%q does not load: %v", body, err)
		}
		if got := cfg.HandoffInAppOn(); got != want {
			t.Errorf("%q: %v, want %v", body, got, want)
		}
	}
}

// handoff-session-model S1-S4: unset gives the default, a plain id replaces
// it, off and inherit give none, and any odd value loads and gives the default.
func TestRepoConfigHandoffEffort(t *testing.T) {
	for body, want := range map[string]string{
		"":                           "",
		"handoff_effort: high\n":     "high",
		"handoff_effort: xhigh\n":    "xhigh",
		"handoff_effort: off\n":      "",
		"handoff_effort: HIGH\n":     "",
		"handoff_effort: ultra\n":    "",
		"handoff_effort:\n":          "",
		"handoff_effort: [high]\n":   "",
		"handoff_effort: \"$(x)\"\n": "",
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadRepoConfig(root)
		if err != nil {
			t.Fatalf("%q does not load: %v", body, err)
		}
		if got := cfg.HandoffEffortValue(); got != want {
			t.Errorf("%q: %q, want %q", body, got, want)
		}
	}
}

// orca-launch-handoff S1: handoff_chain is on only for a plain on; unset, off,
// another word, a quoted value and another type all load and read as off, and
// `config list` shows the key with the value that applies.
func TestHandoffChainConfig(t *testing.T) {
	for body, want := range map[string]bool{
		"":                        false,
		"handoff_chain: on\n":     true,
		"handoff_chain: ON\n":     true,
		"handoff_chain: off\n":    false,
		"handoff_chain: true\n":   false,
		"handoff_chain: yes\n":    false,
		"handoff_chain:\n":        false,
		"handoff_chain: [on]\n":   false,
		"handoff_chain: \"on\"\n": false,
		"handoff_chain: maybe\n":  false,
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadRepoConfig(root)
		if err != nil {
			t.Fatalf("%q does not load: %v", body, err)
		}
		if got := cfg.HandoffChainOn(); got != want {
			t.Errorf("%q: %v, want %v", body, got, want)
		}
	}
	var found bool
	for _, o := range ConfigOptions {
		if o.Key == "handoff_chain" {
			found = true
		}
	}
	if !found {
		t.Error("handoff_chain is not in ConfigOptions")
	}
}

// handoff-closes-old-chat S1: handoff_close reads as always unless a plain
// ask or never is set, and a value outside the three is refused by config set
// without changing the file.
func TestHandoffCloseConfig(t *testing.T) {
	for body, want := range map[string]string{
		"":                           HandoffCloseAlways,
		"handoff_close: always\n":    HandoffCloseAlways,
		"handoff_close: ask\n":       HandoffCloseAsk,
		"handoff_close: NEVER\n":     HandoffCloseNever,
		"handoff_close:\n":           HandoffCloseAlways,
		"handoff_close: maybe\n":     HandoffCloseAlways,
		"handoff_close: \"never\"\n": HandoffCloseAlways,
		"handoff_close: [never]\n":   HandoffCloseAlways,
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadRepoConfig(root)
		if err != nil {
			t.Fatalf("%q does not load: %v", body, err)
		}
		if got := cfg.HandoffCloseMode(); got != want {
			t.Errorf("%q: %q, want %q", body, got, want)
		}
	}
	for _, v := range []string{"ask", "never", "always"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, RepoConfigFile), []byte("pr_mode: change\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := SetConfigOption(dir, "handoff_close", v); err != nil {
			t.Fatalf("set %s: %v", v, err)
		}
	}
	root := t.TempDir()
	path := filepath.Join(root, RepoConfigFile)
	if err := os.WriteFile(path, []byte("pr_mode: change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	if err := SetConfigOption(root, "handoff_close", "maybe"); err == nil {
		t.Error("handoff_close maybe was accepted")
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Errorf("a refused value changed the file:\n%s\nwas:\n%s", after, before)
	}
}

func TestRepoConfigHandoffModel(t *testing.T) {
	d := DefaultHandoffModel
	for body, want := range map[string]string{
		"":                                  d,
		"pr_mode: phase\n":                  d,
		"handoff_model: claude-haiku-5-5\n": "claude-haiku-5-5",
		"handoff_model: off\n":              "",
		"handoff_model: Inherit\n":          "",
		"handoff_model: OFF\n":              "",
		"handoff_model:\n":                  d,
		"handoff_model: \"\"\n":             d,
		"handoff_model: [a, b]\n":           d,
		"handoff_model:\n  a: 1\n":          d,
		"handoff_model: a b\n":              d,
		"handoff_model: \"a;b\"\n":          d,
		"handoff_model: \"a$b\"\n":          d,
		"handoff_model: \"a'b\"\n":          d,
		"handoff_model: \"a\\\"b\"\n":       d,
		"handoff_model: \"$(touch x)\"\n":   d,
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadRepoConfig(root)
		if err != nil {
			t.Fatalf("%q does not load: %v", body, err)
		}
		if got := cfg.HandoffModelID(); got != want {
			t.Errorf("%q: %q, want %q", body, got, want)
		}
	}
}

func TestDefaultVerifyPackages(t *testing.T) {
	root := t.TempDir()
	got, err := DefaultVerifyPackages(root)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty repo: %v %v", got, err)
	}
	for _, pkg := range []string{"a", "b"} {
		if err := os.MkdirAll(filepath.Join(root, pkg), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, pkg, contractFileName), []byte("# "+pkg+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err = DefaultVerifyPackages(root)
	if err != nil || !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("contract packages: %v %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte("verify_packages: [b]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = DefaultVerifyPackages(root)
	if err != nil || !reflect.DeepEqual(got, []string{"b"}) {
		t.Fatalf("configured packages: %v %v", got, err)
	}
}

// slim-skills S9: apply_builder_model is an alias, sonnet unless it names
// another; anything else is ignored.
func TestApplyBuilderModel(t *testing.T) {
	for _, tc := range []struct{ content, value, source, invalid string }{
		{"", "sonnet", "default", ""},
		{"apply_builder_model: sonnet\n", "sonnet", "file", ""},
		{"apply_builder_model: opus\n", "opus", "file", ""},
		{"apply_builder_model: haiku\n", "haiku", "file", ""},
		{"apply_builder_model: inherit\n", "inherit", "file", ""},
		{"apply_builder_model: claude-opus-5-5\n", "sonnet", "file", ConfigIgnored},
		{"apply_builder_model: fast\n", "sonnet", "file", ConfigIgnored},
		{"apply_builder_model: [opus]\n", "sonnet", "file", ConfigIgnored},
	} {
		root, _ := configRoot(t, tc.content)
		values, err := ReadConfigValues(root)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, v := range values {
			if v.Key != "apply_builder_model" {
				continue
			}
			found = true
			if v.Value != tc.value || v.Source != tc.source || v.Invalid != tc.invalid {
				t.Errorf("%q: %+v", tc.content, v)
			}
		}
		if !found {
			t.Fatal("apply_builder_model is not listed")
		}
	}
}

func TestStatusForRepoWithNothingToVerify(t *testing.T) {
	ClearStatusCache()
	st, err := StatusForRepo(t.TempDir(), true)
	if err != nil || st.Freshness != "unknown" {
		t.Fatalf("status %+v %v", st, err)
	}
}
