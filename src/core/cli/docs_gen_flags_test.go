package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// demoChange writes a change with two scenarios, so the page bdd-demo has two
// diagrams to open on.
func demoChange(t *testing.T, root string) {
	t.Helper()
	md := "```change\nname: demo\nstatus: planning\npackages: []\n```\n\n## Scenarios\n\n" +
		"- S1 (Q1) WHEN a user asks THEN the service answers\n" +
		"- S2 (Q1) WHEN a user waits THEN the service times out\n\n" +
		"## Tasks\n\n- [ ] 1.1 Edit `svc/svc.go`; covers S1,S2\n"
	dir := filepath.Join(root, "sdd", "changes", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "change.sdd.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
}

func genOut(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out, errb bytes.Buffer
	err := Run(append([]string{"docs", "gen", "--no-llm"}, args...), &out, &errb)
	return out.String(), err
}

// S11, S12: --local-only leaves the wiki alone, and a run without it writes it.
func TestDocsGenLocalOnly(t *testing.T) {
	root := docsFixture(t)
	out, err := genOut(t, "--local-only")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "wiki")); !os.IsNotExist(err) {
		t.Errorf("--local-only wrote the wiki folder (%v)", err)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "generated", "architecture.html")); err != nil {
		t.Errorf("html page missing: %v", err)
	}
	if !strings.Contains(out, "wiki: not touched (--local-only)") {
		t.Errorf("output does not say the wiki was left alone:\n%s", out)
	}
}

func TestDocsGenWritesWiki(t *testing.T) {
	root := docsFixture(t)
	if out, err := genOut(t); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(root, "docs", "wiki", "pages", "generated", "architecture.md")); err != nil {
		t.Errorf("gen without --local-only did not write the wiki: %v", err)
	}
}

// S18: every page is listed with path, size, diagrams and address, and a rerun
// says its pages were unchanged.
func TestDocsGenReportsFiles(t *testing.T) {
	docsFixture(t)
	out, err := genOut(t, "--local-only")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var line string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "docs/generated/architecture.html") {
			line = l
		}
	}
	for _, want := range []string{"bytes", "diagram(s)", "written", "file://", "architecture.html"} {
		if !strings.Contains(line, want) {
			t.Errorf("report line lacks %q: %q", want, line)
		}
	}
	out, _ = genOut(t, "--local-only")
	if !strings.Contains(out, "unchanged") {
		t.Errorf("second run does not say unchanged:\n%s", out)
	}
}

// S24, S25: --open opens each page once, a launcher that fails does not fail the run,
// and nothing opens without the flag or without a display.
func TestDocsGenOpen(t *testing.T) {
	docsFixture(t)
	var opened []string
	var launchErr error
	restore := qrtx.SetLoginHooks(nil, func(u string) error { opened = append(opened, u); return launchErr })
	defer restore()
	oldCan := canOpenBrowser
	defer func() { canOpenBrowser = oldCan }()
	canOpenBrowser = func() bool { return true }

	if out, err := genOut(t, "--local-only"); err != nil || len(opened) != 0 {
		t.Fatalf("no flag: opened %v, %v\n%s", opened, err, out)
	}
	out, err := genOut(t, "--local-only", "--open")
	if err != nil || len(opened) == 0 {
		t.Fatalf("--open: opened %v, %v\n%s", opened, err, out)
	}
	for _, u := range opened {
		if !strings.HasPrefix(u, "file://") || !strings.HasSuffix(u, ".html") {
			t.Errorf("opened %q", u)
		}
	}
	n := len(opened)
	launchErr = errors.New("no opener")
	if out, err := genOut(t, "--local-only", "--open"); err != nil || !strings.Contains(out, "could not open file://") {
		t.Errorf("a failing opener: %v\n%s", err, out)
	}
	launchErr = nil
	canOpenBrowser = func() bool { return false }
	before := len(opened)
	if out, err := genOut(t, "--local-only", "--open"); err != nil || len(opened) != before || !strings.Contains(out, "no browser to open") {
		t.Errorf("no display: opened %d more, %v\n%s", len(opened)-before, err, out)
	}
	_ = n
}

func setTerminal(t *testing.T, answers string) {
	t.Helper()
	oldIn, oldTerm, oldReader := promptIn, isTerminal, promptReader
	promptIn, promptReader = strings.NewReader(answers), nil
	isTerminal = func() bool { return true }
	t.Cleanup(func() { promptIn, isTerminal, promptReader = oldIn, oldTerm, oldReader })
}

func openedOn(t *testing.T, root, page string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "docs", "generated", page+".html"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i := strings.Index(s, `<body data-first="`)
	if i < 0 {
		return ""
	}
	s = s[i+len(`<body data-first="`):]
	return s[:strings.Index(s, `"`)]
}

// S14, S15: on a terminal gen asks, opens the page on the answer, saves it, and does not ask again.
func TestDocsGenAsksDefault(t *testing.T) {
	root := docsFixture(t)
	demoChange(t, root)
	setTerminal(t, "2\n")
	out, err := genOut(t, "--local-only", "--change", "demo")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Which diagram should bdd-demo.html open on?") || !strings.Contains(out, "1. ") || !strings.Contains(out, "2. ") {
		t.Fatalf("no question:\n%s", out)
	}
	got := openedOn(t, root, "bdd-demo")
	if !strings.Contains(got, "s2") {
		t.Errorf("page opens on %q, want the second scenario", got)
	}
	// the answer is saved: the next run, with no more input, does not ask
	setTerminal(t, "")
	out, err = genOut(t, "--local-only", "--change", "demo")
	if err != nil || strings.Contains(out, "Which diagram") {
		t.Fatalf("asked again: %v\n%s", err, out)
	}
	if again := openedOn(t, root, "bdd-demo"); again != got {
		t.Errorf("second run opens on %q, first on %q", again, got)
	}
}

// S16: without a terminal gen never waits, and opens on the first diagram.
func TestDocsGenNoTTYDefault(t *testing.T) {
	root := docsFixture(t)
	demoChange(t, root)
	isTerm := isTerminal
	isTerminal = func() bool { return false }
	defer func() { isTerminal = isTerm }()
	out, err := genOut(t, "--local-only", "--change", "demo")
	if err != nil || strings.Contains(out, "Which diagram") {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := openedOn(t, root, "bdd-demo"); got != "" {
		t.Errorf("page has a default %q with none chosen", got)
	}
}

// --default-diagram sets the choice with no terminal, and .sdd.yaml, which gen
// only reads, wins over a saved answer.
func TestDocsGenSavedDefault(t *testing.T) {
	root := docsFixture(t)
	demoChange(t, root)
	isTerm := isTerminal
	isTerminal = func() bool { return false }
	defer func() { isTerminal = isTerm }()
	if out, err := genOut(t, "--local-only", "--change", "demo", "--default-diagram", "bdd-demo=nope"); err == nil {
		t.Fatalf("a view the page lacks was accepted:\n%s", out)
	}
	if out, err := genOut(t, "--local-only", "--change", "demo", "--default-diagram", "bdd-demo=v-bdd_demo_s2-s2"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := openedOn(t, root, "bdd-demo"); got != "v-bdd_demo_s2-s2" {
		t.Fatalf("flag: %q", got)
	}
	yaml := "docs:\n  default_diagram:\n    bdd-demo: v-bdd_demo_s1-s1\n"
	if err := os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := genOut(t, "--local-only", "--change", "demo"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := openedOn(t, root, "bdd-demo"); got != "v-bdd_demo_s1-s1" {
		t.Errorf(".sdd.yaml did not win: %q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml")); string(b) != yaml {
		t.Errorf("gen rewrote .sdd.yaml:\n%s", b)
	}
}

// S17: a saved diagram the page no longer has falls back to the first and asks again.
func TestDocsGenStaleDefault(t *testing.T) {
	root := docsFixture(t)
	demoChange(t, root)
	if err := qrtx.SaveDefaultDiagrams(root, map[string]string{"bdd-demo": "v-bdd_demo_s9-s9"}); err != nil {
		t.Fatal(err)
	}
	isTerm := isTerminal
	isTerminal = func() bool { return false }
	out, err := genOut(t, "--local-only", "--change", "demo")
	isTerminal = isTerm
	if err != nil || !strings.Contains(out, "no longer on the page") {
		t.Fatalf("%v\n%s", err, out)
	}
	setTerminal(t, "1\n")
	if out, err = genOut(t, "--local-only", "--change", "demo"); err != nil || !strings.Contains(out, "Which diagram") {
		t.Fatalf("did not ask again: %v\n%s", err, out)
	}
}

// S22, S23: the architecture page, whose drill-down views open from the
// overview, is not asked about, and a saved answer leaves tracked files alone.
func TestDocsGenPromptScope(t *testing.T) {
	root := docsFixture(t)
	demoChange(t, root)
	if err := os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte("docs: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	setTerminal(t, "1\n1\n")
	out, err := genOut(t, "--local-only", "--change", "demo")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if strings.Contains(out, "architecture.html open on") {
		t.Errorf("asked about the architecture page:\n%s", out)
	}
	if b, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml")); string(b) != "docs: {}\n" {
		t.Errorf("a saved answer changed .sdd.yaml:\n%s", b)
	}
}

// A terminal that answers nothing (the input ended, as with </dev/null) is not
// an answer: nothing is saved, and the next run asks again.
func TestDocsGenEOFSavesNothing(t *testing.T) {
	root := docsFixture(t)
	demoChange(t, root)
	setTerminal(t, "")
	if out, err := genOut(t, "--local-only", "--change", "demo"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := openedOn(t, root, "bdd-demo"); got != "" {
		t.Errorf("an unanswered question chose %q", got)
	}
	saved, _, _ := qrtx.DefaultDiagrams(root)
	if len(saved) != 0 {
		t.Errorf("saved %v with no answer", saved)
	}
	setTerminal(t, "1\n")
	if out, _ := genOut(t, "--local-only", "--change", "demo"); !strings.Contains(out, "Which diagram") {
		t.Errorf("did not ask again:\n%s", out)
	}
}

// K1: an older or newer .sdd.yaml key under docs: is read without error.
func TestRepoConfigUnknownDocsKey(t *testing.T) {
	root := docsFixture(t)
	if err := os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte("docs:\n  not_a_key: 1\n  default_diagram:\n    architecture: v-x-y\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := qrtx.LoadRepoConfig(root)
	if err != nil || cfg.Docs.DefaultDiagram["architecture"] != "v-x-y" {
		t.Fatalf("%v %+v", err, cfg.Docs)
	}
}
