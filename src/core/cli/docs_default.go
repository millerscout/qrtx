package cli

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/millerscout/qrtx/src/core"
)

// canOpenBrowser says whether there is a browser to open a page in: always on
// macOS and Windows, on other systems only with a display. Tests replace it.
var canOpenBrowser = func() bool {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return true
	}
	return os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
}

// openGeneratedPages opens each page in the browser. A page that cannot be
// opened is reported, and never fails the run: its address was printed above.
func openGeneratedPages(files []qrtx.DocsHTMLFile, stdout io.Writer) {
	if !canOpenBrowser() {
		fmt.Fprintln(stdout, "docs: --open: no browser to open (no display); open the file:// addresses above")
		return
	}
	for _, f := range files {
		if err := qrtx.OpenInBrowser(f.URL); err != nil {
			fmt.Fprintf(stdout, "docs: could not open %s: %v\n", f.URL, err)
		}
	}
}

// chooseDefaultDiagrams decides which diagram each HTML page of out opens on,
// and applies it. For a page with a choice the order is: --default-diagram, the
// hand-written docs.default_diagram of .sdd.yaml, the answer saved from an
// earlier run, then a question on a terminal, else the first diagram. A new
// answer is saved in the docs state, never in .sdd.yaml.
func chooseDefaultDiagrams(root string, out qrtx.DocsOutput, flags map[string]string, stdout io.Writer) error {
	choices := qrtx.DocsViewChoices(out)
	saved, hand, err := qrtx.DefaultDiagrams(root)
	if err != nil {
		return err
	}
	has := func(page, id string) bool {
		for _, c := range choices[page] {
			if c.ID == id {
				return true
			}
		}
		return false
	}
	for page, id := range flags {
		if _, ok := choices[page]; !ok {
			return fmt.Errorf("docs gen: --default-diagram: page %q has no choice of diagrams (pages with one: %s)", page, strings.Join(sortedKeys(choices), ", "))
		}
		if !has(page, id) {
			return fmt.Errorf("docs gen: --default-diagram: %q is not a diagram of %s (%s)", id, page, viewIDs(choices[page]))
		}
	}
	use, answers := map[string]string{}, map[string]string{}
	for _, page := range sortedKeys(choices) {
		switch {
		case flags[page] != "":
			use[page], answers[page] = flags[page], flags[page]
			continue
		case hand[page] != "" && has(page, hand[page]):
			use[page] = hand[page]
			continue
		case saved[page] != "" && has(page, saved[page]):
			use[page] = saved[page]
			continue
		}
		if id := hand[page]; id != "" {
			fmt.Fprintf(stdout, "docs: docs.default_diagram of %s names %q, which the page does not have; it opens on its first diagram\n", page, id)
		} else if id := saved[page]; id != "" {
			fmt.Fprintf(stdout, "docs: the saved default diagram of %s (%s) is no longer on the page; it opens on its first diagram\n", page, id)
		}
		if !isTerminal() || !outputIsTerminal(stdout) {
			continue
		}
		// no answer (the input ended) is no choice: nothing is saved and the next run asks again
		if id := askDiagram(page, choices[page], stdout); id != "" {
			use[page], answers[page] = id, id
		}
	}
	if _, stale := qrtx.ApplyDefaultViews(out, use); len(stale) > 0 {
		return fmt.Errorf("docs gen: default diagram of %s is not on the page", strings.Join(stale, ", "))
	}
	if err := qrtx.SaveDefaultDiagrams(root, answers); err != nil {
		fmt.Fprintf(stdout, "docs: warning: could not save the default diagram: %v\n", err)
	}
	return nil
}

// outputIsTerminal is true when stdout is a terminal: a pipe or a file is not
// somebody to ask. A writer that is not a file (a test's buffer) is accepted,
// since the input check already decides there.
func outputIsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return true
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// askDiagram lists the diagrams of a page and reads the number of the one it
// opens on; Enter, or an answer that is not a number in range, takes the first.
func askDiagram(page string, list []qrtx.ViewChoice, stdout io.Writer) string {
	fmt.Fprintf(stdout, "Which diagram should %s.html open on?\n", page)
	for i, c := range list {
		fmt.Fprintf(stdout, "  %d. %s\n", i+1, c.Title)
	}
	a := ask(stdout, fmt.Sprintf("Number [1-%d, Enter for 1]: ", len(list)))
	if promptEOF() {
		return ""
	}
	if n, err := strconv.Atoi(a); err == nil && n >= 1 && n <= len(list) {
		return list[n-1].ID
	}
	return list[0].ID
}

func sortedKeys(m map[string][]qrtx.ViewChoice) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func viewIDs(list []qrtx.ViewChoice) string {
	ids := make([]string, len(list))
	for i, c := range list {
		ids[i] = c.ID
	}
	return strings.Join(ids, ", ")
}
