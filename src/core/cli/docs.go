package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

const docsUsage = "Usage: %s docs lint <spec.json> | gen [--change <slug>] [--callgraph types|syntactic] [--no-llm] [--animate-local] [--animate-wiki] | features [--change <slug>] [--check] | publish --retry | status [--graph]\n" +
	"  lint checks a diagram spec (nodes and linear flows) and prints each problem with its\n" +
	"  flow and step; it exits 1 when there is one.\n"

func runDocs(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintf(stderr, docsUsage, qrtx.CLIName)
		return fmt.Errorf("docs: want lint, gen, features, publish or status")
	}
	switch args[0] {
	case "lint":
		return runDocsLint(args[1:], stdout)
	case "gen":
		return runDocsGen(args[1:], stdout)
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

func runDocsLint(args []string, stdout io.Writer) error {
	if len(args) != 1 {
		return fmt.Errorf("docs lint: want one spec file")
	}
	raw, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	spec, err := qrtx.ParseSpec(raw)
	if err != nil {
		return err
	}
	// a file in a change's diagrams folder is hand-written: it gets the larger
	// limits, and every error names the file
	problems := qrtx.LintSpec(spec)
	if abs, aerr := filepath.Abs(args[0]); aerr == nil && qrtx.IsHandSpecPath(abs) {
		problems = qrtx.LintSpecLimits(spec, qrtx.MaxHandSpecNodes, qrtx.MaxHandSpecFlows)
		// inside a change's diagrams folder the targets of opens are checked
		// too, against the diagrams of that change and of the active ones
		problems = append(problems, qrtx.ResolveFileOpens(abs, spec)...)
	}
	for i, p := range problems {
		problems[i] = args[0] + ": " + p
	}
	if len(problems) == 0 {
		fmt.Fprintf(stdout, "spec %s: OK (%d nodes, %d flows)\n", spec.ID, len(spec.Nodes), len(spec.Flows))
		return nil
	}
	for _, p := range problems {
		fmt.Fprintf(stdout, "lint: %s\n", p)
	}
	return fmt.Errorf("docs lint: %d problem(s): %s", len(problems), strings.SplitN(problems[0], "\n", 2)[0])
}

func runDocsGen(args []string, stdout io.Writer) error {
	var slugs []string
	callgraph := ""
	animateWiki := false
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
		case "--no-llm":
			opts = append(opts, qrtx.WithoutLLM())
		case "--animate-local":
			opts = append(opts, qrtx.WithAnimateLocal())
		case "--animate-wiki":
			opts = append(opts, qrtx.WithAnimateWiki())
			animateWiki = true
		default:
			return fmt.Errorf("docs gen: unknown argument %q", args[i])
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
	store, wikiRoot, err := qrtx.OpenDocsWiki(root)
	if err != nil {
		return err
	}
	mode, err := qrtx.WikiMode(root)
	if err != nil {
		return err
	}
	if mode == qrtx.WikiModePR {
		fmt.Fprintf(stdout, "docs: wiki mode is pr: the publish queue is left alone (run `%s docs publish --retry` to open its pull requests)\n", qrtx.CLIName)
	} else if _, rerr := qrtx.RetryDocsQueue(root, stdout); rerr != nil {
		fmt.Fprintf(stdout, "docs: could not read the publish queue: %v\n", rerr)
	}
	out, err := qrtx.GenerateDocsCallgraph(root, slugs, callgraph, time.Now(), stdout, opts...)
	if err != nil {
		return err
	}
	rep, err := qrtx.PublishDocs(store, out)
	if err != nil {
		var ae *qrtx.AdapterError
		if errors.As(err, &ae) {
			return fmt.Errorf("docs gen: %w", err)
		}
		return fmt.Errorf("docs gen: %w (nothing in the wiki was changed by the page that failed; fix the markers and run it again)", err)
	}
	html, err := qrtx.WriteDocsHTML(root, out)
	if err != nil {
		return err
	}
	if err := qrtx.RecordDocsState(root, out); err != nil {
		fmt.Fprintf(stdout, "docs: warning: could not record docs state: %v\n", err)
	}
	rel := qrtx.WikiLabel(root, wikiRoot)
	fmt.Fprintf(stdout, "wiki %s: %d page(s) and %d asset(s) written, %d unchanged\n", rel, rep.Pages, rep.Assets, rep.Unchanged)
	fmt.Fprintf(stdout, "docs/generated: %d html page(s) written (local only, not published)\n", html)
	if out.Arch.Finder != "" {
		fmt.Fprintf(stdout, "docs: call graph: %s finder\n", out.Arch.Finder)
	}
	for _, w := range out.Arch.Warnings {
		fmt.Fprintf(stdout, "docs: warning: %s\n", w)
	}
	for _, w := range out.LLMWarnings {
		fmt.Fprintf(stdout, "docs: warning: %s\n", w)
	}
	if animateWiki {
		fmt.Fprintln(stdout, "docs: warning: --animate-wiki animates the Mermaid edges of the wiki pages, which was checked on Mermaid 11.4 (older 11.x is untested, and Mermaid 10 does not draw them)")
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
		fmt.Fprintf(stdout, "  Go packages with a contract: %d of %d\n", st.WithContract, st.Packages)
		fmt.Fprintf(stdout, "  scenarios with no mapped component: %d of %d\n", st.Unmapped, st.Scenarios)
		if st.DroppedFlows > 0 {
			fmt.Fprintf(stdout, "  architecture flows left out by the %d-flow limit: %d\n", qrtx.MaxSpecFlows, st.DroppedFlows)
		}
		printCallgraphStatus(root, st, stdout)
	}
	store, wikiRoot, err := qrtx.OpenDocsWiki(root)
	if err != nil {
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
