package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/millerscout/qrtx/src/core"
)

const workspaceUsage = "Usage: %s workspace import-orca [<dir>] [--out <file>] [--force]\n" +
	"  import-orca reads the .orca-task-folder.json of an Orca multi-repo task folder (in <dir>, default\n" +
	"  the current folder, or the nearest folder above it) and prints its member repositories as YAML:\n" +
	"  name, path, kind and remote for each, in file order. The list holds no absolute path, id or branch,\n" +
	"  and the remote has its user information removed. It reads only; with --out it writes the list to\n" +
	"  a file outside the task folder and the member repositories, and --force replaces an existing file.\n"

func runWorkspace(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "import-orca" {
		fmt.Fprintf(stderr, workspaceUsage, qrtx.CLIName)
		if len(args) == 0 {
			return fmt.Errorf("missing workspace subcommand")
		}
		return fmt.Errorf("unknown workspace subcommand %q", args[0])
	}
	dir, out, force := "", "", false
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--force":
			force = true
		case a == "--out" && i+1 < len(args):
			i++
			out = args[i]
		case strings.HasPrefix(a, "-") || dir != "":
			fmt.Fprintf(stderr, workspaceUsage, qrtx.CLIName)
			return fmt.Errorf("unknown or misplaced argument %q", a)
		default:
			dir = a
		}
	}
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		dir = wd
	}
	imp, warns, err := qrtx.ImportOrcaTaskFolder(dir)
	if err != nil {
		return err
	}
	for _, w := range warns {
		fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	data, err := imp.YAML()
	if err != nil {
		return err
	}
	if out == "" {
		_, err = stdout.Write(data)
		return err
	}
	if err := qrtx.OutsideOrcaFolder(imp, out); err != nil {
		return err
	}
	return qrtx.WriteOrcaImport(out, data, force)
}
