package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

func TestDocsLintCLI(t *testing.T) {
	dir := t.TempDir()
	good := `{"id":"t","title":"T","nodes":[{"id":"a","label":"A","role":"user"},{"id":"b","label":"B","role":"ext"}],"flows":[{"id":"f","title":"F","steps":[{"from":"a","to":"b"}]}]}`
	bad := strings.Replace(good, `"to":"b"`, `"to":"zzz"`, 1)
	run := func(spec string) (string, error) {
		p := filepath.Join(dir, "spec.json")
		if err := os.WriteFile(p, []byte(spec), 0o644); err != nil {
			t.Fatal(err)
		}
		var out, errb bytes.Buffer
		err := Run([]string{"docs", "lint", p}, &out, &errb)
		return out.String(), err
	}
	if out, err := run(good); err != nil || !strings.Contains(out, "OK") {
		t.Fatalf("good spec: %q %v", out, err)
	}
	out, err := run(bad)
	if err == nil || !strings.Contains(out, `flow "f" step 1`) {
		t.Fatalf("bad spec: %q %v", out, err)
	}
	var o, e bytes.Buffer
	if err := Run([]string{"docs", "--help"}, &o, &e); err != nil || !strings.Contains(o.String(), "docs lint") {
		t.Fatalf("help: %q %v", o.String(), err)
	}
}

func TestDocsLintCLIHandSpec(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sdd", "changes", "x", "diagrams")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	var nodes, steps []string
	for i := 0; i < 20; i++ {
		nodes = append(nodes, `{"id":"n`+string(rune('a'+i))+`","label":"N","role":"compute","group":"svc"}`)
		if i > 0 {
			steps = append(steps, `{"from":"n`+string(rune('a'+i-1))+`","to":"n`+string(rune('a'+i))+`"}`)
		}
	}
	spec := `{"id":"big","title":"B","nodes":[` + strings.Join(nodes, ",") + `],"flows":[{"id":"f","title":"F","steps":[` + strings.Join(steps, ",") + `]}]}`
	run := func(path string) (string, error) {
		var out, errb bytes.Buffer
		err := Run([]string{"docs", "lint", path}, &out, &errb)
		return out.String(), err
	}
	inDiagrams := filepath.Join(dir, "big.json")
	if err := os.WriteFile(inDiagrams, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := run(inDiagrams); err != nil || !strings.Contains(out, "OK (20 nodes") {
		t.Fatalf("20 nodes in a diagrams folder: %q %v", out, err)
	}
	elsewhere := filepath.Join(t.TempDir(), "big.json")
	if err := os.WriteFile(elsewhere, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := run(elsewhere); err == nil || !strings.Contains(out, "the limit is 12") {
		t.Fatalf("20 nodes outside a diagrams folder must keep the limit of 12: %q %v", out, err)
	}
	bad := strings.Replace(spec, `"to":"nc"`, `"to":"zzz"`, 1)
	badPath := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badPath, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := run(badPath)
	if err == nil || !strings.Contains(out, badPath+`: flow "f" step 2`) {
		t.Fatalf("error must name the file, flow and step: %q %v", out, err)
	}
}

func docsFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod":              "module example.com/m\n\ngo 1.22\n",
		"cmd/app/main.go":     "package main\nimport _ \"example.com/m/svc\"\n",
		"svc/svc.go":          "package svc\n",
		"svc/contract.sdd.md": "# svc\n",
	}
	for p, src := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("QRTX_REPO", root)
	return root
}

func TestDocsGenCLI(t *testing.T) {
	root := docsFixture(t)
	gen := func() (string, error) {
		var out, errb bytes.Buffer
		err := Run([]string{"docs", "gen"}, &out, &errb)
		return out.String(), err
	}
	// hand-written text around the chunk
	pageDir := filepath.Join(root, "docs", "wiki", "pages", "generated")
	if err := os.MkdirAll(pageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	page := filepath.Join(pageDir, "architecture.md")
	hand := "# Notes\n\nmine above\n\n<!-- qrtx:begin architecture -->\nstale\n<!-- qrtx:end architecture -->\n\nmine below\n"
	if err := os.WriteFile(page, []byte(hand), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := gen()
	if err != nil {
		t.Fatalf("gen: %v\n%s", err, out)
	}
	got, _ := os.ReadFile(page)
	if !strings.HasPrefix(string(got), "# Notes\n\nmine above\n\n") || !strings.HasSuffix(string(got), "\n\nmine below\n") || strings.Contains(string(got), "stale") {
		t.Fatalf("page after gen:\n%s", got)
	}
	// the interactive html is local, and the wiki holds svg but no html
	if _, err := os.Stat(filepath.Join(root, "docs", "generated", "architecture.html")); err != nil {
		t.Fatalf("local html missing: %v", err)
	}
	var wikiFiles []string
	filepath.Walk(filepath.Join(root, "docs", "wiki"), func(p string, i os.FileInfo, _ error) error {
		if !i.IsDir() {
			wikiFiles = append(wikiFiles, p)
		}
		return nil
	})
	svgs := 0
	for _, f := range wikiFiles {
		if strings.HasSuffix(f, ".html") {
			t.Errorf("html in the wiki: %s", f)
		}
		if strings.HasSuffix(f, ".svg") {
			svgs++
		}
	}
	if svgs == 0 {
		t.Error("no svg in the wiki")
	}
	// the first run was the automatic type-checked one, so the second names another
	// finder and rewrites that one page; after it a run writes nothing
	if out, err = gen(); err != nil || !strings.Contains(out, "syntactic finder") {
		t.Fatalf("second run: %v\n%s", err, out)
	}
	out, err = gen()
	if err != nil || !strings.Contains(out, "0 page(s) and 0 asset(s) written") || !strings.Contains(out, "0 html page(s) written") {
		t.Fatalf("third run: %v\n%s", err, out)
	}
}

func TestDocsGenCLINoPackages(t *testing.T) {
	root := t.TempDir()
	t.Setenv("QRTX_REPO", root)
	var out, errb bytes.Buffer
	err := Run([]string{"docs", "gen"}, &out, &errb)
	if err != nil || !strings.Contains(out.String(), "no architecture page: no packages found") {
		t.Fatalf("a repo with no packages is not a failure: err = %v, output %q", err, out.String())
	}
	if _, serr := os.Stat(filepath.Join(root, "docs", "wiki", "pages", "generated", "workflow.md")); serr != nil {
		t.Errorf("workflow page not written: %v", serr)
	}
	if _, serr := os.Stat(filepath.Join(root, "docs", "wiki", "pages", "generated", "architecture.md")); serr == nil {
		t.Error("empty architecture page written")
	}
}

const docsWikiYAML = "docs:\n  wiki:\n    driver: fs\n    root: wikiroot\n"

func docsArchiveRepo(t *testing.T, withWikiTask bool) (root, dir string) {
	t.Helper()
	root = t.TempDir()
	t.Setenv("QRTX_REPO", root)
	dir = mirrorPlanFile(t, root, "demo")
	if withWikiTask {
		editFile(t, filepath.Join(dir, "change.sdd.md"), "## Non-goals", "## Wiki\n\n- [ ] publish the generated docs\n\n## Non-goals")
	}
	finishMirrorPlan(t, dir)
	return root, dir
}

func archivedManifest(t *testing.T, root string) string {
	t.Helper()
	m, _ := filepath.Glob(filepath.Join(root, "sdd", "changes", "archive", "*-demo", "change.sdd.md"))
	if len(m) != 1 {
		t.Fatalf("archived manifest not found: %v", m)
	}
	raw, _ := os.ReadFile(m[0])
	return string(raw)
}

// S19: no ## Wiki section, and a wiki that works.
func TestArchivePublishNoWikiTask(t *testing.T) {
	root, _ := docsArchiveRepo(t, false)
	writeFile(t, filepath.Join(root, ".sdd.yaml"), docsWikiYAML)
	out, errOut := mustRun(t, "change", "archive", "demo")
	if !strings.Contains(out, "published demo") || !strings.Contains(out, "no ## Wiki task to tick") {
		t.Fatalf("out=%q err=%q", out, errOut)
	}
	if strings.Contains(archivedManifest(t, root), "## Wiki") {
		t.Error("a ## Wiki section was added")
	}
	if _, err := os.Stat(filepath.Join(root, "wikiroot", "pages", "generated", "workflow.md")); err != nil {
		t.Errorf("workflow page not published: %v", err)
	}
}

// Without a docs block the archive does not touch the wiki.
func TestArchivePublishOptIn(t *testing.T) {
	// A session's archive mark would make .sdd in this non-git repo.
	t.Setenv("QRTX_SESSION", "")
	root, _ := docsArchiveRepo(t, false)
	mustRun(t, "change", "archive", "demo")
	for _, p := range []string{"docs", "wikiroot", ".sdd"} {
		if _, err := os.Stat(filepath.Join(root, p)); err == nil {
			t.Errorf("%s exists although the project has no docs block", p)
		}
	}
}

// S11, S12: an unreachable wiki queues the publish; --retry sends it once and ticks.
func TestArchivePublishRetry(t *testing.T) {
	root, _ := docsArchiveRepo(t, true)
	writeFile(t, filepath.Join(root, ".sdd.yaml"), "docs:\n  wiki:\n    root: blocked/wiki\n")
	writeFile(t, filepath.Join(root, "blocked"), "a file where the wiki directory should go")
	_, errOut := mustRun(t, "change", "archive", "demo")
	if !strings.Contains(errOut, "docs publish --retry") {
		t.Fatalf("no retry hint: %q", errOut)
	}
	if m := archivedManifest(t, root); !strings.Contains(m, "- [ ] publish the generated docs") {
		t.Fatal("## Wiki must stay unticked while the wiki is unreachable")
	}
	q, err := qrtx.ListDocsQueue(root)
	if err != nil || len(q) != 1 || q[0].Slug != "demo" {
		t.Fatalf("queue: %+v %v", q, err)
	}
	if out, _ := mustRun(t, "docs", "status"); !strings.Contains(out, "queued publishes: 1") {
		t.Fatalf("status: %s", out)
	}
	// the wiki comes back
	if err := os.Remove(filepath.Join(root, "blocked")); err != nil {
		t.Fatal(err)
	}
	out, _ := mustRun(t, "docs", "publish", "--retry")
	if !strings.Contains(out, "1 publish(es) sent, 0 still queued, 0 ## Wiki tick(s) pending") {
		t.Fatalf("retry: %s", out)
	}
	if m := archivedManifest(t, root); !strings.Contains(m, "- [x] publish the generated docs") {
		t.Errorf("## Wiki not ticked:\n%s", m)
	}
	page := filepath.Join(root, "blocked", "wiki", "pages", "generated", "workflow.md")
	first, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("page: %v", err)
	}
	// a second retry changes nothing
	out, _ = mustRun(t, "docs", "publish", "--retry")
	again, _ := os.ReadFile(page)
	if !strings.Contains(out, "0 publish(es) sent") || string(first) != string(again) {
		t.Fatalf("second retry: %s", out)
	}
	if q, _ := qrtx.ListDocsQueue(root); len(q) != 0 {
		t.Errorf("queue not empty: %+v", q)
	}
}

// S20: a publish that cannot even be queued does not stop the archive.
func TestArchivePublishQueueUnwritable(t *testing.T) {
	root, _ := docsArchiveRepo(t, false)
	writeFile(t, filepath.Join(root, ".sdd.yaml"), docsWikiYAML)
	writeFile(t, filepath.Join(root, ".sdd"), "a file where the state directory should go")
	_, errOut, err := run(t, "change", "archive", "demo")
	if err != nil {
		t.Fatalf("archive failed: %v", err)
	}
	if !strings.Contains(errOut, "could not queue") {
		t.Fatalf("no warning: %q", errOut)
	}
	archivedManifest(t, root)
}

// S22: the ## Wiki box cannot be written: a warning, exit 0, the publish is done,
// the tick is recorded as pending and a later retry writes it.
func TestArchivePublishTickWarning(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write anywhere")
	}
	root, _ := docsArchiveRepo(t, true)
	writeFile(t, filepath.Join(root, ".sdd.yaml"), "docs:\n  wiki:\n    root: blocked/wiki\n")
	writeFile(t, filepath.Join(root, "blocked"), "x")
	mustRun(t, "change", "archive", "demo")
	os.Remove(filepath.Join(root, "blocked"))
	m, _ := filepath.Glob(filepath.Join(root, "sdd", "changes", "archive", "*-demo"))
	if err := os.Chmod(m[0], 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(m[0], 0o755) })
	out, _ := mustRun(t, "docs", "publish", "--retry")
	if !strings.Contains(out, "could not tick ## Wiki") || !strings.Contains(out, "1 publish(es) sent, 0 still queued, 1 ## Wiki tick(s) pending") {
		t.Fatalf("out: %s", out)
	}
	if st, _ := mustRun(t, "docs", "status"); !strings.Contains(st, "queued publishes: none") || !strings.Contains(st, "## Wiki ticks pending: 1") {
		t.Errorf("status: %s", st)
	}
	// the directory is writable again: the next retry ticks and clears the entry
	if err := os.Chmod(m[0], 0o755); err != nil {
		t.Fatal(err)
	}
	out, _ = mustRun(t, "docs", "publish", "--retry")
	if !strings.Contains(out, "ticked ## Wiki") || !strings.Contains(out, "0 ## Wiki tick(s) pending") {
		t.Fatalf("second retry: %s", out)
	}
	if raw, _ := os.ReadFile(filepath.Join(m[0], "change.sdd.md")); !strings.Contains(string(raw), "- [x] publish the generated docs") {
		t.Error("box not ticked after the retry")
	}
	if st, _ := mustRun(t, "docs", "status"); strings.Contains(st, "ticks pending") {
		t.Errorf("status still shows a pending tick: %s", st)
	}
}

// S13: status lists generation time, page versions, queue, coverage.
func TestDocsStatus(t *testing.T) {
	docsFixture(t)
	if out, _ := mustRun(t, "docs", "status"); !strings.Contains(out, "never") {
		t.Fatalf("before gen: %s", out)
	}
	mustRun(t, "docs", "gen")
	out, _ := mustRun(t, "docs", "status")
	for _, want := range []string{"last generated: 20", "packages with a contract: 1 of 2", "scenarios with no mapped component: 0 of 0", "generated/architecture.md  version ", "generated/workflow.md  version ", "queued publishes: none"} {
		if !strings.Contains(out, want) {
			t.Errorf("status lacks %q:\n%s", want, out)
		}
	}
}

// treeSnapshot lists every file under root with its size and time.
func treeSnapshot(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		b.WriteString(p + " " + fi.ModTime().String() + " " + string(rune(fi.Size()%90+33)) + "\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// S1, S4, S5, S8: --graph prints the call graph after the status, also when
// docs gen never ran, writes nothing and prints the same twice; a flag it does
// not know is refused.
func TestDocsStatusGraph(t *testing.T) {
	root := docsFixture(t)
	if err := os.WriteFile(filepath.Join(root, "svc/svc.go"), []byte("package svc\n\nfunc F() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "cmd/app/main.go"), []byte("package main\n\nimport \"example.com/m/svc\"\n\nfunc main() { svc.F() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plain, _ := mustRun(t, "docs", "status")
	snap := treeSnapshot(t, root)
	out, _ := mustRun(t, "docs", "status", "--graph")
	if !strings.HasPrefix(out, plain) {
		t.Errorf("--graph changes the status lines:\n%s", out)
	}
	if !strings.Contains(out, "never") {
		t.Errorf("S8: status lacks the never-generated line:\n%s", out)
	}
	for _, want := range []string{"call graph (syntactic): 1 edge between 2 packages", "flowchart LR", "cmd_app --> svc"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if again, _ := mustRun(t, "docs", "status", "--graph"); again != out {
		t.Error("S5: the output differs between runs")
	}
	if after := treeSnapshot(t, root); after != snap {
		t.Errorf("S4: --graph wrote a file:\n%s\n%s", snap, after)
	}
	var o, e bytes.Buffer
	if err := Run([]string{"docs", "status", "--nope"}, &o, &e); err == nil {
		t.Error("an unknown flag must be refused")
	}
}

// S2: `docs status` without a flag prints the same lines as before the
// `--graph` flag existed, before and after the first `docs gen`. Times, page
// versions and the wiki folder are replaced, the rest is compared line for line.
func TestDocsStatusExact(t *testing.T) {
	docsFixture(t)
	norm := func(s string) string {
		for _, re := range []struct{ re, to string }{
			{`last generated: 20\S+`, `last generated: T`},
			{`version \S+`, `version V`},
			{`wiki \S+: (\d+) generated`, `wiki W: $1 generated`},
			{`ran \S+ \(`, `ran T (`},
			{`due \S+`, `due T`},
		} {
			s = regexp.MustCompile(re.re).ReplaceAllString(s, re.to)
		}
		return s
	}
	before, _ := mustRun(t, "docs", "status")
	if got, want := norm(before), docsStatusBefore; got != want {
		t.Errorf("status before gen changed:\n%s\nwant:\n%s", got, want)
	}
	mustRun(t, "docs", "gen")
	after, _ := mustRun(t, "docs", "status")
	if got, want := norm(after), docsStatusAfter; got != want {
		t.Errorf("status after gen changed:\n%s\nwant:\n%s", got, want)
	}
}

const docsStatusBefore = `docs status
  wiki mode: direct
  last generated: never (run ` + "`qrtx docs gen`" + `)
  wiki W: 0 generated page(s)
  queued publishes: none
`

const docsStatusAfter = `docs status
  wiki mode: direct
  last generated: T
  packages with a contract: 1 of 2
  scenarios with no mapped component: 0 of 0
  call graph: type-checked finder last ran T (ok)
  call graph: next type-checked run: due T
  wiki W: 2 generated page(s)
    generated/architecture.md  version V
    generated/workflow.md  version V
  queued publishes: none
`

func TestDocsFeaturesCLI(t *testing.T) {
	root := docsFixture(t)
	dir := filepath.Join(root, "sdd", "changes", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := "```change\nname: demo\n```\n\n## Scenarios\n\n- S1 (Q1) WHEN it runs THEN it passes\n\n## Tasks\n"
	if err := os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, error) {
		var out, errb bytes.Buffer
		err := Run(append([]string{"docs"}, args...), &out, &errb)
		return out.String(), err
	}
	// docs gen never writes features/
	if out, err := run("gen", "--change", "demo"); err != nil {
		t.Fatalf("gen: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "features")); !os.IsNotExist(err) {
		t.Fatal("docs gen created features/")
	}
	// --check before the export fails and writes nothing
	if _, err := run("features", "--check"); err == nil {
		t.Fatal("--check passed with no file")
	}
	if _, err := os.Stat(filepath.Join(root, "features")); !os.IsNotExist(err) {
		t.Fatal("--check wrote features/")
	}
	if out, err := run("features"); err != nil || !strings.Contains(out, "written") {
		t.Fatalf("features: %v %s", err, out)
	}
	if _, err := run("features", "--check"); err != nil {
		t.Fatalf("--check after export: %v", err)
	}
	if _, err := run("features", "--bogus"); err == nil {
		t.Fatal("unknown flag accepted")
	}
	// evidence recorded after the export makes --check fail until the next export
	t.Setenv(qrtx.EnvRunValidate, "1")
	if out, _, err := runEvidenceCmd(t, "evidence", "record", "--change", "demo", "--scenario", "S1", "--", "true"); err != nil {
		t.Fatalf("record: %v %s", err, out)
	}
	if _, err := run("features", "--check"); err == nil || !strings.Contains(err.Error(), "differs from the scenarios") {
		t.Fatalf("--check after recording: %v", err)
	}
	if out, err := run("features"); err != nil || !strings.Contains(out, "written") {
		t.Fatalf("features after recording: %v %s", err, out)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "features", "demo.feature")); !strings.Contains(string(b), "@S1 @Q1 @evidence-pass") {
		t.Fatalf("feature file lacks the tag:\n%s", b)
	}
	if _, err := run("features", "--check"); err != nil {
		t.Fatalf("--check after the second export: %v", err)
	}
}

// runEvidenceCmd runs a command line through Run, like the tests of evidence.go.
func runEvidenceCmd(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	err := Run(args, &out, &errb)
	return out.String(), errb.String(), err
}

func TestDocsCallgraphStatusCLI(t *testing.T) {
	root := docsFixture(t)
	run := func(args ...string) string {
		var out, errb bytes.Buffer
		if err := Run(append([]string{"docs"}, args...), &out, &errb); err != nil {
			t.Fatalf("docs %v: %v\n%s", args, err, out.String())
		}
		return out.String()
	}
	if got := run("gen", "--callgraph", "syntactic"); !strings.Contains(got, "syntactic finder") {
		t.Fatalf("gen output: %s", got)
	}
	got := run("status")
	if !strings.Contains(got, "type-checked finder never ran") || !strings.Contains(got, "due now") {
		t.Fatalf("status before a type-checked run:\n%s", got)
	}
	if testing.Short() {
		return
	}
	if got := run("gen", "--callgraph", "types"); !strings.Contains(got, "type-checked finder") {
		t.Fatalf("gen types output: %s", got)
	}
	got = run("status")
	if !strings.Contains(got, "type-checked finder last ran") || !strings.Contains(got, "(ok)") || !strings.Contains(got, "next type-checked run: due 20") {
		t.Fatalf("status after a type-checked run:\n%s", got)
	}
	os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte("docs:\n  callgraph:\n    auto: \"off\"\n"), 0o644)
	if got := run("status"); !strings.Contains(got, "automatic type-checked run is off") {
		t.Fatalf("status with auto off:\n%s", got)
	}
	var out, errb bytes.Buffer
	if err := Run([]string{"docs", "gen", "--callgraph", "nope"}, &out, &errb); err == nil {
		t.Fatal("bad --callgraph value accepted")
	}
}

func TestDocsLintMotion(t *testing.T) {
	dir := t.TempDir()
	spec := `{"id":"t","title":"T","nodes":[{"id":"a","label":"A","role":"user"},{"id":"b","label":"B","role":"ext"}],"flows":[{"id":"f","title":"F","motion":"spin","steps":[{"from":"a","to":"b"}]}]}`
	p := filepath.Join(dir, "spec.json")
	if err := os.WriteFile(p, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	err := Run([]string{"docs", "lint", p}, &out, &errb)
	if err == nil || !strings.Contains(out.String(), `flow "f" has motion "spin"`) {
		t.Fatalf("lint: %v\n%s", err, out.String())
	}
}

// S10, S11: docs status shows the wiki mode, and docs gen leaves the queue alone in pr mode.
func TestDocsWikiModeCLI(t *testing.T) {
	root := docsFixture(t)
	if out, _ := mustRun(t, "docs", "status"); !strings.Contains(out, "wiki mode: direct") {
		t.Fatalf("default:\n%s", out)
	}
	writeFile(t, filepath.Join(root, ".sdd.yaml"), "docs:\n  wiki:\n    root: wikiroot\n    mode: pr\n    base: main\n")
	if out, _ := mustRun(t, "docs", "status"); !strings.Contains(out, "wiki mode: pr") {
		t.Fatalf("pr:\n%s", out)
	}
	if err := qrtx.QueueDocsPublish(root, "demo"); err != nil {
		t.Fatal(err)
	}
	out, _ := mustRun(t, "docs", "gen")
	if !strings.Contains(out, "publish queue is left alone") {
		t.Errorf("gen output:\n%s", out)
	}
	if q, _ := qrtx.ListDocsQueue(root); len(q) != 1 {
		t.Errorf("queue: %+v", q)
	}
	if _, err := os.Stat(filepath.Join(root, "wikiroot", "pages", "generated", "workflow.md")); err != nil {
		t.Errorf("gen did not write the wiki root: %v", err)
	}
}

// S10, S11: a plugin driver shows its location in docs status, a missing plugin
// does not abort the status, and pr mode refuses a plugin driver.
func TestDocsPluginDriverCLI(t *testing.T) {
	root := docsFixture(t)
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "qrtx-wiki-memfake"), "#!/bin/sh\ncat >/dev/null\necho '{\"result\":[{\"path\":\"generated/x.md\",\"version\":\"v9\"}]}'\n")
	if err := os.Chmod(filepath.Join(bin, "qrtx-wiki-memfake"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	writeFile(t, filepath.Join(root, ".sdd.yaml"), "docs:\n  wiki:\n    driver: memfake\n    config:\n      bucket: b1\n      prefix: w/\n")
	out, _ := mustRun(t, "docs", "status")
	if !strings.Contains(out, "wiki memfake://b1/w/: 1 generated page(s)") || !strings.Contains(out, "generated/x.md  version v9") {
		t.Fatalf("status:\n%s", out)
	}

	writeFile(t, filepath.Join(root, ".sdd.yaml"), "docs:\n  wiki:\n    driver: nosuchplugin\n")
	out, _ = mustRun(t, "docs", "status")
	if !strings.Contains(out, "wiki: unavailable") || !strings.Contains(out, "go install github.com/millerscout/qrtx/src/qrtx-wiki-nosuchplugin@latest") || !strings.Contains(out, "queued publishes: none") {
		t.Fatalf("missing plugin:\n%s", out)
	}

	writeFile(t, filepath.Join(root, ".sdd.yaml"), "docs:\n  wiki:\n    driver: nosuchplugin\n")
	_, _, err := run(t, "docs", "gen")
	if err == nil || !strings.Contains(err.Error(), "qrtx-wiki-nosuchplugin") || strings.Contains(err.Error(), "fix the markers") {
		t.Fatalf("docs gen with a missing plugin: %v", err)
	}

	writeFile(t, filepath.Join(root, ".sdd.yaml"), "docs:\n  wiki:\n    driver: memfake\n    mode: pr\n")
	_, _, err = run(t, "docs", "gen")
	if err == nil || !strings.Contains(err.Error(), "docs.wiki.mode") || !strings.Contains(err.Error(), "docs.wiki.driver") {
		t.Fatalf("docs gen in pr mode with a plugin: %v", err)
	}
	if err := qrtx.QueueDocsPublish(root, "demo"); err != nil {
		t.Fatal(err)
	}
	_, _, err = run(t, "docs", "publish", "--retry")
	if err == nil {
		t.Error("publish --retry went ahead in pr mode with a plugin driver")
	}
	if q, _ := qrtx.ListDocsQueue(root); len(q) != 1 {
		t.Errorf("queue: %+v", q)
	}
}

func TestDocsGenNoLLMFlag(t *testing.T) {
	docsFixture(t)
	var out, errb bytes.Buffer
	if err := Run([]string{"docs", "gen", "--no-llm"}, &out, &errb); err != nil {
		t.Fatalf("docs gen --no-llm: %v\n%s", err, out.String())
	}
	if !strings.Contains(docsUsage, "--no-llm") {
		t.Error("usage does not name --no-llm")
	}
}

// S3, S4, S6: --animate-wiki animates the Mermaid edges of the wiki pages and
// warns that it needs Mermaid 11; --animate-local leaves the wiki text alone;
// the next plain run writes the pages without animation again. The flag is
// named in the usage.
func TestDocsAnimateWiki(t *testing.T) {
	root := docsFixture(t)
	read := func() string {
		b, err := os.ReadFile(filepath.Join(root, "docs", "wiki", "pages", "generated", "workflow.md"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if !strings.Contains(docsUsage, "--animate-wiki") {
		t.Error("usage does not name --animate-wiki")
	}
	out, _ := mustRun(t, "docs", "gen", "--animate-wiki")
	if !strings.Contains(out, "docs: warning: --animate-wiki") || !strings.Contains(out, "Mermaid 11") {
		t.Errorf("no Mermaid 11 warning:\n%s", out)
	}
	if page := read(); !strings.Contains(page, "E1@{ animate: true }") || !strings.Contains(page, "E1@-->|1 ") {
		t.Errorf("the wiki page has no animated edge:\n%.600s", page)
	}
	if out, _ := mustRun(t, "docs", "gen", "--animate-local"); strings.Contains(out, "Mermaid 11") || strings.Contains(read(), "animate: true") {
		t.Error("--animate-local touched the Mermaid text")
	}
	if out, _ := mustRun(t, "docs", "gen"); strings.Contains(out, "Mermaid 11") || strings.Contains(read(), "@") {
		t.Errorf("a plain run after --animate-wiki still animates:\n%s", out)
	}
}

// docs lint of a file in sdd/changes/<slug>/diagrams/ resolves its opens
// against the diagrams of that change and of the active ones; a sibling that
// does not parse is skipped; a file elsewhere keeps checking the form only.
func TestDocsLintOpens(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) string {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	spec := func(id, opens string) string {
		o := ""
		if opens != "" {
			o = `,"opens":"` + opens + `"`
		}
		return `{"id":"` + id + `","title":"T","nodes":[{"id":"gateway","label":"G","role":"orch"` + o + `},{"id":"api","label":"A","role":"orch"}],"flows":[{"id":"f","title":"F","steps":[{"from":"gateway","to":"api"}]}]}`
	}
	run := func(path string) (string, error) {
		var out, errb bytes.Buffer
		err := Run([]string{"docs", "lint", path}, &out, &errb)
		return out.String(), err
	}
	ghost := write("sdd/changes/shop/diagrams/a.json", spec("main", "ghost"))
	out, err := run(ghost)
	want := ghost + `: diagram "main": node "gateway" opens "ghost", which does not exist`
	if err == nil || !strings.Contains(out, want) {
		t.Fatalf("S3: want %q, got %q %v", want, out, err)
	}
	elsewhere := write("loose/diagrams/a.json", spec("main", "ghost"))
	if out, err := run(elsewhere); err != nil {
		t.Fatalf("S4: a file outside a change must keep checking the form only: %q %v", out, err)
	}
	// a sibling of the same change and a diagram of another change resolve
	write("sdd/changes/shop/diagrams/b.json", spec("payments", ""))
	write("sdd/changes/billing/diagrams/c.json", spec("ledger", ""))
	write("sdd/changes/billing/change.sdd.md", "```change\nname: billing\nstatus: planning\npackages: []\n```\n")
	good := write("sdd/changes/shop/diagrams/d.json", spec("home", "payments"))
	if out, err := run(good); err != nil {
		t.Fatalf("a sibling target must resolve: %q %v", out, err)
	}
	other := write("sdd/changes/shop/diagrams/e.json", spec("home2", "billing/ledger"))
	if out, err := run(other); err != nil {
		t.Fatalf("a target in another change must resolve: %q %v", out, err)
	}
	// S8: a sibling that does not parse is not reported and does not hide ids
	write("sdd/changes/shop/diagrams/z.json", "{not json")
	if out, err := run(good); err != nil || strings.Contains(out, "z.json") {
		t.Fatalf("S8: a broken sibling must be skipped: %q %v", out, err)
	}
	// an archived copy of a change resolves against its own folder
	archived := write("sdd/changes/archive/2026-01-01-old/diagrams/f.json", spec("main", "ghost"))
	if out, err := run(archived); err == nil || !strings.Contains(out, `opens "ghost", which does not exist`) {
		t.Fatalf("an archived file must resolve its opens: %q %v", out, err)
	}
}

func TestDocsLintStdin(t *testing.T) {
	good := `{"id":"t","title":"T","nodes":[{"id":"a","label":"A","role":"user"},{"id":"b","label":"B","role":"ext"}],"flows":[{"id":"f","title":"F","steps":[{"from":"a","to":"b"}]}]}`
	bad := strings.Replace(good, `"to":"b"`, `"to":"zzz"`, 1)
	withOpens := strings.Replace(good, `"label":"A"`, `"label":"A","opens":"other"`, 1)
	lint := func(in string, args ...string) (string, error) {
		old := docsStdin
		docsStdin = strings.NewReader(in)
		defer func() { docsStdin = old }()
		var out, errb bytes.Buffer
		err := Run(append([]string{"docs", "lint"}, args...), &out, &errb)
		return out.String(), err
	}
	if out, err := lint(good, "-"); err != nil || !strings.Contains(out, "OK (2 nodes, 1 flows)") {
		t.Fatalf("good spec on stdin: %q %v", out, err)
	}
	out, err := lint(bad, "-")
	if err == nil || !strings.Contains(out, `stdin: flow "f" step 1`) {
		t.Fatalf("bad spec on stdin: %q %v", out, err)
	}
	if out, _ := lint(withOpens, "-"); !strings.Contains(out, "opens: not checked") {
		t.Fatalf("opens note: %q", out)
	}
	if _, err := lint(good, "--bogus", "-"); err == nil || !strings.Contains(err.Error(), "unknown argument") {
		t.Fatalf("unknown flag: %v", err)
	}
	if _, err := lint(strings.Repeat(" ", 1<<20+1), "-"); err == nil || !strings.Contains(err.Error(), "larger than 1 MiB") {
		t.Fatalf("a spec over 1 MiB: %v", err)
	}
	if _, err := lint("not json", "-"); err == nil {
		t.Fatal("a spec that does not parse must fail")
	}
	// --hand lifts the 12-node limit for a spec that has no path
	var nodes, steps []string
	for i := 0; i < 20; i++ {
		nodes = append(nodes, `{"id":"n`+string(rune('a'+i))+`","label":"N","role":"compute","group":"svc"}`)
		if i > 0 {
			steps = append(steps, `{"from":"n`+string(rune('a'+i-1))+`","to":"n`+string(rune('a'+i))+`"}`)
		}
	}
	big := `{"id":"big","title":"B","nodes":[` + strings.Join(nodes, ",") + `],"flows":[{"id":"f","title":"F","steps":[` + strings.Join(steps, ",") + `]}]}`
	if out, err := lint(big, "-"); err == nil || !strings.Contains(out, "the limit is 12") {
		t.Fatalf("20 nodes on stdin without --hand: %q %v", out, err)
	}
	if out, err := lint(big, "--hand", "-"); err != nil || !strings.Contains(out, "OK (20 nodes") {
		t.Fatalf("20 nodes on stdin with --hand: %q %v", out, err)
	}
}

// S6, S9, S10, S12, S16: the flags of the animated images.
func TestDocsGenGIFFlags(t *testing.T) {
	root := docsFixture(t)
	demoChange(t, root)
	for _, args := range [][]string{{"--anim-max-kb"}, {"--anim-max-kb", "x"}, {"--anim-max-kb", "0"}} {
		out, err := genOut(t, append([]string{"--local-only", "--gif"}, args...)...)
		if err == nil || !strings.Contains(err.Error(), "--anim-max-kb") {
			t.Errorf("%v: err %v out %s", args, err, out)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "generated")); err == nil {
		t.Error("a bad flag wrote docs/generated")
	}

	// without the flag: no anim folder
	if out, err := genOut(t, "--local-only"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "generated", "anim")); err == nil {
		t.Error("an anim folder without --gif")
	}

	out, err := genOut(t, "--local-only", "--gif")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	files, _ := filepath.Glob(filepath.Join(root, "docs", "generated", "anim", "*.gif"))
	if len(files) == 0 {
		if !strings.Contains(out, "no animation written: no diagram has steps") {
			t.Fatalf("no gif and no reason:\n%s", out)
		}
		t.Skip("the fixture has no flow with steps")
	}
	if !strings.Contains(out, "docs/generated/anim/") || !strings.Contains(out, "frame(s)  written") {
		t.Errorf("report lacks the gif rows:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "wiki")); !os.IsNotExist(err) {
		t.Error("--local-only touched the wiki")
	}
	out, err = genOut(t, "--local-only", "--gif")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(out, "frame(s)  written") || !strings.Contains(out, "frame(s)  unchanged") {
		t.Errorf("second run rewrote a gif:\n%s", out)
	}

	// published: the wiki holds the gif next to the svg
	if out, err = genOut(t, "--gif"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	pub, _ := filepath.Glob(filepath.Join(root, "docs", "wiki", "assets", "generated", "*.gif"))
	if len(pub) == 0 {
		t.Error("the wiki has no gif asset")
	}
	// a tiny limit skips with a reason and still succeeds
	out, err = genOut(t, "--local-only", "--gif", "--anim-max-kb", "1")
	if err != nil {
		t.Fatalf("a skipped image failed the run: %v\n%s", err, out)
	}
	if !strings.Contains(out, "skipped:") {
		t.Errorf("no skipped row:\n%s", out)
	}
}

// S19: --webp and --gif together write both, and --apng writes a third.
func TestDocsGenGIFFlagsFormats(t *testing.T) {
	root := docsFixture(t)
	demoChange(t, root)
	out, err := genOut(t, "--local-only", "--webp", "--gif", "--apng")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, ext := range []string{"gif", "apng", "webp"} {
		files, _ := filepath.Glob(filepath.Join(root, "docs", "generated", "anim", "*."+ext))
		if len(files) == 0 {
			t.Errorf("no .%s file written:\n%s", ext, out)
		}
	}
	if !strings.Contains(out, "  webp  ") || !strings.Contains(out, "  apng  ") {
		t.Errorf("report lacks the formats:\n%s", out)
	}
}
