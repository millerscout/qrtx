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
		// edit-guard-scratch-heredoc S3, S4, S7, S8: what stays a hit.
		{"argv repo file", "python3 - src/x.go <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF", false},
		{"argv unset variable", "python3 - \"$SCRATCH/out.json\" <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF", false},
		{"argv missing index", "python3 - /tmp/a <<'EOF'\nimport sys\nopen(sys.argv[2],'w').write('x')\nEOF", false},
		{"argv with -c", "python3 -c 'pass' /tmp/a <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF", false},
		{"argv temp plus repo literal", "python3 - /tmp/a <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nopen('src/x.go','w').write('y')\nEOF", false},
		{"bound name repo file", "python3 -I - src/x.go <<'EOF'\nimport sys\nout = sys.argv[1]\nopen(out, 'w').write('x')\nEOF", false},
		{"variable set to repo dir", "S=src; cat > \"$S/a.md\" <<'EOF'\nhi\nEOF", false},
		{"variable never set", "cat > \"$S/a.md\" <<'EOF'\nhi\nEOF", false},
		// Found by the critic: a write qrtx cannot place keeps the hit.
		{"argv temp plus unseen write", "python3 - /tmp/a <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\np='src/a'\nopen(p,'w').write('y')\nEOF", false},
		{"argv r+ write to repo file", "python3 - /tmp/a src/b <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nopen(sys.argv[2],'r+').write('y')\nEOF", false},
		{"bound name rebound", "python3 - /tmp/a <<'EOF'\nimport sys\nout = sys.argv[1]\nout = 'src/x'\nopen(out,'w').write('x')\nEOF", false},
		{"second python heredoc", "python3 - /tmp/a <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF\npython3 - src/b <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF", false},
		{"variable appended", "S=/tmp/x; S+=/../src; cat > $S/a <<'EOF'\nhi\nEOF", false},
		{"variable as env prefix", "S=/tmp/x cat > $S/a <<'EOF'\nhi\nEOF", false},
		{"variable in a subshell", "(S=/tmp/x); cat > $S/a <<'EOF'\nhi\nEOF", false},
		{"variable set after use", "cat > $S/a <<'EOF'; S=/tmp/x\nhi\nEOF", false},
		{"mktemp under the repo", "S=$(mktemp -d src/XXXX); cat > $S/a <<'EOF'\nhi\nEOF", false},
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
		// edit-guard-scratch-heredoc S1, S2, S6, S7, S8: scratch writes.
		{"argv temp", "python3 -I - /private/tmp/x/out.json <<'EOF'\nimport sys\nopen(sys.argv[1],\"w\").write(\"x\")\nEOF"},
		{"argv flags quotes and a command before", "cd src && python3 -u - /tmp/in '/var/folders/a b/out' <<'EOF'\nimport sys\nfrom pathlib import Path\nPath(sys.argv[2]).write_text(\"x\")\nEOF"},
		{"argv only read", "python3 - src/in.go <<'EOF'\nimport sys\nsrc = open(sys.argv[1]).read()\nopen('/tmp/o','w').write(src)\nEOF"},
		{"bound name temp", "python3 -I - /private/tmp/x/o <<'EOF'\nimport sys\nout = sys.argv[1]\nopen(out, 'w').write('x')\nEOF"},
		{"bound Path temp", "python3 -I - /tmp/o <<'EOF'\nimport sys\nfrom pathlib import Path\nout = Path(sys.argv[1])\nout.write_text('x')\nEOF"},
		{"argv variable set in the command", "S=/private/tmp/x/scratchpad; python3 -I - \"$S/out.json\" <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF"},
		{"cat into variable set in the command", "S=/private/tmp/x; cat > \"${S}/a.md\" <<'EOF'\nhi\nEOF"},
		{"cat into mktemp variable", "S=\"$(mktemp -d)\" && cat > \"$S/a.md\" <<'EOF'\nhi\nEOF"},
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

	// edit-guard-scratch-heredoc S1: a scratch file passed as an argument is no edit.
	if out := runHook(bashHook(t, project, "Bash", "python3 -I - /private/tmp/x/out.json <<'EOF'\nimport sys\nopen(sys.argv[1],'w').write('x')\nEOF")); out != "" {
		t.Errorf("argv scratch write printed %q", out)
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
