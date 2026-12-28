package qrtx

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const wiringGateGo = `package gate

import "os"

type Gate struct{ lease int }

func New(enabled bool) *Gate { return &Gate{} }

func Init(g *Gate) {}

type Settings struct{ Enabled bool }

func SettingsFromEnv() Settings {
	return Settings{Enabled: os.Getenv("APP_LLM_GATE_ENABLED") != "0"}
}

func (g *Gate) Acquire() func() { return func() {} }
`

// wiringRepo writes a gate package built two ways (server New+Init, worker
// SettingsFromEnv) plus a streaming caller that releases on body close.
func wiringRepo(t *testing.T, root string) {
	t.Helper()
	files := map[string]string{
		"internal/gate/gate.go":     wiringGateGo,
		"internal/config/config.go": "package config\n\nimport \"os\"\n\nvar Queue = os.Getenv(\"APP_LLM_GATE_QUEUE\")\n",
		"internal/server/http.go":   "package server\n\nimport \"example.com/x/internal/gate\"\n\nfunc start() {\n\tgate.Init(gate.New(true))\n}\n",
		"internal/worker/worker.go": "package worker\n\nimport \"example.com/x/internal/gate\"\n\nfunc run() {\n\t_ = gate.SettingsFromEnv()\n}\n",
		"internal/stream/stream.go": "package stream\n\nimport \"example.com/x/internal/gate\"\n\nfunc serve(g *gate.Gate, body *Body) {\n\trel := g.Acquire()\n\tbody.onClose = rel\n}\n",
		"internal/ide/ide.go":       "package ide\n\nimport \"example.com/x/internal/gate\"\n\nfunc post(g *gate.Gate) {\n\tdefer g.Acquire()()\n}\n",
	}
	for p, body := range files {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func wiringManifest(t *testing.T, decisions, review string) (string, string) {
	t.Helper()
	root, slug := reviewManifest(t, "- A held slot is reclaimed after the lease.", "- S1 WHEN a holder never releases THEN the slot frees after the lease\n- S2 WHEN a flag is unknown THEN exit 2", decisions, "- Lease too short → default 15m.\n\nDeploy: ship the server and worker together.\n\nRollback: set `APP_LLM_GATE_LEASE_SEC=0`.", review)
	wiringRepo(t, root)
	path := changeFilePath(root, slug)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := replaceSection(string(raw), "Observed", "- `internal/gate/gate.go` reads settings in `SettingsFromEnv`.")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, slug
}

const wiringDecision = "- D1 Read `APP_LLM_GATE_LEASE_SEC` in `SettingsFromEnv` and reclaim after it. Rejected: a fixed lease because operators need to tune it."

func hintOf(p ReviewPacket, kind string) *ReviewHint {
	for i, h := range p.Hints {
		if h.Kind == kind {
			return &p.Hints[i]
		}
	}
	return nil
}

func TestSettingUnwiredHint(t *testing.T) {
	root, slug := wiringManifest(t, wiringDecision, "- None: x")
	p, err := BuildReviewPacket(root, slug)
	if err != nil {
		t.Fatal(err)
	}
	h := hintOf(p, "setting-unwired")
	if h == nil {
		t.Fatalf("no setting-unwired hint in %+v", p.Hints)
	}
	for _, want := range []string{"APP_LLM_GATE_LEASE_SEC", "internal/config", "internal/gate", "internal/server/http.go", "Init()", "SettingsFromEnv()"} {
		if !strings.Contains(h.Text, want) {
			t.Fatalf("hint lacks %q: %s", want, h.Text)
		}
	}
	if strings.Join(h.Claims, ",") != "D1" {
		t.Fatalf("claims %v", h.Claims)
	}
	if err := ValidateChangeManifest(root, slug); err == nil || !strings.Contains(err.Error(), "review hint not answered") {
		t.Fatalf("want unanswered hint, got %v", err)
	}
	root, slug = wiringManifest(t, wiringDecision, "- R1 D1 vs internal/server/http.go New(true) → D2 server passes the lease into New")
	if err := ValidateChangeManifest(root, slug); err != nil {
		t.Fatal(err)
	}
}

func TestSettingUnwiredSkipsExistingSetting(t *testing.T) {
	root, slug := wiringManifest(t, "- D1 Keep `APP_LLM_GATE_ENABLED` as the switch. Rejected: a new flag because one exists.", "- None: x")
	p, err := BuildReviewPacket(root, slug)
	if err != nil {
		t.Fatal(err)
	}
	if h := hintOf(p, "setting-unwired"); h != nil && strings.Contains(h.Text, "APP_LLM_GATE_ENABLED") {
		t.Fatalf("existing setting flagged: %s", h.Text)
	}
}

func TestAllCallersHint(t *testing.T) {
	decision := "- D1 Every call site releases `Gate.Acquire` with defer, as in `internal/worker/worker.go`. Rejected: manual release because it leaks on panic."
	root, slug := wiringManifest(t, decision, "- None: x")
	p, err := BuildReviewPacket(root, slug)
	if err != nil {
		t.Fatal(err)
	}
	h := hintOf(p, "all-callers")
	if h == nil {
		t.Fatalf("no all-callers hint in %+v", p.Hints)
	}
	if !strings.Contains(h.Text, "internal/stream/stream.go") || !strings.Contains(h.Text, "internal/ide/ide.go") {
		t.Fatalf("hint lacks call sites: %s", h.Text)
	}
	if !strings.Contains(h.Text, "internal/worker/worker.go does not call it") {
		t.Fatalf("hint should flag the non-caller: %s", h.Text)
	}
	found := false
	for _, c := range p.Callers {
		if c.Path == "internal/stream/stream.go" && strings.Contains(c.Snippet, "body.onClose = rel") {
			found = true
		}
	}
	if !found {
		t.Fatalf("callers lack the body-close site: %+v", p.Callers)
	}
	if out := FormatReviewPacket(p); !strings.Contains(out, "## Every call site") {
		t.Fatalf("packet lacks call-site section\n%s", out)
	}
}

// S2, S3: the literal check never changes an answer; the pattern still decides.
func TestSymbolUseNeedle(t *testing.T) {
	re := regexp.MustCompile(`(?:^|[^.\w])Save\(`)
	u := symbolUse{key: "Save()", need: "Save", dir: "a", local: re, remote: re}
	for line, want := range map[string]bool{
		"x := Save(1)":    true,
		"x := SaveAll(1)": false, // the name is part of a longer identifier
		"x := Resave(1)":  false,
		"nothing here":    false,
	} {
		if got := u.match("a/f.go", line); got != want {
			t.Errorf("match(%q) = %v, want %v", line, got, want)
		}
	}
	// A non-Go definition: the constructor and call patterns carry the name.
	for _, d := range []codeDef{
		{name: "Widget", path: "w.js", lang: "js", isType: true},
		{name: "build", path: "w.js", lang: "js"},
		{name: "run", recv: "Widget", path: "w.js", lang: "js"},
		{name: "Widget", path: "w.rs", lang: "rs", isType: true},
	} {
		for _, f := range foreignUses(d, "", d.name, nil, tsAliases{}) {
			if f.need == "" {
				t.Errorf("%s %s: no literal set", d.path, f.key)
			}
			for _, line := range []string{"new Widget(1)", "Widget::new(1)", "Widget {", "build(2)", "w.run(3)", "other(4)"} {
				plain := f
				plain.need = ""
				if f.match(d.path, line) != plain.match(d.path, line) {
					t.Errorf("%s %s: %q differs with the literal check", d.path, f.key, line)
				}
				if plain.match(d.path, line) && !strings.Contains(line, f.need) {
					t.Errorf("%s %s: %q matches without containing %q", d.path, f.key, line, f.need)
				}
			}
		}
	}
}

// S1, S4: over this repository's own sources the filtered answer equals the
// pattern alone for every line, and patterns run on few lines.
func TestSymbolUsePrefilterEquivalence(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	srcs := loadSources(root)
	defs := goDefs(root, srcs)
	var syms []planSymbol
	for _, tok := range []string{"loadSources", "reviewShare.sources", "symbolUse", "ProposeRule", "FinishApply", "sectionMarkdown"} {
		syms = append(syms, planSymbol{token: tok})
	}
	uses := symbolUses(defs, syms, map[string]bool{"src/core": true}, tsAliases{})
	if len(uses) < 4 {
		t.Fatalf("only %d uses built", len(uses))
	}
	runs := 0
	symbolRegexRuns = func() { runs++ }
	defer func() { symbolRegexRuns = nil }()
	checked := 0
	for _, u := range uses {
		if u.need == "" {
			t.Errorf("use %s has no literal", u.key)
		}
		plain := u
		plain.need = ""
		for _, s := range srcs {
			for _, line := range s.lines {
				checked++
				got := u.match(s.path, line)
				symbolRegexRuns = nil
				want := plain.match(s.path, line)
				symbolRegexRuns = func() { runs++ }
				if got != want {
					t.Fatalf("%s %s: %q: filtered %v, pattern %v", u.key, s.path, line, got, want)
				}
				if want && !strings.Contains(line, u.need) {
					t.Fatalf("%s: %q matches without containing %q", u.key, line, u.need)
				}
			}
		}
	}
	if checked == 0 || runs*10 >= checked {
		t.Fatalf("patterns ran on %d of %d lines; want under a tenth", runs, checked)
	}
}

// S1, S3: over this repository's own sources callsAt answers as the two checks
// do in either order, and the definition check runs only on matching lines.
func TestSymbolUseCallSite(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	srcs := loadSources(root)
	defs := goDefs(root, srcs)
	var syms []planSymbol
	for _, tok := range []string{"loadSources", "reviewShare.sources", "symbolUse", "ProposeRule", "FinishApply", "sectionMarkdown"} {
		syms = append(syms, planSymbol{token: tok})
	}
	uses := symbolUses(defs, syms, map[string]bool{"src/core": true}, tsAliases{})
	checks := 0
	count := func() { checks++ }
	defer func() { symbolDefChecks = nil }()
	matched, defLines := 0, 0
	for _, u := range uses {
		for _, s := range srcs {
			for _, line := range s.lines {
				match, def := u.match(s.path, line), u.isDefLine(line)
				if match {
					matched++
					if def {
						defLines++
					}
				}
				symbolDefChecks = count
				got := u.callsAt(s.path, line)
				symbolDefChecks = nil
				if got != (!def && match) {
					t.Fatalf("%s %s: %q: callsAt %v, match %v, definition %v", u.key, s.path, line, got, match, def)
				}
			}
		}
	}
	if defLines == 0 {
		t.Fatal("no matching definition line, so S1 is not exercised")
	}
	if checks != matched {
		t.Fatalf("definition check ran %d times for %d matching lines", checks, matched)
	}
}
