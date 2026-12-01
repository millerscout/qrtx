// Package tally reads and writes lists of name=count lines.
package tally

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Parse reads text made of lines such as "apples=3". Blank lines are skipped.
// A name that appears twice has its counts added. A line without "=", with an
// empty name or with a count that is not a whole number of at least zero is an
// error, and no map is returned with it.
func Parse(text string) (map[string]int, error) {
	counts := map[string]int{}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("bad line %q", line)
		}
		n, err := strconv.Atoi(value)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("bad count in %q", line)
		}
		counts[name] += n
	}
	return counts, nil
}

// Format writes counts as lines such as "apples=3", ordered by name, each line
// ending in a newline. An empty or nil map gives the empty string.
func Format(counts map[string]int) string {
	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		fmt.Fprintf(&b, "%s=%d\n", name, counts[name])
	}
	return b.String()
}
