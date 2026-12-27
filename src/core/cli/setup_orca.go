package cli

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

// orcaListProbe is how long init waits for Orca to list its projects: a stuck
// Orca must not hold a setup command.
const orcaListProbe = 5 * time.Second

// orcaUnlisted is replaced by tests, so that none reaches the real app.
var orcaUnlisted = qrtx.OrcaUnlisted

func orcaQuestion(main string) string { return "Add " + main + " to Orca?" }

// orcaRetry is the command that adds main by hand.
func orcaRetry(cli, main string) string {
	return filepath.Base(cli) + " repo add --path " + shellQuote(main) + " --kind git"
}

// offerOrca asks to add the project to Orca when it is not listed there, and
// without a terminal only says how.
func offerOrca(root string, stdout io.Writer) {
	cli, main, ok := orcaUnlisted(root, orcaListProbe)
	if !ok {
		return
	}
	if !isTerminal() || stdinIsNull() {
		fmt.Fprintf(stdout, "note: Orca does not list this project; to add it: %s\n", orcaRetry(cli, main))
		return
	}
	switch strings.ToLower(ask(stdout, orcaQuestion(main)+" [y/N] ")) {
	case "y", "yes":
		addToOrca(cli, main, stdout)
	}
}

// addToOrca registers main. A failure is a warning: init's own work is done.
func addToOrca(cli, main string, stdout io.Writer) {
	if _, err := qrtx.OrcaRegister(cli, main, orcaListProbe, stdout, stdout); err != nil {
		fmt.Fprintf(stdout, "warning: not added to Orca: %v\nretry: %s\n", err, orcaRetry(cli, main))
	}
}
