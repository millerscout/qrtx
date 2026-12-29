package qrtx

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// orca-cli-contract-test: the flags qrtx passes to the Orca CLI are still in
// Orca's own help. Only help is asked for; nothing is started or changed.

// orcaHelpFunc returns the help text of one help request: no words for the
// top-level help, or the words of a command (`agent launch`) for its own.
type orcaHelpFunc func(command []string) (string, error)

// orcaContractCalls are the Orca calls qrtx makes or prints. The flags of the
// argument builders come from the builders themselves, so a flag added there
// is checked with no edit here; the commands qrtx writes out by hand are
// listed in full.
func orcaContractCalls() [][]string {
	start := &OrcaStart{Slug: "s", Main: "/main", Checkout: "/main", Branch: "s", Base: "main", Prompt: "p", Model: "m"}
	made := &OrcaStart{Slug: "s", Main: "/main", Branch: "s", Base: "main", Prompt: "p", Model: "m"}
	automations := OrcaAutomationLines("orca", "/main", "proj", "m", "high", OrcaRecipes)
	calls := [][]string{
		orcaLaunchArgs("/w", "p", "m", "high"),
		start.launchArgs(),
		made.createArgs(),
		orcaRepoAddArgs("/main"),
		orcaRepoShowArgs("/main"),
		{"worktree", "show", "--worktree", "path:/w"},
		{"worktree", "rm", "--worktree", "path:/w", "--run-hooks"},
		// Printed by `change handoff` for the agent to run.
		{"worktree", "set", "--worktree", "path:/w", "--pr", "1", "--display-name", "s", "--comment", "c"},
		{"agent", "list", "--worktree", "path:/w"},
		{"chat", "rename", "--session", "id", "--name", "n"},
		{"repo", "list"},
		{"status"},
		{"open"},
		{"automations", "list"},
	}
	for _, a := range automations {
		calls = append(calls, a.Args)
	}
	return append(calls, orcaWorkerCalls()...)
}

// orcaWorkerCalls are the orchestration calls of orca-close-chat.
func orcaWorkerCalls() [][]string {
	return [][]string{
		orcaRunCreateArgs("s"),
		orcaRunUseArgs("r"),
		orcaWorkerStartArgs("r", "path:/w", "t", "p", "m", "high"),
		// A phase worker's new worktree.
		append(orcaWorkerStartArgs("r", "new-child", "t", "p", "m", "high"), "--name", "n", "--base-branch", "b", "--repo", "path:/w"),
		orcaInboxArgs("r"),
		orcaWorkerListArgs("r"),
		orcaWorkerReleaseArgs("d"),
	}
}

// S1, S2: the installed Orca still has every orchestration flag.
func TestOrcaFlags(t *testing.T) {
	cli, skip := orcaContractCLI()
	if skip != "" {
		t.Skip(skip)
	}
	for _, p := range checkOrcaContract(orcaHelpRunner(cli), orcaWorkerCalls()) {
		t.Error(p)
	}
}

// orcaFlagsOf lists the flags in args, without --json, which every run adds.
func orcaFlagsOf(args []string) []string {
	var out []string
	for _, a := range args {
		if !strings.HasPrefix(a, "--") || a == "--" {
			continue
		}
		a, _, _ = strings.Cut(a, "=")
		if a != "--json" {
			out = append(out, a)
		}
	}
	return out
}

// orcaUsageHas reports whether flag is a word of a usage line in text: the
// lines `orca <command> …` of the top-level help, or the `Usage:` lines of a
// command's own help.
func orcaUsageHas(text string, command []string, flag string) bool {
	re := regexp.MustCompile(`(^|[^A-Za-z0-9-])` + regexp.QuoteMeta(flag) + `($|[^A-Za-z0-9-])`)
	own := "orca " + strings.Join(command, " ")
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimPrefix(line, "Usage: ")
		if line != own && !strings.HasPrefix(line, own+" ") {
			continue
		}
		if re.MatchString(line) {
			return true
		}
	}
	return false
}

// orcaOptionHas reports whether the options list of a command's own help has
// a line that starts with flag (`  --extra-agent-args=<args> …`). Some flags
// are listed there and not on the Usage line.
func orcaOptionHas(own, flag string) bool {
	for _, line := range strings.Split(own, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), flag)
		if ok && (rest == "" || strings.ContainsAny(rest[:1], "= \t,")) {
			return true
		}
	}
	return false
}

// orcaUsageFound reports whether text has a usage line for command at all.
func orcaUsageFound(text string, command []string) bool {
	own := "orca " + strings.Join(command, " ")
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimPrefix(strings.TrimSpace(line), "Usage: ")
		if line == own || strings.HasPrefix(line, own+" ") {
			return true
		}
	}
	return false
}

// checkOrcaContract returns one problem for each flag of calls that is in
// neither the top-level help nor the command's own help, and one for each
// command that has no usage line in either.
func checkOrcaContract(help orcaHelpFunc, calls [][]string) []string {
	top, topErr := help(nil)
	var problems []string
	if topErr != nil {
		problems = append(problems, "orca --help: "+topErr.Error())
	}
	seen := map[string]bool{}
	for _, call := range calls {
		command := orcaVerb(call)
		if len(command) == 0 {
			continue
		}
		own, ownErr := help(command)
		name := strings.Join(command, " ")
		if !orcaUsageFound(top, command) && !orcaUsageFound(own, command) {
			msg := fmt.Sprintf("orca %s: no usage line in `orca --help` or `orca %s --help`", name, name)
			if ownErr != nil {
				msg += " (" + ownErr.Error() + ")"
			}
			if !seen[msg] {
				seen[msg] = true
				problems = append(problems, msg)
			}
			continue
		}
		for _, flag := range orcaFlagsOf(call) {
			if orcaUsageHas(top, command, flag) || orcaUsageHas(own, command, flag) || orcaOptionHas(own, flag) {
				continue
			}
			msg := fmt.Sprintf("orca %s: %s is in neither `orca --help` nor `orca %s --help`", name, flag, name)
			if !seen[msg] {
				seen[msg] = true
				problems = append(problems, msg)
			}
		}
	}
	return problems
}

// orcaContractCLI finds the Orca CLI, or says why the contract is not checked.
func orcaContractCLI() (cli, skip string) {
	cli, looked := findOrcaCLI()
	if cli == "" {
		return "", "no Orca CLI found (looked: " + strings.Join(looked, ", ") + ")"
	}
	return cli, ""
}

// orcaHelpRunner asks the CLI for help only: `--help`, or `<command> --help`.
// A non-zero exit still returns the text, which the checker reads.
func orcaHelpRunner(cli string) orcaHelpFunc {
	return func(command []string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, cli, append(append([]string{}, command...), "--help")...)
		cmd.WaitDelay = time.Second
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			return "", fmt.Errorf("no answer after 20s")
		}
		if len(out) == 0 && err != nil {
			return "", err
		}
		return string(out), nil
	}
}

// S7: the installed Orca still has every flag qrtx passes.
func TestOrcaCLIContract(t *testing.T) {
	cli, skip := orcaContractCLI()
	if skip != "" {
		t.Skip(skip)
	}
	for _, p := range checkOrcaContract(orcaHelpRunner(cli), orcaContractCalls()) {
		t.Error(p)
	}
}

// S1-S6: the checker, against canned help.
func TestOrcaContractChecker(t *testing.T) {
	const top = "Usage: orca <command> [options]\n" +
		"  orca agent launch --agent <id> [--worktree <selector>] [--prompt <text>] [--model <id>] [--effort <level>] [--focus] [--json]\n" +
		"  orca status [--json]\n"
	const launchOwn = "orca agent launch\n\nUsage: orca agent launch --agent <id> [--worktree <selector>] [--prompt <text>] [--model <id>] [--effort <level>] [--surface chat|terminal] [--focus] [--extra <x>] [--json]\n"
	launch := [][]string{{"agent", "launch", "--agent", "claude", "--worktree", "path:/w", "--surface", "chat", "--model", "m", "--effort", "high", "--prompt", "p", "--focus"}}

	canned := func(texts map[string]string, asked *[][]string) orcaHelpFunc {
		return func(command []string) (string, error) {
			if asked != nil {
				*asked = append(*asked, command)
			}
			return texts[strings.Join(command, " ")], nil
		}
	}

	t.Run("S1 a flag in neither source fails with the command and the flag", func(t *testing.T) {
		got := checkOrcaContract(canned(map[string]string{"": top, "agent launch": strings.ReplaceAll(launchOwn, " [--surface chat|terminal]", "")}, nil), launch)
		if len(got) != 1 || !strings.Contains(got[0], "orca agent launch") || !strings.Contains(got[0], "--surface") {
			t.Fatalf("problems: %q", got)
		}
	})
	t.Run("S2 a flag only in the command's own help passes", func(t *testing.T) {
		if got := checkOrcaContract(canned(map[string]string{"": top, "agent launch": launchOwn}, nil), launch); len(got) != 0 {
			t.Fatalf("problems: %q", got)
		}
	})
	t.Run("a flag only in the top-level help passes", func(t *testing.T) {
		call := [][]string{{"agent", "launch", "--agent", "claude", "--focus"}}
		if got := checkOrcaContract(canned(map[string]string{"": top, "agent launch": "Unknown command: agent launch\n"}, nil), call); len(got) != 0 {
			t.Fatalf("problems: %q", got)
		}
	})
	t.Run("a command with no usage line anywhere fails", func(t *testing.T) {
		got := checkOrcaContract(canned(map[string]string{"": top}, nil), [][]string{{"chat", "rename", "--name", "n"}})
		if len(got) != 1 || !strings.Contains(got[0], "orca chat rename") || !strings.Contains(got[0], "no usage line") {
			t.Fatalf("problems: %q", got)
		}
	})
	t.Run("a flag that only prefixes another does not count", func(t *testing.T) {
		call := [][]string{{"status", "--json", "--verb"}}
		if got := checkOrcaContract(canned(map[string]string{"": "  orca status [--verbose] [--json]\n"}, nil), call); len(got) != 1 || !strings.Contains(got[0], "--verb") {
			t.Fatalf("problems: %q", got)
		}
	})
	t.Run("a flag in the options list of the command's own help passes", func(t *testing.T) {
		own := "orca automations create\n\nUsage: orca automations create --name <name> [--json]\n\nOptions:\n  --name <name>   The name\n  --extra-agent-args=<args> Extra agent arguments\n"
		call := [][]string{{"automations", "create", "--name", "n", "--extra-agent-args=--model m"}}
		if got := checkOrcaContract(canned(map[string]string{"": top, "automations create": own}, nil), call); len(got) != 0 {
			t.Fatalf("problems: %q", got)
		}
		call = [][]string{{"automations", "create", "--name", "n", "--extra-agent"}}
		if got := checkOrcaContract(canned(map[string]string{"": top, "automations create": own}, nil), call); len(got) != 1 {
			t.Fatalf("a prefix of an option passed: %q", got)
		}
	})
	t.Run("S6 extra flags in the help pass", func(t *testing.T) {
		// launchOwn lists --extra, which no call passes.
		if got := checkOrcaContract(canned(map[string]string{"": top, "agent launch": launchOwn}, nil), launch); len(got) != 0 {
			t.Fatalf("problems: %q", got)
		}
	})
	t.Run("S4 only help is asked for", func(t *testing.T) {
		var asked [][]string
		cli := orcaHelpRunner("/nonexistent/orca-for-test")
		_, _ = cli([]string{"agent", "launch"})
		checkOrcaContract(canned(map[string]string{"": top, "agent launch": launchOwn}, &asked), orcaContractCalls())
		for _, c := range asked {
			if len(c) == 0 {
				continue
			}
			// The runner adds --help to each; the checker passes command words only.
			if strings.HasPrefix(c[len(c)-1], "-") {
				t.Errorf("a help request carries a flag: %q", c)
			}
		}
	})
	t.Run("S5 the flags of the builders are checked", func(t *testing.T) {
		var flags []string
		for _, c := range orcaContractCalls() {
			flags = append(flags, orcaFlagsOf(c)...)
		}
		for _, want := range []string{"--surface", "--model", "--effort", "--agent", "--prompt", "--worktree", "--external-worktree-visibility", "--no-parent"} {
			found := false
			for _, f := range flags {
				found = found || f == want
			}
			if !found {
				t.Errorf("%s is not among the flags checked", want)
			}
		}
	})
	t.Run("S3 no Orca CLI skips", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		prev := OrcaBundleCLI
		OrcaBundleCLI = filepath.Join(t.TempDir(), "missing-orca")
		t.Cleanup(func() { OrcaBundleCLI = prev })
		cli, skip := orcaContractCLI()
		if cli != "" || !strings.Contains(skip, "no Orca CLI found") {
			t.Fatalf("cli %q skip %q", cli, skip)
		}
	})
}
