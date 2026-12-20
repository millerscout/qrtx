package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core/testroot"
)

// line builders for fixture transcripts, in the shape Claude Code stores.

func toolUse(ts, id, name, command string) string {
	input := map[string]string{}
	if command != "" {
		input["command"] = command
	}
	block := map[string]any{"type": "tool_use", "name": name, "input": input}
	if id != "" {
		block["id"] = id
	}
	b, _ := json.Marshal(map[string]any{
		"type":      "assistant",
		"timestamp": ts,
		"message":   map[string]any{"role": "assistant", "content": []any{block}},
	})
	return string(b)
}

// reminder returns the two attachment lines Claude Code stores for one hook
// answer: hook_success with the hook's stdout, and hook_additional_context.
func reminder(ts, toolUseID string) string {
	text := reminderPrefix + " (sed -i, perl -pi, a python or shell heredoc)."
	stdout, _ := json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName": "PostToolUse", "additionalContext": text,
	}})
	success, _ := json.Marshal(map[string]any{
		"type": "attachment", "uuid": toolUseID + "-a", "timestamp": ts,
		"attachment": map[string]any{
			"type": "hook_success", "hookName": "PostToolUse:Bash", "hookEvent": "PostToolUse",
			"toolUseID": toolUseID, "stdout": string(stdout) + "\n", "command": "qrtx sync edit-guard --hook",
		},
	})
	context, _ := json.Marshal(map[string]any{
		"type": "attachment", "uuid": toolUseID + "-b", "timestamp": ts,
		"attachment": map[string]any{
			"type": "hook_additional_context", "hookEvent": "PostToolUse",
			"toolUseID": toolUseID, "content": []string{text},
		},
	})
	return string(success) + "\n" + string(context)
}

// fileAttachment quotes the reminder text in an attached file, as when a
// session @-mentions sync.go.
func fileAttachment(ts string) string {
	b, _ := json.Marshal(map[string]any{
		"type": "attachment", "uuid": "file-1", "timestamp": ts,
		"attachment": map[string]any{"type": "file", "filename": "sync.go", "content": `text := "` + reminderPrefix + `"`},
	})
	return string(b)
}

// toolResult carries the reminder text inside a tool result, as in a session
// that read sync.go.
func toolResult(ts string) string {
	b, _ := json.Marshal(map[string]any{
		"type":      "user",
		"timestamp": ts,
		"message": map[string]any{"role": "user", "content": []any{map[string]any{
			"type": "tool_result", "tool_use_id": "toolu_x", "content": `text := "` + reminderPrefix + `"`,
		}}},
	})
	return string(b)
}

func writeTranscript(t *testing.T, dir, rel string, lines ...string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func runCount(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return out.String(), errb.String(), code
}

func mustContain(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("output lacks %q:\n%s", w, out)
		}
	}
}

func mustLack(t *testing.T, out string, bad ...string) {
	t.Helper()
	for _, w := range bad {
		if strings.Contains(out, w) {
			t.Errorf("output has %q:\n%s", w, out)
		}
	}
}

const proj = "-Users-x-projects-leadhype"

// S1, S3, S6: counts on each side of the default split, the split's source,
// reminders after it and the per-day table.
func TestBeforeAfter(t *testing.T) {
	dir := t.TempDir()
	writeTranscript(t, dir, proj+"/a.jsonl",
		toolUse("2026-12-10T09:00:00Z", "toolu_1", "Edit", ""),
		toolUse("2026-12-11T09:00:00Z", "toolu_2", "Bash", "sed -i 's/a/b/' f.go"),
		toolUse("2026-12-11T10:00:00Z", "toolu_3", "Bash", "ls -la"),
		reminder("2026-12-19T17:40:33.502Z", "u1"),
		toolUse("2026-12-20T09:00:00Z", "toolu_4", "Write", ""),
	)
	out, errs, code := runCount(t, "--dir", dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustContain(t, out,
		"split: 2026-12-19T17:40:33Z (first edit-guard reminder)",
		"before: tool 1  scripted 1  (50% scripted)",
		"after:  tool 1  scripted 0  (0% scripted)",
		"reminders after the split in matching folders: 1",
		"2026-12-10  tool 1  scripted 0  (0% scripted)",
		"2026-12-11  tool 0  scripted 1  (100% scripted)",
		"2026-12-20  tool 1  scripted 0  (0% scripted)",
	)
}

// S6: a side with no edits prints 0%, not an error.
func TestEmptySide(t *testing.T) {
	dir := t.TempDir()
	writeTranscript(t, dir, proj+"/a.jsonl",
		toolUse("2026-12-10T09:00:00Z", "toolu_1", "Edit", ""),
		toolUse("2026-12-12T09:00:00Z", "toolu_2", "Bash", "python3 - <<'EOF'\nopen('x','w')\nEOF"),
	)
	out, errs, code := runCount(t, "--dir", dir, "--split", "2026-12-15")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustContain(t, out,
		"split: 2026-12-15T00:00:00Z (--split)",
		"before: tool 1  scripted 1  (50% scripted)",
		"after:  tool 0  scripted 0  (0% scripted)",
		"2026-12-10", "2026-12-12",
	)
}

// S2: other projects, skipped paths and lines before --since are not counted.
func TestSkipped(t *testing.T) {
	dir := t.TempDir()
	writeTranscript(t, dir, "-Users-x-projects-other/a.jsonl",
		toolUse("2026-12-10T09:00:00Z", "toolu_1", "Edit", ""))
	writeTranscript(t, dir, proj+"-planning-bench/a.jsonl",
		toolUse("2026-12-10T09:00:00Z", "toolu_2", "Edit", ""))
	writeTranscript(t, dir, proj+"-scratchpad/a.jsonl",
		toolUse("2026-12-10T09:00:00Z", "toolu_3", "Edit", ""))
	writeTranscript(t, dir, proj+"/a.jsonl",
		toolUse("2026-12-01T09:00:00Z", "toolu_4", "Edit", ""),
		toolUse("2026-12-10T09:00:00Z", "toolu_5", "Bash", "cat > notes.md <<'EOF'\nx\nEOF"))
	out, errs, code := runCount(t, "--dir", dir, "--split", "2026-12-15")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustContain(t, out, "before: tool 0  scripted 1  (100% scripted)")
	out, _, _ = runCount(t, "--dir", dir, "--split", "2026-12-15", "--match", "other")
	mustContain(t, out, "before: tool 1  scripted 0  (0% scripted)")
}

// S4: no reminder and no --split.
func TestNoSplit(t *testing.T) {
	dir := t.TempDir()
	writeTranscript(t, dir, proj+"/a.jsonl", toolUse("2026-12-10T09:00:00Z", "toolu_1", "Edit", ""))
	_, errs, code := runCount(t, "--dir", dir)
	if code != 2 || !strings.Contains(errs, "--split") {
		t.Fatalf("exit %d, stderr %q", code, errs)
	}
}

// S5, S13: an id seen in two files counts once; blocks with no id always count.
func TestDedup(t *testing.T) {
	dir := t.TempDir()
	edit := toolUse("2026-12-10T09:00:00Z", "toolu_1", "Edit", "")
	noID := toolUse("2026-12-10T10:00:00Z", "", "Edit", "")
	writeTranscript(t, dir, proj+"/a.jsonl", edit, noID)
	writeTranscript(t, dir, proj+"/b.jsonl", edit, noID)
	out, errs, code := runCount(t, "--dir", dir, "--split", "2026-12-15")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustContain(t, out, "before: tool 3  scripted 0")
}

// S7: a malformed line is skipped; a missing folder or a bad time fails.
func TestBadInput(t *testing.T) {
	dir := t.TempDir()
	writeTranscript(t, dir, proj+"/a.jsonl",
		`{"type":"assistant","timestamp":`,
		"not json at all",
		toolUse("2026-12-10T09:00:00Z", "toolu_1", "Edit", ""))
	out, errs, code := runCount(t, "--dir", dir, "--split", "2026-12-15")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustContain(t, out, "before: tool 1  scripted 0")

	missing := filepath.Join(dir, "nope")
	if _, errs, code := runCount(t, "--dir", missing, "--split", "2026-12-15"); code != 2 || !strings.Contains(errs, missing) {
		t.Fatalf("missing dir: exit %d, stderr %q", code, errs)
	}
	if _, errs, code := runCount(t, "--dir", dir, "--split", "yesterday"); code != 2 || !strings.Contains(errs, "--split") {
		t.Fatalf("bad split: exit %d, stderr %q", code, errs)
	}
	if _, errs, code := runCount(t, "--dir", dir, "--since", "soon"); code != 2 || !strings.Contains(errs, "--since") {
		t.Fatalf("bad since: exit %d, stderr %q", code, errs)
	}
	if _, _, code := runCount(t, "--nope"); code != 2 {
		t.Fatalf("unknown flag: exit %d", code)
	}
}

// S8: the run leaves every fixture file as it was.
func TestReadOnly(t *testing.T) {
	dir := t.TempDir()
	writeTranscript(t, dir, proj+"/a.jsonl",
		toolUse("2026-12-10T09:00:00Z", "toolu_1", "Edit", ""),
		reminder("2026-12-19T17:40:33Z", "u1"))
	writeTranscript(t, dir, proj+"/s1/subagents/agent-1.jsonl",
		toolUse("2026-12-10T09:00:00Z", "toolu_2", "Edit", ""))
	old := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	type snap struct {
		data []byte
		mod  time.Time
	}
	before := map[string]snap{}
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(p)
		before[p] = snap{b, old}
		return nil
	})
	if _, errs, code := runCount(t, "--dir", dir, "--subagents"); code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	n := 0
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		n++
		b, _ := os.ReadFile(p)
		s, ok := before[p]
		if !ok || !bytes.Equal(b, s.data) || !info.ModTime().Equal(s.mod) {
			t.Errorf("%s changed", p)
		}
		return nil
	})
	if n != len(before) {
		t.Errorf("%d files after the run, %d before", n, len(before))
	}
}

// S9: the prefix the script looks for is still what the hook prints.
func TestReminderPrefixInHook(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(testroot.Dir(t), "src", "core", "cli", "sync.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), reminderPrefix) {
		t.Fatalf("src/core/cli/sync.go no longer contains the reminder prefix %q; update reminderPrefix", reminderPrefix)
	}
}

// S10: subagent transcripts count only with --subagents.
func TestSubagents(t *testing.T) {
	dir := t.TempDir()
	writeTranscript(t, dir, proj+"/s1.jsonl", toolUse("2026-12-10T09:00:00Z", "toolu_1", "Edit", ""))
	writeTranscript(t, dir, proj+"/s1/subagents/agent-1.jsonl",
		toolUse("2026-12-10T09:30:00Z", "toolu_2", "Bash", "sed -i 's/a/b/' f.go"),
		toolUse("2026-12-10T09:00:00Z", "toolu_1", "Edit", ""))
	out, errs, code := runCount(t, "--dir", dir, "--split", "2026-12-15")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustContain(t, out, "before: tool 1  scripted 0", "main transcripts only")
	out, _, _ = runCount(t, "--dir", dir, "--split", "2026-12-15", "--subagents")
	mustContain(t, out, "before: tool 1  scripted 1", "subagent transcripts included")
}

// S11: the reminder text outside an attachment sets no split and is not a
// reminder.
func TestReminderTextElsewhere(t *testing.T) {
	dir := t.TempDir()
	writeTranscript(t, dir, proj+"/a.jsonl",
		toolResult("2026-12-18T09:00:00Z"),
		fileAttachment("2026-12-18T09:30:00Z"),
		toolUse("2026-12-18T10:00:00Z", "toolu_1", "Edit", ""),
		reminder("2026-12-19T17:40:33Z", "u1"),
		toolResult("2026-12-20T09:00:00Z"),
		fileAttachment("2026-12-20T09:30:00Z"))
	out, errs, code := runCount(t, "--dir", dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustContain(t, out, "split: 2026-12-19T17:40:33Z", "before: tool 1", "reminders after the split in matching folders: 1")
	mustLack(t, out, "2026-12-18T09:00:00Z", "2026-12-18T09:30:00Z")
}

// F1: a --dir whose own path holds a skipped part still counts; F3: a file
// that cannot be read is reported and the rest counts.
func TestDirUnderScratchpadAndUnreadable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "scratchpad", "projects")
	writeTranscript(t, dir, proj+"/a.jsonl", toolUse("2026-12-10T09:00:00Z", "toolu_1", "Edit", ""))
	writeTranscript(t, dir, proj+"/b.jsonl", toolUse("2026-12-10T09:00:00Z", "toolu_2", "Edit", ""))
	if err := os.Chmod(filepath.Join(dir, proj, "b.jsonl"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, proj, "b.jsonl"), 0o600) })
	want := "before: tool 1  scripted 0"
	unreadable := true
	if f, err := os.Open(filepath.Join(dir, proj, "b.jsonl")); err == nil {
		f.Close() // root or Windows can still read it
		want, unreadable = "before: tool 2  scripted 0", false
	}
	out, errs, code := runCount(t, "--dir", dir, "--split", "2026-12-15")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustContain(t, out, want)
	if unreadable && !strings.Contains(errs, "b.jsonl") {
		t.Errorf("stderr does not name the unreadable file: %q", errs)
	}
}

// S12: --split with an offset is compared as an instant.
func TestSplitOffset(t *testing.T) {
	dir := t.TempDir()
	writeTranscript(t, dir, proj+"/a.jsonl",
		toolUse("2026-12-19T16:59:00Z", "toolu_1", "Edit", ""),
		toolUse("2026-12-19T17:30:00Z", "toolu_2", "Bash", "sed -i 's/a/b/' f.go"))
	out, errs, code := runCount(t, "--dir", dir, "--split", "2026-12-19T19:00:00+02:00")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustContain(t, out,
		"split: 2026-12-19T17:00:00Z (--split)",
		"before: tool 1  scripted 0",
		"after:  tool 0  scripted 1")
}

// The default --dir follows CLAUDE_CONFIG_DIR.
func TestDefaultDir(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	writeTranscript(t, filepath.Join(cfg, "projects"), proj+"/a.jsonl",
		toolUse("2026-12-10T09:00:00Z", "toolu_1", "Edit", ""))
	out, errs, code := runCount(t, "--split", "2026-12-15")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errs)
	}
	mustContain(t, out, filepath.Join(cfg, "projects"), "before: tool 1  scripted 0")
}
