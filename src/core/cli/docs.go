package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/wiki"
)

const docsUsage = "Usage: %s docs lint [--hand] <spec.json|-> | gen [--change <slug>] [--callgraph types|syntactic] [--emit-specs <dir>] [--no-llm] [--animate-local] [--animate-wiki] [--gif] [--apng] [--webp] [--anim-max-kb <KiB>] [--no-animate] [--local-only] [--open] [--default-diagram <page>=<view id>] | preview [--change <slug>] [--callgraph types|syntactic] [--page <name> [--full] | --diagram <id> | --spec <file|-> [--hand]] | features [--change <slug>] [--check] | publish --retry | status [--graph]\n" +
	"  lint checks a diagram spec (nodes and linear flows) and prints each problem with its\n" +
	"  flow and step; it exits 1 when there is one. - reads the spec from stdin.\n" +
	"  preview shows what gen would write, or one diagram, and writes nothing.\n" +
	"  gen --local-only writes docs/generated and the docs state, and leaves the wiki alone;\n" +
	"  --open opens each page in the browser; on a terminal gen asks which diagram a page\n" +
	"  with several opens on and remembers it (--default-diagram sets it without asking).\n" +
	"  terms goes at the top level of a hand-written spec and explains an id that a box\n" +
	"  mentions, so gen stops warning that the id has no entry in terms:\n" +
	"    {\"id\":\"x\",\"nodes\":[{\"id\":\"oq\",\"label\":\"Open question OQ-15\",\"role\":\"ext\"}],\"terms\":{\"OQ-15\":\"one sentence on what it asks\"}}\n"

// specSummary lists what a sequence spec holds, since its counts of nodes and
// flows are 0 and read as an empty result.
func specSummary(spec qrtx.DocSpec) []string {
	if qrtx.KindOf(spec) != qrtx.KindSequence {
		return nil
	}
	out := []string{fmt.Sprintf("  participants (%d):", len(spec.Participants))}
	for _, p := range spec.Participants {
		out = append(out, fmt.Sprintf("    %s: %s", p.ID, p.Label))
	}
	out = append(out, fmt.Sprintf("  messages (%d):", len(spec.Messages)))
	for i, m := range spec.Messages {
		arrow := "->"
		if m.Reply {
			arrow = "-->"
		}
		out = append(out, fmt.Sprintf("    %d. %s %s %s: %s", i+1, m.From, arrow, m.To, m.Label))
	}
	return out
}

func runDocs(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintf(stderr, docsUsage, qrtx.CLIName)
		return fmt.Errorf("docs: want lint, gen, preview, features, publish or status")
	}
	switch args[0] {
	case "lint":
		return runDocsLint(args[1:], stdout)
	case "gen":
		return runDocsGen(args[1:], stdout)
	case "preview":
		return runDocsPreview(args[1:], stdout)
	case "features":
		return runDocsFeatures(args[1:], stdout)
	case "publish":
		return runDocsPublish(args[1:], stdout)
	case "status":
		return runDocsStatus(args[1:], stdout)
	}
	fmt.Fprintf(stderr, docsUsage, qrtx.CLIName)
	return fmt.Errorf("docs: unknown subcommand %q", args[0])
}

// docsStdin is where `docs lint -` and `docs preview --spec -` read a spec.
var docsStdin io.Reader = os.Stdin

// readSpecArg reads the spec named by a file argument, or from stdin for "-".
func readSpecArg(arg string) (raw []byte, name string, fromStdin bool, err error) {
	if arg == "-" {
		raw, err = io.ReadAll(io.LimitReader(docsStdin, 1<<20+1))
		if err == nil && len(raw) > 1<<20 {
			err = fmt.Errorf("the spec on stdin is larger than 1 MiB")
		}
		return raw, "stdin", true, err
	}
	raw, err = os.ReadFile(arg)
	return raw, arg, false, err
}

// lintSpecArg lints the spec read from arg. A file in a change's diagrams
// folder is hand-written: it gets the larger limits, and its opens are
// resolved. A spec on stdin has no path, so its opens are not resolved; hand
// asks for the larger limits for it, or for a file elsewhere.
func lintSpecArg(arg string, hand bool) (spec qrtx.DocSpec, problems []string, opensUnchecked bool, err error) {
	raw, name, fromStdin, err := readSpecArg(arg)
	if err != nil {
		return spec, nil, false, err
	}
	if spec, err = qrtx.ParseSpec(raw); err != nil {
		return spec, nil, false, err
	}
	problems = qrtx.LintSpec(spec)
	abs, aerr := filepath.Abs(arg)
	handPath := !fromStdin && aerr == nil && qrtx.IsHandSpecPath(abs)
	if hand || handPath {
		problems = qrtx.LintSpecLimits(spec, qrtx.MaxHandSpecNodes, qrtx.MaxHandSpecFlows)
	}
	if handPath {
		// inside a change's diagrams folder the targets of opens are checked
		// too, against the diagrams of that change and of the active ones
		problems = append(problems, qrtx.ResolveFileOpens(abs, spec)...)
	}
	for i, p := range problems {
		problems[i] = name + ": " + p
	}
	return spec, problems, !handPath && qrtx.HasOpens(spec), nil
}

func runDocsLint(args []string, stdout io.Writer) error {
	hand := false
	var files []string
	for _, a := range args {
		if a == "--hand" {
			hand = true
			continue
		}
		if strings.HasPrefix(a, "--") {
			return fmt.Errorf("docs lint: unknown argument %q", a)
		}
		files = append(files, a)
	}
	if len(files) != 1 {
		return fmt.Errorf("docs lint: want one spec file, or - for stdin, and optionally --hand")
	}
	spec, problems, opensUnchecked, err := lintSpecArg(files[0], hand)
	if err != nil {
		return err
	}
	if len(problems) == 0 {
		fmt.Fprintf(stdout, "spec %s: OK (%d nodes, %d flows)\n", spec.ID, len(spec.Nodes), len(spec.Flows))
		for _, l := range specSummary(spec) {
			fmt.Fprintln(stdout, l)
		}
		if opensUnchecked && files[0] == "-" {
			fmt.Fprintln(stdout, "opens: not checked (the spec came from stdin, which has no path to resolve them against)")
		}
		return nil
	}
	for _, p := range problems {
		fmt.Fprintf(stdout, "lint: %s\n", p)
	}
	return fmt.Errorf("docs lint: %d problem(s): %s", len(problems), strings.SplitN(problems[0], "\n", 2)[0])
}

// runDocsPreview shows what `docs gen` would write, or one diagram, and writes
// nothing: it builds in memory with the call finder, never the LLM command, and
// never touches the wiki, the publish queue, the docs state or docs/generated.
func runDocsPreview(args []string, stdout io.Writer) error {
	var slugs []string
	callgraph, page, diagram, specArg := "", "", "", ""
	full, hand := false, false
	pageGiven, diagramGiven := false, false
	next := func(i *int, flag string) (string, error) {
		if *i+1 >= len(args) {
			return "", fmt.Errorf("docs preview: %s needs a value", flag)
		}
		*i++
		return args[*i], nil
	}
	for i := 0; i < len(args); i++ {
		var err error
		switch args[i] {
		case "--change":
			var s string
			if s, err = next(&i, "--change"); err == nil {
				slugs = append(slugs, s)
			}
		case "--callgraph":
			callgraph, err = next(&i, "--callgraph")
		case "--page":
			page, err = next(&i, "--page")
			pageGiven = true
		case "--diagram":
			diagram, err = next(&i, "--diagram")
			diagramGiven = true
		case "--spec":
			specArg, err = next(&i, "--spec")
		case "--full":
			full = true
		case "--hand":
			hand = true
		default:
			return fmt.Errorf("docs preview: unknown argument %q", args[i])
		}
		if err != nil {
			return err
		}
	}
	if specArg != "" {
		if pageGiven || diagramGiven || len(slugs) > 0 || callgraph != "" {
			return fmt.Errorf("docs preview: --spec stands alone; it takes only --hand")
		}
		spec, problems, opensUnchecked, err := lintSpecArg(specArg, hand)
		if err != nil {
			return err
		}
		if len(problems) > 0 {
			for _, p := range problems {
				fmt.Fprintf(stdout, "lint: %s\n", p)
			}
			return fmt.Errorf("docs preview: %d problem(s): %s", len(problems), strings.SplitN(problems[0], "\n", 2)[0])
		}
		fmt.Fprintf(stdout, "spec %s: OK (%d nodes, %d flows)\n", spec.ID, len(spec.Nodes), len(spec.Flows))
		for _, l := range specSummary(spec) {
			fmt.Fprintln(stdout, l)
		}
		if opensUnchecked && specArg == "-" {
			fmt.Fprintln(stdout, "opens: not checked (the spec came from stdin, which has no path to resolve them against)")
		}
		fmt.Fprintf(stdout, "\n%s\n%s", qrtx.RenderSpecMarkdown(spec), qrtx.DiagramMermaid(spec))
		return nil
	}
	if hand {
		return fmt.Errorf("docs preview: --hand goes with --spec")
	}
	if pageGiven && diagramGiven {
		return fmt.Errorf("docs preview: pass --page or --diagram, not both")
	}
	if callgraph != "" && callgraph != "types" && callgraph != "syntactic" {
		return fmt.Errorf("docs preview: --callgraph wants types or syntactic, not %q", callgraph)
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	if len(slugs) == 0 {
		if slugs, err = qrtx.ListChanges(root); err != nil {
			return err
		}
	}
	finder := qrtx.SyntacticFinder
	if callgraph == "types" {
		finder = qrtx.TypesFinder
	}
	out, err := qrtx.GenerateDocsWith(root, slugs, finder, qrtx.WithoutLLM())
	if err != nil && finder.Name == qrtx.CallFinderTypes {
		fmt.Fprintf(stdout, "docs: the type-checked call finder failed (%v); used the syntactic one\n", err)
		out, err = qrtx.GenerateDocsWith(root, slugs, qrtx.SyntacticFinder, qrtx.WithoutLLM())
	}
	if err != nil {
		return err
	}
	switch {
	case pageGiven:
		text, err := qrtx.PreviewPage(out, page, full)
		if err != nil {
			return fmt.Errorf("docs preview: %w", err)
		}
		fmt.Fprint(stdout, text)
	case diagramGiven:
		pg, spec, err := qrtx.FindDiagram(out, diagram)
		if err != nil {
			return fmt.Errorf("docs preview: %w", err)
		}
		fmt.Fprintf(stdout, "%s/%s: %s\n\n%s", pg, spec.ID, spec.Title, qrtx.DiagramMermaid(spec))
	default:
		if out.Arch.Finder != "" {
			fmt.Fprintf(stdout, "docs preview: call graph: %s finder (nothing is written; the type-checked one runs only with --callgraph types, whatever docs.callgraph.auto says)\n", out.Arch.Finder)
		}
		for _, e := range qrtx.PreviewIndex(out) {
			fmt.Fprintf(stdout, "  %-28s %7d bytes  diagrams: %s\n", e.Page, e.Size, strings.Join(e.SpecIDs, ", "))
		}
		for _, w := range out.Arch.Warnings {
			fmt.Fprintf(stdout, "docs: warning: %s\n", w)
		}
		fmt.Fprintf(stdout, "print one with --page <name>, or --diagram <id> (<page>/<id> when an id is on two pages)\n")
	}
	return nil
}

func runDocsGen(args []string, stdout io.Writer) error {
	var slugs []string
	callgraph := ""
	animateWiki, noAnimate := false, false
	emitDir := ""
	localOnly, openPages := false, false
	var animFormats []string // the animated image formats asked for, in order
	animMaxKB := 0
	flagDefaults := map[string]string{}
	var opts []qrtx.DocsOption
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--change":
			if i+1 >= len(args) {
				return fmt.Errorf("docs gen: --change needs a slug")
			}
			i++
			slugs = append(slugs, args[i])
		case "--callgraph":
			if i+1 >= len(args) {
				return fmt.Errorf("docs gen: --callgraph needs types or syntactic")
			}
			i++
			callgraph = args[i]
		case "--emit-specs":
			if i+1 >= len(args) {
				return fmt.Errorf("docs gen: --emit-specs needs a folder")
			}
			i++
			emitDir = args[i]
		case "--no-llm":
			opts = append(opts, qrtx.WithoutLLM())
		case "--animate-local":
			opts = append(opts, qrtx.WithAnimateLocal())
		case "--animate-wiki":
			opts = append(opts, qrtx.WithAnimateWiki())
			animateWiki = true
		case "--no-animate":
			noAnimate = true
		case "--local-only":
			localOnly = true
		case "--gif", "--apng", "--webp":
			animFormats = append(animFormats, strings.TrimPrefix(args[i], "--"))
		case "--anim-max-kb":
			if i+1 >= len(args) {
				return fmt.Errorf("docs gen: --anim-max-kb needs a size in KiB")
			}
			i++
			n, perr := strconv.Atoi(args[i])
			if perr != nil || n <= 0 {
				return fmt.Errorf("docs gen: --anim-max-kb wants a whole number of KiB above 0, not %q", args[i])
			}
			animMaxKB = n
		case "--open":
			openPages = true
		case "--default-diagram":
			if i+1 >= len(args) {
				return fmt.Errorf("docs gen: --default-diagram needs <page>=<view id>")
			}
			i++
			page, id, ok := strings.Cut(args[i], "=")
			if !ok || page == "" || id == "" {
				return fmt.Errorf("docs gen: --default-diagram wants <page>=<view id>, not %q", args[i])
			}
			flagDefaults[page] = id
		default:
			return fmt.Errorf("docs gen: unknown argument %q", args[i])
		}
	}
	for _, f := range animFormats {
		opts = append(opts, qrtx.WithAnimation(f, animMaxKB))
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	// docs.animate is checked before anything is written; its formats come after
	// the flags', so a format named on the command line is the embedded one
	setting, err := qrtx.AnimateSettings(root)
	if err != nil {
		return fmt.Errorf("docs gen: %w", err)
	}
	// a queued publish applies the list, so --no-animate does not send it
	holdQueue := false
	if noAnimate {
		holdQueue = len(setting.Options(0)) > 0
		setting = qrtx.DocsAnimation{}
	}
	opts = append(opts, setting.Options(animMaxKB)...)
	animFormats = append(animFormats, setting.Formats...)
	if len(slugs) == 0 {
		if slugs, err = qrtx.ListChanges(root); err != nil {
			return err
		}
	}
	// --local-only never opens the wiki: nothing under it is read or written
	var store wiki.Store
	wikiRoot := ""
	if !localOnly {
		var mode string
		store, wikiRoot, err = qrtx.OpenDocsWiki(root)
		if err != nil {
			return err
		}
		mode, err = qrtx.WikiMode(root)
		if err != nil {
			return err
		}
		if mode == qrtx.WikiModePR {
			fmt.Fprintf(stdout, "docs: wiki mode is pr: the publish queue is left alone (run `%s docs publish --retry` to open its pull requests)\n", qrtx.CLIName)
		} else if holdQueue {
			if q, _ := qrtx.ListDocsQueue(root); len(q) > 0 {
				fmt.Fprintf(stdout, "docs: --no-animate: the publish queue is left alone (run `%s docs publish --retry` to send it)\n", qrtx.CLIName)
			}
		} else if _, rerr := qrtx.RetryDocsQueue(root, stdout); rerr != nil {
			fmt.Fprintf(stdout, "docs: could not read the publish queue: %v\n", rerr)
		}
	}
	out, err := qrtx.GenerateDocsCallgraph(root, slugs, callgraph, time.Now(), stdout, opts...)
	if err != nil {
		return err
	}
	var rep qrtx.PublishReport
	if !localOnly {
		rep, err = qrtx.PublishDocs(store, out)
		if err != nil {
			var ae *qrtx.AdapterError
			if errors.As(err, &ae) {
				return fmt.Errorf("docs gen: %w", err)
			}
			return fmt.Errorf("docs gen: %w (nothing in the wiki was changed by the page that failed; fix the markers and run it again)", err)
		}
	}
	if err := chooseDefaultDiagrams(root, out, flagDefaults, stdout); err != nil {
		return err
	}
	written, err := qrtx.WriteDocsHTMLNames(root, out)
	if err != nil {
		return err
	}
	html := len(written)
	if err := qrtx.RecordDocsState(root, out); err != nil {
		fmt.Fprintf(stdout, "docs: warning: could not record docs state: %v\n", err)
	}
	if emitDir != "" {
		files, werr := qrtx.WriteDocsSpecs(out, emitDir)
		if werr != nil {
			return fmt.Errorf("docs gen: --emit-specs: %w", werr)
		}
		fmt.Fprintf(stdout, "docs: %d spec file(s) written to %s (lint them with `%s docs lint <file>`, hand-written ones spec-*__*.json with --hand)\n", len(files), emitDir, qrtx.CLIName)
	}
	if localOnly {
		fmt.Fprintln(stdout, "wiki: not touched (--local-only)")
	} else {
		rel := qrtx.WikiLabel(root, wikiRoot)
		fmt.Fprintf(stdout, "wiki %s: %d page(s) and %d asset(s) written, %d unchanged\n", rel, rep.Pages, rep.Assets, rep.Unchanged)
	}
	fmt.Fprintf(stdout, "docs/generated: %d html page(s) written (local only, not published)\n", html)
	files := qrtx.DocsHTMLReport(root, out, written)
	for _, f := range files {
		state := "unchanged"
		if f.Written {
			state = "written"
		}
		fmt.Fprintf(stdout, "  docs/generated/%s  %d bytes  %d diagram(s)  %s  %s\n", f.Name, f.Size, f.Views, state, f.URL)
	}
	if len(files) == 0 {
		fmt.Fprintln(stdout, "  no html page was generated")
	}
	if len(animFormats) > 0 {
		if err := reportAnimations(root, out, stdout); err != nil {
			return err
		}
	}
	if openPages {
		openGeneratedPages(files, stdout)
	}
	if out.Arch.Finder != "" {
		fmt.Fprintf(stdout, "docs: call graph: %s finder\n", out.Arch.Finder)
	}
	for _, w := range out.Arch.Warnings {
		fmt.Fprintf(stdout, "docs: warning: %s\n", w)
	}
	for _, w := range out.Warnings {
		fmt.Fprintf(stdout, "docs: warning: %s\n", w)
	}
	for _, w := range out.LLMWarnings {
		fmt.Fprintf(stdout, "docs: warning: %s\n", w)
	}
	if animateWiki || setting.Wiki {
		source := "--animate-wiki"
		if !animateWiki {
			source = "docs.animate wiki"
		}
		fmt.Fprintf(stdout, "docs: warning: %s animates the Mermaid edges of the wiki pages, which was checked on Mermaid 11.4 (older 11.x is untested, and Mermaid 10 does not draw them)\n", source)
	}
	if errors.Is(out.ArchErr, qrtx.ErrNoComponents) { // no first-party package: no architecture page, and not a failure
		fmt.Fprintln(stdout, "docs: no architecture page: "+out.ArchErr.Error())
		if store != nil {
			if _, gerr := store.GetPage("generated/architecture.md"); gerr == nil {
				fmt.Fprintln(stdout, "docs: warning: generated/architecture.md from an earlier run is still in the wiki and is now stale; delete it if it should go")
			}
		}
		return nil
	}
	if out.ArchErr != nil {
		return fmt.Errorf("docs gen: architecture view: %w", out.ArchErr)
	}
	return nil
}

func runDocsPublish(args []string, stdout io.Writer) error {
	if len(args) != 1 || args[0] != "--retry" {
		return fmt.Errorf("docs publish: want --retry")
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	res, err := qrtx.RetryDocsQueue(root, stdout)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "docs: %d publish(es) sent, %d still queued, %d ## Wiki tick(s) pending\n", res.Sent, res.Remaining, res.TickPending)
	if res.Remaining > 0 {
		return fmt.Errorf("docs publish: %d publish(es) still queued", res.Remaining)
	}
	return nil
}

func runDocsStatus(args []string, stdout io.Writer) error {
	graph := false
	switch {
	case len(args) == 0:
	case len(args) == 1 && args[0] == "--graph":
		graph = true
	default:
		return fmt.Errorf("docs status: takes no arguments except --graph")
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, "docs status")
	if mode, merr := qrtx.WikiMode(root); merr != nil {
		fmt.Fprintf(stdout, "  wiki mode: %v\n", merr)
	} else {
		fmt.Fprintf(stdout, "  wiki mode: %s\n", mode)
	}
	st, ok, err := qrtx.LoadDocsState(root)
	if err != nil {
		return err
	}
	if !ok {
		fmt.Fprintln(stdout, "  last generated: never (run `qrtx docs gen`)")
	} else {
		fmt.Fprintf(stdout, "  last generated: %s\n", st.LastGenerated)
		if st.Packages > 0 {
			fmt.Fprintf(stdout, "  packages with a contract: %d of %d\n", st.WithContract, st.Packages)
		} else {
			fmt.Fprintln(stdout, "  architecture: no first-party packages found, no architecture page")
		}
		fmt.Fprintf(stdout, "  scenarios with no mapped component: %d of %d\n", st.Unmapped, st.Scenarios)
		if st.DroppedFlows > 0 {
			fmt.Fprintf(stdout, "  architecture flows left out by the %d-flow limit: %d\n", qrtx.MaxSpecFlows, st.DroppedFlows)
		}
		printCallgraphStatus(root, st, stdout)
	}
	var store wiki.Store
	var wikiRoot string
	label, notCreated := qrtx.WikiNotCreated(root)
	if !notCreated {
		// opening the fs wiki creates its folder, so status skips it when absent
		store, wikiRoot, err = qrtx.OpenDocsWiki(root)
	}
	if notCreated {
		fmt.Fprintf(stdout, "  wiki %s: 0 generated page(s)\n", label)
	} else if err != nil {
		fmt.Fprintf(stdout, "  wiki: unavailable: %v\n", err)
	} else {
		rel := qrtx.WikiLabel(root, wikiRoot)
		if pages, err := store.ListPages("generated/"); err != nil {
			fmt.Fprintf(stdout, "  wiki: unavailable: %v\n", err)
		} else {
			fmt.Fprintf(stdout, "  wiki %s: %d generated page(s)\n", rel, len(pages))
			for _, p := range pages {
				fmt.Fprintf(stdout, "    %s  version %s\n", p.Path, p.Version)
			}
		}
	}
	q, err := qrtx.ListDocsQueue(root)
	if err != nil {
		return err
	}
	var unsent, ticks []qrtx.DocsQueueEntry
	for _, e := range q {
		if e.TickPending {
			ticks = append(ticks, e)
		} else {
			unsent = append(unsent, e)
		}
	}
	if len(unsent) == 0 {
		fmt.Fprintln(stdout, "  queued publishes: none")
	} else {
		fmt.Fprintf(stdout, "  queued publishes: %d (run `%s docs publish --retry`)\n", len(unsent), qrtx.CLIName)
		for _, e := range unsent {
			fmt.Fprintf(stdout, "    %s  queued %s\n", e.Slug, e.Queued)
		}
	}
	if len(ticks) > 0 {
		fmt.Fprintf(stdout, "  ## Wiki ticks pending: %d (published, but the box could not be written; run `%s docs publish --retry`)\n", len(ticks), qrtx.CLIName)
		for _, e := range ticks {
			fmt.Fprintf(stdout, "    %s\n", e.Slug)
		}
	}
	if graph {
		// the syntactic scan only parses; it is read-only and needs no docs state
		pkgs, err := qrtx.ScanGoPackages(root)
		if err != nil {
			return fmt.Errorf("docs status --graph: %w", err)
		}
		fmt.Fprint(stdout, qrtx.CallGraphMermaid(pkgs, "syntactic"))
	}
	return nil
}

// publishDocsAfterArchive queues the docs publish of an archived change and
// tries it once, when the repository has a docs.wiki block in .sdd.yaml. It never fails the archive: any problem is printed with the
// command that sends it later.
func publishDocsAfterArchive(root, slug string, stdout, stderr io.Writer) {
	if !qrtx.DocsEnabled(root) {
		return
	}
	if err := qrtx.QueueDocsPublish(root, slug); err != nil {
		fmt.Fprintf(stderr, "warning: docs: could not queue the publish of %s: %v; run `%s docs gen` later\n", slug, err, qrtx.CLIName)
		return
	}
	res, err := qrtx.RetryDocsQueue(root, stdout)
	if err != nil {
		fmt.Fprintf(stderr, "warning: docs: %v; run `%s docs publish --retry` later\n", err, qrtx.CLIName)
		return
	}
	if res.Remaining > 0 {
		fmt.Fprintf(stderr, "warning: docs: %d publish(es) stay queued; run `%s docs publish --retry` later\n", res.Remaining, qrtx.CLIName)
	}
}

// runDocsFeatures exports the scenarios of the named changes (every active
// change when none is named) to features/<slug>.feature.
func runDocsFeatures(args []string, stdout io.Writer) error {
	var slugs []string
	check := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--change":
			if i+1 >= len(args) {
				return fmt.Errorf("docs features: --change needs a slug")
			}
			i++
			slugs = append(slugs, args[i])
		case "--check":
			check = true
		default:
			return fmt.Errorf("docs features: unknown argument %q", args[i])
		}
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	if len(slugs) == 0 {
		if slugs, err = qrtx.ListChanges(root); err != nil {
			return err
		}
	}
	return qrtx.WriteFeatures(root, slugs, check, stdout)
}

// printCallgraphStatus prints the type-checked call finder's last run and when
// the automatic run is next due.
func printCallgraphStatus(root string, st qrtx.DocsState, stdout io.Writer) {
	auto, window, err := qrtx.CallgraphSettings(root)
	if err != nil {
		fmt.Fprintf(stdout, "  call graph: %v\n", err)
		return
	}
	if st.CallgraphTypesAt == "" {
		fmt.Fprintln(stdout, "  call graph: type-checked finder never ran")
	} else {
		fmt.Fprintf(stdout, "  call graph: type-checked finder last ran %s (%s)\n", st.CallgraphTypesAt, st.CallgraphTypesResult)
	}
	if !auto {
		fmt.Fprintln(stdout, "  call graph: automatic type-checked run is off (docs.callgraph.auto)")
		return
	}
	due, next := qrtx.TypesDue(st, window, time.Now())
	switch {
	case next.IsZero():
		fmt.Fprintln(stdout, "  call graph: next type-checked run: due now")
	case due:
		fmt.Fprintf(stdout, "  call graph: next type-checked run: due now (was due %s)\n", next.UTC().Format(time.RFC3339))
	default:
		fmt.Fprintf(stdout, "  call graph: next type-checked run: due %s\n", next.UTC().Format(time.RFC3339))
	}
}

// reportAnimations writes the animated images of out under docs/generated/anim
// and says what became of each: written, unchanged, or left out with the reason.
func reportAnimations(root string, out qrtx.DocsOutput, stdout io.Writer) error {
	rows, err := qrtx.WriteDocsAnimations(root, out)
	if err != nil {
		return fmt.Errorf("docs gen: animated images: %w", err)
	}
	for _, r := range rows {
		state := "unchanged"
		if r.Written {
			state = "written"
		}
		fmt.Fprintf(stdout, "  docs/generated/anim/%s  %s  %d bytes  %d frame(s)  %s  %s\n", r.Name, r.Format, r.Size, r.Frames, state, r.URL)
	}
	for _, r := range out.AnimRows {
		if r.Skip != "" {
			fmt.Fprintf(stdout, "  docs/generated/anim/%s  skipped: %s\n", r.Name, r.Skip)
		}
	}
	if len(out.AnimRows) == 0 {
		fmt.Fprintln(stdout, "docs: no animation written: no diagram has steps")
	}
	return nil
}
