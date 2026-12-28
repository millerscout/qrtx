package install

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/skills"
)

func env(t *testing.T) Env {
	t.Helper()
	return Env{ConfigDir: filepath.Join(t.TempDir(), ".claude"), QrtxCmd: "qrtx", Version: "v-test", StateDir: filepath.Join(t.TempDir(), "state")}
}

func settings(t *testing.T, e Env) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(e.settingsPath())
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func allow(m map[string]any) []string {
	perms, _ := m["permissions"].(map[string]any)
	var out []string
	for _, a := range perms["allow"].([]any) {
		out = append(out, a.(string))
	}
	return out
}

// S13: install allows exactly the read-only prefixes, and nothing that writes.
func TestPlanModeSet(t *testing.T) {
	e := env(t)
	_ = os.MkdirAll(e.ConfigDir, 0o755)
	_ = os.WriteFile(e.settingsPath(), []byte(`{"permissions":{"allow":["Bash(ls:*)"],"deny":["Bash(rm:*)"]}}`), 0o644)
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	got := allow(settings(t, e))
	for _, want := range append([]string{"Bash(ls:*)"}, ReadOnlyAllow...) {
		if !slices.Contains(got, want) {
			t.Fatalf("missing %s in %v", want, got)
		}
	}
	for _, bad := range []string{"change new", "finish-propose", "sync inbox", "sync claim", "propose-context", "install:", "remove", "tracker start"} {
		for _, rule := range got {
			if strings.Contains(rule, "qrtx "+bad) {
				t.Fatalf("a writing command is allowed: %s", rule)
			}
		}
	}
	if perms := settings(t, e)["permissions"].(map[string]any); perms["deny"] == nil {
		t.Fatal("deny list lost")
	}

	// Installing again claims nothing new and writes nothing.
	items, err := InstallClaude(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.Action != "unchanged" {
			t.Fatalf("second install: %+v", it)
		}
	}

	// --plan-writes adds change new, and dropping it takes it away again.
	e.PlanWrites = true
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(allow(settings(t, e)), "Bash(qrtx change new:*)") {
		t.Fatal("--plan-writes did not allow change new")
	}
	e.PlanWrites = false
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(allow(settings(t, e)), "Bash(qrtx change new:*)") {
		t.Fatal("change new stayed allowed after install without --plan-writes")
	}

	// Remove takes out what qrtx added and keeps the user's rules.
	if _, err := RemoveClaude(e); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"permissions": map[string]any{"allow": []any{"Bash(ls:*)"}, "deny": []any{"Bash(rm:*)"}}}
	if got := settings(t, e); !reflect.DeepEqual(got, want) {
		t.Fatalf("after remove: %v", got)
	}
}

// A rule the user wrote themselves is never claimed, so remove keeps it.
func TestPlanModeSetKeepsUsersOwnRule(t *testing.T) {
	e := env(t)
	_ = os.MkdirAll(e.ConfigDir, 0o755)
	mine := "Bash(qrtx change list:*)"
	_ = os.WriteFile(e.settingsPath(), []byte(`{"permissions":{"allow":["`+mine+`"]}}`), 0o644)
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveClaude(e); err != nil {
		t.Fatal(err)
	}
	if got := allow(settings(t, e)); !reflect.DeepEqual(got, []string{mine}) {
		t.Fatalf("user's rule lost or others left: %v", got)
	}
}

// Remove drops an empty permissions object it created.
func TestRemovePrunesEmptyPermissions(t *testing.T) {
	e := env(t)
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveClaude(e); err != nil {
		t.Fatal(err)
	}
	if got := settings(t, e); !reflect.DeepEqual(got, map[string]any{}) {
		t.Fatalf("settings after remove: %v", got)
	}
}

func TestCheckReportsMissingRule(t *testing.T) {
	e := env(t)
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := CheckClaude(e); err != nil || !ok {
		t.Fatalf("healthy check: %v %v", ok, err)
	}
	m := settings(t, e)
	m["permissions"] = map[string]any{"allow": []any{}}
	raw, _ := json.Marshal(m)
	_ = os.WriteFile(e.settingsPath(), raw, 0o644)
	items, ok, err := CheckClaude(e)
	if err != nil || ok {
		t.Fatalf("check after dropping the rules: %v %v", ok, err)
	}
	found := false
	for _, it := range items {
		if it.Name == "permissions" && it.Action == "missing" && strings.Contains(it.Note, "change list") {
			found = true
		}
	}
	if !found {
		t.Fatalf("permissions not reported missing: %+v", items)
	}
}

// S6: a settings file that is not valid JSON, or has a value of the wrong type
// where qrtx merges, stops install and remove before anything is written.
func TestInstallRefusesBadSettingsBeforeWriting(t *testing.T) {
	for name, body := range map[string]string{
		"invalid json":       `{nope`,
		"hooks is a list":    `{"hooks":[{"keep":"me"}]}`,
		"permissions string": `{"permissions":"oops"}`,
		"allow is a string":  `{"permissions":{"allow":"Bash(ls:*)"}}`,
		"event is an object": `{"hooks":{"SessionStart":{"a":1}}}`,
	} {
		e := env(t)
		_ = os.MkdirAll(e.ConfigDir, 0o755)
		_ = os.WriteFile(e.settingsPath(), []byte(body), 0o644)
		if _, err := InstallClaude(e); err == nil || !strings.Contains(err.Error(), e.settingsPath()) {
			t.Fatalf("%s: install error: %v", name, err)
		}
		if _, err := RemoveClaude(e); err == nil {
			t.Fatalf("%s: remove must refuse too", name)
		}
		entries, _ := os.ReadDir(e.ConfigDir)
		if len(entries) != 1 {
			t.Fatalf("%s: something was written next to the bad file: %v", name, entries)
		}
		if raw, _ := os.ReadFile(e.settingsPath()); string(raw) != body {
			t.Fatalf("%s: the bad file was changed: %s", name, raw)
		}
	}
}

// A lone qrtx marker in CLAUDE.md is refused by install, remove and check, and
// nothing else is written.
func TestUnbalancedBlockIsRefused(t *testing.T) {
	e := env(t)
	_ = os.MkdirAll(e.ConfigDir, 0o755)
	body := "old stuff\n" + BlockBegin + "\nmy notes\n"
	_ = os.WriteFile(e.claudeMD(), []byte(body), 0o644)
	if _, err := InstallClaude(e); err == nil || !strings.Contains(err.Error(), e.claudeMD()) {
		t.Fatalf("install: %v", err)
	}
	if _, err := RemoveClaude(e); err == nil {
		t.Fatal("remove must refuse")
	}
	if _, ok, _ := CheckClaude(e); ok {
		t.Fatal("check must fail")
	}
	if raw, _ := os.ReadFile(e.claudeMD()); string(raw) != body {
		t.Fatalf("CLAUDE.md changed: %q", raw)
	}
	if _, err := os.Stat(e.skillsDir()); err == nil {
		t.Fatal("skills were written before the refusal")
	}
}

// Q3: without a manifest remove still takes out the rules qrtx writes.
func TestRemoveWithoutManifestDropsReadOnlyRules(t *testing.T) {
	e := env(t)
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(e.manifest()); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveClaude(e); err != nil {
		t.Fatal(err)
	}
	if got := settings(t, e); !reflect.DeepEqual(got, map[string]any{}) {
		t.Fatalf("after remove without a manifest: %v", got)
	}
}

func TestBlockRoundTrip(t *testing.T) {
	for _, in := range []string{"", "# mine\n", "# mine\n\ntext without newline"} {
		with := ensureBlock([]byte(in))
		if string(ensureBlock(with)) != string(with) {
			t.Fatalf("ensureBlock not idempotent for %q", in)
		}
		if got := string(dropBlock(with)); got != strings.TrimRight(in, "\n")+map[bool]string{true: "\n", false: ""}[in != ""] {
			t.Fatalf("dropBlock(%q) = %q", in, got)
		}
	}
	// Text after the block stays.
	s := "# a\n\n" + Block + "\n# b\n"
	if got := string(dropBlock([]byte(s))); got != "# a\n\n# b\n" {
		t.Fatalf("got %q", got)
	}
}

// S7: only an installed, not opted out state holding all four parts (in any
// order, or an empty list) counts as a complete install.
func TestToolStateHoldsAll(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    ToolState
		want bool
	}{
		{"empty parts", ToolState{Installed: true}, true},
		{"four parts", ToolState{Installed: true, Parts: []string{"block", "hooks", "permissions", "skills"}}, true},
		{"other order", ToolState{Installed: true, Parts: []string{"skills", "permissions", "hooks", "block"}}, true},
		{"three parts", ToolState{Installed: true, Parts: []string{"skills", "hooks", "block"}}, false},
		{"opted out", ToolState{Installed: true, OptedOut: true}, false},
		{"not installed", ToolState{}, false},
	} {
		if got := tc.s.HoldsAll(); got != tc.want {
			t.Errorf("%s: HoldsAll = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// makeStale writes an older stamped copy of a bundled skill.
func makeStale(t *testing.T, e Env, name string) {
	t.Helper()
	old := []byte("old " + name + "\n")
	if err := os.WriteFile(filepath.Join(e.skillsDir(), name, "SKILL.md"), old, 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(e.skillsDir(), skills.StampFile))
	if err != nil {
		t.Fatal(err)
	}
	var st map[string]any
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(old)
	st["skills"].(map[string]any)[name] = hex.EncodeToString(sum[:])
	out, _ := json.Marshal(st)
	if err := os.WriteFile(filepath.Join(e.skillsDir(), skills.StampFile), out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func agentItemOf(items []Item) (Item, bool) {
	for _, it := range items {
		if it.Name == "agent" {
			return it, true
		}
	}
	return Item{}, false
}

// orca-orchestrator S10: install writes, checks and removes the orchestrator
// agent as it does the builder, and allows none of its launching commands.
func TestOrchestrator(t *testing.T) {
	e := env(t)
	e.PlanWrites = true
	path := skills.AgentPathOf(e.ConfigDir, skills.OrchestratorName)
	item := func(items []Item) (got Item) {
		for _, it := range items {
			if it.Name == "agent" && it.Note == skills.OrchestratorName {
				got = it
			}
		}
		return got
	}
	for _, want := range []string{"created", "unchanged"} {
		items, err := InstallClaude(e)
		if it := item(items); err != nil || it.Action != want || it.Path != path {
			t.Fatalf("want %s: %+v %v", want, items, err)
		}
	}
	for _, rule := range e.wantAllow() {
		if strings.Contains(rule, "orchestrate") {
			t.Errorf("allows %s", rule)
		}
	}
	checked, ok, err := CheckClaude(e)
	if it := item(checked); err != nil || !ok || it.Action != "ok" {
		t.Fatalf("check: %+v %v %v", checked, ok, err)
	}
	if _, err := RemoveClaude(e); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("the agent file stayed: %v", err)
	}
}

// lean-build-sessions S8: install writes the builder agent beside the skills
// and a second run leaves it unchanged; an edited copy is kept and said so (S9).
func TestBuilderAgentInstall(t *testing.T) {
	e := env(t)
	path := skills.AgentPath(e.ConfigDir)
	for _, want := range []string{"created", "unchanged"} {
		items, err := InstallClaude(e)
		if it, ok := agentItemOf(items); err != nil || !ok || it.Action != want || it.Path != path {
			t.Fatalf("want %s: %+v %v", want, items, err)
		}
	}
	if raw, err := os.ReadFile(path); err != nil || !bytes.Equal(raw, skills.ReadAgent()) {
		t.Fatalf("agent file: %v", err)
	}
	if err := os.WriteFile(path, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	items, err := InstallClaude(e)
	if it, _ := agentItemOf(items); err != nil || it.Action != "kept" {
		t.Fatalf("edited: %+v %v", items, err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "mine\n" {
		t.Fatal("an edited agent file was replaced")
	}
	checked, ok, err := CheckClaude(e)
	if it, _ := agentItemOf(checked); err != nil || !ok || it.Action != "edited" {
		t.Fatalf("check: %+v %v %v", checked, ok, err)
	}
}

// lean-build-sessions S9: remove deletes only an unedited agent file, and
// agents/ only when that leaves it empty.
func TestBuilderAgentRemoveKeepsOthers(t *testing.T) {
	for _, tc := range []struct {
		name          string
		other, edited bool
	}{{"alone", false, false}, {"beside another", true, false}, {"edited", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			e := env(t)
			if _, err := InstallClaude(e); err != nil {
				t.Fatal(err)
			}
			dir, path := skills.AgentsDir(e.ConfigDir), skills.AgentPath(e.ConfigDir)
			other := filepath.Join(dir, "mine.md")
			if tc.other {
				if err := os.WriteFile(other, []byte("mine\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if tc.edited {
				if err := os.WriteFile(path, []byte("changed\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := RemoveClaude(e); err != nil {
				t.Fatal(err)
			}
			has := func(p string) bool { _, err := os.Stat(p); return err == nil }
			if has(path) != tc.edited {
				t.Errorf("agent file there: %v", has(path))
			}
			if tc.other && !has(other) {
				t.Error("another agent file was deleted")
			}
			if has(dir) != (tc.other || tc.edited) {
				t.Errorf("agents/ there: %v", has(dir))
			}
		})
	}
}

// lean-build-sessions S10: an install without the agent file is named by the
// check, and install adds it without touching anything else.
func TestBuilderAgentOlderInstall(t *testing.T) {
	e := env(t)
	old := e
	old.NoNewAgent = true
	if _, err := InstallClaude(old); err != nil {
		t.Fatal(err)
	}
	items, ok, err := CheckClaude(e)
	if it, _ := agentItemOf(items); err != nil || ok || it.Action != "missing" {
		t.Fatalf("check: %+v %v %v", items, ok, err)
	}
	inv, err := Inventory(e)
	if err != nil || inv.Agent != "missing" || !inv.Whole {
		t.Fatalf("inventory: %+v %v", inv, err)
	}
	before := snapshot(t, e.ConfigDir)
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	after := snapshot(t, e.ConfigDir)
	for _, p := range []string{e.settingsPath(), e.claudeMD()} {
		if before[p] != after[p] {
			t.Errorf("%s changed", p)
		}
	}
	if after[skills.AgentPath(e.ConfigDir)] != string(skills.ReadAgent()) {
		t.Fatal("agent not created")
	}
}

// lean-build-sessions S10: what `qrtx update` runs creates no agent file and
// replaces an older bundled copy.
func TestBuilderAgentUpdateCreatesNone(t *testing.T) {
	e := env(t)
	e.NoNewAgent = true
	path := skills.AgentPath(e.ConfigDir)
	for range 2 {
		if _, err := InstallClaude(e); err != nil {
			t.Fatal(err)
		}
	}
	if items, err := RefreshHeld(e); err != nil || len(items) != 0 {
		t.Fatalf("refresh: %+v %v", items, err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("an agent file was created")
	}
	for name, run := range map[string]func() ([]Item, error){
		"install": func() ([]Item, error) { return InstallClaude(e) },
		"refresh": func() ([]Item, error) { return RefreshHeld(e) },
	} {
		makeStaleAgent(t, e)
		items, err := run()
		if it, _ := agentItemOf(items); err != nil || it.Action != "updated" {
			t.Fatalf("%s: %+v %v", name, items, err)
		}
		if raw, _ := os.ReadFile(path); !bytes.Equal(raw, skills.ReadAgent()) {
			t.Fatalf("%s: not replaced", name)
		}
	}
}

// makeStaleAgent writes an older stamped copy of the agent file.
func makeStaleAgent(t *testing.T, e Env) {
	t.Helper()
	old := []byte("old agent\n")
	if err := os.MkdirAll(skills.AgentsDir(e.ConfigDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(skills.AgentPath(e.ConfigDir), old, 0o644); err != nil {
		t.Fatal(err)
	}
	stampPath := filepath.Join(e.skillsDir(), skills.StampFile)
	raw, err := os.ReadFile(stampPath)
	if err != nil {
		t.Fatal(err)
	}
	var st map[string]any
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(old)
	st["agents"] = map[string]string{skills.AgentName: hex.EncodeToString(sum[:])}
	out, _ := json.Marshal(st)
	if err := os.WriteFile(stampPath, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// snapshot reads every file under dir.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			out[p] = string(b)
		}
		return nil
	})
	return out
}

// S4, S5: the inventory names what is held and what is missing.
func TestInventory(t *testing.T) {
	t.Run("full install is whole", func(t *testing.T) {
		e := env(t)
		if _, err := InstallClaude(e); err != nil {
			t.Fatal(err)
		}
		inv, err := Inventory(e)
		if err != nil {
			t.Fatal(err)
		}
		if !inv.Whole || len(inv.Missing) > 0 || len(inv.MissingParts) > 0 || !reflect.DeepEqual(inv.Present, allParts) {
			t.Fatalf("inventory of a full install: %+v", inv)
		}
	})
	t.Run("hooks only", func(t *testing.T) {
		e := env(t)
		if _, err := skills.InstallHooks(e.settingsPath(), "qrtx"); err != nil {
			t.Fatal(err)
		}
		inv, err := Inventory(e)
		if err != nil {
			t.Fatal(err)
		}
		if inv.Whole || !reflect.DeepEqual(inv.Present, []string{"hooks"}) {
			t.Fatalf("present: %+v", inv)
		}
		want := []string{"CLAUDE.md block", "permission rules", "skills"}
		if !reflect.DeepEqual(inv.MissingParts, want) || len(inv.MissingItems) != 0 {
			t.Fatalf("missing parts %v items %v", inv.MissingParts, inv.MissingItems)
		}
	})
	t.Run("deleted skill is an item", func(t *testing.T) {
		e := env(t)
		if _, err := InstallClaude(e); err != nil {
			t.Fatal(err)
		}
		_ = os.RemoveAll(filepath.Join(e.skillsDir(), "sdd-archive"))
		inv, err := Inventory(e)
		if err != nil {
			t.Fatal(err)
		}
		if inv.Whole || !reflect.DeepEqual(inv.MissingItems, []string{"skill sdd-archive"}) || len(inv.MissingParts) != 0 {
			t.Fatalf("inventory: %+v", inv)
		}
	})
	t.Run("broken block", func(t *testing.T) {
		e := env(t)
		if _, err := InstallClaude(e); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(e.claudeMD(), []byte(BlockBegin+"\n"), 0o644)
		inv, err := Inventory(e)
		if err != nil {
			t.Fatal(err)
		}
		if inv.Whole || !slices.Contains(inv.MissingItems, "CLAUDE.md block (markers do not pair up)") {
			t.Fatalf("inventory: %+v", inv)
		}
	})
	t.Run("invalid settings of another tool is empty", func(t *testing.T) {
		e := env(t)
		_ = os.MkdirAll(e.ConfigDir, 0o755)
		_ = os.WriteFile(e.settingsPath(), []byte("{not json"), 0o644)
		inv, err := Inventory(e)
		if err != nil || !inv.Empty() {
			t.Fatalf("inventory: %+v %v", inv, err)
		}
	})
	t.Run("plan writes inferred without a manifest", func(t *testing.T) {
		e := env(t)
		e.PlanWrites = true
		if _, err := InstallClaude(e); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(e.manifest())
		e.PlanWrites = false
		inv, err := Inventory(e)
		if err != nil {
			t.Fatal(err)
		}
		if !inv.Whole || !inv.PlanWrites || inv.HasRecord {
			t.Fatalf("inventory: %+v", inv)
		}
	})
}

// S6, S7: only a held, stamped, untouched skill is refreshed.
func TestRefreshHeld(t *testing.T) {
	e := env(t)
	if _, err := InstallClaude(e); err != nil {
		t.Fatal(err)
	}
	makeStale(t, e, "sdd-apply")
	edited := filepath.Join(e.skillsDir(), "sdd-propose", "SKILL.md")
	_ = os.WriteFile(edited, []byte("mine\n"), 0o644)
	_ = os.RemoveAll(filepath.Join(e.skillsDir(), "sdd-archive"))
	_ = os.Remove(e.claudeMD())
	before := snapshot(t, e.ConfigDir)

	e.DryRun = true
	items, err := RefreshHeld(e)
	if err != nil || len(items) != 1 || items[0].Note != "sdd-apply" || items[0].Action != "would update" {
		t.Fatalf("dry run: %+v %v", items, err)
	}
	if !reflect.DeepEqual(before, snapshot(t, e.ConfigDir)) {
		t.Fatal("a dry run wrote")
	}

	e.DryRun = false
	items, err = RefreshHeld(e)
	if err != nil || len(items) != 1 || items[0].Note != "sdd-apply" {
		t.Fatalf("refresh: %+v %v", items, err)
	}
	after := snapshot(t, e.ConfigDir)
	want, _ := skills.Read("sdd-apply")
	if after[filepath.Join(e.skillsDir(), "sdd-apply", "SKILL.md")] != string(want) {
		t.Fatal("sdd-apply not refreshed")
	}
	for p, v := range before {
		if strings.HasSuffix(p, "sdd-apply/SKILL.md") || strings.HasSuffix(p, skills.StampFile) {
			continue
		}
		if after[p] != v {
			t.Fatalf("%s changed", p)
		}
	}
	if _, ok := after[filepath.Join(e.skillsDir(), "sdd-archive", "SKILL.md")]; ok {
		t.Fatal("sdd-archive was created")
	}
	if _, ok := after[e.claudeMD()]; ok {
		t.Fatal("CLAUDE.md was written")
	}
}
