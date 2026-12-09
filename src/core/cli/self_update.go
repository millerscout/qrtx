package cli

import (
	"fmt"
	"io"

	"github.com/millerscout/qrtx/src/core"
)

const selfUpdateUsage = `Usage: %[1]s self-update [--check] [--quiet]

self-update installs the latest qrtx release over the running binary with
go install, in the same build mode. It only replaces a binary that sits in the
directory go install writes to (GOBIN, else the first GOPATH entry's bin), and
leaves the old one in place when anything fails. --check only looks up the
latest release and records it. --quiet prints no progress lines. --auto is
what the background install runs: it also updates the installed plugins with
the new binary.

A run in the foreground then runs "skills refresh" with the new binary in the
current project: it updates the sdd skills already installed there (never one
you edited) and asks about each .sdd.yaml option the file does not set yet.
--check, --quiet and --auto never do.
`

func runSelfUpdate(args []string, stdout, stderr io.Writer) error {
	var opts qrtx.SelfUpdateOpts
	for _, a := range args {
		switch a {
		case "--check":
			opts.Check = true
		case "--quiet":
			opts.Quiet = true
		case "--auto":
			opts.Chain = true
		default:
			return fmt.Errorf("qrtx self-update: unexpected %q (usage: self-update [--check] [--quiet])", a)
		}
	}
	return qrtx.SelfUpdate(stdout, opts)
}
