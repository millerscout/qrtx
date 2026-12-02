package cli

import (
	"fmt"
	"io"

	"github.com/millerscout/qrtx"
)

const domainUsage = "Usage: %s domain propose [--write]\n" +
	"  Prints candidate domains from top-level code directories, package contracts and\n" +
	"  the bracketed tags and labels of open issues, with evidence and issue counts.\n" +
	"  --write creates sdd/domains.yaml from them; it never overwrites one.\n"

func runDomain(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "propose" {
		fmt.Fprintf(stderr, domainUsage, qrtx.CLIName)
		return fmt.Errorf("domain: want propose")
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
