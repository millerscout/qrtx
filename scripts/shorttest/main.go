// Command shorttest is the local test check. By default it runs, with -short
// and under a load cap, only the tests of what differs from the base branch:
// a changed package whole, but of the two slowest packages only the tests of
// the changed files. CI runs the rest.
//
// With -all it runs what `go test -short ./...` runs, in less time: the two
// slowest packages run their tests one at a time, and most of those tests set
// environment variables or change directory, so they cannot share a process.
// It builds each of the two once and runs its tests in several processes at
// the same time. That loads the machine heavily.
//
//	go run ./scripts/shorttest [-base ref] [-n]
//	go run ./scripts/shorttest -all [-workers n]
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/millerscout/qrtx/internal/testgit"
)

// splitPackages are the packages worth splitting, relative to the module root.
var splitPackages = []string{"./src/core", "./src/core/cli"}

// batchSize is how many tests one process runs. Small batches keep the workers
// evenly busy without recorded times; starting a process costs about 10 ms.
const batchSize = 12

func main() {
	all := flag.Bool("all", false, "run every test, not only those of the changed files")
	dry := flag.Bool("n", false, "print the commands of a changed run and do not run them")
	base := flag.String("base", "origin/main", "branch the changed files are compared with")
	workers := flag.Int("workers", max(2, runtime.NumCPU()/2), "with -all, processes that run tests at the same time")
	flag.Parse()
	if flag.NArg() > 0 || *workers < 1 || (*all && *dry) {
		fmt.Fprintln(os.Stderr, "usage: go run ./scripts/shorttest [-base ref] [-n] | -all [-workers n]")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), stopSignals...)
	restoreGit := testgit.Use()
	err := check(ctx, os.Stdout, ".", options{all: *all, dry: *dry, base: *base, workers: *workers, lock: lockPath(), split: splitPackages})
	restoreGit()
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "shorttest:", err)
		os.Exit(1)
	}
}

type options struct {
	all, dry bool
	base     string
	workers  int
	lock     string // file held while tests run, "" for none
	split    []string
}

// lockPath is one file for the machine, so that worktrees take turns.
func lockPath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "qrtx", "shorttest.lock")
}

// check runs the changed tests, or all of them, holding the lock.
func check(ctx context.Context, out io.Writer, root string, o options) error {
	if o.dry {
		return runChanged(ctx, out, root, o, nil)
	}
	held, err := lockRun(ctx, out, o.lock)
	if err != nil {
		return err
	}
	if held != nil {
		defer held.Close()
	}
	if o.all {
		return run(ctx, out, root, o.split, o.workers)
	}
	return runChanged(ctx, out, root, o, held)
}

// runChanged tests what differs from the base, one `go test` after another.
// Each child inherits held, so the lock lasts as long as any test does.
func runChanged(ctx context.Context, out io.Writer, root string, o options, held *os.File) error {
	files, err := changedFiles(ctx, root, o.base)
	if err != nil {
		return err
	}
	s, err := selectTests(ctx, root, files, o.split)
	if err != nil {
		return err
	}
	if len(s.left) > 0 {
		fmt.Fprintf(out, "left to CI:\n  %s\n", strings.Join(s.left, "\n  "))
	}
	commands := s.commands()
	if len(commands) == 0 && len(s.over) == 0 {
		if len(s.left) == 0 {
			fmt.Fprintln(out, "nothing to test")
		} else {
			fmt.Fprintln(out, "no tests ran: everything that changed is left to CI")
		}
		return nil
	}

	var bad []string
	for _, args := range commands {
		if o.dry {
			fmt.Fprintln(out, "go", quoted(args))
			continue
		}
		if i := slices.Index(args, "-run"); i >= 0 {
			pkg := args[len(args)-1]
			fmt.Fprintf(out, "testing %s: %d selected tests\n", pkg, strings.Count(args[i+1], "|")+1)
		} else {
			fmt.Fprintf(out, "testing %s\n", strings.Join(s.whole, " "))
		}
		name := "go"
		if nice, err := exec.LookPath("nice"); err == nil {
			name, args = nice, slices.Concat([]string{"-n", "10", "go"}, args)
		}
		cmd := command(ctx, root, name, args...)
		cmd.Env = append(os.Environ(), "GOMAXPROCS=2")
		cmd.Stdout, cmd.Stderr = out, out
		if held != nil {
			cmd.ExtraFiles = []*os.File{held}
		}
		err := cmd.Run()
		if ctx.Err() != nil {
			return errors.New("interrupted")
		}
		if err != nil {
			bad = append(bad, args[len(args)-1])
		}
	}
	if len(s.over) > 0 {
		return fmt.Errorf("not run, too many tests selected: %s (run the tests you mean with `go test -run`, or leave it to CI)", strings.Join(s.over, ", "))
	}
	if len(bad) > 0 {
		return fmt.Errorf("failed: %s", strings.Join(bad, ", "))
	}
	if !o.dry {
		fmt.Fprintln(out, "passed: only the tests selected for the changed files ran, with -short; the rest is left to CI")
	}
	return nil
}

// quoted joins args for a shell.
func quoted(args []string) string {
	out := slices.Clone(args)
	for i, a := range out {
		if strings.ContainsAny(a, "^$|()") {
			out[i] = "'" + a + "'"
		}
	}
	return strings.Join(out, " ")
}

// pkg is one split package.
type pkg struct {
	path, dir, bin string
	tests          int

	mu     sync.Mutex
	failed []string
	spent  time.Duration
}

type job struct {
	p     *pkg
	names []string
}

// run tests the module at root and returns an error when anything failed.
func run(ctx context.Context, out io.Writer, root string, split []string, workers int) error {
	start := time.Now()
	// The name matters: a test binary under a go-build folder counts as a
	// temporary build, as it does under `go test`, and some tests check that.
	tmp, err := os.MkdirTemp("", "go-build-shorttest-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	// Test binaries start in their package's folder, so a relative TMPDIR
	// would not find them.
	if tmp, err = filepath.Abs(tmp); err != nil {
		return err
	}

	all, err := goList(ctx, root, "{{.ImportPath}}", "./...")
	if err != nil {
		return err
	}
	splitPaths, err := goList(ctx, root, "{{.ImportPath}}\t{{.Dir}}", split...)
	if err != nil {
		return err
	}
	var pkgs []*pkg
	for i, line := range splitPaths {
		importPath, dir, _ := strings.Cut(line, "\t")
		all = slices.DeleteFunc(all, func(p string) bool { return p == importPath })
		// go test names the binary after the package folder; keep that.
		bin := filepath.Join(tmp, fmt.Sprintf("b%03d", i+1), path.Base(importPath)+".test")
		if runtime.GOOS == "windows" {
			bin += ".exe"
		}
		pkgs = append(pkgs, &pkg{path: importPath, dir: dir, bin: bin})
	}

	var (
		wg      sync.WaitGroup
		printMu sync.Mutex
		badMu   sync.Mutex
		bad     []string
	)
	print := func(b []byte) {
		printMu.Lock()
		defer printMu.Unlock()
		_, _ = out.Write(b)
	}
	fail := func(what string) {
		badMu.Lock()
		defer badMu.Unlock()
		bad = append(bad, what)
	}

	if len(all) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, err := command(ctx, root, "go", append([]string{"test", "-short"}, all...)...).CombinedOutput()
			print(dropNoTestFiles(b))
			if err != nil {
				fail("other packages")
			}
		}()
	}

	env, err := testEnv(ctx, root)
	if err != nil {
		return err
	}
	jobs := make(chan job)
	var builds sync.WaitGroup
	for _, p := range pkgs {
		builds.Add(1)
		go func() {
			defer builds.Done()
			names, b, err := build(ctx, root, p)
			if err != nil {
				print(fmt.Appendf(b, "FAIL\t%s [%v]\n", p.path, err))
				fail(p.path)
				return
			}
			p.tests = len(names)
			for _, batch := range batches(names, batchSize) {
				select {
				case jobs <- job{p, batch}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	go func() { builds.Wait(); close(jobs) }()

	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				t := time.Now()
				// The flags `go test -short` passes: a hung test ends, and a
				// test that calls os.Exit(0) fails instead of hiding the rest.
				// It is stopped a minute after its own timeout, for a hang
				// outside the tests, and a child that keeps the output open
				// gets a minute too.
				limit, cancel := context.WithTimeout(ctx, 11*time.Minute)
				cmd := command(limit, j.p.dir, j.p.bin, "-test.short", "-test.paniconexit0", "-test.timeout=10m", "-test.run="+pattern(j.names))
				cmd.Env = append(slices.Clone(env), "PWD="+j.p.dir)
				cmd.WaitDelay = time.Minute
				b, err := cmd.CombinedOutput()
				cancel()
				j.p.mu.Lock()
				j.p.spent += time.Since(t)
				if err != nil {
					j.p.failed = append(j.p.failed, pattern(j.names))
				}
				j.p.mu.Unlock()
				if err != nil {
					print(fmt.Appendf(b, "FAIL\t%s [%v]\n", j.p.path, err))
				}
			}
		}()
	}
	wg.Wait()

	for _, p := range pkgs {
		if len(p.failed) > 0 {
			fail(p.path)
			for _, f := range p.failed {
				fmt.Fprintf(out, "rerun: go test -short %s -run '%s'\n", p.path, f)
			}
		} else if p.tests > 0 && ctx.Err() == nil {
			fmt.Fprintf(out, "ok  \t%s\t%d tests, %.1fs of test time\n", p.path, p.tests, p.spent.Seconds())
		}
	}
	if ctx.Err() != nil {
		return errors.New("interrupted")
	}
	if len(bad) > 0 {
		slices.Sort(bad)
		return fmt.Errorf("failed: %s", strings.Join(bad, ", "))
	}
	fmt.Fprintf(out, "all passed in %.0fs\n", time.Since(start).Seconds())
	return nil
}

// build compiles the tests of p, which runs the vet checks of `go test`, and lists what `go test` would run.
func build(ctx context.Context, root string, p *pkg) (names []string, out []byte, err error) {
	if err := os.MkdirAll(filepath.Dir(p.bin), 0o700); err != nil {
		return nil, nil, err
	}
	if out, err := command(ctx, root, "go", "test", "-c", "-o", p.bin, p.path).CombinedOutput(); err != nil {
		return nil, out, errors.New("build failed")
	}
	if _, err := os.Stat(p.bin); err != nil {
		return nil, nil, nil // no test files
	}
	limit, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := command(limit, p.dir, p.bin, "-test.list=.*")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	list, err := cmd.Output()
	if err != nil {
		return nil, append(list, stderr.Bytes()...), fmt.Errorf("listing tests: %w", err)
	}
	return runnable(string(list)), nil, nil
}

// A Go name may hold any letter, and \w matches ASCII only.
var runnableName = regexp.MustCompile(`^(Test|Example|Fuzz)[\p{L}\p{Nd}_]*$`)

// runnable keeps the tests, examples and fuzz targets of a -test.list output.
// Benchmarks do not run under `go test` without -bench.
func runnable(list string) []string {
	var names []string
	for _, line := range strings.Split(list, "\n") {
		if name := strings.TrimSpace(line); runnableName.MatchString(name) {
			names = append(names, name)
		}
	}
	return names
}

// batches splits names into groups of at most size, in order.
func batches(names []string, size int) [][]string {
	return slices.Collect(slices.Chunk(names, size))
}

// pattern is the -run expression that matches exactly names.
func pattern(names []string) string { return "^(" + strings.Join(names, "|") + ")$" }

// testEnv is the environment `go test` gives a test: $GOROOT/bin comes first
// on PATH, so a test that runs go gets the toolchain that built it.
func testEnv(ctx context.Context, root string) ([]string, error) {
	b, err := command(ctx, root, "go", "env", "GOROOT").Output()
	if err != nil {
		return nil, fmt.Errorf("go env GOROOT: %w", err)
	}
	bin := filepath.Join(strings.TrimSpace(string(b)), "bin")
	return append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH")), nil
}

func goList(ctx context.Context, root, format string, pkgs ...string) ([]string, error) {
	cmd := command(ctx, root, "go", append([]string{"list", "-f", format}, pkgs...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, stderr.String())
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n"), nil
}

func command(ctx context.Context, dir, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	groupStop(cmd)
	cmd.WaitDelay = 5 * time.Second // after an interrupt, then it is killed
	return cmd
}

func dropNoTestFiles(b []byte) []byte {
	var keep [][]byte
	for _, line := range bytes.SplitAfter(b, []byte("\n")) {
		if !bytes.Contains(line, []byte("[no test files]")) {
			keep = append(keep, line)
		}
	}
	return bytes.Join(keep, nil)
}
