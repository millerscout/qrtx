package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/millerscout/qrtx/src/core"
)

const domainUsage = "Usage: %s domain propose [--write] | apply [--yes]\n" +
	"  Prints candidate domains from top-level code directories, package contracts and\n" +
	"  the bracketed tags and labels of open issues, with evidence and issue counts.\n" +
	"  --write creates sdd/domains.yaml from them; it never overwrites one.\n" +
	"  apply lists the domain each open issue without a parent belongs to, by the match\n" +
	"  words of sdd/domains.yaml in its title or labels, and the issues matching none or\n" +
	"  several. With --yes it makes each a subtask of its domain's parent issue; an issue\n" +
	"  that has a parent is left alone, and running it again writes nothing new.\n"

func runDomain(args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 && args[0] == "apply" {
		return runDomainApply(args[1:], stdout, stderr)
	}
	if len(args) == 0 || args[0] != "propose" {
		fmt.Fprintf(stderr, domainUsage, qrtx.CLIName)
		return fmt.Errorf("domain: want propose or apply")
	}
	write := false
	for _, a := range args[1:] {
		if a != "--write" {
			return fmt.Errorf("domain propose: unknown argument %q", a)
		}
		write = true
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	cands, warn, err := qrtx.ProposeDomains(root)
	if err != nil {
		return err
	}
	if warn != "" {
		fmt.Fprintf(stderr, "warning: %s\n", warn)
	}
	qrtx.WriteDomainCandidates(stdout, cands)
	if !write {
		return nil
	}
	if err := qrtx.WriteDomainsFile(root, cands); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "wrote %s\n", qrtx.DomainsFile)
	return nil
}

func runDomainApply(args []string, stdout, stderr io.Writer) error {
	yes := false
	for _, a := range args {
		if a != "--yes" {
			return fmt.Errorf("domain apply: unknown argument %q", a)
		}
		yes = true
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	t, err := qrtx.OpenTracker(root)
	if err != nil {
		return err
	}
	for _, w := range t.Warnings() {
		fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	plan, err := qrtx.PlanDomainApply(t)
	if err != nil {
		return err
	}
	show := func(title string, list []qrtx.DomainMatch, ids bool) {
		if len(list) == 0 {
			return
		}
		fmt.Fprintf(stdout, "%s (%d):\n", title, len(list))
		for _, m := range list {
			line := fmt.Sprintf("  %s\t%s", t.Ref("", "", m.Issue.ID), m.Issue.Title)
			if ids {
				line += "\t-> " + strings.Join(m.Domains, ", ")
			}
			fmt.Fprintln(stdout, line)
		}
	}
	show("assign", plan.Assign, true)
	show("no domain matches", plan.Unmatched, false)
	show("several domains match", plan.Ambiguous, true)
	if len(plan.Assign) == 0 {
		fmt.Fprintln(stdout, "nothing to assign")
		return nil
	}
	if !yes {
		fmt.Fprintf(stdout, "nothing written; run `%s domain apply --yes` to assign %d issues\n", qrtx.CLIName, len(plan.Assign))
		return nil
	}
	done, failed, err := qrtx.ApplyDomainPlan(t, plan)
	fmt.Fprintf(stdout, "assigned %d issues\n", done)
	for _, f := range failed {
		fmt.Fprintf(stderr, "failed: %s\n", f)
	}
	if err != nil {
		return err
	}
	if len(failed) > 0 {
		return fmt.Errorf("domain apply: %d issues failed", len(failed))
	}
	return nil
}
