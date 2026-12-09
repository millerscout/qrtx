package qrtx

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func callFlowSteps(t *testing.T, v ArchView, flowTitle string) []string {
	t.Helper()
	for _, s := range v.Specs {
		for _, f := range s.Flows {
			if strings.HasPrefix(f.Title, flowTitle) {
				var out []string
				for _, st := range f.Steps {
					out = append(out, st.From+">"+st.To+":"+st.Label)
				}
				return out
			}
		}
	}
	return nil
}

func TestCallgraphFlowFromCalls(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"cmd/app/main.go": "package main\nimport (\n\t\"example.com/m/svc\"\n\tst \"example.com/m/store\"\n)\nfunc main() { svc.Run(); svc.Alpha(); st.Open() }\n",
		"svc/svc.go":      "package svc\nimport \"example.com/m/store\"\nfunc Run() { store.Save() }\nfunc Alpha() {}\n",
		"store/store.go":  "package store\nfunc Save() {}\nfunc Open() {}\n",
	})
	v, err := BuildArchView(root)
	if err != nil {
		t.Fatal(err)
	}
	// the flow follows the first unvisited callee in sorted order, labelled with the first function called there
	got := strings.Join(callFlowSteps(t, v, "Calls from cmd/app (syntactic)"), " ")
	// store sorts before svc and calls nothing, so the chain ends there
	if got != "cmd_app>store:calls Open" {
		t.Fatalf("flow = %q", got)
	}
	if v.Finder != "syntactic" {
		t.Errorf("Finder = %q", v.Finder)
	}
}

func TestCallgraphChainAndLabels(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"cmd/app/main.go": "package main\nimport \"example.com/m/svc\"\nfunc main() { svc.Run(); svc.Alpha() }\n",
		"svc/svc.go":      "package svc\nimport \"example.com/m/store\"\nfunc Run() { store.Save() }\nfunc Alpha() {}\n",
		"store/store.go":  "package store\nfunc Save() {}\n",
	})
	v, _ := BuildArchView(root)
	got := strings.Join(callFlowSteps(t, v, "Calls from cmd/app"), " ")
	if got != "cmd_app>svc:calls Alpha svc>store:calls Save" {
		t.Fatalf("flow = %q", got)
	}
}

func TestCallgraphImportFallbackAndShadow(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		// imported, never called: and a local variable named like the package is not a call
		"cmd/app/main.go": "package main\nimport _ \"example.com/m/svc\"\nimport \"example.com/m/store\"\nfunc main() { store := 1; _ = store }\nvar _ = store.Save\n",
		"svc/svc.go":      "package svc\n",
		"store/store.go":  "package store\nfunc Save() {}\n",
	})
	v, _ := BuildArchView(root)
	if got := callFlowSteps(t, v, "Calls from"); got != nil {
		t.Fatalf("calls found where none exist: %v", got)
	}
	got := strings.Join(callFlowSteps(t, v, "Imports from cmd/app"), " ")
	if got != "cmd_app>store:imports" {
		t.Fatalf("fallback flow = %q", got)
	}
}

func TestCallgraphTypeErrorAndSyntaxError(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"cmd/app/main.go": "package main\nimport \"example.com/m/svc\"\nfunc main() { var x int = \"s\"; svc.Run() }\n",
		"svc/svc.go":      "package svc\nfunc Run() {}\n",
		"svc/broken.go":   "package svc\nfunc Broken( {\n",
	})
	v, err := BuildArchView(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(callFlowSteps(t, v, "Calls from cmd/app"), " "); got != "cmd_app>svc:calls Run" {
		t.Fatalf("type error file: flow = %q", got)
	}
	if len(v.Warnings) != 1 || !strings.Contains(v.Warnings[0], "svc/broken.go") {
		t.Fatalf("warnings = %q", v.Warnings)
	}
}

// S7: the page of a diagram found by a call finder says which one, in a note
// under its heading, now that no flow title carries it.
func TestDocsGenFinderNamed(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"cmd/app/main.go":  "package main\nimport \"example.com/m/a\"\nfunc main() { a.F() }\n",
		"cmd/tool/main.go": "package main\nimport \"example.com/m/a\"\nfunc main() { a.F() }\n",
		"a/a.go":           "package a\nfunc F() {}\n",
	})
	out, err := GenerateDocs(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	page := out.HTML["architecture.html"]
	if !strings.Contains(page, `<p class="note">Calls found by the syntactic call finder.</p>`) {
		t.Error("the architecture page does not name the call finder in a note")
	}
	if strings.Contains(page, `class="tab"`) {
		t.Error("the architecture page has a tab per entry package")
	}
}

func TestCallgraphCycleAndDeterminism(t *testing.T) {
	root := fixtureModule(t, map[string]string{
		"cmd/app/main.go": "package main\nimport \"example.com/m/a\"\nfunc main() { a.F() }\n",
		"a/a.go":          "package a\nimport \"example.com/m/b\"\nfunc F() { b.G() }\n",
		"b/b.go":          "package b\nimport \"example.com/m/a\"\nfunc G() { a.F() }\n",
	})
	v, _ := BuildArchView(root)
	if got := strings.Join(callFlowSteps(t, v, "Calls from cmd/app"), " "); got != "cmd_app>a:calls F a>b:calls G" {
		t.Fatalf("cycle flow = %q", got)
	}
	for _, s := range v.Specs {
		if p := LintSpec(s); len(p) != 0 {
			t.Errorf("lint: %v", p)
		}
	}
	a, _ := GenerateDocs(root, nil)
	b, _ := GenerateDocs(root, nil)
	if a.Pages["generated/architecture.md"] != b.Pages["generated/architecture.md"] {
		t.Error("architecture page differs between runs")
	}
	page := a.Pages["generated/architecture.md"]
	if !strings.Contains(page, "(syntactic)") {
		t.Error("page does not name the finder")
	}
	for _, bad := range []string{"2026", "T00:", "UTC"} {
		if strings.Contains(page, bad) {
			t.Errorf("page carries a date or time (%q)", bad)
		}
	}
}

func TestCallgraphTypesSeesInterfaceCalls(t *testing.T) {
	if testing.Short() {
		t.Skip("loads the module with the go command")
	}
	root := fixtureModule(t, map[string]string{
		"cmd/app/main.go": "package main\nimport (\n\t\"example.com/m/iface\"\n\t\"example.com/m/impl\"\n)\nfunc main() { var s iface.S = impl.New(); s.Do() }\n",
		"iface/iface.go":  "package iface\ntype S interface{ Do() }\n",
		"impl/impl.go":    "package impl\ntype T struct{}\nfunc (T) Do() {}\nfunc New() T { return T{} }\n",
	})
	syn, _ := BuildArchView(root)
	typ, err := BuildArchViewWith(root, TypesFinder)
	if err != nil {
		t.Fatal(err)
	}
	if typ.Finder != "type-checked" {
		t.Errorf("Finder = %q", typ.Finder)
	}
	// both see impl.New; only the type-checked one sees the interface method on iface
	synFlow := strings.Join(callFlowSteps(t, syn, "Calls from cmd/app"), " ")
	typFlow := strings.Join(callFlowSteps(t, typ, "Calls from cmd/app"), " ")
	if !strings.Contains(synFlow, "impl:calls New") || strings.Contains(synFlow, "iface") {
		t.Errorf("syntactic flow = %q", synFlow)
	}
	if !strings.Contains(typFlow, "calls Do") {
		t.Errorf("type-checked flow = %q", typFlow)
	}
}

func TestCallgraphTypesFailureOnNoModule(t *testing.T) {
	if testing.Short() {
		t.Skip("loads the module with the go command")
	}
	root := t.TempDir() // no go.mod
	if _, _, err := typedCalls(root, []goModule{{Dir: ".", Path: "example.com/m"}}, []string{"a"}); err == nil {
		t.Fatal("want an error when the module cannot be loaded")
	}
}

func callgraphFixture(t *testing.T) string {
	return fixtureModule(t, map[string]string{
		"cmd/app/main.go": "package main\nimport \"example.com/m/svc\"\nfunc main() { svc.Run() }\n",
		"svc/svc.go":      "package svc\nfunc Run() {}\n",
	})
}

func TestCallgraphWindowAutoRun(t *testing.T) {
	if testing.Short() {
		t.Skip("loads the module with the go command")
	}
	root := callgraphFixture(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	gen := func(requested string, at time.Time) DocsOutput {
		o, err := GenerateDocsCallgraph(root, nil, requested, at, &out)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	// S5: never ran, so due once
	if o := gen("", now); o.Arch.Finder != CallFinderTypes {
		t.Fatalf("first run used %q", o.Arch.Finder)
	}
	st, _, _ := LoadDocsState(root)
	if st.CallgraphTypesResult != "ok" || st.CallgraphTypesAt != now.Format(time.RFC3339) {
		t.Fatalf("state = %+v", st)
	}
	// inside the window the default finder runs
	if o := gen("", now.Add(29*24*time.Hour)); o.Arch.Finder != CallFinderSyntactic {
		t.Fatalf("inside the window used %q", o.Arch.Finder)
	}
	// S6: on request inside the window, which restarts it
	later := now.Add(10 * 24 * time.Hour)
	if o := gen("types", later); o.Arch.Finder != CallFinderTypes {
		t.Fatalf("--callgraph types used %q", o.Arch.Finder)
	}
	st, _, _ = LoadDocsState(root)
	if st.CallgraphTypesAt != later.Format(time.RFC3339) {
		t.Fatalf("window did not restart: %+v", st)
	}
	if o := gen("", later.Add(29*24*time.Hour)); o.Arch.Finder != CallFinderSyntactic {
		t.Fatal("restarted window not honoured")
	}
	// past the window it is due again
	if o := gen("", later.Add(31*24*time.Hour)); o.Arch.Finder != CallFinderTypes {
		t.Fatal("not due after the window")
	}
	// the state survives a normal generation record
	if err := RecordDocsState(root, gen("syntactic", later)); err != nil {
		t.Fatal(err)
	}
	if st, _, _ = LoadDocsState(root); st.CallgraphTypesResult != "ok" {
		t.Errorf("RecordDocsState dropped the run: %+v", st)
	}
}

func TestCallgraphTypesFailureFallsBack(t *testing.T) {
	if testing.Short() {
		t.Skip("loads the module with the go command")
	}
	root := t.TempDir() // a module whose only package imports what cannot be loaded
	os.MkdirAll(filepath.Join(root, "cmd", "app"), 0o755)
	os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x.io/app\n\nrequire (\n"), 0o644) // a go.mod the go command rejects
	os.WriteFile(filepath.Join(root, "cmd", "app", "main.go"), []byte("package main\nfunc main() {}\n"), 0o644)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	o, err := GenerateDocsCallgraph(root, nil, "", now, &out)
	if err != nil {
		t.Fatalf("a failed type-checked run failed docs gen: %v", err)
	}
	if o.Arch.Finder != CallFinderSyntactic || !strings.Contains(out.String(), "type-checked call finder failed") {
		t.Fatalf("finder %q, output %q", o.Arch.Finder, out.String())
	}
	st, _, _ := LoadDocsState(root)
	if st.CallgraphTypesResult != "failed" {
		t.Fatalf("state = %+v", st)
	}
	out.Reset()
	if _, err := GenerateDocsCallgraph(root, nil, "", now.Add(24*time.Hour), &out); err != nil || out.Len() != 0 {
		t.Fatalf("retried inside the window: %v %q", err, out.String())
	}
}

func TestCallgraphConfig(t *testing.T) {
	root := callgraphFixture(t)
	write := func(y string) {
		os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(y), 0o644)
	}
	if auto, w, err := CallgraphSettings(root); err != nil || !auto || w != 30*24*time.Hour {
		t.Fatalf("defaults: %v %v %v", auto, w, err)
	}
	write("docs:\n  callgraph:\n    auto: \"off\"\n    window_days: 7\n")
	if auto, w, err := CallgraphSettings(root); err != nil || auto || w != 7*24*time.Hour {
		t.Fatalf("custom: %v %v %v", auto, w, err)
	}
	// S11: auto off never runs the type-checked finder by itself
	var out bytes.Buffer
	o, err := GenerateDocsCallgraph(root, nil, "", time.Now(), &out)
	if err != nil || o.Arch.Finder != CallFinderSyntactic {
		t.Fatalf("auto off: %v %q", err, o.Arch.Finder)
	}
	if !testing.Short() {
		if o, err = GenerateDocsCallgraph(root, nil, "types", time.Now(), &out); err != nil || o.Arch.Finder != CallFinderTypes {
			t.Fatalf("--callgraph types with auto off: %v %q", err, o.Arch.Finder)
		}
	}
	// S13: bad values name their key
	for y, key := range map[string]string{
		"docs:\n  callgraph:\n    window_days: 0\n":   "docs.callgraph.window_days",
		"docs:\n  callgraph:\n    window_days: abc\n": "docs.callgraph.window_days",
		"docs:\n  callgraph:\n    auto: sometimes\n":  "docs.callgraph.auto",
	} {
		write(y)
		if _, _, err := CallgraphSettings(root); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%q: %v", y, err)
		}
		if _, err := GenerateDocsCallgraph(root, nil, "", time.Now(), &out); err == nil {
			t.Errorf("%q: docs gen accepted it", y)
		}
	}
	if _, err := GenerateDocsCallgraph(root, nil, "bogus", time.Now(), &out); err == nil {
		t.Error("unknown --callgraph value accepted")
	}
}

func TestCallgraphTypesDue(t *testing.T) {
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	if due, next := TypesDue(DocsState{}, 30*24*time.Hour, now); !due || !next.IsZero() {
		t.Errorf("never ran: %v %v", due, next)
	}
	st := DocsState{CallgraphTypesAt: now.Format(time.RFC3339), CallgraphTypesResult: "failed"}
	if due, next := TypesDue(st, 30*24*time.Hour, now.Add(24*time.Hour)); due || !next.Equal(now.Add(30*24*time.Hour)) {
		t.Errorf("failed run inside the window: %v %v", due, next)
	}
}

func TestCallgraphTypesStdlibImport(t *testing.T) {
	if testing.Short() {
		t.Skip("loads the module with the go command")
	}
	root := fixtureModule(t, map[string]string{
		"cmd/app/main.go": "package main\nimport (\n\t\"fmt\"\n\t\"os\"\n\t\"example.com/m/svc\"\n)\nfunc main() { fmt.Fprintln(os.Stderr, \"x\"); svc.Run() }\n",
		"svc/svc.go":      "package svc\nimport \"os\"\nfunc Run() { _ = os.Args }\n",
	})
	v, err := BuildArchViewWith(root, TypesFinder)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(callFlowSteps(t, v, "Calls from cmd/app"), " "); got != "cmd_app>svc:calls Run" {
		t.Fatalf("flow = %q", got)
	}
}

func TestCallgraphPageNamesFinderAndOddState(t *testing.T) {
	root := callgraphFixture(t)
	o, err := GenerateDocsWith(root, nil, SyntacticFinder)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(o.Pages["generated/architecture.md"], "Call finder: syntactic\n") {
		t.Errorf("page does not open with the finder:\n%.80s", o.Pages["generated/architecture.md"])
	}
	// a state date in the future (clock moved back) is due
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	st := DocsState{CallgraphTypesAt: now.Add(400 * 24 * time.Hour).Format(time.RFC3339), CallgraphTypesResult: "ok"}
	if due, _ := TypesDue(st, 30*24*time.Hour, now); !due {
		t.Error("a future run date suppressed the automatic run")
	}
	// an unreadable state is "never ran" in the automatic path, with a warning
	dir, _ := ensureTrackerStateDir(root)
	os.WriteFile(filepath.Join(dir, "docs-state.json"), []byte("{not json"), 0o644)
	var out bytes.Buffer
	if _, err := GenerateDocsCallgraph(root, nil, "syntactic", now, &out); err != nil {
		t.Fatalf("syntactic run with a corrupt state: %v", err)
	}
	o2, err := GenerateDocsCallgraph(root, nil, "", now, &out)
	if err != nil {
		t.Fatalf("docs gen with a corrupt state: %v", err)
	}
	if !strings.Contains(out.String(), "could not read the docs state") || o2.Arch.Finder == "" {
		t.Errorf("output %q finder %q", out.String(), o2.Arch.Finder)
	}
}
