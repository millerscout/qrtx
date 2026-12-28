// Command sdd manages spec-driven development changes under sdd/changes/.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/cli"
	_ "modernc.org/sqlite" // the driver of the stored index; library users import it themselves
)

func main() {
	if root, err := qrtx.RepoRoot(); err == nil {
		qrtx.SetCodeIndex(qrtx.NewIndex(root, os.Stderr))
	}
	cli.Maintain(os.Args[1:], os.Stderr)
	if err := cli.Run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "qrtx: %v\n", err)
		// 3 tells the orchestrator that a launch waits for the user's yes.
		if errors.Is(err, qrtx.ErrNeedsApproval) {
			os.Exit(3)
		}
		os.Exit(1)
	}
}
