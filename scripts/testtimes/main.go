// Command testtimes turns `go test -json` into the log `go test` would print,
// followed by a table of the slowest tests. In a GitHub Actions job the table
// also goes to the job summary.
//
//	go test -json ./... | go run ./scripts/testtimes
package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

// slowest is how many tests the table names.
const slowest = 30

type event struct {
	Action, Package, Test, Output string
	Elapsed                       float64
}

type timed struct {
	pkg, test string
	seconds   float64
}

func main() {
	table, failed, err := report(os.Stdout, os.Stdin)
	if err == nil {
		err = summary(os.Getenv("GITHUB_STEP_SUMMARY"), table)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "testtimes:", err)
	}
	if err != nil || failed {
		os.Exit(1)
	}
}

// report copies what matters of the events in in to out: one line per package,
// the output of failed tests and builds, and the table, which it also returns.
func report(out io.Writer, in io.Reader) (table []timed, failed bool, err error) {
	// Output not yet known to matter, by package and then test; "" is the
	// package's own.
	held := map[string]map[string][]string{}
	flush := func(pkg, test string) {
		for _, line := range held[pkg][test] {
			_, _ = io.WriteString(out, line)
		}
		delete(held[pkg], test)
	}
	// A package that did not finish prints all it held: a panic or a timeout
	// ends no test.
	flushAll := func(pkg string) {
		for _, test := range slices.Sorted(maps.Keys(held[pkg])) {
			flush(pkg, test)
		}
		delete(held, pkg)
	}

	r := bufio.NewReader(in) // lines of any length
	for {
		line, readErr := r.ReadBytes('\n')
		var e event
		switch {
		case len(line) == 0:
		case line[0] != '{' || json.Unmarshal(line, &e) != nil:
			_, _ = out.Write(line)
		case e.Action == "build-output":
			_, _ = io.WriteString(out, e.Output)
		case e.Action == "build-fail":
			failed = true
		case e.Action == "output":
			if held[e.Package] == nil {
				held[e.Package] = map[string][]string{}
			}
			held[e.Package][e.Test] = append(held[e.Package][e.Test], e.Output)
		case e.Test != "":
			if e.Action == "pass" || e.Action == "fail" {
				if !strings.Contains(e.Test, "/") { // a subtest's time is in its parent's
					table = append(table, timed{e.Package, e.Test, e.Elapsed})
				}
			}
			switch e.Action {
			case "fail":
				failed = true
				flush(e.Package, e.Test)
			case "pass", "skip":
				delete(held[e.Package], e.Test)
			}
		case e.Action == "fail":
			failed = true
			flushAll(e.Package)
		case e.Action == "pass", e.Action == "skip":
			for _, l := range held[e.Package][""] {
				if strings.HasPrefix(l, "ok ") || strings.HasPrefix(l, "? ") {
					_, _ = io.WriteString(out, l)
				}
			}
			delete(held, e.Package)
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) {
				err = readErr
			}
			break
		}
	}
	for _, pkg := range slices.Sorted(maps.Keys(held)) {
		flushAll(pkg)
	}

	slices.SortFunc(table, func(a, b timed) int {
		return cmp.Or(cmp.Compare(b.seconds, a.seconds), cmp.Compare(a.pkg, b.pkg), cmp.Compare(a.test, b.test))
	})
	table = table[:min(len(table), slowest)]
	if len(table) > 0 {
		fmt.Fprintf(out, "\nSlowest %d tests:\n", len(table))
		for _, t := range table {
			fmt.Fprintf(out, "%8.2fs  %s  %s\n", t.seconds, t.pkg, t.test)
		}
	}
	return table, failed, err
}

// summary appends the table to the job summary at path, when there is one.
func summary(path string, table []timed) error {
	if path == "" || len(table) == 0 {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	fmt.Fprintf(f, "### Slowest %d tests\n\n| Seconds | Package | Test |\n| ---: | --- | --- |\n", len(table))
	for _, t := range table {
		fmt.Fprintf(f, "| %.2f | %s | %s |\n", t.seconds, t.pkg, t.test)
	}
	return f.Close()
}
