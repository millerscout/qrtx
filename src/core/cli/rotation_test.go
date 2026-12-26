package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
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
	return transcriptWith(t, tokens, "", time.Time{})
}

// transcriptWith is transcriptOf with the model and the timestamp of the
// usage entry ("" and the zero time leave them out).
func transcriptWith(t *testing.T, tokens int, model string, at time.Time) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.jsonl")
	extra, msgExtra := "", ""
	if !at.IsZero() {
		extra = fmt.Sprintf(`"timestamp":%q,`, at.UTC().Format(time.RFC3339Nano))
	}
	if model != "" {
		msgExtra = fmt.Sprintf(`"model":%q,`, model)
	}
	body := `{"isSidechain":false,"type":"user","message":{"role":"user","content":"hi"}}` + "\n" +
		fmt.Sprintf(`{"isSidechain":false,%s"type":"assistant","message":{%s"role":"assistant","usage":{"input_tokens":2,"cache_creation_input_tokens":98,"cache_read_input_tokens":%d,"output_tokens":7}}}`, extra, msgExtra, tokens-100) + "\n" +
		`{"isSidechain":false,"type":"user","message":{"role":"user","content":"next"}}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestContextTokensAfterBoundary: usage entries before the last
// compact_boundary do not count (S13, Q4); one after it does.
func TestContextTokensAfterBoundary(t *testing.T) {
	usage := func(n int) string {
		return fmt.Sprintf(`{"isSidechain":false,"type":"assistant","message":{"role":"assistant","usage":{"input_tokens":2,"cache_creation_input_tokens":98,"cache_read_input_tokens":%d}}}`, n-100) + "\n"
	}
	boundary := `{"type":"system","subtype":"compact_boundary","isSidechain":false}` + "\n"
	summary := `{"isSidechain":false,"type":"user","isCompactSummary":true,"message":{"role":"user","content":"summary"}}` + "\n"
	write := func(body string) string {
		p := filepath.Join(t.TempDir(), "t.jsonl")
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if u, ok := contextTokens(write(usage(356000) + boundary + summary)); ok {
		t.Fatalf("usage before the boundary counted: %d", u.Tokens)
	}
	u, ok := contextTokens(write(usage(356000) + boundary + summary + usage(30000)))
	if !ok || u.Tokens != 30000 {
		t.Fatalf("usage after the boundary = %d, %v; want 30000", u.Tokens, ok)
	}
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
		setConfig(root, "session_rotate_at: 100000\n")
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
		for _, want := range []string{"138k", "38%", "367k", "`qrtx change handoff --change demo`", "before the conversation is compacted", "give the user the prompt it prints for a fresh session, and stop."} {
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
			{"session_rotate_at: 600000\nsession_rotate_at_phase: off\n", false},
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
		if _, line := advice(inboxHook(t, root, "small", transcriptOf(t, 1600))); !strings.Contains(line, "2k tokens (0% of the 367k") {
			t.Fatalf("small limit: %q", line)
		}
	})

	t.Run("no change to pick", func(t *testing.T) {
		root := rotationProject(t)
		if _, _, err := run(t, "change", "new", "other"); err != nil {
			t.Fatal(err)
		}
		gitIn(t, root, "checkout", "-q", "-b", "zzz")
		setConfig(root, "session_rotate_at: 100000\n")
		_, line := advice(inboxHook(t, root, "A", fixture("main.jsonl")))
		if !strings.Contains(line, "138k") || !strings.Contains(line, "fresh session") || strings.Contains(line, "handoff") || strings.Contains(line, "lists the steps") {
			t.Fatalf("S8 line: %q", line)
		}
	})

	t.Run("markers", func(t *testing.T) {
		root := rotationProject(t)
		setConfig(root, "session_rotate_at: 100000\n")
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

// compactHook runs `sync compact --hook` the way PreCompact does and returns
// its stdout.
func compactHook(t *testing.T, root, session, transcript, trigger string) string {
	t.Helper()
	in := map[string]string{"session_id": session, "cwd": root, "hook_event_name": "PreCompact", "trigger": trigger}
	if transcript != "" {
		in["transcript_path"] = transcript
	}
	b, _ := json.Marshal(in)
	withHookStdin(t, string(b))
	out, errOut, err := run(t, "sync", "compact", "--hook")
	if err != nil {
		t.Fatalf("the compact hook failed: %v %s", err, errOut)
	}
	return out
}

// rotation-phase-boundary S1, S3, S12: what the PreCompact hook records and
// writes.
func TestCompactHook(t *testing.T) {
	recorded := func(root, model string) bool {
		return qrtx.CompactPoint(root, model) != qrtx.DefaultCompactPoint
	}
	t.Run("records an automatic compaction", func(t *testing.T) {
		root := rotationProject(t)
		recent := time.Now().Add(-20 * time.Second)
		compactHook(t, root, "A", transcriptWith(t, 356000, "m", recent), "auto")
		if got := qrtx.CompactPoint(root, "m"); got != 356000 {
			t.Fatalf("recorded %d, want 356000", got)
		}
		compactHook(t, root, "A", transcriptWith(t, 350000, "", recent), "auto")
		if got := qrtx.CompactPoint(root, "unknown"); got != 350000 {
			t.Fatalf("model-less entry recorded as %d, want unknown=350000", got)
		}
	})
	t.Run("records nothing", func(t *testing.T) {
		root := rotationProject(t)
		recent := time.Now().Add(-20 * time.Second)
		compactHook(t, root, "A", transcriptWith(t, 356000, "old", time.Now().Add(-2*time.Hour)), "auto")
		compactHook(t, root, "A", transcriptWith(t, 356000, "manual", recent), "manual")
		compactHook(t, root, "A", transcriptWith(t, 356000, "<synthetic>", recent), "auto")
		compactHook(t, root, "A", transcriptWith(t, 356000, "notime", time.Time{}), "auto")
		zero := filepath.Join(t.TempDir(), "z.jsonl")
		line := fmt.Sprintf(`{"isSidechain":false,"timestamp":%q,"message":{"model":"zero","usage":{"input_tokens":0,"cache_creation_input_tokens":0,"cache_read_input_tokens":0}}}`+"\n", recent.UTC().Format(time.RFC3339Nano))
		if err := os.WriteFile(zero, []byte(line), 0o644); err != nil {
			t.Fatal(err)
		}
		compactHook(t, root, "A", zero, "auto")
		compactHook(t, root, "A", filepath.Join(t.TempDir(), "none.jsonl"), "auto")
		compactHook(t, root, "A", "", "auto")
		for _, m := range []string{"old", "manual", "<synthetic>", "notime", "zero", "unknown"} {
			if recorded(root, m) {
				t.Errorf("a size was recorded for %q", m)
			}
		}
	})
	t.Run("off", func(t *testing.T) {
		for _, body := range []string{"session_rotate_at: off\n", "session_rotate_at: 0\n"} {
			root := rotationProject(t)
			writeConfig(t, root, body)
			out := compactHook(t, root, "A", transcriptWith(t, 356000, "m", time.Now()), "auto")
			if out != "" || recorded(root, "m") || exists(handoffPath(root, "demo")) {
				t.Errorf("%q: out %q recorded %v handoff %v", body, out, recorded(root, "m"), exists(handoffPath(root, "demo")))
			}
		}
	})
	t.Run("writes the handoff", func(t *testing.T) {
		root := rotationProject(t)
		if err := os.WriteFile(handoffPath(root, "demo"), []byte("# Handoff: demo\n\n## Notes\n\nKeep me\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, trigger := range []string{"auto", "manual"} {
			out := compactHook(t, root, "A", "", trigger)
			for _, want := range []string{"demo", "sdd/changes/demo/handoff.md", "decision"} {
				if !strings.Contains(out, want) {
					t.Fatalf("%s: output lacks %q: %q", trigger, want, out)
				}
			}
			if len(out) >= 10000 || strings.Contains(out, "\x00") {
				t.Fatalf("%s: output of %d bytes", trigger, len(out))
			}
			got := readHandoff(t, root, "demo")
			if !strings.Contains(got, "## Open tasks") || !strings.Contains(got, "1.3 Third open") || !strings.Contains(got, "Keep me") {
				t.Fatalf("%s: handoff.md:\n%s", trigger, got)
			}
		}
	})
	t.Run("nothing to write", func(t *testing.T) {
		root := rotationProject(t)
		if err := os.Mkdir(handoffPath(root, "demo"), 0o755); err != nil {
			t.Fatal(err)
		}
		if out := compactHook(t, root, "A", "", "auto"); out != "" {
			t.Fatalf("unwritable handoff.md printed %q", out)
		}
		_ = os.Remove(handoffPath(root, "demo"))
		if _, _, err := run(t, "change", "new", "other"); err != nil {
			t.Fatal(err)
		}
		gitIn(t, root, "checkout", "-q", "-b", "zzz")
		if out := compactHook(t, root, "A", "", "auto"); out != "" || exists(handoffPath(root, "demo")) {
			t.Fatalf("no change picked, printed %q", out)
		}
	})
	t.Run("needs --hook", func(t *testing.T) {
		root := rotationProject(t)
		withHookStdin(t, "{}")
		if _, _, err := run(t, "sync", "compact"); err == nil {
			t.Fatalf("sync compact without --hook did not fail (%s)", root)
		}
	})
}

// rotation-phase-boundary S1, S13: the line after a compaction.
func TestBeginAfterCompact(t *testing.T) {
	begin := func(t *testing.T, root, session, source string) string {
		t.Helper()
		b, _ := json.Marshal(map[string]string{"session_id": session, "cwd": root, "hook_event_name": "SessionStart", "source": source})
		withHookStdin(t, string(b))
		out, _, err := run(t, "sync", "begin", "--hook")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	t.Run("phased change", func(t *testing.T) {
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		out := begin(t, root, "A", "compact")
		if !strings.HasPrefix(out, "qrtx: this conversation was compacted") || strings.Count(out, "\n") != 1 {
			t.Fatalf("line: %q", out)
		}
		for _, want := range []string{"sdd/changes/demo/handoff.md", "sdd/changes/demo/phases/02-p.md", "summary"} {
			if !strings.Contains(out, want) {
				t.Fatalf("line lacks %q: %q", want, out)
			}
		}
		for _, source := range []string{"startup", "resume", "clear", "fork", ""} {
			if out := begin(t, root, "A", source); out != "" {
				t.Errorf("source %q printed %q", source, out)
			}
		}
	})
	t.Run("one phase file", func(t *testing.T) {
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{1, 2})
		if out := begin(t, root, "A", "compact"); !strings.Contains(out, "sdd/changes/demo/phases/01-p.md") {
			t.Fatalf("line: %q", out)
		}
	})
	t.Run("unphased change", func(t *testing.T) {
		root := rotationProject(t)
		if out := begin(t, root, "A", "compact"); !strings.Contains(out, "sdd/changes/demo/change.sdd.md") || !strings.Contains(out, "handoff.md") {
			t.Fatalf("line: %q", out)
		}
	})
	t.Run("no change and off", func(t *testing.T) {
		root := rotationProject(t)
		writeConfig(t, root, "session_rotate_at: off\n")
		if out := begin(t, root, "A", "compact"); out != "" {
			t.Fatalf("off printed %q", out)
		}
		writeConfig(t, root, "")
		if _, _, err := run(t, "change", "new", "other"); err != nil {
			t.Fatal(err)
		}
		gitIn(t, root, "checkout", "-q", "-b", "zzz")
		if out := begin(t, root, "A", "compact"); out != "" {
			t.Fatalf("no change printed %q", out)
		}
	})
	t.Run("marker cleared", func(t *testing.T) {
		root := rotationProject(t)
		if line := promptLine(t, root, "A", 205000); !strings.Contains(line, "Prepare") {
			t.Fatalf("prepare line: %q", line)
		}
		if line := promptLine(t, root, "A", 210000); line != "" {
			t.Fatalf("second prepare line: %q", line)
		}
		begin(t, root, "A", "compact")
		if exists(rotationMarker(root, "A")) {
			t.Fatal("the marker survived the compaction")
		}
		if line := promptLine(t, root, "A", 205000); !strings.Contains(line, "Prepare") {
			t.Fatalf("no prepare line after the compaction: %q", line)
		}
	})
}

// toolHook runs a PostToolUse hook command (`sync rotate --hook` or
// `sync edit-guard --hook`) and returns its stdout.
func toolHook(t *testing.T, sub, cwd, session, transcript, tool, filePath, command string) string {
	t.Helper()
	return sendHook(t, sub, "", cwd, session, transcript, tool, filePath, command)
}

// agentHook is toolHook for a call made by an agent inside the session.
func agentHook(t *testing.T, sub, cwd, session, transcript, tool, filePath, command string) string {
	t.Helper()
	return sendHook(t, sub, "agent-1", cwd, session, transcript, tool, filePath, command)
}

func sendHook(t *testing.T, sub, agent, cwd, session, transcript, tool, filePath, command string) string {
	t.Helper()
	in := map[string]any{"session_id": session, "cwd": cwd, "hook_event_name": "PostToolUse", "tool_name": tool,
		"tool_input": map[string]string{"file_path": filePath, "command": command}}
	if agent != "" {
		in["agent_id"] = agent
	}
	if transcript != "" {
		in["transcript_path"] = transcript
	}
	b, _ := json.Marshal(in)
	withHookStdin(t, string(b))
	out, errOut, err := run(t, "sync", sub, "--hook")
	if err != nil {
		t.Fatalf("sync %s failed: %v %s", sub, err, errOut)
	}
	return out
}

// hookContext returns the additionalContext of a hook answer, failing when
// the answer is not the expected object.
func hookContext(t *testing.T, out string) string {
	t.Helper()
	var obj struct {
		Hook struct {
			Event   string `json:"hookEventName"`
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &obj); err != nil || obj.Hook.Event != "PostToolUse" || strings.Count(out, "\n") != 1 {
		t.Fatalf("not a hook answer: %q (%v)", out, err)
	}
	return obj.Hook.Context
}

// rotation-phase-boundary S10, S11: the lines right after a tick.
func TestRotateHook(t *testing.T) {
	phaseFile := func(root string) string {
		return filepath.Join(root, "sdd", "changes", "demo", "phases", "01-p.md")
	}
	t.Run("last task of a phase", func(t *testing.T) { // S10
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		out := toolHook(t, "rotate", root, "A", transcriptOf(t, 220000), "Edit", phaseFile(root), "")
		line := hookContext(t, out)
		for _, want := range []string{"220k", "Phase p1", "`qrtx change handoff --change demo`", "give the user the prompt it prints for a fresh session, and stop."} {
			if !strings.Contains(line, want) {
				t.Fatalf("line lacks %q: %q", want, line)
			}
		}
		if got := promptLine(t, root, "A", 221000); got != "" {
			t.Fatalf("the next prompt repeated it: %q", got)
		}
		// the same through Write, with a relative path
		out = toolHook(t, "rotate", root, "W", transcriptOf(t, 220000), "Write", "sdd/changes/demo/phases/01-p.md", "")
		if !strings.Contains(hookContext(t, out), "Phase p1") {
			t.Fatalf("Write: %q", out)
		}
	})
	t.Run("qrtx change tick", func(t *testing.T) { // S10
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		out := toolHook(t, "edit-guard", root, "B", transcriptOf(t, 220000), "Bash", "", "qrtx change tick --change demo 1.3")
		if !strings.Contains(hookContext(t, out), "Phase p1") {
			t.Fatalf("tick: %q", out)
		}
		if got := promptLine(t, root, "B", 221000); got != "" {
			t.Fatalf("the next prompt repeated it: %q", got)
		}
		// another change named in the command
		if out := toolHook(t, "edit-guard", root, "C", transcriptOf(t, 220000), "Bash", "", "qrtx change tick --change other 1.3"); out != "" {
			t.Fatalf("another change: %q", out)
		}
	})
	t.Run("tick chained with a scripted edit", func(t *testing.T) { // S10
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		out := toolHook(t, "edit-guard", root, "D", transcriptOf(t, 220000), "Bash", "", "sed -i 's/a/b/' x.txt && qrtx change tick --change demo 1.3")
		if !strings.Contains(out, "Phase p1") {
			t.Fatalf("chained tick lost its line: %q", out)
		}
	})
	t.Run("ceiling and prepare", func(t *testing.T) { // S10
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{1, 1})
		out := toolHook(t, "rotate", root, "A", transcriptOf(t, 315000), "Edit", phaseFile(root), "")
		if line := hookContext(t, out); !strings.Contains(line, "315k") || !strings.Contains(line, "stop") || strings.Contains(line, "Prepare") {
			t.Fatalf("ceiling: %q", line)
		}
		if got := promptLine(t, root, "A", 316000); got != "" {
			t.Fatalf("the next prompt repeated the ceiling line: %q", got)
		}
		out = toolHook(t, "rotate", root, "B", transcriptOf(t, 205000), "Edit", phaseFile(root), "")
		if line := hookContext(t, out); !strings.Contains(line, "Prepare") {
			t.Fatalf("prepare: %q", line)
		}
		if got := promptLine(t, root, "B", 206000); got != "" {
			t.Fatalf("the prompt repeated the prepare line: %q", got)
		}
	})
	t.Run("source edit inside the project", func(t *testing.T) { // S1
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{1, 1})
		src := filepath.Join(root, "src", "core", "x.go")
		out := toolHook(t, "rotate", root, "A", transcriptOf(t, 205000), "Edit", src, "")
		if line := hookContext(t, out); !strings.Contains(line, "Prepare") {
			t.Fatalf("prepare: %q", line)
		}
		if out := toolHook(t, "rotate", root, "A", transcriptOf(t, 210000), "Edit", src, ""); out != "" {
			t.Fatalf("second edit: %q", out)
		}
		// the same through Write, with a relative path
		out = toolHook(t, "rotate", root, "W", transcriptOf(t, 205000), "Write", "README.md", "")
		if !strings.Contains(hookContext(t, out), "Prepare") {
			t.Fatalf("Write: %q", out)
		}
	})
	t.Run("source edit at the ceiling", func(t *testing.T) { // S3
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{1, 1})
		out := toolHook(t, "rotate", root, "A", transcriptOf(t, 315000), "Edit", filepath.Join(root, "x.go"), "")
		if line := hookContext(t, out); !strings.Contains(line, "315k") || !strings.Contains(line, "stop") {
			t.Fatalf("ceiling: %q", line)
		}
		if got := promptLine(t, root, "A", 316000); got != "" {
			t.Fatalf("the next prompt repeated the ceiling line: %q", got)
		}
	})
	t.Run("call made by an agent", func(t *testing.T) { // S2
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		src := filepath.Join(root, "x.go")
		for _, c := range []struct{ name, sub, tool, file, command string }{
			{"edit", "rotate", "Edit", src, ""},
			{"write", "rotate", "Write", phaseFile(root), ""},
			{"tick", "edit-guard", "Bash", "", "qrtx change tick --change demo 1.3"},
		} {
			transcript := transcriptOf(t, 220000)
			if out := agentHook(t, c.sub, root, c.name, transcript, c.tool, c.file, c.command); out != "" {
				t.Errorf("%s by an agent printed %q", c.name, out)
			}
			// the main conversation's next call still gets the line
			out := toolHook(t, c.sub, root, c.name, transcript, c.tool, c.file, c.command)
			if !strings.Contains(hookContext(t, out), "Phase p1") {
				t.Errorf("%s after an agent: %q", c.name, out)
			}
		}
	})
	t.Run("nothing to say", func(t *testing.T) { // S11
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		if _, _, err := run(t, "change", "new", "other"); err != nil {
			t.Fatal(err)
		}
		big := transcriptOf(t, 220000)
		silent := func(name, out string) {
			t.Helper()
			if out != "" {
				t.Errorf("%s: printed %q", name, out)
			}
		}
		silent("outside the root", toolHook(t, "rotate", root, "A", big, "Edit", filepath.Join(t.TempDir(), "a.txt"), ""))
		silent("outside the root, relative", toolHook(t, "rotate", root, "A", big, "Write", "../a.txt", ""))
		silent("archive", toolHook(t, "rotate", root, "A", big, "Edit", filepath.Join(root, "sdd", "changes", "archive", "demo", "x.md"), ""))
		silent("another change", toolHook(t, "rotate", root, "A", big, "Edit", filepath.Join(root, "sdd", "changes", "other", "change.sdd.md"), ""))
		silent("another tool", toolHook(t, "rotate", root, "A", big, "Read", phaseFile(root), ""))
		silent("no tick", toolHook(t, "edit-guard", root, "A", big, "Bash", "", "go test ./..."))
		silent("no line due", toolHook(t, "rotate", root, "A", transcriptOf(t, 100000), "Edit", phaseFile(root), ""))
		silent("no transcript", toolHook(t, "rotate", root, "A", "", "Edit", phaseFile(root), ""))
		silent("unreadable transcript", toolHook(t, "rotate", root, "A", filepath.Join(t.TempDir(), "none"), "Edit", phaseFile(root), ""))
		writeConfig(t, root, "session_rotate_at: [\n")
		silent("unreadable .sdd.yaml", toolHook(t, "rotate", root, "A", big, "Edit", phaseFile(root), ""))
		writeConfig(t, root, "")
		// the guard keeps its own answer
		out := toolHook(t, "edit-guard", root, "A", big, "Bash", "", "sed -i s/a/b/ x.txt")
		if !strings.Contains(hookContext(t, out), "edited a file by script") || strings.Contains(out, "Phase p1") {
			t.Errorf("edit guard changed: %q", out)
		}
		// outside a project
		outside := t.TempDir()
		t.Setenv(qrtx.EnvRepo, "")
		silent("outside a project", toolHook(t, "rotate", outside, "A", big, "Edit", filepath.Join(outside, "sdd", "changes", "demo", "phases", "01-p.md"), ""))
		if exists(filepath.Join(outside, ".sdd")) {
			t.Error("a state folder was made outside a project")
		}
	})
}

// benchProject makes a project on branch demo with a change demo that has a
// phase file, and a transcript whose last 512 KiB hold requests of 150k.
func benchProject(b *testing.B) (root, transcript string) {
	b.Helper()
	root, err := filepath.EvalSymlinks(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Setenv(qrtx.EnvRepo, root)
	for _, args := range [][]string{{"init", "-q", "-b", "demo"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			b.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if err := Run([]string{"change", "new", "demo"}, io.Discard, io.Discard); err != nil {
		b.Fatal(err)
	}
	dir := filepath.Join(root, "sdd", "changes", "demo")
	if err := os.MkdirAll(filepath.Join(dir, "phases"), 0o755); err != nil {
		b.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		body := fmt.Sprintf("- [x] %d.1 done\n- [ ] %d.2 open\n", i, i)
		if err := os.WriteFile(filepath.Join(dir, "phases", fmt.Sprintf("%02d-p.md", i)), []byte(body), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	var sb strings.Builder
	filler := `{"isSidechain":false,"type":"assistant","message":{"role":"assistant","model":"m","content":"` + strings.Repeat("x", 800) + `","usage":{"input_tokens":2,"cache_creation_input_tokens":98,"cache_read_input_tokens":149900,"output_tokens":7}}}` + "\n"
	for sb.Len() < 3*rotationTail/2 {
		sb.WriteString(filler)
	}
	transcript = filepath.Join(b.TempDir(), "t.jsonl")
	if err := os.WriteFile(transcript, []byte(sb.String()), 0o644); err != nil {
		b.Fatal(err)
	}
	return root, transcript
}

// BenchmarkRotationPrompt is what the prompt hook adds to every prompt: the
// transcript tail, the change, its phases and the decision.
func BenchmarkRotationPrompt(b *testing.B) {
	root, transcript := benchProject(b)
	hook := hookInput{SessionID: "bench", TranscriptPath: transcript}
	who := qrtx.SessionInfo{ID: "bench"}
	now := time.Now()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rotationAdvice(root, hook, who, now)
	}
}

// BenchmarkRotationTick is the hook after an Edit of a phase file of the
// change.
func BenchmarkRotationTick(b *testing.B) {
	root, transcript := benchProject(b)
	hook := hookInput{SessionID: "bench", Cwd: root, TranscriptPath: transcript, ToolName: "Edit"}
	hook.ToolInput.FilePath = filepath.Join(root, "sdd", "changes", "demo", "phases", "01-p.md")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = runRotate(hook, io.Discard)
	}
}

// BenchmarkRotationTickSkip is the hook after an Edit it leaves alone, here
// of an archived change.
func BenchmarkRotationTickSkip(b *testing.B) {
	root, transcript := benchProject(b)
	hook := hookInput{SessionID: "bench", Cwd: root, TranscriptPath: transcript, ToolName: "Edit"}
	hook.ToolInput.FilePath = filepath.Join(root, "sdd", "changes", "archive", "demo", "x.md")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = runRotate(hook, io.Discard)
	}
}

// promptLine runs the prompt hook of session at a transcript of tokens and
// returns the rotation line it printed ("" for none), failing when the output
// holds more than one.
func promptLine(t *testing.T, root, session string, tokens int) string {
	t.Helper()
	out := inboxHook(t, root, session, transcriptOf(t, tokens))
	if n := strings.Count(out, "qrtx: this session's context") + strings.Count(out, "qrtx: this conversation"); n > 1 {
		t.Fatalf("%d rotation lines at %d: %q", n, tokens, out)
	}
	_, line := advice(out)
	return line
}

func writeConfig(t *testing.T, root, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// handoff-toggle S4: with handoff_in_app on, the phase and ceiling lines end
// by pointing at the steps the handoff command lists; off (the default) they
// end by giving the user the prompt. The prepare line is the same in both.
func TestRotationHandoffInApp(t *testing.T) {
	const (
		inApp = "start the fresh session when its output lists the steps for that, otherwise give the user the prompt it prints, and stop."
		off   = "give the user the prompt it prints for a fresh session, and stop."
	)
	for _, on := range []bool{false, true} {
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		if on {
			writeConfig(t, root, "handoff_in_app: true\n")
		}
		want, other := off, inApp
		if on {
			want, other = inApp, off
		}
		phase := promptLine(t, root, "A", 210000)
		ceiling := promptLine(t, root, "B", 315000)
		for name, line := range map[string]string{"phase": phase, "ceiling": ceiling} {
			if !strings.Contains(line, want) || strings.Contains(line, other) || (!on && strings.Contains(line, "lists the steps")) {
				t.Errorf("on=%v %s line: %q", on, name, line)
			}
		}
		plain := rotationProject(t) // no phases: the prepare line, not the phase line
		if on {
			writeConfig(t, plain, "handoff_in_app: true\nsession_rotate_at_phase: 100000\n")
		} else {
			writeConfig(t, plain, "session_rotate_at_phase: 100000\n")
		}
		prep := promptLine(t, plain, "C", 205000)
		if !strings.Contains(prep, "Prepare the handoff now") || strings.Contains(prep, "lists the steps") {
			t.Errorf("on=%v prepare line: %q", on, prep)
		}
	}
}

// rotation-phase-boundary S1, S2, S4, S5, S9, S14, S15: the lines below the
// ceiling and the learned point.
func TestRotationAdviceDefaults(t *testing.T) {
	t.Run("ceiling follows the default point", func(t *testing.T) {
		root := rotationProject(t)
		if line := promptLine(t, root, "A", 300000); line != "" && !strings.Contains(line, "Prepare the handoff") {
			t.Fatalf("line below the ceiling: %q", line)
		}
		line := promptLine(t, root, "A", 315000)
		for _, want := range []string{"315k", "86%", "367k", "`qrtx change handoff --change demo`", "before the conversation is compacted", "give the user the prompt it prints for a fresh session, and stop."} {
			if !strings.Contains(line, want) {
				t.Fatalf("ceiling line lacks %q: %q", want, line)
			}
		}
		for _, body := range []string{"session_rotate_at: soon\n", "session_rotate_at: -1\n", "session_rotate_at: [1]\n", "session_rotate_at:\n  a: 1\n"} {
			writeConfig(t, root, body)
			if line := promptLine(t, root, body, 315000); !strings.Contains(line, "315k") {
				t.Errorf("%q: no ceiling line", body)
			}
		}
		writeConfig(t, root, "session_rotate_at: 120000\nsession_rotate_at_phase: off\n")
		if line := promptLine(t, root, "B", 121000); !strings.Contains(line, "121k") {
			t.Errorf("override 120000: %q", line)
		}
		for _, body := range []string{"session_rotate_at: off\n", "session_rotate_at: 0\n"} {
			writeConfig(t, root, body)
			if line := promptLine(t, root, "C"+body, 900000); line != "" {
				t.Errorf("%q: line %q", body, line)
			}
		}
	})

	t.Run("prepare line without phases", func(t *testing.T) {
		root := rotationProject(t)
		base := inboxHook(t, root, "A", "")
		for _, n := range []int{150000, 199000} {
			if out := inboxHook(t, root, "A", transcriptOf(t, n)); out != base {
				t.Fatalf("output changed at %d: %q", n, out)
			}
		}
		line := promptLine(t, root, "A", 205000)
		for _, want := range []string{"205k", "56%", "`qrtx change handoff --change demo`", "Notes", "carry on"} {
			if !strings.Contains(line, want) {
				t.Fatalf("prepare line lacks %q: %q", want, line)
			}
		}
		for _, n := range []int{250000, 300000} {
			if line := promptLine(t, root, "A", n); line != "" {
				t.Fatalf("line at %d: %q", n, line)
			}
		}
		if line := promptLine(t, root, "A", 315000); !strings.Contains(line, "315k") || strings.Contains(line, "Prepare") {
			t.Fatalf("ceiling line: %q", line)
		}
		// S14: the ceiling step already advised.
		if line := promptLine(t, root, "A", 325000); line != "" {
			t.Fatalf("line after the ceiling step: %q", line)
		}
	})

	t.Run("no change to pick", func(t *testing.T) {
		root := rotationProject(t)
		if _, _, err := run(t, "change", "new", "other"); err != nil {
			t.Fatal(err)
		}
		gitIn(t, root, "checkout", "-q", "-b", "zzz")
		for _, n := range []int{205000, 300000} {
			if line := promptLine(t, root, "A", n); line != "" {
				t.Fatalf("line at %d: %q", n, line)
			}
		}
		if line := promptLine(t, root, "A", 315000); !strings.Contains(line, "315k") || !strings.Contains(line, "fresh session") {
			t.Fatalf("ceiling line: %q", line)
		}
	})

	t.Run("phase limit setting", func(t *testing.T) {
		root := rotationProject(t)
		for i, body := range []string{"session_rotate_at_phase: off\n", "session_rotate_at_phase: 0\n"} {
			writeConfig(t, root, body)
			if line := promptLine(t, root, fmt.Sprint("off", i), 250000); line != "" {
				t.Errorf("%q: line %q", body, line)
			}
			if line := promptLine(t, root, fmt.Sprint("off", i), 315000); !strings.Contains(line, "315k") {
				t.Errorf("%q: no ceiling line", body)
			}
		}
		writeConfig(t, root, "session_rotate_at_phase: 150000\n")
		if line := promptLine(t, root, "n", 151000); !strings.Contains(line, "Prepare") {
			t.Errorf("150000: %q", line)
		}
		writeConfig(t, root, "session_rotate_at_phase: 400000\n")
		if line := promptLine(t, root, "above", 250000); line != "" {
			t.Errorf("limit above the ceiling: %q", line)
		}
		if line := promptLine(t, root, "above", 315000); !strings.Contains(line, "315k") {
			t.Errorf("limit above the ceiling: no ceiling line")
		}
	})

	t.Run("learned point", func(t *testing.T) {
		root := rotationProject(t)
		for _, n := range []int{352000, 355000, 359000} {
			if err := qrtx.RecordCompactPoint(root, "m", n); err != nil {
				t.Fatal(err)
			}
		}
		at := func(session string, tokens int, model string) string {
			out := inboxHook(t, root, session, transcriptWith(t, tokens, model, time.Time{}))
			_, line := advice(out)
			return line
		}
		if line := at("A", 301000, "m"); strings.Contains(line, "compacted") || strings.Contains(line, "stop") {
			t.Fatalf("ceiling line below 302k: %q", line)
		}
		if line := at("A", 303000, "m"); !strings.Contains(line, "355k") || !strings.Contains(line, "stop") {
			t.Fatalf("ceiling line at 303k: %q", line)
		}
		// another model keeps the default point
		if line := at("B", 303000, "other"); strings.Contains(line, "stop") {
			t.Fatalf("other model: %q", line)
		}
	})

	t.Run("marker of the earlier version", func(t *testing.T) {
		root := rotationProject(t)
		writeConfig(t, root, "session_rotate_at: 300000\n")
		who := "old"
		dir, err := qrtx.EnsureStateDir(root)
		if err != nil {
			t.Fatal(err)
		}
		marker := rotationMarker(root, who)
		if filepath.Dir(marker) != dir {
			t.Fatal("marker outside the state folder")
		}
		if err := os.WriteFile(marker, []byte("300000\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if line := promptLine(t, root, who, 320000); line != "" {
			t.Fatalf("the earlier marker did not silence the step: %q", line)
		}
	})
}

// phasedDemo rewrites the tasks of change demo as phases, each with the given
// number of ticked and open tasks, and returns nothing.
func phasedDemo(t *testing.T, root string, phases ...[2]int) {
	t.Helper()
	dir := filepath.Join(root, "sdd", "changes", "demo")
	path := filepath.Join(dir, "change.sdd.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "phases"), 0o755); err != nil {
		t.Fatal(err)
	}
	var tasks strings.Builder
	for i, p := range phases {
		file := fmt.Sprintf("phases/%02d-p.md", i+1)
		tasks.WriteString(fmt.Sprintf("### Phase p%d\n{: id=\"phase-%02d\" status=\"accepted\" file=%q}\n\n", i+1, i+1, file))
		var body strings.Builder
		for k := 0; k < p[0]+p[1]; k++ {
			box := " "
			if k < p[0] {
				box = "x"
			}
			body.WriteString(fmt.Sprintf("- [%s] %d.%d task\n", box, i+1, k+1))
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	head, rest, ok := strings.Cut(string(raw), "## Tasks\n")
	if !ok {
		t.Fatalf("no Tasks section in %s", path)
	}
	tail := ""
	if i := strings.Index(rest, "\n## "); i >= 0 {
		tail = rest[i:]
	}
	text := head + "## Tasks\n\n" + tasks.String() + tail
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// rotation-phase-boundary S6, S7, S8, S14, S15: the phase line and the
// boundary read from the plan.
func TestRotationPhase(t *testing.T) {
	t.Run("boundary layouts", func(t *testing.T) {
		root := rotationProject(t)
		check := func(want qrtx.PhaseBoundary, phases ...[2]int) {
			t.Helper()
			phasedDemo(t, root, phases...)
			got := qrtx.RotationBoundary(root, "demo")
			if got.Phased != want.Phased || got.Finished != want.Finished || got.AtBoundary != want.AtBoundary || got.LastFinished != want.LastFinished {
				t.Errorf("%v: %+v, want %+v", phases, got, want)
			}
		}
		check(qrtx.PhaseBoundary{Phased: true, Finished: 1, LastFinished: "Phase p1", AtBoundary: true}, [2]int{3, 0}, [2]int{0, 2})
		check(qrtx.PhaseBoundary{Phased: true, Finished: 1, LastFinished: "Phase p1"}, [2]int{3, 0}, [2]int{1, 2}) // S7: one task ticked
		check(qrtx.PhaseBoundary{Phased: true, Finished: 2, LastFinished: "Phase p2"}, [2]int{3, 0}, [2]int{2, 0}) // every phase ticked
		check(qrtx.PhaseBoundary{Phased: true, Finished: 2, LastFinished: "Phase p2", AtBoundary: true}, [2]int{3, 0}, [2]int{2, 0}, [2]int{0, 1})
		check(qrtx.PhaseBoundary{Phased: true}, [2]int{0, 3}, [2]int{0, 2}) // nothing finished
		check(qrtx.PhaseBoundary{}, [2]int{3, 0})                           // one phase
		check(qrtx.PhaseBoundary{}, [2]int{3, 0}, [2]int{0, 0})             // S15: a phase file without a checkbox
		// S15: a phase file that does not exist
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		if err := os.Remove(filepath.Join(root, "sdd", "changes", "demo", "phases", "02-p.md")); err != nil {
			t.Fatal(err)
		}
		if got := qrtx.RotationBoundary(root, "demo"); got.Phased || got.AtBoundary {
			t.Errorf("missing phase file: %+v", got)
		}
		if got := qrtx.RotationBoundary(root, "nope"); got.Phased {
			t.Errorf("no change: %+v", got)
		}
	})

	t.Run("phase line once, then prepare", func(t *testing.T) { // S6
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		line := promptLine(t, root, "A", 210000)
		for _, want := range []string{"210k", "57%", "Phase p1", "`qrtx change handoff --change demo`", "give the user the prompt it prints for a fresh session, and stop."} {
			if !strings.Contains(line, want) {
				t.Fatalf("phase line lacks %q: %q", want, line)
			}
		}
		if line := promptLine(t, root, "A", 215000); line != "" {
			t.Fatalf("second line: %q", line)
		}
		if line := promptLine(t, root, "A", 260000); line != "" {
			t.Fatalf("prepare line after the phase line: %q", line)
		}
	})

	t.Run("boundary seen below the limit", func(t *testing.T) { // S7
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		if line := promptLine(t, root, "A", 150000); line != "" {
			t.Fatalf("line at 150k: %q", line)
		}
		if line := promptLine(t, root, "A", 205000); !strings.Contains(line, "Prepare") || strings.Contains(line, "lists the steps") {
			t.Fatalf("want the prepare line, unchanged: %q", line)
		}
		phasedDemo(t, root, [2]int{3, 0}, [2]int{2, 1}, [2]int{0, 1})
		if line := promptLine(t, root, "A", 215000); line != "" {
			t.Fatalf("line at the first task of phase 02 done: %q", line)
		}
		phasedDemo(t, root, [2]int{3, 0}, [2]int{2, 0}, [2]int{0, 1})
		if line := promptLine(t, root, "A", 230000); !strings.Contains(line, "Phase p2") {
			t.Fatalf("want the phase line naming phase 02: %q", line)
		}
		// one task ticked in the open phase: no phase line, in a fresh session
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		phasedDemo(t, root, [2]int{3, 0}, [2]int{1, 2})
		if line := promptLine(t, root, "B", 250000); !strings.Contains(line, "Prepare") {
			t.Fatalf("mid-phase: %q", line)
		}
		phasedDemo(t, root, [2]int{3, 0}, [2]int{2, 0})
		if line := promptLine(t, root, "C", 250000); !strings.Contains(line, "Prepare") {
			t.Fatalf("every phase ticked: %q", line)
		}
	})

	t.Run("session starts after a finished phase", func(t *testing.T) { // S8
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		if line := promptLine(t, root, "A", 80000); line != "" {
			t.Fatalf("line at 80k: %q", line)
		}
		if line := promptLine(t, root, "A", 205000); !strings.Contains(line, "Prepare") {
			t.Fatalf("want the prepare line: %q", line)
		}
	})

	t.Run("one line per call", func(t *testing.T) { // S14
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		line := promptLine(t, root, "A", 320000)
		if !strings.Contains(line, "320k") || strings.Contains(line, "Phase p1") {
			t.Fatalf("want the ceiling line: %q", line)
		}
		if line := promptLine(t, root, "A", 325000); line != "" {
			t.Fatalf("line after the ceiling step: %q", line)
		}
		if line := promptLine(t, root, "B", 240000); !strings.Contains(line, "Phase p1") {
			t.Fatalf("want the phase line: %q", line)
		}
	})

	t.Run("broken plans and the earlier marker", func(t *testing.T) { // S15
		root := rotationProject(t)
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		if err := os.Remove(filepath.Join(root, "sdd", "changes", "demo", "phases", "02-p.md")); err != nil {
			t.Fatal(err)
		}
		if line := promptLine(t, root, "A", 250000); !strings.Contains(line, "Prepare") {
			t.Fatalf("a missing phase file still gives the prepare line: %q", line)
		}
		phasedDemo(t, root, [2]int{3, 0}, [2]int{0, 2})
		writeConfig(t, root, "session_rotate_at: 300000\n")
		marker := rotationMarker(root, "old")
		if _, err := qrtx.EnsureStateDir(root); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(marker, []byte("300000\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if line := promptLine(t, root, "old", 250000); !strings.Contains(line, "Phase p1") {
			t.Fatalf("phase line at 250k: %q", line)
		}
		raw, _ := os.ReadFile(marker)
		if st := qrtx.ParseRotationState(string(raw)); st.Phase != 1 || st.Step != 0 {
			t.Fatalf("marker not rewritten: %q", raw)
		}
	})
}
