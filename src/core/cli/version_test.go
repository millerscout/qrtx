package cli

import (
	"bytes"
	"strings"
	"testing"
)

// S13: `version` and `--version` print the version on one line and succeed.
func TestVersionCommand(t *testing.T) {
	for _, arg := range []string{"version", "--version"} {
		var out, errb bytes.Buffer
		if err := Run([]string{arg}, &out, &errb); err != nil {
			t.Fatalf("%s: %v", arg, err)
		}
		line := out.String()
		if !strings.HasPrefix(line, "qrtx ") || strings.Count(line, "\n") != 1 || len(strings.Fields(line)) != 2 {
			t.Errorf("%s: want one line `qrtx <version>`, got %q", arg, line)
		}
	}
}
