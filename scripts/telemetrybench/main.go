// Command telemetrybench checks that stored telemetry can be trusted. It starts
// Claude Code, which spends your usage, only when QRTX_TELEMETRY_BENCH=1.
//
//	QRTX_TELEMETRY_BENCH=1 go run ./scripts/telemetrybench smoke [flags]
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/millerscout/qrtx/telemetry"
)

const optIn = "QRTX_TELEMETRY_BENCH"

const usage = `Usage: telemetrybench smoke [--advisor] [--model <m>] [--advisor-model <m>]
       [--out <new dir>] [--settings <file>] [--max-utilization <0-1>] [--claude <program>]
       telemetrybench run --version name=<n>[,model=,effort=,path=,settings=,files=<dir>] [--version ...]
       [--runs <n>] [--task <dir>] [--out <new dir>] [--max-utilization <0-1>] [--claude <program>]
       telemetrybench routes --task <dir> --runs <file> [--runs <file>] --off <name> --on <name>
  smoke and run start Claude Code and spend your usage. Set QRTX_TELEMETRY_BENCH=1 to allow it.
  Do not run them while another usage measurement is running.
  routes only reads finished runs, the store and the task; it needs no opt-in.
`

// Replaced by tests.
var (
	matchWait  = 30 * time.Second
	runTimeout = 5 * time.Minute
)

type options struct {
	out, settings, claude, model, advisorModel string
	advisor                                    bool
	maxUtilization                             float64
}

func main() {
	// This program has no "telemetry serve": the receiver is the installed qrtx.
	telemetry.ServeCommand = func() (string, []string, error) {
		path, err := exec.LookPath("qrtx")
		return path, []string{"telemetry", "serve"}, err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "telemetrybench:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(out, usage)
		return errors.New("nothing to do")
	}
	if args[0] == "routes" {
		return routesCommand(args[1:], out)
	}
	if args[0] != "smoke" && args[0] != "run" {
		fmt.Fprint(out, usage)
		return fmt.Errorf("unknown command: %s", args[0])
	}
	if os.Getenv(optIn) != "1" {
		return fmt.Errorf("%s starts Claude Code and spends your usage; set %s=1 to allow it", args[0], optIn)
	}
	if args[0] == "run" {
		return runCommand(ctx, args[1:], out)
	}
	var o options
	f := flag.NewFlagSet("smoke", flag.ContinueOnError)
	f.SetOutput(out)
	f.StringVar(&o.out, "out", "", "new directory for run output, outside any git repository")
	f.StringVar(&o.settings, "settings", "", "extra settings file for Claude Code")
	f.StringVar(&o.claude, "claude", "claude", "Claude Code program")
	f.StringVar(&o.model, "model", "haiku", "model of the runs")
	f.StringVar(&o.advisorModel, "advisor-model", "opus", "advisor model of the advisor check")
	f.BoolVar(&o.advisor, "advisor", false, "also check an advisor run")
	f.Float64Var(&o.maxUtilization, "max-utilization", 0.70, "start nothing more at or above this share of the five-hour window")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	if f.NArg() > 0 {
		return fmt.Errorf("unexpected argument: %s", f.Arg(0))
	}
	if !(o.maxUtilization > 0 && o.maxUtilization <= 1) {
		return errors.New("--max-utilization must be above 0 and at most 1")
	}
	if o.advisorModel == "" || strings.Contains(o.advisorModel, advisorMain) {
		return errors.New("--advisor-model must name a model other than " + advisorMain)
	}
	if o.advisor && o.settings != "" {
		return errors.New("--advisor sets its own settings and cannot be combined with --settings")
	}
	if err := checkSettings(o.settings); err != nil {
		return err
	}
	if o.settings != "" {
		abs, err := filepath.Abs(o.settings)
		if err != nil {
			return err
		}
		o.settings = abs
	}
	store, check, err := preconditions()
	if err != nil {
		return err
	}
	dir, err := newDir(o.out)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "store: %s\noutput: %s\n", store, dir)
	b := &bench{options: o, store: store, dir: dir, receiver: check}
	return b.smoke(ctx, out)
}

func runCommand(ctx context.Context, args []string, out io.Writer) error {
	var o options
	var list versions
	var taskDir string
	var times int
	f := flag.NewFlagSet("run", flag.ContinueOnError)
	f.SetOutput(out)
	f.Var(&list, "version", "a version: name=,model=,effort=,path=,settings=,files= (once for calibration, twice to compare)")
	f.IntVar(&times, "runs", 5, "runs of each version")
	f.StringVar(&taskDir, "task", "", "task directory; the shipped task when empty")
	f.StringVar(&o.out, "out", "", "new directory for run output, outside any git repository")
	f.StringVar(&o.claude, "claude", "claude", "Claude Code program")
	f.Float64Var(&o.maxUtilization, "max-utilization", 0.70, "start nothing more at or above this share of the five-hour window")
	if err := f.Parse(args); err != nil {
		return err
	}
	switch {
	case f.NArg() > 0:
		return fmt.Errorf("unexpected argument: %s", f.Arg(0))
	case len(list) < 1 || len(list) > 2:
		return errors.New("give --version once (calibration) or twice (comparison)")
	case times < 1:
		return errors.New("--runs must be at least 1")
	case !(o.maxUtilization > 0 && o.maxUtilization <= 1):
		return errors.New("--max-utilization must be above 0 and at most 1")
	}
	t, err := loadTask(taskDir)
	if err != nil {
		return err
	}
	store, check, err := preconditions()
	if err != nil {
		return err
	}
	dir, err := newDir(o.out)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "store: %s\noutput: %s\n", store, dir)
	b := &bench{options: o, store: store, dir: dir, receiver: check}
	return b.compareRuns(ctx, t, list, times, out)
}
