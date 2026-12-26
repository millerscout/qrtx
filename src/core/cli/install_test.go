package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	qrtx "github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/install"
	"github.com/millerscout/qrtx/src/core/settingsfile"
	"github.com/millerscout/qrtx/src/core/skills"
)

// settingsOrca is a settings file as the author's machine has it: hooks that
// are not qrtx's, a model, and a legacy sdd hook that must survive remove.
const settingsOrca = `{"model":"sonnet","permissions":{"allow":["Bash(ls:*)"]},"hooks":{` +
	`"PostToolUse":[{"matcher":"*","hooks":[{"type":"command","command":"orca-hook.sh","timeout":10}]}],` +
	`"SessionStart":[{"hooks":[{"type":"command","command":"sdd sync begin --hook"},{"type":"command","command":"orca-hook.sh"}]}],` +
	`"Stop":[{"hooks":[{"type":"command","command":"orca-hook.sh"}]}]}}`

func installSetup(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell-script stand-in for qrtx")
	}
	clearRepoEnv(t)
	fakeQrtxOnPath(t)
	chdir(t, t.TempDir())
	cfg := filepath.Join(t.TempDir(), ".claude")
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	t.Setenv("QRTX_PLUGIN_DIR", filepath.Join(t.TempDir(), "state"))
	return cfg
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%s: %v\n%s", path, err, raw)
	}
	return m
}

func backups(t *testing.T, dir string) int {
	t.Helper()
	n := 0
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if settingsfile.IsBackup(e.Name()) {
			n++
		}
	}
	return n
}

// S1: install on a config dir that already has settings and a CLAUDE.md.
// S2: a second run writes nothing.
// S3, S4, S18: remove takes out only what qrtx owns.
func TestInstallRemove(t *testing.T) {
	cfg := installSetup(t)
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(cfg, "settings.json")
	claudeMD := filepath.Join(cfg, "CLAUDE.md")
	_ = os.WriteFile(settings, []byte(settingsOrca), 0o644)
	_ = os.WriteFile(claudeMD, []byte("# mine\n\nBe brief.\n"), 0o644)
	var orig map[string]any
	_ = json.Unmarshal([]byte(settingsOrca), &orig)

	out, _, err := run(t, "install")
	if err != nil {
		t.Fatalf("install: %q %v", out, err)
	}
	for _, name := range []string{"sdd-propose", "sdd-apply", "sdd-archive"} {
		if _, err := os.Stat(filepath.Join(cfg, "skills", name, "SKILL.md")); err != nil {
			t.Fatalf("skill %s: %v\n%s", name, err, out)
		}
	}
	if have, _ := os.ReadFile(settings); len(regexp.MustCompile(`qrtx sync [\w-]+ --hook`).FindAllString(string(have), -1)) != 8 || !strings.Contains(string(have), "orca-hook.sh") {
		t.Fatalf("hooks not merged beside the Orca ones:\n%s", have)
	}
	if md, _ := os.ReadFile(claudeMD); !strings.Contains(string(md), install.BlockBegin) || !strings.HasPrefix(string(md), "# mine\n\nBe brief.\n") {
		t.Fatalf("CLAUDE.md:\n%s", md)
	}
	if backups(t, cfg) != 2 {
		t.Fatalf("want a backup of settings.json and of CLAUDE.md, got %d", backups(t, cfg))
	}

	// S2: nothing changes the second time.
	before := map[string]time.Time{}
	for _, p := range []string{settings, claudeMD, filepath.Join(cfg, install.ManifestFile)} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		before[p] = info.ModTime()
	}
	time.Sleep(20 * time.Millisecond)
	out, _, err = run(t, "install")
	if err != nil || strings.Contains(out, "created") || strings.Contains(out, "updated") {
		t.Fatalf("second install: %q %v", out, err)
	}
	for p, mt := range before {
		if info, _ := os.Stat(p); !info.ModTime().Equal(mt) {
			t.Fatalf("%s rewritten by the second install", p)
		}
	}
	if backups(t, cfg) != 2 {
		t.Fatalf("second install made a backup: %d", backups(t, cfg))
	}
	if _, _, err := run(t, "install", "--check"); err != nil {
		t.Fatalf("check on a healthy install: %v", err)
	}

	// S4: a skill the user wrote stays.
	mine := filepath.Join(cfg, "skills", "sdd-notes")
	_ = os.MkdirAll(mine, 0o755)
	_ = os.WriteFile(filepath.Join(mine, "SKILL.md"), []byte("mine\n"), 0o644)

	out, _, err = run(t, "remove")
	if err != nil {
		t.Fatalf("remove: %q %v", out, err)
	}
	got := readJSON(t, settings)
	if !reflect.DeepEqual(got, orig) {
		raw, _ := os.ReadFile(settings)
		t.Fatalf("settings after remove differ from the original:\n%s", raw)
	}
	if md, _ := os.ReadFile(claudeMD); string(md) != "# mine\n\nBe brief.\n" {
		t.Fatalf("CLAUDE.md after remove: %q", md)
	}
	for _, name := range []string{"sdd-propose", "sdd-apply", "sdd-archive"} {
		if _, err := os.Stat(filepath.Join(cfg, "skills", name)); err == nil {
			t.Fatalf("skill %s left", name)
		}
	}
	if _, err := os.Stat(filepath.Join(mine, "SKILL.md")); err != nil {
		t.Fatalf("user skill removed: %v", err)
	}
	m, err := install.ReadManifest(cfg)
	if err != nil || !m.Tools[install.ToolClaude].OptedOut || m.Tools[install.ToolClaude].Installed {
		t.Fatalf("manifest after remove: %+v %v", m, err)
	}
	if _, _, err := run(t, "install", "--check"); err == nil {
		t.Fatal("check after remove must fail")
	}
}

// S2: remove on a machine installed before this change has no manifest.
func TestRemoveWithoutManifest(t *testing.T) {
	cfg := installSetup(t)
	_ = os.MkdirAll(cfg, 0o755)
	settings := filepath.Join(cfg, "settings.json")
	_ = os.WriteFile(settings, []byte(settingsOrca), 0o644)
	if _, _, err := run(t, "skills", "install", "--hooks", "--global"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cfg, install.ManifestFile)); err == nil {
		t.Fatal("setup: a manifest exists")
	}
	if _, _, err := run(t, "remove"); err != nil {
		t.Fatal(err)
	}
	var orig map[string]any
	_ = json.Unmarshal([]byte(settingsOrca), &orig)
	if got := readJSON(t, settings); !reflect.DeepEqual(got, orig) {
		raw, _ := os.ReadFile(settings)
		t.Fatalf("settings after remove:\n%s", raw)
	}
}

// S7: --check names what is broken and writes nothing.
func TestInstallCheck(t *testing.T) {
	cfg := installSetup(t)
	if _, _, err := run(t, "install"); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(cfg, "settings.json")
	if out, _, err := run(t, "install", "--check"); err != nil || strings.Contains(out, "missing") {
		t.Fatalf("healthy check: %q %v", out, err)
	}
	if _, err := os.Stat(settings); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cfg, "skills", "sdd-apply")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(cfg, "skills", "sdd-apply")); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "install", "--check")
	if err == nil || !strings.Contains(out, "missing") || !strings.Contains(out, "sdd-apply") {
		t.Fatalf("check after deleting a skill: %q %v", out, err)
	}
	if _, statErr := os.Stat(filepath.Join(cfg, "skills", "sdd-apply")); statErr == nil {
		t.Fatal("--check recreated the skill")
	}
}

// lean-build-sessions S8: only `qrtx install` writes the builder agent; the
// project commands write none.
func TestBuilderAgentNotInProjectInstall(t *testing.T) {
	noTerminal(t)
	cfg := installSetup(t)
	other := filepath.Join(t.TempDir(), "skills")
	repo := newGitRepo(t, nil)
	t.Setenv(qrtx.EnvRepo, repo)
	chdir(t, repo)
	tempCreds(t)
	for _, args := range [][]string{{"skills", "install"}, {"skills", "install", "--dir", other}, {"init"}} {
		out, _, err := run(t, args...)
		if err != nil || strings.Contains(out, skills.AgentName) {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	for _, dir := range []string{cfg, filepath.Join(repo, ".claude"), filepath.Dir(other)} {
		if _, err := os.Stat(filepath.Join(dir, "agents")); err == nil {
			t.Errorf("an agents folder was made in %s", dir)
		}
	}
}

// lean-build-sessions S10: `qrtx update` on an install without the agent file
// succeeds and creates none.
func TestBuilderAgentUpdateKeepsItAbsent(t *testing.T) {
	projectsFile(t)
	release(t, "v0.12.0")
	fakePlugins(t)
	cfg := completeInstall(t)
	if err := os.Remove(skills.AgentPath(cfg)); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "update", "--no-prompt", "--no-binary")
	if err != nil || !strings.Contains(out, "global install: unchanged, checked") {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(skills.AgentPath(cfg)); err == nil {
		t.Fatal("update created the agent file")
	}
}

// --dry-run writes nothing, not even the config dir.
func TestInstallDryRun(t *testing.T) {
	cfg := installSetup(t)
	out, _, err := run(t, "install", "--dry-run")
	if err != nil || !strings.Contains(out, "would") {
		t.Fatalf("dry run: %q %v", out, err)
	}
	if _, err := os.Stat(cfg); err == nil {
		t.Fatalf("dry run created %s", cfg)
	}
}

// S8, S11: `install --heal --hook` repairs a reset settings file and never
// fails the hook; a file that is not JSON is reported and left alone.
func TestHealHook(t *testing.T) {
	cfg := installSetup(t)
	if _, _, err := run(t, "install"); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(cfg, "settings.json")
	if err := os.WriteFile(settings, []byte(`{"model":"sonnet"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, _, err := run(t, "install", "--heal", "--hook")
	if err != nil || !strings.Contains(out, "repaired") {
		t.Fatalf("heal: %q %v", out, err)
	}
	if _, _, err := run(t, "install", "--check"); err != nil {
		t.Fatalf("check after heal: %v", err)
	}
	if err := os.WriteFile(settings, []byte(`{nope`), 0o644); err != nil {
		t.Fatal(err)
	}
	// Past the ten-minute repair limit the heal tries again and meets the bad file.
	if err := os.Remove(filepath.Join(os.Getenv("QRTX_PLUGIN_DIR"), "heal.json")); err != nil {
		t.Fatal(err)
	}
	if _, errOut, err := run(t, "install", "--heal", "--hook"); err != nil || !strings.Contains(errOut, settings) {
		t.Fatalf("hook mode must not fail: %q %v", errOut, err)
	}
	if _, _, err := run(t, "install", "--heal"); err == nil {
		t.Fatal("without --hook the error is returned")
	}
	if raw, _ := os.ReadFile(settings); string(raw) != `{nope` {
		t.Fatalf("bad file overwritten: %s", raw)
	}
	for _, args := range [][]string{{"install", "--hook"}, {"install", "--heal", "--dry-run"}, {"remove", "--heal"}} {
		if _, _, err := run(t, args...); err == nil {
			t.Fatalf("%v: want an error", args)
		}
	}
}

// S11: any qrtx command only tells; the surviving `sync begin --hook` repairs;
// the opt-out and the environment switch keep heal quiet.
func TestHealTriggers(t *testing.T) {
	cfg := installSetup(t)
	if _, _, err := run(t, "install"); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(cfg, "settings.json")
	reset := func() {
		if err := os.WriteFile(settings, []byte(`{}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reset()
	var buf strings.Builder
	maintainHeal([]string{"change", "list"}, &buf)
	if !strings.Contains(buf.String(), "run `qrtx install`") {
		t.Fatalf("no notice from another command: %q", buf.String())
	}
	if raw, _ := os.ReadFile(settings); string(raw) != `{}` {
		t.Fatalf("a notice-only trigger wrote the settings: %s", raw)
	}
	// A session start refreshes only stale skills; the reset file waits for
	// `qrtx install --heal` (S11).
	buf.Reset()
	maintainHeal([]string{"sync", "begin", "--hook"}, &buf)
	if raw, _ := os.ReadFile(settings); string(raw) != `{}` {
		t.Fatalf("sync begin --hook rewrote the settings file: %s", raw)
	}
	if out, _, err := run(t, "install", "--heal", "--hook"); err != nil || !strings.Contains(out, "repaired") {
		t.Fatalf("install --heal: %q %v", out, err)
	}
	if _, _, err := run(t, "install", "--check"); err != nil {
		t.Fatalf("check after repair: %v", err)
	}

	reset()
	// An ordinary non-hook command, `sync status` included, gets the notice.
	reset()
	if err := os.Remove(filepath.Join(os.Getenv("QRTX_PLUGIN_DIR"), "heal.json")); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	maintainHeal([]string{"sync", "status"}, &buf)
	if !strings.Contains(buf.String(), "run `qrtx install`") {
		t.Fatalf("no notice for sync status: %q", buf.String())
	}
	buf.Reset()
	maintainHeal([]string{"sync", "heartbeat", "--hook", "--quiet"}, &buf)
	if buf.Len() != 0 {
		t.Fatalf("a hook call printed: %q", buf.String())
	}

	t.Setenv(noSelfHealEnv, "1")
	buf.Reset()
	maintainHeal([]string{"sync", "begin", "--hook"}, &buf)
	if buf.Len() != 0 {
		t.Fatalf("%s did not silence heal: %q", noSelfHealEnv, buf.String())
	}
	t.Setenv(noSelfHealEnv, "")
	if _, _, err := run(t, "remove"); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	maintainHeal([]string{"sync", "begin", "--hook"}, &buf)
	if buf.Len() != 0 {
		t.Fatalf("heal ran after remove: %q", buf.String())
	}
}

func TestInstallFlags(t *testing.T) {
	installSetup(t)
	for _, args := range [][]string{
		{"install", "--tools", "cursor"},
		{"install", "--bogus"},
		{"install", "--check", "--dry-run"},
		{"remove", "--check"},
	} {
		if _, _, err := run(t, args...); err == nil {
			t.Fatalf("%v: want an error", args)
		}
	}
}
