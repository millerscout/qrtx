// Command sdd manages spec-driven development changes under sdd/changes/.
package main

import (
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
	cli.MaintainPlugins(os.Args[1:], os.Stderr)
	if err := cli.Run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "qrtx: %v\n", err)
		os.Exit(1)
	}
}
