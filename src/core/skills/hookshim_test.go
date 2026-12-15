package skills

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeBuild is a BuildRunner that writes a stand-in launcher at the -o path and
// records where it ran and the source it saw.
type fakeBuild struct {
	dir    string
	source string
	args   []string
	fail   error
}

func (f *fakeBuild) run(dir string, env []string, args ...string) error {
	f.dir = dir
	f.args = args
	if b, err := os.ReadFile(filepath.Join(dir, "main.go")); err == nil {
		f.source = string(b)
	}
	if f.fail != nil {
		return f.fail
	}
	for i, a := range args {
		if a == "-o" {
			return os.WriteFile(args[i+1], []byte("MZ launcher"), 0o700)
		}
	}
	return fmt.Errorf("no -o in %v", args)
}

// S9, S10: the launcher is built into the plugin directory, holds the qrtx
// path (spaces included) as a Go string, and a deleted one is built again.
func TestBuildHookShim(t *testing.T) {
	dir := t.TempDir()
	qrtx := `C:\Users\Jane Doe\go\bin\qrtx.exe`
	f := &fakeBuild{}
	got, err := BuildHookShim(dir, qrtx, f.run)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, HookShimName); got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}
	if b, _ := os.ReadFile(got); string(b) != "MZ launcher" {
		t.Fatalf("launcher not written: %q", b)
	}
	if !strings.Contains(f.source, `var target = "C:\\Users\\Jane Doe\\go\\bin\\qrtx.exe"`) {
		t.Fatalf("source lacks the quoted qrtx path:\n%s", f.source)
	}
	joined := strings.Join(f.args, " ")
	if !strings.Contains(joined, "-H=windowsgui") || strings.Contains(joined, "-X") {
		t.Fatalf("go args = %v", f.args)
	}
	if _, err := os.Stat(f.dir); !os.IsNotExist(err) {
		t.Fatalf("build directory %s was left behind", f.dir)
	}
	if err := os.Remove(got); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildHookShim(dir, qrtx, f.run); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatalf("deleted launcher was not rebuilt: %v", err)
	}
}

// S9: a failed build returns an error, keeps the launcher already there, and
// leaves no temporary directory or half file.
func TestBuildHookShimFailureKeepsOld(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, HookShimName)
	if err := os.WriteFile(old, []byte("old"), 0o700); err != nil {
		t.Fatal(err)
	}
	f := &fakeBuild{fail: fmt.Errorf("go: not found")}
	if _, err := BuildHookShim(dir, "/bin/qrtx", f.run); err == nil {
		t.Fatal("want an error")
	}
	if b, _ := os.ReadFile(old); string(b) != "old" {
		t.Fatalf("old launcher changed: %q", b)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("files left in %s: %v", dir, entries)
	}
	if _, err := os.Stat(f.dir); !os.IsNotExist(err) {
		t.Fatalf("build directory %s was left behind", f.dir)
	}
}

// S6: the embedded launcher keeps the marker line BuildHookShim replaces.
func TestHookShimSourceHasMarker(t *testing.T) {
	if strings.Count(hookShimSource, hookShimMarker) != 1 {
		t.Fatalf("launcher source must hold %q exactly once", hookShimMarker)
	}
}

const heartbeat = " sync heartbeat --hook --quiet"

func settingsWith(t *testing.T, command string) map[string]any {
	t.Helper()
	raw := fmt.Sprintf(`{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":%q}]}]}}`, command+heartbeat)
	var s map[string]any
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

// commandsOf lists every command under the event.
func commandsOf(s map[string]any, event string) []string {
	var out []string
	groups, _ := s["hooks"].(map[string]any)[event].([]any)
	for _, g := range groups {
		list, _ := g.(map[string]any)["hooks"].([]any)
		for _, h := range list {
			c, _ := h.(map[string]any)["command"].(string)
			out = append(out, c)
		}
	}
	return out
}

func countContaining(cmds []string, sub string) int {
	n := 0
	for _, c := range cmds {
		if strings.Contains(c, sub) {
			n++
		}
	}
	return n
}

// S7, S14: a plain or absolute-path qrtx hook becomes the launcher hook in
// place, one per event, and a second merge changes nothing.
func TestMergeSyncHooksMigrates(t *testing.T) {
	shim := `"C:\\Users\\me\\.qrtx\\qrtx-hook.exe"`
	for name, old := range map[string]string{
		"plain":    "qrtx",
		"absolute": `"C:\\Users\\me\\go\\bin\\qrtx.exe"`,
	} {
		t.Run(name, func(t *testing.T) {
			s := settingsWith(t, old)
			if !MergeSyncHooks(s, shim) {
				t.Fatal("merge reported no change")
			}
			cmds := commandsOf(s, "UserPromptSubmit")
			if n := countContaining(cmds, "heartbeat"); n != 1 {
				t.Fatalf("%d heartbeat hooks, want 1: %v", n, cmds)
			}
			if !strings.HasPrefix(cmds[0], shim+" sync heartbeat") {
				t.Fatalf("heartbeat not rewritten to the launcher: %v", cmds)
			}
			if MergeSyncHooks(s, shim) {
				t.Fatal("second merge changed the settings")
			}
		})
	}
}

// S15: when the installer could not build the launcher, a launcher hook whose
// file exists stays, and one whose file is gone goes back to plain qrtx.
func TestMergeSyncHooksKeepsShim(t *testing.T) {
	dir := t.TempDir()
	shimPath := filepath.Join(dir, HookShimName)
	if err := os.WriteFile(shimPath, []byte("MZ"), 0o700); err != nil {
		t.Fatal(err)
	}
	quoted := fmt.Sprintf("%q", shimPath)

	s := settingsWith(t, quoted)
	MergeSyncHooks(s, "qrtx")
	if cmds := commandsOf(s, "UserPromptSubmit"); cmds[0] != quoted+heartbeat {
		t.Fatalf("existing launcher hook was replaced: %v", cmds)
	}

	if err := os.Remove(shimPath); err != nil {
		t.Fatal(err)
	}
	s = settingsWith(t, quoted)
	if !MergeSyncHooks(s, "qrtx") {
		t.Fatal("hook for a missing launcher was kept")
	}
	if cmds := commandsOf(s, "UserPromptSubmit"); cmds[0] != "qrtx"+heartbeat {
		t.Fatalf("hook for a missing launcher not rewritten to plain: %v", cmds)
	}
}

// S8, S14: detection and removal treat every program form as qrtx's, whatever
// separator the path uses and on whatever platform the test runs.
func TestIsSyncCommandShim(t *testing.T) {
	for _, prog := range []string{
		"qrtx",
		`"/usr/local/bin/qrtx"`,
		`"C:\\Users\\me\\go\\bin\\qrtx.exe"`,
		`C:\Users\me\.qrtx\qrtx-hook.exe`,
		`"C:\\Users\\Jane Doe\\.qrtx\\qrtx-hook.exe"`,
	} {
		if !isSyncCommand(prog + heartbeat) {
			t.Errorf("%s not recognised as a qrtx sync hook", prog)
		}
	}
	for _, prog := range []string{"other", `"C:\\tools\\notqrtx.exe"`, `C:\x\qrtx-hook.exe.bak`} {
		if isSyncCommand(prog + heartbeat) {
			t.Errorf("%s recognised as a qrtx sync hook", prog)
		}
	}
}

// S14: a %q-quoted Windows path, with doubled backslashes, is read the same on
// macOS and Linux.
func TestIsSyncCommandWindowsPath(t *testing.T) {
	cmd := fmt.Sprintf("%q", `C:\Users\me\go\bin\qrtx.exe`) + heartbeat
	if !strings.Contains(cmd, `\\`) {
		t.Fatalf("test needs doubled backslashes: %s", cmd)
	}
	if !isSyncCommand(cmd) {
		t.Fatalf("%s not recognised", cmd)
	}
	if got := programBase(`"C:\\Users\\me\\qrtx-hook.exe"`); got != HookShimName {
		t.Fatalf("programBase = %q", got)
	}
}

// S8: removing the hooks drops both forms and keeps hooks that are not qrtx's.
func TestRemoveSyncHooksBoth(t *testing.T) {
	s := map[string]any{"hooks": map[string]any{"UserPromptSubmit": []any{
		map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "qrtx" + heartbeat}}},
		map[string]any{"hooks": []any{map[string]any{"type": "command", "command": `"C:\\x\\qrtx-hook.exe"` + heartbeat}}},
		map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "echo mine"}}},
	}}}
	if !RemoveSyncHooks(s) {
		t.Fatal("nothing removed")
	}
	cmds := commandsOf(s, "UserPromptSubmit")
	if len(cmds) != 1 || cmds[0] != "echo mine" {
		t.Fatalf("hooks left: %v", cmds)
	}
}
