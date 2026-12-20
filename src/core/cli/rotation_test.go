package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

const rotationMark = "this session's context is about"

// rotationProject is handoffProject on a branch named like its change, so
// the advice can name the change.
func rotationProject(t *testing.T) string {
	t.Helper()
	root := handoffProject(t, false)
	gitIn(t, root, "checkout", "-q", "-b", "demo")
	return root
}

// transcriptOf writes a transcript whose last main-conversation entry has a
// context of tokens, followed by a user line, and returns its path.
func transcriptOf(t *testing.T, tokens int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.jsonl")
	body := `{"isSidechain":false,"type":"user","message":{"role":"user","content":"hi"}}` + "\n" +
		fmt.Sprintf(`{"isSidechain":false,"type":"assistant","message":{"role":"assistant","usage":{"input_tokens":2,"cache_creation_input_tokens":98,"cache_read_input_tokens":%d,"output_tokens":7}}}`, tokens-100) + "\n" +
		`{"isSidechain":false,"type":"user","message":{"role":"user","content":"next"}}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// inboxHook runs the UserPromptSubmit inbox hook for session with the given
// transcript path ("" sends none) and returns its stdout.
func inboxHook(t *testing.T, root, session, transcript string, extra ...string) string {
	t.Helper()
	in := map[string]string{"session_id": session, "cwd": root, "hook_event_name": "UserPromptSubmit"}
	if transcript != "" {
		in["transcript_path"] = transcript
	}
	b, _ := json.Marshal(in)
	withHookStdin(t, string(b))
	out, _, err := run(t, append([]string{"sync", "inbox", "--hook", "--brief"}, extra...)...)
	if err != nil {
		t.Fatalf("the hook failed: %v", err)
	}
	return out
}

// advice splits a hook output into what it printed before the rotation line
// and the line itself ("" when there is none).
func advice(out string) (rest, line string) {
	i := strings.Index(out, "qrtx: "+rotationMark)
	if i < 0 {
		return out, ""
	}
	return out[:i], strings.TrimSuffix(out[i:], "\n")
}

func TestRotationAdvice(t *testing.T) {
	fixture := func(name string) string {
		abs, err := filepath.Abs(filepath.Join("testdata", "rotation", name))
		if err != nil {
			t.Fatal(err)
		}
		return abs
	}
	setConfig := func(root, body string) {
		if err := os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("at the limit, steps and compaction", func(t *testing.T) {
		root := rotationProject(t)
		status := gitIn(t, root, "status", "--short")
		base := inboxHook(t, root, "A", "")

		// S2: below the limit the output is what it is without a transcript.
		if out := inboxHook(t, root, "A", transcriptOf(t, 80000)); out != base {
			t.Fatalf("below the limit changed the output: %q vs %q", out, base)
		}
		// S1: the fixture's last main entry is 2 + 4793 + 133137 tokens.
		rest, line := advice(inboxHook(t, root, "A", fixture("main.jsonl")))
		if rest != base || strings.Count(line, "\n") != 0 {
			t.Fatalf("rest=%q line=%q", rest, line)
		}
		for _, want := range []string{"138k", "limit 100k", "`qrtx change handoff --change demo`"} {
			if !strings.Contains(line, want) {
				t.Fatalf("line lacks %q: %q", want, line)
			}
		}
		// S3: no repeat inside a step, again at the next one.
		if out := inboxHook(t, root, "A", transcriptOf(t, 140000)); out != base {
			t.Fatalf("repeated inside a step: %q", out)
		}
		if _, line := advice(inboxHook(t, root, "A", transcriptOf(t, 151000))); !strings.Contains(line, "151k") {
			t.Fatalf("no line at the next step: %q", line)
		}
		if out := inboxHook(t, root, "A", transcriptOf(t, 199000)); out != base {
			t.Fatalf("repeated inside the second step: %q", out)
		}
		// S4: below the limit again (compacted), then past it.
		if out := inboxHook(t, root, "A", transcriptOf(t, 30000)); out != base {
			t.Fatalf("below the limit after advice: %q", out)
		}
		if _, line := advice(inboxHook(t, root, "A", transcriptOf(t, 120000))); line == "" {
			t.Fatal("no line after compaction and regrowth")
		}
		// S9: nothing appeared in the work tree.
		if after := gitIn(t, root, "status", "--short"); after != status {
			t.Fatalf("git status changed:\n%s\nvs\n%s", after, status)
		}
	})

	t.Run("unreadable transcripts and json mode", func(t *testing.T) {
		root := rotationProject(t)
		base := inboxHook(t, root, "A", "")
		for name, path := range map[string]string{
			"missing":   filepath.Join(t.TempDir(), "none.jsonl"),
			"directory": t.TempDir(),
			"no usage":  fixture("nousage.jsonl"),
			"broken":    fixture("broken.jsonl"),
			// S6: the sidechain entries (190000) come after the main one (80000).
			"sidechain": fixture("sidechain.jsonl"),
		} {
			if out := inboxHook(t, root, "A", path); out != base {
				t.Errorf("%s: output changed: %q", name, out)
			}
		}
		// S5: --hook --json keeps its JSON.
		plain := inboxHook(t, root, "J", "", "--json")
		if out := inboxHook(t, root, "J", fixture("main.jsonl"), "--json"); out != plain || strings.Contains(out, rotationMark) {
			t.Fatalf("--json output changed: %q vs %q", out, plain)
		}
	})

	t.Run("setting", func(t *testing.T) {
		root := rotationProject(t)
		big := transcriptOf(t, 500000)
		for i, c := range []struct {
			body string
			want bool
		}{
			{"session_rotate_at: off\n", false},
			{"session_rotate_at: 0\n", false},
			{"session_rotate_at: [\n", false}, // .sdd.yaml does not load
			{"session_rotate_at: 600000\n", false},
			{"session_rotate_at: soon\n", true},
			{"session_rotate_at: -1\n", true},
			{"session_rotate_at: [1]\n", true},
			{"session_rotate_at: 1000\n", true},
			{"pr_mode: change\n", true},
		} {
			setConfig(root, c.body)
			_, line := advice(inboxHook(t, root, fmt.Sprintf("S%d", i), big))
			if (line != "") != c.want {
				t.Errorf("%q: line=%q, want a line: %v", c.body, line, c.want)
			}
		}
		setConfig(root, "session_rotate_at: 1000\n")
		if _, line := advice(inboxHook(t, root, "small", transcriptOf(t, 1600))); !strings.Contains(line, "2k tokens (limit 1k)") {
			t.Fatalf("small limit: %q", line)
		}
	})

	t.Run("no change to pick", func(t *testing.T) {
		root := rotationProject(t)
		if _, _, err := run(t, "change", "new", "other"); err != nil {
			t.Fatal(err)
		}
		gitIn(t, root, "checkout", "-q", "-b", "zzz")
		_, line := advice(inboxHook(t, root, "A", fixture("main.jsonl")))
		if !strings.Contains(line, "138k") || !strings.Contains(line, "fresh session") || strings.Contains(line, "handoff") {
			t.Fatalf("S8 line: %q", line)
		}
	})

	t.Run("markers", func(t *testing.T) {
		root := rotationProject(t)
		status := gitIn(t, root, "status", "--short")
		big := fixture("main.jsonl")
		dir := qrtx.StateDir(root)
		markers := func() []string {
			m, _ := filepath.Glob(filepath.Join(dir, rotationMarkerPrefix+"*"))
			return m
		}
		// Two sessions are advised each by their own size.
		for _, s := range []string{"A", "B"} {
			if _, line := advice(inboxHook(t, root, s, big)); line == "" {
				t.Fatalf("session %s not advised", s)
			}
		}
		if n := len(markers()); n != 2 {
			t.Fatalf("%d markers, want 2: %v", n, markers())
		}
		// Ending A removes only A's marker.
		b, _ := json.Marshal(map[string]string{"session_id": "A", "cwd": root, "hook_event_name": "SessionEnd"})
		withHookStdin(t, string(b))
		if _, _, err := run(t, "sync", "end", "--hook"); err != nil {
			t.Fatal(err)
		}
		if n := len(markers()); n != 1 {
			t.Fatalf("%d markers after A ended, want 1", n)
		}
		if _, line := advice(inboxHook(t, root, "B", big)); line != "" {
			t.Fatalf("B advised twice: %q", line)
		}
		if _, line := advice(inboxHook(t, root, "A", big)); line == "" {
			t.Fatal("A not advised after its marker went")
		}
		// An unsafe session id still makes one file inside the state folder.
		before := len(markers())
		if _, line := advice(inboxHook(t, root, "../../x/y:z", big)); line == "" {
			t.Fatal("unsafe id not advised")
		}
		if len(markers()) != before+1 {
			t.Fatalf("unsafe id: markers %v", markers())
		}
		for _, m := range markers() {
			if filepath.Dir(m) != dir || strings.ContainsAny(filepath.Base(m), ":/\\") {
				t.Fatalf("marker outside the state folder: %s", m)
			}
		}
		// A stale marker goes the next time one is written.
		stale := filepath.Join(dir, rotationMarkerPrefix+"stale")
		if err := os.WriteFile(stale, []byte("100000\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-8 * 24 * time.Hour)
		if err := os.Chtimes(stale, old, old); err != nil {
			t.Fatal(err)
		}
		if _, line := advice(inboxHook(t, root, "C", big)); line == "" || exists(stale) {
			t.Fatalf("stale marker kept (line=%q)", line)
		}
		// A marker that cannot be written does not silence the line.
		if runtime.GOOS != "windows" && os.Geteuid() != 0 {
			if err := os.Chmod(dir, 0o555); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
			for i := 0; i < 2; i++ {
				if _, line := advice(inboxHook(t, root, "D", big)); line == "" {
					t.Fatalf("no line with an unwritable marker (run %d)", i)
				}
			}
			_ = os.Chmod(dir, 0o755)
		}
		if after := gitIn(t, root, "status", "--short"); after != status {
			t.Fatalf("git status changed:\n%s\nvs\n%s", after, status)
		}
	})
}
