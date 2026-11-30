package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/millerscout/qrtx"
)

// routeFlags reads args, which may hold only the named value flags and
// switches, each once.
func routeFlags(args, valued, switches []string) (map[string]string, error) {
	out := map[string]string{}
	for i := 0; i < len(args); i++ {
		name := args[i]
		if _, seen := out[name]; seen {
			return nil, fmt.Errorf("%s is given twice", name)
		}
		switch {
		case slices.Contains(switches, name):
			out[name] = "true"
		case slices.Contains(valued, name):
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return nil, fmt.Errorf("%s needs a value", name)
			}
			i++
			out[name] = args[i]
		default:
			return nil, fmt.Errorf("unknown argument %q", name)
		}
	}
	return out, nil
}

func runChangeRoute(root string, args []string, stdout io.Writer) error {
	flags, err := routeFlags(args, []string{"--change"}, []string{"--json"})
	if err != nil {
		return fmt.Errorf("%s change route: %w", qrtx.CLIName, err)
	}
	if flags["--change"] == "" {
		return fmt.Errorf("%s change route: pass --change <slug>", qrtx.CLIName)
	}
	report, err := qrtx.RouteChange(root, flags["--change"])
	if err != nil {
		return err
	}
	if flags["--json"] != "" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	}
	toggle := "off (no routing block in " + qrtx.RepoConfigFile + ")"
	switch {
	case report.Enabled:
		toggle = "on"
	case report.Configured:
		toggle = "off"
	}
	fmt.Fprintf(stdout, "routing: %s\n", toggle)
	for _, p := range report.Phases {
		name := "whole change"
		if p.Phase != "" {
			name = fmt.Sprintf("%s %s [%s]", p.ID, strings.TrimPrefix(p.Phase, "### "), p.Status)
		}
		fmt.Fprintf(stdout, "%s: %s (%s), from %s: %s\n", name, p.Tier, p.Model, p.Source, strings.Join(p.Reasons, "; "))
	}
	return nil
}

func runChangeRouteLog(root string, args []string, stdout io.Writer) error {
	flags, err := routeFlags(args, []string{"--change", "--phase", "--attempt", "--result", "--model", "--agent"}, nil)
	if err != nil {
		return fmt.Errorf("%s change route-log: %w", qrtx.CLIName, err)
	}
	for _, name := range []string{"--change", "--attempt", "--result"} {
		if flags[name] == "" {
			return fmt.Errorf("%s change route-log: pass %s", qrtx.CLIName, name)
		}
	}
	if phase, given := flags["--phase"]; given && phase == "" {
		return fmt.Errorf("%s change route-log: --phase needs a phase id", qrtx.CLIName)
	}
	attempt, err := strconv.Atoi(flags["--attempt"])
	if err != nil {
		return fmt.Errorf("%s change route-log: attempt %q: use 1 or 2", qrtx.CLIName, flags["--attempt"])
	}
	if err := qrtx.LogRoute(root, qrtx.RouteAttempt{
		Slug: flags["--change"], Phase: flags["--phase"], Attempt: attempt,
		Result: flags["--result"], Model: flags["--model"], Agent: flags["--agent"],
	}); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(stdout, "recorded attempt %d (%s)\n", attempt, flags["--result"])
	return nil
}
