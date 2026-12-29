package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/millerscout/qrtx/src/core"
)

// The seams of close-self, replaced by tests.
var (
	closeRoot      = qrtx.RepoRoot
	closeHandedOff = qrtx.CloseSelfHandedOff
	closeChange    = qrtx.CloseSelfChange
)

// runOrcaCommand is `qrtx orca`. The caller of close-self states the case:
// --change <slug> is checked, --handed-off is not, and a bare call closes
// nothing.
func runOrcaCommand(args []string, stdout, stderr io.Writer) error {
	refuse := func() error {
		fmt.Fprintf(stderr, orcaUsage, qrtx.CLIName)
		return errors.New("qrtx orca: pass close-self with --change <slug> or --handed-off")
	}
	if len(args) == 0 || args[0] != "close-self" {
		return refuse()
	}
	switch rest := args[1:]; {
	case len(rest) == 0:
		qrtx.CloseSelfStays(stdout, errors.New("pass --change <slug> when this chat finished a change, or --handed-off when another session carries it on"))
	case len(rest) == 1 && rest[0] == "--handed-off":
		closeHandedOff(stdout)
	case len(rest) == 2 && rest[0] == "--change" && qrtx.ValidChangeSlug(rest[1]) && rest[1] == strings.TrimSpace(rest[1]) && rest[1] != "archive":
		root, err := closeRoot()
		if err != nil {
			qrtx.CloseSelfStays(stdout, err)
			return nil
		}
		closeChange(root, rest[1], stdout)
	default:
		return refuse()
	}
	return nil
}
