package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-telemetry"
)

const telemetryUsage = "Usage: %s telemetry enable [--port <n>] | disable [--purge] | status [--json] | start [--hook] | stop | serve | report [--change <slug> | --session <id>] [--json] |\n" +
	"  compare --runs <file> --calibration <file> --a <version> --b <version> [--json]\n" +
	"  Collects Claude Code and qrtx telemetry on this machine only; qrtx sends it nowhere.\n" +
	"  enable edits the user's Claude Code settings, so it covers every project.\n"

// telemetryValueFlags are the telemetry flags that take a value.
var telemetryValueFlags = []string{"--port", "--change", "--session", "--runs", "--calibration", "--a", "--b"}

var sessionRE = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

func runTelemetry(args []string, stdout, stderr io.Writer) error {
	usage := func() { fmt.Fprintf(stderr, telemetryUsage, qrtx.CLIName) }
	if len(args) == 0 {
		usage()
		return fmt.Errorf("missing telemetry subcommand")
	}
	sub, rest := args[0], args[1:]
	flags := map[string][]string{
		"enable": {"--port"}, "disable": {"--purge"}, "status": {"--json"},
		"start": {"--hook"}, "stop": {}, "serve": {}, "report": {"--change", "--session", "--json"},
		"compare": {"--runs", "--calibration", "--a", "--b", "--json"},
	}
	known, ok := flags[sub]
	if !ok {
		usage()
		return fmt.Errorf("unknown telemetry subcommand: %s", sub)
	}
	for i := 0; i < len(rest); i++ {
		if !slices.Contains(known, rest[i]) {
			usage()
			return fmt.Errorf("unknown flag: %s", rest[i])
		}
		if slices.Contains(telemetryValueFlags, rest[i]) {
			if i++; i >= len(rest) {
				return fmt.Errorf("telemetry %s: %s needs a value", sub, rest[i-1])
			}
		}
	}
	dir, err := telemetry.Dir()
	if err != nil {
		return err
	}
	settingsPath := func() (string, error) {
		cfg, err := claudeConfigDir()
		return filepath.Join(cfg, "settings.json"), err
	}
	switch sub {
	case "serve":
		return telemetry.Serve(dir)
	case "start":
		if hasFlag(rest, "--hook") {
			startFromHook(dir, stderr)
			return nil
		}
		started, err := telemetry.Start(dir)
		if err != nil {
			return err
		}
		if started {
			fmt.Fprintln(stdout, "started the receiver")
		} else {
			fmt.Fprintln(stdout, "the receiver is already running")
		}
		return nil
	case "stop":
		stopped, err := telemetry.Stop(dir)
		if err != nil {
			return err
		}
		if stopped {
			fmt.Fprintln(stdout, "stopped the receiver")
		} else {
			fmt.Fprintln(stdout, "no receiver running")
		}
		return nil
	case "enable":
		port := 0
		if v := flagValue(rest, "--port"); v != "" {
			if port, err = telemetry.PortArg(v); err != nil {
				return err
			}
		}
		path, err := settingsPath()
		if err != nil {
			return err
		}
		ensureHookShim(stdout)
		command := hookCommand()
		if command != qrtx.CLIName && isTempBuild(strings.Trim(command, `"`)) {
			return fmt.Errorf("telemetry enable: %s is not on PATH and this binary is a temporary build; install it first", qrtx.CLIName)
		}
		if err := runsTelemetry(command); err != nil {
			return fmt.Errorf("telemetry enable: %w; nothing changed", err)
		}
		changes, err := telemetry.Enable(dir, path, command+" telemetry start --hook", port)
		if err != nil {
			return fmt.Errorf("telemetry enable: %w", err)
		}
		if len(changes) == 0 {
			fmt.Fprintf(stdout, "unchanged %s\n", path)
		} else {
			fmt.Fprintf(stdout, "%s:\n", path)
			printChanges(stdout, changes)
			fmt.Fprintf(stdout, "store: %s\n", dir)
			fmt.Fprintln(stdout, "This covers every project that uses these settings. Managed settings are not checked.")
			fmt.Fprintln(stdout, "Restart Claude Code sessions that are already open.")
		}
		if _, err := telemetry.Start(dir); err != nil {
			fmt.Fprintf(stdout, "warning: %v\n", err)
		}
		return nil
	case "disable":
		path, err := settingsPath()
		if err != nil {
			return err
		}
		changes, err := telemetry.Disable(dir, path, hasFlag(rest, "--purge"))
		printChanges(stdout, changes)
		if errors.Is(err, telemetry.ErrNotEnabled) {
			fmt.Fprintln(stdout, err)
			return nil
		}
		if err != nil {
			return fmt.Errorf("telemetry disable: %w", err)
		}
		return nil
	case "status":
		path, err := settingsPath()
		if err != nil {
			return err
		}
		st, err := telemetry.Status(dir, path)
		if err != nil {
			return err
		}
		if hasFlag(rest, "--json") {
			return writeJSON(stdout, st)
		}
		printStatus(stdout, st)
		return nil
	case "compare":
		files := map[string]string{}
		for _, name := range []string{"--runs", "--calibration", "--a", "--b"} {
			v := flagValue(rest, name)
			if v == "" || strings.HasPrefix(v, "--") {
				usage()
				return fmt.Errorf("telemetry compare: %s is required", name)
			}
			files[name] = v
		}
		runs, err := telemetry.ReadRuns(files["--runs"])
		if err != nil {
			return fmt.Errorf("telemetry compare: %w", err)
		}
		calibration, err := telemetry.ReadRuns(files["--calibration"])
		if err != nil {
			return fmt.Errorf("telemetry compare: %w", err)
		}
		c, err := telemetry.Compare(dir, calibration, runs, files["--a"], files["--b"])
		if err != nil {
			return fmt.Errorf("telemetry compare: %w", err)
		}
		if hasFlag(rest, "--json") {
			return writeJSON(stdout, c)
		}
		return printComparison(stdout, c)
	default: // report
		if hasFlag(rest, "--session") {
			if hasFlag(rest, "--change") {
				return fmt.Errorf("telemetry report: --session and --change cannot be used together")
			}
			id := flagValue(rest, "--session")
			if !sessionRE.MatchString(id) || strings.HasPrefix(id, "-") {
				return fmt.Errorf("telemetry report: --session needs a session id")
			}
			rep, err := telemetry.BuildSession(dir, id)
			if err != nil {
				return err
			}
			if hasFlag(rest, "--json") {
				return writeJSON(stdout, rep)
			}
			return printSession(stdout, rep)
		}
		rep, err := telemetry.BuildReport(dir, flagValue(rest, "--change"))
		if err != nil {
			return err
		}
		if hasFlag(rest, "--json") {
			return writeJSON(stdout, rep)
		}
		return printReport(stdout, rep)
	}
}

// runsTelemetry checks that the qrtx the hook will call has this command: an
// older qrtx earlier on PATH would fail at every session start.
func runsTelemetry(command string) error {
	program := strings.Trim(command, `"`)
	if p, err := strconv.Unquote(command); err == nil {
		program = p
	}
	path, err := exec.LookPath(program)
	if err != nil {
		return err
	}
	if err := exec.Command(path, "telemetry", "--help").Run(); err != nil {
		return fmt.Errorf("%s has no telemetry command; install this version of %s there first", path, qrtx.CLIName)
	}
	return nil
}

// startFromHook runs at session start. It never fails the session.
func startFromHook(dir string, stderr io.Writer) {
	h := readHook([]string{"--hook"})
	if !telemetry.Enabled(dir) {
		return
	}
	// Commands run in this session carry its id even without sync hooks.
	if env := os.Getenv("CLAUDE_ENV_FILE"); env != "" && sessionRE.MatchString(h.SessionID) {
		f, err := os.OpenFile(env, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err == nil {
			_, err = fmt.Fprintf(f, "export QRTX_SESSION=%s\n", h.SessionID)
			err = errors.Join(err, f.Close())
		}
		if err != nil {
			fmt.Fprintf(stderr, "qrtx telemetry start: warning: %v\n", err)
		}
	}
	if _, err := telemetry.Start(dir); err != nil {
		fmt.Fprintf(stderr, "qrtx telemetry start: warning: %v\n", err)
	}
}

func printChanges(w io.Writer, changes []telemetry.Change) {
	for _, c := range changes {
		fmt.Fprintf(w, "  %s %s\n", c.Action, c.What)
	}
}

func printStatus(w io.Writer, s telemetry.StatusReport) {
	yes := map[bool]string{true: "yes", false: "no"}
	fmt.Fprintf(w, "enabled:  %s (%s)\n", yes[s.Enabled], s.Settings)
	fmt.Fprintf(w, "store:    %s (%d bytes)\n", s.Store, s.Bytes)
	if s.Enabled {
		keys := make([]string, 0, len(s.Keys))
		for k := range s.Keys {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if s.Keys[k] != "present" {
				fmt.Fprintf(w, "setting:  %s %s\n", k, s.Keys[k])
			}
		}
		fmt.Fprintf(w, "hook:     %s\n", yes[s.Hook])
		fmt.Fprintf(w, "receiver: %s on 127.0.0.1:%d\n", s.Receiver, s.Port)
		if s.Receiver == telemetry.Foreign {
			fmt.Fprintln(w, "warning:  exports are reaching another program")
		}
		if s.StartError != "" {
			fmt.Fprintf(w, "reason:   %s\n", s.StartError)
		}
		if s.LastData["metrics"] == "" && s.LastData["events"] == "" {
			fmt.Fprintln(w, "data:     none has arrived from Claude Code; restart sessions started before enable")
		}
	}
	for _, source := range []string{"metrics", "events", "qrtx"} {
		if at := s.LastData[source]; at != "" {
			fmt.Fprintf(w, "last %s: %s\n", source, at)
		}
	}
	for _, c := range s.Conflicts {
		fmt.Fprintf(w, "conflict: %s\n", c)
	}
	fmt.Fprintf(w, "not checked: %s\n", strings.Join(s.NotChecked, ", "))
}

func printReport(w io.Writer, r telemetry.Report) error {
	if len(r.Changes) == 0 {
		fmt.Fprintln(w, "no recorded change commands")
	}
	t := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	usage := func(u *telemetry.Usage) string {
		if u == nil {
			return "missing\tmissing\tmissing\tmissing\tmissing"
		}
		return fmt.Sprintf("%d\t%d\t%d\t%d\t%.4f", u.Requests, u.InputTokens+u.CacheWriteTokens, u.CacheReadTokens, u.OutputTokens, u.CostUSD)
	}
	if len(r.Changes) > 0 {
		fmt.Fprintln(t, "CHANGE\tPROJECT\tCOMMANDS\tFAILED\tSESSIONS\tNO USAGE\tREQUESTS\tIN+WRITE\tCACHE READ\tOUT\tCOST USD")
		for _, c := range r.Changes {
			fmt.Fprintf(t, "%s\t%s\t%d\t%d\t%d\t%d\t%s\n", c.Change, c.Project, c.Commands, c.Failures, c.Sessions, c.SessionsWithoutUsage, usage(c.Usage))
		}
	}
	if err := t.Flush(); err != nil {
		return err
	}
	for _, c := range r.Changes {
		if c.CommandsNoSession > 0 {
			fmt.Fprintf(w, "%s: %d command(s) had no session id\n", c.Change, c.CommandsNoSession)
		}
	}
	if u := r.Unattributed; u != nil {
		fmt.Fprintf(w, "unattributed: %d requests, %d output tokens, %.4f USD\n", u.Requests, u.OutputTokens, u.CostUSD)
	}
	if r.BrokenLines > 0 {
		fmt.Fprintf(w, "skipped %d broken line(s)\n", r.BrokenLines)
	}
	return nil
}

func printSession(w io.Writer, s telemetry.SessionReport) error {
	fmt.Fprintf(w, "session: %s\n", s.Session)
	t := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	dash := func(v string) string {
		if v == "" {
			return "-"
		}
		return v
	}
	row := func(model, source, agent string, u telemetry.Usage) {
		fmt.Fprintf(t, "%s\t%s\t%s\t%d\t%d\t%d\t%d\t%d\t%.4f\n", model, source, agent,
			u.Requests, u.InputTokens, u.CacheWriteTokens, u.CacheReadTokens, u.OutputTokens, u.CostUSD)
	}
	if s.Usage == nil {
		fmt.Fprintln(w, "usage: missing (no request is stored for this session)")
	} else {
		fmt.Fprintln(t, "MODEL\tSOURCE\tAGENT\tREQUESTS\tIN\tCACHE WRITE\tCACHE READ\tOUT\tCOST USD")
		for _, m := range s.Models {
			row(dash(m.Model), dash(m.QuerySource), dash(m.Agent), m.Usage)
		}
		row("total", "", "", *s.Usage)
		if err := t.Flush(); err != nil {
			return err
		}
	}
	if len(s.ModelTotals) > 0 {
		fmt.Fprintln(w, "per model, from metrics (includes models without request events, such as an advisor):")
		fmt.Fprintln(t, "MODEL\tIN\tCACHE WRITE\tCACHE READ\tOUT\tCOST USD")
		for _, m := range s.ModelTotals {
			fmt.Fprintf(t, "%s\t%d\t%d\t%d\t%d\t%.4f\n", dash(m.Model), m.Input, m.CacheWrite, m.CacheRead, m.Output, m.CostUSD)
		}
		if err := t.Flush(); err != nil {
			return err
		}
	}
	if len(s.Tools) > 0 {
		fmt.Fprintln(t, "TOOL\tCALLS\tFAILED\tRESULT BYTES")
		for _, u := range s.Tools {
			fmt.Fprintf(t, "%s\t%d\t%d\t%d\n", dash(u.Tool), u.Calls, u.Failures, u.ResultBytes)
		}
		if err := t.Flush(); err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "api errors: %d\n", s.APIErrors)
	if s.BrokenLines > 0 {
		fmt.Fprintf(w, "skipped %d broken line(s)\n", s.BrokenLines)
	}
	return nil
}

func printComparison(w io.Writer, c telemetry.Comparison) error {
	fmt.Fprintf(w, "verdict: %s\n", c.Verdict)
	for _, cause := range c.Causes {
		fmt.Fprintf(w, "  %s\n", cause)
	}
	t := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	fmt.Fprintln(t, "GROUP\tVERSION\tRUNS\tUSABLE\tPASSED\tMEDIAN COST USD\tMODEL")
	for _, g := range []struct {
		name string
		v    telemetry.VersionSummary
	}{{"calibration", c.Calibration}, {"A", c.A}, {"B", c.B}} {
		median := "missing"
		if g.v.MedianCostUSD != nil {
			median = fmt.Sprintf("%.4f", *g.v.MedianCostUSD)
		}
		fmt.Fprintf(t, "%s\t%s\t%d\t%d\t%d/%d\t%s\t%s\n", g.name, g.v.Version, g.v.Runs, g.v.Usable, g.v.Passed, g.v.Runs, median, strings.Join(g.v.Models, ", "))
	}
	if err := t.Flush(); err != nil {
		return err
	}
	percent := func(v *float64) string {
		if v == nil {
			return "missing"
		}
		return fmt.Sprintf("%.1f%%", 100**v)
	}
	allowed := "-"
	if c.AllowedFailures != nil {
		allowed = strconv.Itoa(*c.AllowedFailures)
	}
	fmt.Fprintf(w, "noise band: %s (smallest cost change that can be reported)\nchange: %s\nallowed failures: %s\n", percent(c.Band), percent(c.Change), allowed)
	return nil
}

// recorded lists the commands that are stored, by subcommand. telemetry is
// left out so a purge cannot recreate the store.
var recorded = map[string][]string{
	"verify-ast": nil, "graph": nil, "sync-from-code": nil, "mutate": nil, "init": nil,
	"change":       {"new", "list", "status", "verify", "score", "review-packet", "critic-packet", "lint-active", "propose-context", "finish-propose", "finish-apply", "run-validate", "archive", "cleanup"},
	"skills":       {"list", "install"},
	"constitution": {"show", "init"},
	"tracker":      {"list", "get", "add", "close", "move", "link", "unlink", "parent", "priority", "start", "card", "review", "land", "from-deferred", "mirror", "outbox", "check", "init", "setup"},
	"sync":         {"begin", "end", "heartbeat", "claim", "inbox", "watch", "status", "stop"},
}

var slugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,100}$`)

// recordCommand stores one command when telemetry is enabled. It writes
// nothing to the caller's output and ignores its own errors. No argument other
// than the subcommand and a change slug is stored.
func recordCommand(args []string, started time.Time, failed bool) {
	if len(args) == 0 || helpRequested(args[1:]) {
		return
	}
	subs, ok := recorded[args[0]]
	if !ok {
		return
	}
	dir, err := telemetry.Dir()
	if err != nil || !telemetry.Enabled(dir) {
		return
	}
	name, slug := args[0], ""
	if subs != nil {
		if len(args) < 2 || !slices.Contains(subs, args[1]) {
			return
		}
		name += " " + args[1]
	}
	// The sync hooks that run on every prompt would drown the rest.
	if args[0] == "sync" && hasFlag(args, "--hook") && (args[1] == "heartbeat" || args[1] == "inbox") {
		return
	}
	if args[0] == "change" {
		slug = flagValue(args, "--change")
		if (args[1] == "new" || args[1] == "archive") && slug == "" {
			if pos := positionals(args[2:]); len(pos) > 0 {
				slug = pos[0]
			}
		}
		if !slugRE.MatchString(slug) {
			slug = ""
		}
	}
	root, err := qrtx.RepoRoot()
	if err != nil || !qrtx.IsProject(root) {
		return
	}
	session := os.Getenv("QRTX_SESSION")
	if !sessionRE.MatchString(session) {
		session = ""
	}
	version := ""
	if info, ok := debug.ReadBuildInfo(); ok {
		version = info.Main.Version
	}
	_ = telemetry.RecordCommand(dir, telemetry.Command{
		At: started, Command: name, Change: slug, Project: qrtx.ProjectID(root),
		Session: session, Version: version, OK: !failed, Duration: time.Since(started),
	})
}
