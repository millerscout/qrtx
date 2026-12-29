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
	"       %[1]s workspace move <slug>\n" +
	"  move carries sdd/changes/<slug>/ out of this folder into an Orca workspace on branch <slug>,\n" +
	"  made from the default branch with the orca.yaml setup and no agent, so that a build does not\n" +
	"  share a busy folder. It refuses a taken branch name, a plan git already tracks and a build\n" +
	"  under way (a claim on one of its tasks, or edits here to a file they name, among other signs).\n" +
	"  One move of a change runs at a time; running it again after a failure reuses the workspace.\n" +
	"       %[1]s workspace automations [--recipe update|outbox|backlog] [--apply] [--yes]\n" +
	"  automations prints the `orca automations create` line of each read-only chore (a weekly update\n" +
	"  check, an hourly tracker outbox report, a weekday backlog report) for this project and changes\n" +
	"  nothing. --apply creates the ones Orca does not list yet, after a yes on a terminal or --yes.\n" +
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

func runWorkspaceMove(args []string, stdout, stderr io.Writer) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		fmt.Fprintf(stderr, workspaceUsage, qrtx.CLIName)
		return fmt.Errorf("pass the change slug and nothing else")
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	who := qrtx.ResolveSession(root, "", "")
	if who.Unattributed {
		who.ID = ""
	}
	return qrtx.MoveWorkspace(root, args[0], who, stdout, stderr)
}

func runWorkspaceAutomations(args []string, stdout, stderr io.Writer) error {
	recipe, apply, yes := "", false, false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--apply":
			apply = true
		case a == "--yes":
			yes = true
		case a == "--recipe" && (i+1 >= len(args) || args[i+1] == "" || strings.HasPrefix(args[i+1], "--")):
			fmt.Fprintf(stderr, workspaceUsage, qrtx.CLIName)
			return fmt.Errorf("--recipe needs a name")
		case a == "--recipe":
			i++
			recipe = args[i]
		default:
			fmt.Fprintf(stderr, workspaceUsage, qrtx.CLIName)
			return fmt.Errorf("unknown or misplaced argument %q", a)
		}
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	p, err := qrtx.PlanOrcaAutomations(root, recipe)
	if err != nil {
		return err
	}
	if !apply {
		if !p.Found {
			fmt.Fprintln(stderr, "note: the Orca CLI was not found; the lines below name it as orca")
		}
		for _, it := range p.Items {
			fmt.Fprintln(stdout, it.Line)
		}
		return nil
	}
	if !p.Found {
		return fmt.Errorf("the Orca CLI was not found: nothing was created")
	}
	if !yes {
		if !isTerminal() || stdinIsNull() {
			return fmt.Errorf("--apply asks before it creates anything and there is no terminal: pass --yes")
		}
		for _, it := range p.Items {
			fmt.Fprintln(stdout, it.Line)
		}
		switch strings.ToLower(ask(stdout, fmt.Sprintf("Create these %d automations in Orca? [y/N] ", len(p.Items)))) {
		case "y", "yes":
		default:
			fmt.Fprintln(stdout, "nothing was created")
			return nil
		}
	}
	return qrtx.OrcaAutomationsApply(p, func(s string) { fmt.Fprintln(stdout, s) })
}

func runWorkspace(args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 && args[0] == "start" {
		return runWorkspaceStart(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "move" {
		return runWorkspaceMove(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "automations" {
		return runWorkspaceAutomations(args[1:], stdout, stderr)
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
