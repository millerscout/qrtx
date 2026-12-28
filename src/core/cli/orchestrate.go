package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

const orchestrateUsage = "Usage: %[1]s orchestrate start [--level ask|auto] [--cap <n>]\n" +
	"       %[1]s orchestrate launch <slug> [--role build|validate] [--approved] [--forget]\n" +
	"       %[1]s orchestrate wait [--change <slug>] [--timeout <seconds>]\n" +
	"       %[1]s orchestrate status [--json]\n" +
	"       %[1]s orchestrate level ask|auto --cap <n>|stop\n" +
	"  Needs `%[1]s config set orchestrator on`.\n" +
	"  start opens the qrtx-orchestrator chat in Orca on the main checkout. Run it yourself: it is your\n" +
	"  consent to the launches of the run, up to the cap in level auto.\n" +
	"  launch starts one session of a change, once. In level ask it needs --approved, which says the\n" +
	"  user approved this launch; without it the exit code is 3. --forget removes the record of a\n" +
	"  launch after you checked `orca agent list` that no session of it runs.\n" +
	"  wait prints the next event of a change as one JSON line, or `timeout` (default 600, at most\n" +
	"  1800 seconds). It does not call Orca.\n" +
	"  level changes what the next launch may do, at any time; auto starts its count again.\n"

func runOrchestrate(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintf(stderr, orchestrateUsage, qrtx.CLIName)
		return fmt.Errorf("missing orchestrate subcommand")
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	// Before the arguments are read, so that every subcommand says the same
	// while the key is off.
	if err := qrtx.RequireOrchestrator(root); err != nil {
		return err
	}
	switch args[0] {
	case "start":
		return runOrchestrateStart(root, args[1:], stdout)
	case "level":
		return runOrchestrateLevel(root, args[1:], stdout)
	case "launch":
		return runOrchestrateLaunch(root, args[1:], stdout)
	case "wait":
		return runOrchestrateWait(root, args[1:], stdout)
	case "status":
		return runOrchestrateStatus(root, args[1:], stdout)
	}
	fmt.Fprintf(stderr, orchestrateUsage, qrtx.CLIName)
	return fmt.Errorf("unknown orchestrate subcommand %q", args[0])
}

// flagNumber reads the whole number above 0 that follows args[i].
func flagNumber(args []string, i int) (int, error) {
	if i+1 >= len(args) {
		return 0, fmt.Errorf("%s needs a number", args[i])
	}
	n, err := strconv.Atoi(args[i+1])
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s needs a whole number above 0, got %q", args[i], args[i+1])
	}
	return n, nil
}

func runOrchestrateLevel(root string, args []string, stdout io.Writer) error {
	level, limit := "", 0
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--cap":
			n, err := flagNumber(args, i)
			if err != nil {
				return err
			}
			limit = n
			i++
		case level == "":
			level = args[i]
		default:
			return fmt.Errorf("unexpected argument %q", args[i])
		}
	}
	run, err := qrtx.SetOrchestrateLevel(root, level, limit)
	if err != nil {
		return err
	}
	if run.Level == qrtx.OrchestrateAuto {
		fmt.Fprintf(stdout, "level auto, up to %d launches\n", run.Cap)
		return nil
	}
	fmt.Fprintf(stdout, "level %s\n", run.Level)
	return nil
}

func runOrchestrateStart(root string, args []string, stdout io.Writer) error {
	var opt qrtx.OrchestratorOptions
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--level" && i+1 < len(args):
			opt.Level = args[i+1]
			i++
		case args[i] == "--cap":
			n, err := flagNumber(args, i)
			if err != nil {
				return err
			}
			opt.Cap = n
			i++
		default:
			return fmt.Errorf("unexpected argument %q", args[i])
		}
	}
	return qrtx.StartOrchestrator(root, opt, stdout)
}

func runOrchestrateLaunch(root string, args []string, stdout io.Writer) error {
	var opt qrtx.LaunchOptions
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--role" && i+1 < len(args):
			opt.Role = args[i+1]
			i++
		case a == "--approved":
			opt.Approved = true
		case a == "--forget":
			opt.Forget = true
		case opt.Slug == "" && !strings.HasPrefix(a, "-"):
			opt.Slug = a
		default:
			return fmt.Errorf("unexpected argument %q", a)
		}
	}
	return qrtx.OrchestrateLaunch(root, opt, time.Now(), stdout)
}

func runOrchestrateWait(root string, args []string, stdout io.Writer) error {
	var opt qrtx.WaitOptions
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--change" && i+1 < len(args):
			opt.Change = args[i+1]
			i++
		case args[i] == "--timeout":
			n, err := flagNumber(args, i)
			if err != nil {
				return err
			}
			opt.Timeout = time.Duration(n) * time.Second
			i++
		default:
			return fmt.Errorf("unexpected argument %q", args[i])
		}
	}
	return qrtx.OrchestrateWait(root, opt, stdout)
}

func runOrchestrateStatus(root string, args []string, stdout io.Writer) error {
	asJSON := false
	for _, a := range args {
		if a != "--json" {
			return fmt.Errorf("unexpected argument %q", a)
		}
		asJSON = true
	}
	s, err := qrtx.ReadOrchestrateStatus(root, time.Now())
	if err != nil {
		return err
	}
	if !asJSON {
		s.Write(stdout)
		return nil
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, string(b))
	return nil
}
