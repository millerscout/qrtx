package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

func TestScriptedEdit(t *testing.T) {
	hits := []struct {
		name, cmd string
		tick      bool
	}{
		{"sed -i", "sed -i '' 's/a/b/' src/x.go", false},
		{"sed -i gnu", "sed -i 's/a/b/' src/x.go", false},
		{"sed -i suffix", "sed -i.bak 's/a/b/' src/x.go", false},
		{"sed in-place", "sed --in-place 's/a/b/' src/x.go", false},
		{"perl -pi", "perl -pi -e 's/a/b/' src/x.go", false},
		{"python heredoc", "python3 - <<'EOF'\nopen('src/x.go','w').write('x')\nEOF", false},
		{"python write_text", "python3 - <<'EOF'\nfrom pathlib import Path\nPath('src/x.go').write_text('x')\nEOF", false},
		{"cat heredoc", "cat > src/x.go <<'EOF'\nhi\nEOF", false},
		{"tee heredoc", "tee src/x.go <<'EOF'\nhi\nEOF", false},
		{"tick", "sed -i '' 's/- \\[ \\] 1.1/- [x] 1.1/' sdd/changes/a/phases/01.md", true},
	}
	for _, c := range hits {
		hit, tick := scriptedEdit(c.cmd)
		if !hit || tick != c.tick {
			t.Errorf("%s: hit=%v tick=%v, want hit tick=%v", c.name, hit, tick, c.tick)
		}
	}
	misses := []struct{ name, cmd string }{
		{"sed -n", "sed -n 1,5p x.go"},
		{"sed -n with -i text", "sed -n 's/a/-i/p' x.go"},
		{"grep", "grep -rn foo src"},
		{"go test", "go test ./..."},
		{"tmp cat", "cat > /tmp/x.txt <<'EOF'\nhi\nEOF"},
		{"tmp python", "python3 - <<'EOF'\nopen('/tmp/x.txt','w').write('x')\nEOF"},
		{"cat read", "cat src/x.go"},
		{"empty", ""},
	}
	for _, c := range misses {
		if hit, _ := scriptedEdit(c.cmd); hit {
			t.Errorf("%s: should not be a scripted edit", c.name)
		}
	}
}

func bashHook(t *testing.T, cwd, tool, cmd string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUse",
		"cwd":             cwd,
		"tool_name":       tool,
		"tool_input":      map[string]string{"command": cmd},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEditGuardHook(t *testing.T) {
	clearRepoEnv(t)
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, qrtx.RepoConfigFile), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	chdir(t, outside)

	runHook := func(stdin string) string {
		t.Helper()
		withHookStdin(t, stdin)
		out, errOut, err := run(t, "sync", "edit-guard", "--hook")
		if err != nil || errOut != "" {
			t.Fatalf("edit-guard: err %v stderr %q", err, errOut)
		}
		return out
	}

	// S6: a scripted edit gets one reminder naming the Edit tool.
	out := runHook(bashHook(t, project, "Bash", "sed -i '' 's/a/b/' src/x.go"))
	var got struct {
		Out struct {
			Event   string `json:"hookEventName"`
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not JSON: %q", out)
	}
	if got.Out.Event != "PostToolUse" || !strings.Contains(got.Out.Context, "Edit tool") {
		t.Fatalf("reminder = %q", out)
	}
	if strings.Contains(got.Out.Context, "qrtx change tick") {
		t.Fatalf("a plain edit should not mention tick: %q", got.Out.Context)
	}

	// S7: a checkbox tick also names the tick command.
	out = runHook(bashHook(t, project, "Bash", "sed -i '' 's/\\[ \\] 1.1/[x] 1.1/' sdd/changes/a/change.sdd.md"))
	if !strings.Contains(out, "qrtx change tick") {
		t.Fatalf("tick reminder = %q", out)
	}

	// S8: empty input, bad JSON and another tool print nothing.
	for name, in := range map[string]string{
		"empty":      "",
		"bad json":   "{nope",
		"other tool": bashHook(t, project, "Edit", "sed -i 's/a/b/' x"),
		"no edit":    bashHook(t, project, "Bash", "go test ./..."),
	} {
		if out := runHook(in); out != "" {
			t.Errorf("%s: printed %q", name, out)
		}
	}

	// S10: outside a project the hook is silent.
	if out := runHook(bashHook(t, outside, "Bash", "sed -i 's/a/b/' x")); out != "" {
		t.Errorf("outside a project printed %q", out)
	}

	// S10: edit_guard: off silences it.
	if err := os.WriteFile(filepath.Join(project, qrtx.RepoConfigFile), []byte("edit_guard: off\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := runHook(bashHook(t, project, "Bash", "sed -i 's/a/b/' x")); out != "" {
		t.Errorf("edit_guard off printed %q", out)
	}
}
