package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

const workspaceUsage = "Usage: %[1]s workspace import-orca [<dir>] [--out <file>] [--force]\n" +
	"       %[1]s workspace start <slug> [--request <text>] [--dry-run]\n" +
	"  start opens Orca and starts a Claude agent in the checkout that holds change <slug>, or, when\n" +
	"  none does, in a new workspace on branch <slug> with the orca.yaml setup run. Run it yourself:\n" +
	"  it refuses when another live session claims the change or an agent is at work there, and it\n" +
	"  never repeats a launch. --request is added to the prompt of a change with no plan yet.\n" +
	"  --dry-run prints the target, the prompt and the Orca commands and calls nothing.\n" +
	"  import-orca reads the .orca-task-folder.json of an Orca multi-repo task folder (in <dir>, default\n" +
	"  the current folder, or the nearest folder above it) and prints its member repositories as YAML:\n" +
	"  name, path, kind and remote for each, in file order. The list holds no absolute path, id or branch,\n" +
	"  and the remote has its user information removed. It reads only; with --out it writes the list to\n" +
	"  a file outside the task folder and the member repositories, and --force replaces an existing file.\n"

func runWorkspaceStart(args []string, stdout, stderr io.Writer) error {
	slug, request, dry := "", "", false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--dry-run":
			dry = true
		case a == "--request" && (i+1 >= len(args) || strings.HasPrefix(args[i+1], "--")):
			fmt.Fprintf(stderr, workspaceUsage, qrtx.CLIName)
			return fmt.Errorf("--request needs a text")
		case a == "--request":
			i++
			request = args[i]
		case strings.HasPrefix(a, "-") || slug != "":
			fmt.Fprintf(stderr, workspaceUsage, qrtx.CLIName)
			return fmt.Errorf("unknown or misplaced argument %q", a)
		default:
			slug = a
		}
	}
	if slug == "" {
		fmt.Fprintf(stderr, workspaceUsage, qrtx.CLIName)
		return fmt.Errorf("pass the change slug")
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	s, err := qrtx.PlanOrcaStart(root, slug, request, qrtx.ResolveSession(root, "", ""), time.Now())
	if err != nil {
		return err
	}
	for _, w := range s.Warnings {
		fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	if !dry {
		return s.Run(stdout, stderr)
	}
	model := s.Model
	if model == "" {
		model = "(Orca's default)"
	}
	fmt.Fprintf(stdout, "checkout: %s\nmodel: %s\nprompt: %s\ncommands:\n", s.Target(), model, s.Prompt)
	for _, c := range s.Commands() {
		fmt.Fprintf(stdout, "  %s\n", c)
	}
	fmt.Fprintln(stdout, "dry run: nothing was changed, and Orca was not asked about agents at work")
	return nil
}

func runWorkspace(args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 && args[0] == "start" {
		return runWorkspaceStart(args[1:], stdout, stderr)
	}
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
