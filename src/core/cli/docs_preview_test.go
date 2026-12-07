package cli

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const previewTestSpec = `{"id":"flow","title":"Flow","nodes":[{"id":"a","label":"A","role":"user"},{"id":"b","label":"B","role":"compute"}],"flows":[{"id":"go","title":"Go","steps":[{"from":"a","to":"b","label":"x"}]}]}`

// previewFixture is the docs fixture with one change that has a hand diagram.
func previewFixture(t *testing.T) string {
	t.Helper()
	root := docsFixture(t)
	mustRun(t, "change", "new", "demo")
	dir := filepath.Join(root, "sdd", "changes", "demo", "diagrams")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "flow.json"), []byte(previewTestSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// snapshotTree maps every path under root (directories too) to a hash of its
// content, so a test can tell that a command wrote, removed or created nothing.
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() {
			snap[rel+"/"] = "dir"
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		snap[rel] = fmt.Sprintf("%x", sha256.Sum256(raw))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func diffTrees(before, after map[string]string) []string {
	var d []string
	for p, h := range after {
		if old, ok := before[p]; !ok {
			d = append(d, "created "+p)
		} else if old != h {
			d = append(d, "changed "+p)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			d = append(d, "removed "+p)
		}
	}
	sort.Strings(d)
	return d
}

func previewRun(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()
	old := docsStdin
	docsStdin = strings.NewReader(stdin)
	defer func() { docsStdin = old }()
	var out, errb bytes.Buffer
	err := Run(append([]string{"docs", "preview"}, args...), &out, &errb)
	return out.String(), err
}

// S2, S3, S5, S6: the index, a page, one diagram and the ambiguity of an id.
func TestDocsPreviewPagesAndDiagrams(t *testing.T) {
	previewFixture(t)
	out, err := previewRun(t, "")
	if err != nil {
		t.Fatalf("index: %v\n%s", err, out)
	}
	for _, want := range []string{"nothing is written", "architecture", "workflow", "spec-demo", "--page <name>"} {
		if !strings.Contains(out, want) {
			t.Errorf("index lacks %q:\n%s", want, out)
		}
	}
	page, err := previewRun(t, "", "--page", "workflow", "--full")
	if err != nil || !strings.Contains(page, "```mermaid") {
		t.Fatalf("page: %v\n%s", err, page)
	}
	if out, err := previewRun(t, "", "--page", "nope"); err == nil || !strings.Contains(err.Error(), "workflow") {
		t.Errorf("unknown page: %q %v", out, err)
	}
	if out, err := previewRun(t, "", "--diagram", "propose_steps"); err != nil || !strings.Contains(out, "workflow/propose_steps") || !strings.Contains(out, "```mermaid") {
		t.Errorf("diagram: %q %v", out, err)
	}
	if _, err := previewRun(t, "", "--diagram", "nope"); err == nil || !strings.Contains(err.Error(), "workflow/") {
		t.Errorf("unknown diagram: %v", err)
	}
	// Q7: unknown flag, both selectors, bad callgraph, --hand alone
	for _, args := range [][]string{{"--bogus"}, {"--page", "workflow", "--diagram", "x"}, {"--callgraph", "other"}, {"--hand"}, {"--page"}, {"--page", ""}, {"--diagram", ""}} {
		if out, err := previewRun(t, "", args...); err == nil {
			t.Errorf("%v must fail: %q", args, out)
		}
	}
}

// S9: the same id on two pages is ambiguous, and <page>/<id> picks one.
func TestDocsPreviewAmbiguousDiagram(t *testing.T) {
	root := previewFixture(t)
	mustRun(t, "change", "new", "other")
	dir := filepath.Join(root, "sdd", "changes", "other", "diagrams")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "flow.json"), []byte(previewTestSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := previewRun(t, "", "--diagram", "flow"); err == nil || !strings.Contains(err.Error(), "spec-demo/flow") || !strings.Contains(err.Error(), "spec-other/flow") {
		t.Fatalf("ambiguous id: %v", err)
	}
	if out, err := previewRun(t, "", "--diagram", "spec-demo/flow"); err != nil || !strings.Contains(out, "```mermaid") {
		t.Fatalf("qualified id: %q %v", out, err)
	}
}

// S8, Q4: a spec on stdin is linted and drawn; --hand lifts the node limit.
func TestDocsPreviewSpecStdin(t *testing.T) {
	previewFixture(t)
	out, err := previewRun(t, previewTestSpec, "--spec", "-")
	if err != nil || !strings.Contains(out, "OK (2 nodes, 1 flows)") || !strings.Contains(out, "```mermaid") {
		t.Fatalf("spec: %q %v", out, err)
	}
	bad := strings.Replace(previewTestSpec, `"to":"b"`, `"to":"zzz"`, 1)
	if out, err := previewRun(t, bad, "--spec", "-"); err == nil || !strings.Contains(out, `flow "go" step 1`) {
		t.Fatalf("bad spec: %q %v", out, err)
	}
	var nodes, steps []string
	for i := 0; i < 20; i++ {
		nodes = append(nodes, `{"id":"n`+string(rune('a'+i))+`","label":"N","role":"compute","group":"svc"}`)
		if i > 0 {
			steps = append(steps, `{"from":"n`+string(rune('a'+i-1))+`","to":"n`+string(rune('a'+i))+`"}`)
		}
	}
	big := `{"id":"big","title":"B","nodes":[` + strings.Join(nodes, ",") + `],"flows":[{"id":"f","title":"F","steps":[` + strings.Join(steps, ",") + `]}]}`
	if _, err := previewRun(t, big, "--spec", "-"); err == nil {
		t.Error("20 nodes without --hand must fail")
	}
	if out, err := previewRun(t, big, "--spec", "-", "--hand"); err != nil || !strings.Contains(out, "OK (20 nodes") {
		t.Errorf("20 nodes with --hand: %q %v", out, err)
	}
	if _, err := previewRun(t, previewTestSpec, "--spec", "-", "--page", "workflow"); err == nil {
		t.Error("--spec with --page must fail")
	}
}

// S13: --callgraph types that fails falls back to the syntactic finder.
func TestDocsPreviewTypesFallback(t *testing.T) {
	root := previewFixture(t)
	// a module the type checker cannot load: the import is of a missing package
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/m\n\ngo 1.22\n\nrequire (\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := previewRun(t, "", "--callgraph", "types")
	if err != nil {
		t.Fatalf("types: %v\n%s", err, out)
	}
	if !strings.Contains(out, "architecture") {
		t.Errorf("no index after the fallback:\n%s", out)
	}
	t.Logf("types output:\n%s", out)
	if !strings.Contains(out, "used the syntactic one") {
		t.Errorf("the fallback did not happen:\n%s", out)
	}
}

// Q1, S1: preview writes nothing: no page, no html, no docs state, no queue, no
// run record and no change to go.mod, go.sum or .sdd.
func TestDocsPreviewWritesNothing(t *testing.T) {
	root := previewFixture(t)
	before := snapshotTree(t, root)
	for _, args := range [][]string{
		{},
		{"--page", "architecture", "--full"},
		{"--page", "workflow"},
		{"--page", "spec-demo"},
		{"--diagram", "propose_steps"},
		{"--change", "demo"},
		{"--callgraph", "syntactic"},
		{"--callgraph", "types"},
		{"--callgraph", "types", "--page", "architecture"},
		{"--spec", "-"},
	} {
		if _, err := previewRun(t, previewTestSpec, args...); err != nil {
			t.Logf("preview %v: %v", args, err)
		}
		if d := diffTrees(before, snapshotTree(t, root)); len(d) > 0 {
			t.Fatalf("preview %v wrote: %v", args, d)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "generated")); err == nil {
		t.Error("docs/generated exists after preview")
	}
}

// P1: every command the sdd-propose skill calls safe in plan mode leaves the
// tree as it was.
func TestReadOnlyCommandsWriteNothing(t *testing.T) {
	t.Run("before docs gen", func(t *testing.T) { readOnlyCommands(t, false) })
	t.Run("after docs gen", func(t *testing.T) { readOnlyCommands(t, true) })
}

func readOnlyCommands(t *testing.T, gen bool) {
	root := previewFixture(t)
	if gen {
		// a recorded docs state and a wiki, so `docs status` has something to read
		mustRun(t, "docs", "gen", "--no-llm")
	}
	before := snapshotTree(t, root)
	commands := [][]string{
		{"change", "list"},
		{"change", "status", "--change", "demo"},
		{"change", "propose-context", "--change", "demo"},
		{"change", "review-packet", "--change", "demo"},
		{"change", "critic-packet", "--change", "demo"},
		{"constitution", "show"},
		{"verify-ast"},
		{"docs", "status"},
		{"docs", "status", "--graph"},
		{"docs", "preview"},
		{"docs", "preview", "--page", "workflow"},
	}
	for _, args := range commands {
		var out, errb bytes.Buffer
		err := Run(args, &out, &errb)
		t.Logf("%v: err=%v", args, err)
		if d := diffTrees(before, snapshotTree(t, root)); len(d) > 0 {
			t.Fatalf("%v wrote: %v", args, d)
		}
	}
}
