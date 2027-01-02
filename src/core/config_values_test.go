package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func configRoot(t *testing.T, content string) (string, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, RepoConfigFile)
	if content != "" {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, path
}

// S8: several edits land in one replacement, other bytes keep, and one refused
// edit leaves the file as it was.
func TestConfigOptionBatchEdit(t *testing.T) {
	const base = "# top\npr_mode: change # keep me\ndiff_check: fail\nx:   'as is'\n"
	str := func(s string) *string { return &s }
	root, path := configRoot(t, base)
	if err := EditConfig(root, []ConfigEdit{{"pr_mode", str("phase")}, {"diff_check", nil}, {"tracker.mirror", str("phases")}, {"pr_sync", nil}}); err != nil {
		t.Fatal(err)
	}
	want := "# top\npr_mode: phase # keep me\nx:   'as is'\ntracker:\n  mirror: phases\n"
	if got, _ := os.ReadFile(path); string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, bad := range [][]ConfigEdit{
		{{"pr_mode", str("change")}, {"pr_sync", str("never")}},
		{{"pr_mode", str("change")}, {"nope", nil}},
	} {
		if err := EditConfig(root, bad); err == nil {
			t.Fatalf("%v was accepted", bad)
		}
		if got, _ := os.ReadFile(path); string(got) != want {
			t.Fatalf("a refused batch changed the file: %q", got)
		}
	}
}

func TestConfigOptionSetEditsOneLine(t *testing.T) {
	const base = "# top\npr_mode: change # keep me\n\ntracker:\n  backend: file\n  applied:\n    backend: file\n"
	for _, tc := range []struct{ name, in, key, value, want string }{
		{"replace keeps comment", base, "pr_mode", "phase", strings.Replace(base, "pr_mode: change", "pr_mode: phase", 1)},
		{"append", base, "handoff_in_app", "true", base + "handoff_in_app: true\n"},
		{"no file", "", "diff_check", "off", "diff_check: off\n"},
		{"empty value", "pr_sync:\n", "pr_sync", "merge", "pr_sync: merge\n"},
		{"crlf", "pr_sync: off\r\nx: 1\r\n", "pr_sync", "merge", "pr_sync: merge\r\nx: 1\r\n"},
		{"mirror in block", base, "tracker.mirror", "phases", strings.Replace(base, "tracker:\n", "tracker:\n  mirror: phases\n", 1)},
		{"mirror no tracker", "x: 1\n", "tracker.mirror", "phases", "x: 1\ntracker:\n  mirror: phases\n"},
		{"model with brackets", "", "handoff_model", "claude-x[1m]", "handoff_model: claude-x[1m]\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, path := configRoot(t, tc.in)
			if err := SetConfigValue(root, tc.key, tc.value); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(path); string(got) != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
	root, _ := configRoot(t, "")
	if err := SetConfigValue(root, "handoff_in_app", "true"); err != nil {
		t.Fatal(err)
	}
	if cfg, err := LoadRepoConfig(root); err != nil || !cfg.HandoffInAppOn() {
		t.Fatalf("handoff_in_app is not read as on: %v", err)
	}
}

func TestConfigOptionSetRefuses(t *testing.T) {
	for _, tc := range []struct{ name, in, key, value, says string }{
		{"unknown", "x: 1\n", "nope", "1", "unknown key"},
		{"tracker setup key", "x: 1\n", "tracker.backend", "file", "tracker setup"},
		{"bad enum", "x: 1\n", "pr_mode", "per-phase", "change or phase"},
		{"negative", "x: 1\n", "session_rotate_at", "-5", "a share of the compaction point"},
		{"share over 100", "x: 1\n", "session_rotate_at", "101%", "a share of the compaction point"},
		{"zero share", "x: 1\n", "session_rotate_at_phase", "0%", "a share of the compaction point"},
		{"spaced model", "x: 1\n", "handoff_model", "a b", "model id"},
		{"list-like model", "x: 1\n", "handoff_model", "[abc]", "by hand"},
		{"colon model", "x: 1\n", "handoff_model", "abc:", "by hand"},
		{"not yaml", "a: [\n", "pr_mode", "phase", RepoConfigFile},
		{"flow top", "{x: 1}\n", "pr_mode", "phase", "flow-style"},
		{"two documents", "x: 1\n---\ny: 2\n", "pr_mode", "phase", "more than one"},
		{"list value", "pr_mode:\n  - a\n", "pr_mode", "phase", "by hand"},
		{"block scalar", "pr_mode: |\n  change\n", "pr_mode", "phase", "by hand"},
		{"multi-line", "pr_mode: change\n  more\n", "pr_mode", "phase", "by hand"},
		{"flow tracker", "tracker: {backend: file}\n", "tracker.mirror", "phases", "by hand"},
		{"flow tracker set", "tracker: {mirror: change}\n", "tracker.mirror", "phases", "by hand"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, path := configRoot(t, tc.in)
			err := SetConfigValue(root, tc.key, tc.value)
			if err == nil || !strings.Contains(err.Error(), tc.says) {
				t.Fatalf("err=%v, want %q", err, tc.says)
			}
			if got, _ := os.ReadFile(path); string(got) != tc.in {
				t.Fatalf("the file changed: %q", got)
			}
		})
	}
	outside, target := configRoot(t, "x: 1\n")
	_ = outside
	root := t.TempDir()
	if err := os.Symlink(target, filepath.Join(root, RepoConfigFile)); err != nil {
		t.Skip("no symlinks:", err)
	}
	if err := SetConfigValue(root, "pr_mode", "phase"); err == nil || !strings.Contains(err.Error(), "outside the project") {
		t.Fatalf("followed a link out: %v", err)
	}
	if _, err := UnsetConfigValue(root, "pr_mode"); err == nil {
		t.Fatal("unset followed a link out")
	}
}

func TestConfigOptionUnset(t *testing.T) {
	root, path := configRoot(t, "# c\nsession_rotate_at: 5\ntracker:\n  mirror: phases\nx: 1\n")
	for _, key := range []string{"session_rotate_at", "tracker.mirror"} {
		if was, err := UnsetConfigValue(root, key); err != nil || !was {
			t.Fatalf("%s: %v %v", key, was, err)
		}
	}
	if got, _ := os.ReadFile(path); string(got) != "# c\nx: 1\n" {
		t.Fatalf("got %q", got)
	}
	if was, err := UnsetConfigValue(root, "pr_mode"); err != nil || was {
		t.Fatalf("unset key: %v %v", was, err)
	}
}

func TestConfigOptionMergeKeysAndLineEnds(t *testing.T) {
	root, path := configRoot(t, "d: &d\n  pr_mode: phase\n<<: *d\n")
	values, err := ReadConfigValues(root)
	if err != nil || values[0].Value != "phase" || values[0].Source != "file" {
		t.Fatalf("merged key: %+v %v", values, err)
	}
	if missing, _ := MissingConfigOptions(root); len(missing) != 1 {
		t.Fatalf("merged key counted as missing: %v", missing)
	}
	if _, err := UnsetConfigValue(root, "pr_mode"); err == nil {
		t.Fatal("unset a merged key")
	}
	if err := SetConfigValue(root, "pr_mode", "change"); err != nil {
		t.Fatal(err)
	}
	if cfg, err := LoadRepoConfig(root); err != nil || cfg.PRMode != "change" {
		t.Fatalf("override: %q %v", cfg.PRMode, err)
	}
	for in, want := range map[string]string{
		"x: 1\r\n":                     "x: 1\r\npr_mode: phase\r\n",
		"tracker:\r\n  backend: f\r\n": "tracker:\r\n  backend: f\r\npr_mode: phase\r\n",
	} {
		root, path = configRoot(t, in)
		if err := SetConfigValue(root, "pr_mode", "phase"); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(path); string(got) != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	root, path = configRoot(t, "tracker: # hdr\n  mirror: phases\n")
	if _, err := UnsetConfigValue(root, "tracker.mirror"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "# hdr\n" {
		t.Fatalf("comment lost: %q", got)
	}
	for _, in := range []string{"pr_mode: change\npr_mode: phase\n", "edit_guard: [a]\n"} {
		root, _ = configRoot(t, in)
		if _, err := ReadConfigValues(root); err == nil {
			t.Fatalf("listed a file the commands cannot load: %q", in)
		}
	}
}

// lean-build-sessions S11: apply_builder is off or phase, default off.
func TestConfigApplyBuilder(t *testing.T) {
	value := func(content string) ConfigValue {
		t.Helper()
		root, _ := configRoot(t, content)
		values, err := ReadConfigValues(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range values {
			if v.Key == "apply_builder" {
				return v
			}
		}
		t.Fatal("apply_builder is not listed")
		return ConfigValue{}
	}
	for _, tc := range []struct{ content, value, source, invalid string }{
		{"", "off", "default", ""},
		{"apply_builder: phase\n", "phase", "file", ""},
		{"apply_builder: off\n", "off", "file", ""},
		{"apply_builder: always\n", "off", "file", ConfigIgnored},
		{"apply_builder: [phase]\n", "off", "file", ConfigIgnored},
	} {
		if v := value(tc.content); v.Value != tc.value || v.Source != tc.source || v.Invalid != tc.invalid {
			t.Errorf("%q: %+v", tc.content, v)
		}
	}
	o, err := FindConfigOption("apply_builder")
	if err != nil || o.Default != "off" {
		t.Fatalf("%+v %v", o, err)
	}
	for v, ok := range map[string]bool{"off": true, "phase": true, "on": false, "": false} {
		if got := o.Check(v) == nil; got != ok {
			t.Errorf("Check(%q) = %v", v, got)
		}
	}
}

// session-flow-fixes S11: pr_account is a login name, unset by default.
func TestConfigOptionPRAccount(t *testing.T) {
	value := func(root string) ConfigValue {
		t.Helper()
		values, err := ReadConfigValues(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range values {
			if v.Key == "pr_account" {
				return v
			}
		}
		t.Fatal("pr_account is not listed")
		return ConfigValue{}
	}
	root, path := configRoot(t, "")
	if v := value(root); v.Value != "" || v.Source != "default" || v.Invalid != "" {
		t.Fatalf("unset: %+v", v)
	}
	for _, login := range []string{"millerscout", "a", "1", "a-b", "name_corp"} {
		if err := SetConfigValue(root, "pr_account", login); err != nil {
			t.Fatalf("set %s: %v", login, err)
		}
		if v := value(root); v.Value != login || v.Source != "file" || v.Invalid != "" {
			t.Errorf("set %s: %+v", login, v)
		}
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "-a", "a-", "_a", "a b", "a\"b", "a'b", "$x", "a$", "$(x)", "a\nb"} {
		if err := SetConfigValue(root, "pr_account", bad); err == nil {
			t.Errorf("set %q was accepted", bad)
		}
		if got, _ := os.ReadFile(path); string(got) != string(before) {
			t.Errorf("set %q changed the file: %q", bad, got)
		}
	}
	for _, content := range []string{"pr_account: \"-a\"\n", "pr_account: \"$(x)\"\n", "pr_account: [a]\n"} {
		root, _ := configRoot(t, content)
		if v := value(root); v.Value != "" || v.Invalid != ConfigIgnored {
			t.Errorf("%q: %+v", content, v)
		}
	}
	o, err := FindConfigOption("pr_account")
	if err != nil || o.Default != "" || o.AskOnRefresh || ConfigWritable(t.TempDir(), o) != nil {
		t.Fatalf("%+v %v", o, err)
	}

	longest := strings.Repeat("a", 39)
	if err := SetConfigValue(root, "pr_account", longest); err != nil || value(root).Value != longest {
		t.Fatalf("39 characters: %v %+v", err, value(root))
	}
	if before, err = os.ReadFile(path); err != nil {
		t.Fatal(err)
	}
	// Built from two parts so that no secret scanner reads them as tokens.
	refused := []string{strings.Repeat("a", 40)}
	for _, p := range [][2]string{{"gh", "p_"}, {"gh", "o_"}, {"gh", "u_"}, {"gh", "s_"}, {"gh", "r_"}, {"github", "_pat_"}, {"GH", "P_"}, {"GitHub", "_Pat_"}} {
		refused = append(refused, p[0]+p[1]+"zzzzzzzz")
	}
	for _, bad := range refused {
		for name, err := range map[string]error{
			"set":   SetConfigValue(root, "pr_account", bad),
			"check": o.Check(bad),
			"edit":  EditConfig(root, []ConfigEdit{{Key: "pr_account", Value: &bad}}),
		} {
			if err == nil || strings.Contains(err.Error(), bad) {
				t.Errorf("%s %q: %v", name, bad, err)
			}
		}
		if got, _ := os.ReadFile(path); string(got) != string(before) {
			t.Errorf("set %q changed the file: %q", bad, got)
		}
		hand, _ := configRoot(t, "pr_account: "+bad+"\n")
		if v := value(hand); v.Value != "" || v.Invalid != ConfigIgnored {
			t.Errorf("hand-edited %q: %+v", bad, v)
		}
	}
}

// propose-read-rule S5: a share is stored as typed and shown as N%.
func TestConfigOptionRotationShare(t *testing.T) {
	for typed, shown := range map[string]string{"78": "78%", "78%": "78%", "100": "100%", "101": "101", "off": "off"} {
		root, path := configRoot(t, "")
		if err := SetConfigValue(root, "session_rotate_at_phase", typed); err != nil {
			t.Fatalf("set %s: %v", typed, err)
		}
		if got, _ := os.ReadFile(path); string(got) != "session_rotate_at_phase: "+typed+"\n" {
			t.Errorf("set %s wrote %q", typed, got)
		}
		values, err := ReadConfigValues(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range values {
			if v.Key == "session_rotate_at_phase" && (v.Value != shown || v.Source != "file" || v.Invalid != "") {
				t.Errorf("set %s: %+v, want %s", typed, v, shown)
			}
		}
	}
}

func TestConfigOptionValues(t *testing.T) {
	root, _ := configRoot(t, "pr_mode: x\nsession_rotate_at: lots\nsession_rotate_at_phase: false\nhandoff_in_app: \"true\"\nedit_guard: off\ntracker:\n  mirror: nope\n")
	values, err := ReadConfigValues(root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][3]string{
		"pr_mode":                 {"x", "file", ConfigRefused},
		"pr_sync":                 {"off", "default", ""},
		"session_rotate_at":       {"85% of the compaction point", "file", ConfigIgnored},
		"session_rotate_at_phase": {"off", "file", ""},
		"handoff_in_app":          {"false", "file", ConfigIgnored},
		"edit_guard":              {"off", "file", ""},
		"handoff_model":           {DefaultHandoffModel, "default", ""},
		"tracker.mirror":          {"nope", "file", ConfigRefused},
	}
	for _, v := range values {
		if w, ok := want[v.Key]; ok && w != [3]string{v.Value, v.Source, v.Invalid} {
			t.Errorf("%s: %+v, want %v", v.Key, v, w)
		}
	}
	root, _ = configRoot(t, "handoff_in_app: yes\n")
	values, _ = ReadConfigValues(root)
	for _, v := range values {
		if v.Key == "handoff_in_app" && (v.Value != "true" || v.Invalid != "") {
			t.Errorf("yes: %+v", v)
		}
	}
}

// cleanup-ignore-setting S3: an entry cleanup could never match is refused and
// nothing is written.
func TestConfigOptionCleanupIgnoreRefuses(t *testing.T) {
	for _, bad := range []string{
		"", "a,", ",a", "a,,b", ".", "/abs", "a/..", "../a", "./target/", "a//b", "a/./b", "a//",
		"my dir/", "target/, dist/", "*.log", "a[0]", "a:b", "a#b", "null", "a,NULL",
	} {
		root, path := configRoot(t, "x: 1\n")
		err := SetConfigValue(root, "cleanup_ignore", bad)
		if err == nil || !strings.Contains(err.Error(), "comma-separated relative paths") {
			t.Errorf("%q: %v", bad, err)
		}
		if got, _ := os.ReadFile(path); string(got) != "x: 1\n" {
			t.Errorf("%q wrote %q", bad, got)
		}
	}
}

// cleanup-ignore-setting S5: only the usable entries show.
func TestConfigOptionCleanupIgnoreShown(t *testing.T) {
	for _, tc := range []struct{ in, value, invalid string }{
		{"cleanup_ignore: [target/, .env]\n", "target/,.env", ""},
		{"cleanup_ignore:\n  - my dir/\n  - bin/\n", "my dir/,bin/", ""},
		{"cleanup_ignore: []\n", "", ""},
		{"cleanup_ignore:\n", "", ""},
		{"cleanup_ignore: [target/, ./x, /a, a/..]\n", "target/", ConfigIgnored},
		{"cleanup_ignore: [target/, null]\n", "target/", ConfigIgnored},
		{"cleanup_ignore: [.]\n", "", ConfigIgnored},
		{"y: &l [a/]\ncleanup_ignore: *l\n", "a/", ""},
	} {
		root, _ := configRoot(t, tc.in)
		values, err := ReadConfigValues(root)
		if err != nil {
			t.Fatalf("%q: %v", tc.in, err)
		}
		for _, v := range values {
			if v.Key == "cleanup_ignore" && (v.Value != tc.value || v.Invalid != tc.invalid || v.Source != "file") {
				t.Errorf("%q: %+v", tc.in, v)
			}
		}
	}
}

// cleanup-ignore-setting S1, S2: the list is one line, and only it changes.
func TestConfigOptionCleanupIgnoreSetUnset(t *testing.T) {
	const base = "# top\npr_mode: change # keep me\n"
	for _, tc := range []struct{ name, in, value, want, unset string }{
		{"append", base, "target/,dist/", base + "cleanup_ignore: [target/, dist/]\n", base},
		{"replace", "cleanup_ignore: [target/, dist/]\nx: 1\n", "build/", "cleanup_ignore: [build/]\nx: 1\n", "x: 1\n"},
		{"comment and crlf", "cleanup_ignore: [a/] # see [b]\r\nx: 1\r\n", "build/,.env", "cleanup_ignore: [build/, .env] # see [b]\r\nx: 1\r\n", "x: 1\r\n"},
		{"empty", "cleanup_ignore:\nx: 1\n", "a", "cleanup_ignore: [a]\nx: 1\n", "x: 1\n"},
		{"quoted", "cleanup_ignore: [\"a b/\", 'c]']\n", "d/", "cleanup_ignore: [d/]\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, path := configRoot(t, tc.in)
			if err := SetConfigValue(root, "cleanup_ignore", tc.value); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(path); string(got) != tc.want {
				t.Fatalf("set: got %q, want %q", got, tc.want)
			}
			cfg, err := LoadRepoConfig(root)
			if err != nil || strings.Join(cfg.CleanupIgnore, ",") != tc.value {
				t.Fatalf("read back %q: %v", cfg.CleanupIgnore, err)
			}
			if was, err := UnsetConfigValue(root, "cleanup_ignore"); !was || err != nil {
				t.Fatalf("unset: %v %v", was, err)
			}
			if got, _ := os.ReadFile(path); string(got) != tc.unset {
				t.Fatalf("unset: got %q, want %q", got, tc.unset)
			}
		})
	}
}

// cleanup-ignore-setting S4: a list on more than one line is changed by hand.
func TestConfigOptionCleanupIgnoreByHand(t *testing.T) {
	for _, in := range []string{
		"cleanup_ignore:\n  - a/\n  - b/\nx: 1\n",
		"cleanup_ignore:\n- a/\n",
		"cleanup_ignore: [a/,\n  b/]\n",
		"cleanup_ignore: [a/\n]\n",
		"cleanup_ignore:\n  [a/]\n",
		"cleanup_ignore: &l [a/]\n",
		"cleanup_ignore: a/\n",
	} {
		root, path := configRoot(t, in)
		_, unsetErr := UnsetConfigValue(root, "cleanup_ignore")
		for _, err := range []error{SetConfigValue(root, "cleanup_ignore", "c/"), unsetErr} {
			if err == nil || !strings.Contains(err.Error(), "change it by hand") {
				t.Errorf("%q: %v", in, err)
			}
		}
		if got, _ := os.ReadFile(path); string(got) != in {
			t.Errorf("%q became %q", in, got)
		}
	}
}
