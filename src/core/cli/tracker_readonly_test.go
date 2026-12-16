package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// S16: `tracker check --read-only` writes nothing on any backend. A recording
// plugin sees only capabilities and list_issues, with and without the flag
// (plain `check` already needs --allow-writes to write); the file backend's
// issues file stays byte for byte; the flag cannot be combined with
// --allow-writes; the output and the JSON say read-only.
func TestTrackerCheckReadOnly(t *testing.T) {
	t.Run("a plugin sees only reads", func(t *testing.T) {
		skipOnWindows(t, "sh-script plugins")
		if _, err := exec.LookPath("sh"); err != nil {
			t.Skip("needs sh")
		}
		root := t.TempDir()
		t.Setenv(qrtx.EnvRepo, root)
		bin := t.TempDir()
		logf := filepath.Join(bin, "log")
		script := `#!/bin/sh
cat >/dev/null
echo "$1" >> "` + logf + `"
case "$1" in
capabilities) echo '{"result":{"protocols":["sdd.adapter/v1"],"ops":["capabilities","list_issues","get_issue","create_issue","update_issue","transition_issue"]}}' ;;
list_issues) echo '{"result":{"issues":[]}}' ;;
*) echo '{"error":{"code":"unsupported","message":"a write reached the read-only fake"}}'; exit 1 ;;
esac
`
		if err := os.WriteFile(filepath.Join(bin, "qrtx-tracker-shfake"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		_ = os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte("tracker:\n  backend: shfake\n"), 0o644)

		for _, args := range [][]string{{"tracker", "check"}, {"tracker", "check", "--read-only"}} {
			_ = os.Remove(logf)
			out, _, err := run(t, args...)
			if err != nil {
				t.Fatalf("%v: %v\n%s", args, err, out)
			}
			raw, _ := os.ReadFile(logf)
			if got := strings.Join(strings.Fields(string(raw)), ","); got != "capabilities,list_issues" {
				t.Fatalf("%v: the plugin saw %q", args, got)
			}
			if has := strings.Contains(out, "read-only"); has != (len(args) == 3) {
				t.Fatalf("%v: read-only line = %v:\n%s", args, has, out)
			}
		}
		out, _, err := run(t, "tracker", "check", "--read-only", "--json")
		if err != nil || !strings.Contains(out, `"op": "read-only"`) {
			t.Fatalf("json: %v\n%s", err, out)
		}
	})

	t.Run("the file backend is not even copied to and written", func(t *testing.T) {
		root := t.TempDir()
		t.Setenv(qrtx.EnvRepo, root)
		if _, _, err := run(t, "tracker", "add", "keep me"); err != nil {
			t.Fatal(err)
		}
		before, _ := os.ReadFile(filepath.Join(root, "sdd", "issues.jsonl"))
		tmp := t.TempDir()
		t.Setenv("TMPDIR", tmp) // a temporary copy would appear here
		t.Setenv("TMP", tmp)
		t.Setenv("TEMP", tmp)
		out, _, err := run(t, "tracker", "check", "--read-only")
		if left, _ := os.ReadDir(tmp); len(left) != 0 {
			t.Errorf("a temporary file or directory was created: %v", left)
		}
		if err != nil {
			t.Fatalf("check: %v\n%s", err, out)
		}
		for _, op := range []string{"create_issue", "update_issue", "transition_issue", "get_issue"} {
			if strings.Contains(out, "pass  "+op) || strings.Contains(out, "FAIL  "+op) {
				t.Errorf("a write op ran: %s\n%s", op, out)
			}
		}
		if !strings.Contains(out, "pass  capabilities") || !strings.Contains(out, "pass  list_issues") || !strings.Contains(out, "pass  read-only") {
			t.Fatalf("missing read lines:\n%s", out)
		}
		after, _ := os.ReadFile(filepath.Join(root, "sdd", "issues.jsonl"))
		if string(before) != string(after) {
			t.Fatal("check --read-only changed sdd/issues.jsonl")
		}
	})

	t.Run("it cannot be combined with --allow-writes", func(t *testing.T) {
		root := t.TempDir()
		t.Setenv(qrtx.EnvRepo, root)
		_, _, err := run(t, "tracker", "check", "--read-only", "--allow-writes")
		if err == nil || !strings.Contains(err.Error(), "cannot be combined") {
			t.Fatalf("%v", err)
		}
	})
}
