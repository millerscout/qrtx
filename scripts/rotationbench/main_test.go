package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixture builds a transcript: for each size an assistant request of that
// context, then a user prompt. The first request also edits a file of a
// change, and a compact_boundary follows the request at compactAfter.
func fixture(prefix string, sizes []int, compactAfter int) string {
	var b strings.Builder
	ts := func(i int) string { return fmt.Sprintf("2026-12-10T10:%02d:00Z", i%60) }
	for i, n := range sizes {
		tool := ""
		if i == 0 {
			tool = `,{"type":"tool_use","id":"` + prefix + `-t","name":"Edit","input":{"file_path":"/p/sdd/changes/demo/change.sdd.md"}}`
		}
		fmt.Fprintf(&b, `{"type":"assistant","uuid":"%s-a%d","timestamp":"%s","isSidechain":false,"message":{"content":[{"type":"text","text":"ok"}%s],"usage":{"input_tokens":2,"cache_creation_input_tokens":98,"cache_read_input_tokens":%d}}}`+"\n", prefix, i, ts(i), tool, n-100)
		// a sidechain request must not move the size
		fmt.Fprintf(&b, `{"type":"assistant","uuid":"%s-s%d","timestamp":"%s","isSidechain":true,"message":{"usage":{"input_tokens":1,"cache_read_input_tokens":999999}}}`+"\n", prefix, i, ts(i))
		fmt.Fprintf(&b, `{"type":"user","uuid":"%s-u%d","timestamp":"%s","isSidechain":false,"message":{"content":"next %d"}}`+"\n", prefix, i, ts(i), i)
		fmt.Fprintf(&b, `{"type":"user","uuid":"%s-r%d","timestamp":"%s","isSidechain":false,"message":{"content":[{"type":"tool_result","tool_use_id":"x","content":"r"}]}}`+"\n", prefix, i, ts(i))
		if i == 0 {
			b.WriteString("this line is not json\n")
		}
		if n == compactAfter {
			fmt.Fprintf(&b, `{"type":"system","subtype":"compact_boundary","uuid":"%s-c","timestamp":"%s","compactMetadata":{"trigger":"auto","preTokens":%d}}`+"\n", prefix, ts(i), n)
		}
	}
	return b.String()
}

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func digest(t *testing.T, dir string) map[string][32]byte {
	t.Helper()
	out := map[string][32]byte{}
	paths, _ := filepath.Glob(filepath.Join(dir, "*", "*.jsonl"))
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[p] = sha256.Sum256(raw)
	}
	return out
}

func runBench(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return out.String(), errOut.String(), code
}

// row returns the numbers of the table row that starts with name.
func row(t *testing.T, out, name string) []string {
	t.Helper()
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) == 7 && f[0] == name {
			return f[1:]
		}
	}
	t.Fatalf("no %q row in:\n%s", name, out)
	return nil
}

// rotation-phase-boundary S18: the replay of two fixture transcripts.
func TestRotationBench(t *testing.T) {
	big := fixture("big", []int{30000, 95000, 100000, 150000, 200000, 250000, 300000, 350000, 380000}, 380000) +
		fixture("after", []int{60000}, 0)
	dir := writeTree(t, map[string]string{
		"proj-a/big.jsonl": strings.ReplaceAll(big, `"after-`, `"big2-`),
		// the first line of a real transcript often has no time
		"proj-a/small.jsonl": `{"type":"derived-from","v":1}` + "\n" + fixture("small", []int{50000, 85000}, 0),
		"proj-b/other.jsonl": fixture("other", []int{50000}, 0),
	})
	before := digest(t, dir)
	out, errOut, code := runBench(t, "--dir", dir, "--match", "proj-a")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	// columns: stop lines, prepare lines, sessions without a line, "<n> of <m>"
	if got := strings.Join(row(t, out, "earlier"), " "); got != "6 0 1 1 of 1" {
		t.Errorf("earlier rule row %q\n%s", got, out)
	}
	if got := strings.Join(row(t, out, "new"), " "); got != "1 1 1 1 of 1" {
		t.Errorf("new rule row %q\n%s", got, out)
	}
	if !strings.Contains(out, "Phase lines are not replayed") || !strings.Contains(out, "2 sessions, 1 automatic compactions") {
		t.Errorf("notes missing:\n%s", out)
	}
	// --learn follows the session's own compaction: still one handoff asked.
	if out, _, _ := runBench(t, "--dir", dir, "--match", "proj-a", "--learn"); strings.Join(row(t, out, "new"), " ") != "1 1 1 1 of 1" {
		t.Errorf("--learn:\n%s", out)
	}
	// --since leaves out sessions that start earlier, judged by the first
	// entry that has a time
	if out, _, _ := runBench(t, "--dir", dir, "--since", "2026-12-11"); !strings.Contains(out, "no transcripts") {
		t.Errorf("--since:\n%s", out)
	}
	if out, _, _ := runBench(t, "--dir", dir, "--match", "proj-a", "--since", "2026-12-01"); !strings.Contains(out, "2 sessions") {
		t.Errorf("--since before the sessions:\n%s", out)
	}
	for p, sum := range digest(t, dir) {
		if before[p] != sum {
			t.Errorf("%s was changed", p)
		}
	}
}

// A prompt after a compaction is replayed at the size of the new context, not
// the size before the compaction: no line for it.
func TestRotationBenchResetsAtCompaction(t *testing.T) {
	body := `{"type":"assistant","uuid":"a1","timestamp":"2026-12-10T10:00:00Z","isSidechain":false,"message":{"content":[{"type":"tool_use","id":"t1","name":"Edit","input":{"file_path":"/p/sdd/changes/demo/change.sdd.md"}}],"usage":{"input_tokens":2,"cache_creation_input_tokens":98,"cache_read_input_tokens":379900}}}` + "\n" +
		`{"type":"system","subtype":"compact_boundary","uuid":"c1","timestamp":"2026-12-10T10:01:00Z","compactMetadata":{"trigger":"auto","preTokens":380000}}` + "\n" +
		`{"type":"user","uuid":"u1","timestamp":"2026-12-10T10:02:00Z","isSidechain":false,"message":{"content":"after the compaction"}}` + "\n"
	dir := writeTree(t, map[string]string{"proj-a/c.jsonl": body})
	out, errOut, code := runBench(t, "--dir", dir)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	// earlier: the only prompt is after the compaction, so no line at all.
	if got := strings.Join(row(t, out, "earlier"), " "); got != "0 0 1 0 of 1" {
		t.Errorf("earlier row %q\n%s", got, out)
	}
	// new: one stop line at the tick before the compaction, none for the prompt.
	if got := strings.Join(row(t, out, "new"), " "); got != "1 0 0 1 of 1" {
		t.Errorf("new row %q\n%s", got, out)
	}
}

// --learn takes no point from a compaction of an idle session, which still
// counts as a compaction.
func TestLearnSkipsIdle(t *testing.T) {
	request := func(id, clock string) string {
		return `{"type":"assistant","uuid":"` + id + `","timestamp":"2026-12-10T` + clock + `Z","isSidechain":false,"message":{"content":[{"type":"tool_use","id":"t-` + id + `","name":"Edit","input":{"file_path":"/p/sdd/changes/demo/change.sdd.md"}}],"usage":{"input_tokens":2,"cache_creation_input_tokens":98,"cache_read_input_tokens":199900}}}` + "\n"
	}
	for name, tc := range map[string]struct{ boundary, want string }{
		"50 minutes later": {"10:50:00", "0 0 1 0 of 1"},
		"49 minutes later": {"10:49:00", "1 0 0 0 of 1"},
	} {
		body := request("a1", "10:00:00") +
			`{"type":"system","subtype":"compact_boundary","uuid":"c1","timestamp":"2026-12-10T` + tc.boundary + `Z","compactMetadata":{"trigger":"auto","preTokens":200000}}` + "\n" +
			request("a2", "10:51:00")
		dir := writeTree(t, map[string]string{"proj-a/c.jsonl": body})
		out, errOut, code := runBench(t, "--dir", dir, "--learn")
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", name, code, errOut)
		}
		if got := strings.Join(row(t, out, "new"), " "); got != tc.want {
			t.Errorf("%s: new row %q, want %q\n%s", name, got, tc.want, out)
		}
	}
}

func TestRotationBenchNoTranscripts(t *testing.T) {
	for name, dir := range map[string]string{"empty": t.TempDir(), "missing": filepath.Join(t.TempDir(), "none")} {
		out, _, code := runBench(t, "--dir", dir)
		if code != 0 || strings.TrimSpace(out) != "no transcripts" {
			t.Errorf("%s: exit %d, %q", name, code, out)
		}
	}
	if _, _, code := runBench(t, "--dir", t.TempDir(), "--since", "soon"); code != 2 {
		t.Errorf("bad --since: exit %d", code)
	}
}

// lean-build-sessions S4: an edit of a source file gives the new rule its
// line before the next tick; an edit under the archive does not.
func TestRotationBenchSourceEdit(t *testing.T) {
	edit := func(id, path string, size int) string {
		return fmt.Sprintf(`{"type":"assistant","uuid":"%s","timestamp":"2026-12-10T10:00:00Z","isSidechain":false,"message":{"content":[{"type":"tool_use","id":"t-%s","name":"Edit","input":{"file_path":"%s"}}],"usage":{"input_tokens":2,"cache_creation_input_tokens":98,"cache_read_input_tokens":%d}}}`+"\n", id, id, path, size-100)
	}
	work := func(prefix string) string { return edit(prefix+"-plan", "/p/sdd/changes/demo/change.sdd.md", 50000) }
	for name, tc := range map[string]struct {
		body string
		want string
	}{
		"source":  {work("s") + edit("s2", "/p/src/core/x.go", 220000), "0 1 0 0 of 0"},
		"archive": {work("a") + edit("a2", "/p/sdd/changes/archive/demo/x.md", 220000), "0 0 1 0 of 0"},
	} {
		out, errOut, code := runBench(t, "--dir", writeTree(t, map[string]string{"proj-a/c.jsonl": tc.body}))
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", name, code, errOut)
		}
		if got := strings.Join(row(t, out, "new"), " "); got != tc.want {
			t.Errorf("%s: new row %q\n%s", name, got, out)
		}
		if got := strings.Join(row(t, out, "earlier"), " "); got != "0 0 1 0 of 0" {
			t.Errorf("%s: earlier row %q\n%s", name, got, out)
		}
	}
}
