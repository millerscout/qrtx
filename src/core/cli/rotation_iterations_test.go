package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

// iterationsTranscript writes a transcript whose last request has the given
// iterations (raw JSON; "" leaves the field out) and top-level fields that add
// up to 357000, and returns its path.
func iterationsTranscript(t *testing.T, iterations string) string {
	t.Helper()
	if iterations != "" {
		iterations = `,"iterations":` + iterations
	}
	body := fmt.Sprintf(`{"isSidechain":false,"timestamp":%q,"type":"assistant","message":{"model":"m","role":"assistant","usage":{"input_tokens":4,"cache_creation_input_tokens":1996,"cache_read_input_tokens":355000%s}}}`,
		time.Now().UTC().Format(time.RFC3339Nano), iterations) + "\n"
	path := filepath.Join(t.TempDir(), "t.jsonl")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// advisorPasses is a request that ran the advisor: two message passes around
// the advisor's own, and a pass of another type after them.
const advisorPasses = `[
 {"type":"message","input_tokens":2,"cache_creation_input_tokens":998,"cache_read_input_tokens":176000},
 {"type":"advisor_message","input_tokens":238000,"cache_creation_input_tokens":0,"cache_read_input_tokens":0},
 {"type":"message","input_tokens":2,"cache_creation_input_tokens":998,"cache_read_input_tokens":179000},
 {"type":"other","input_tokens":5000}
]`

// context-last-iteration S1, S3.
func TestContextTokensIterations(t *testing.T) {
	// a transcript line is one line
	passes := strings.ReplaceAll(advisorPasses, "\n", "")
	for name, tc := range map[string]struct {
		iterations string
		want       int
	}{
		"last message pass": {passes, 180000},
		"absent":            {"", 357000},
		"null":              {`null`, 357000},
		"empty":             {`[]`, 357000},
		"no message pass":   {`[{"type":"advisor_message","input_tokens":238000}]`, 357000},
	} {
		u, ok := contextTokens(iterationsTranscript(t, tc.iterations))
		if !ok || u.Tokens != tc.want {
			t.Errorf("%s: %d, %v; want %d", name, u.Tokens, ok, tc.want)
		}
	}
}

// context-last-iteration S2, S4: the hooks see the size of the last pass.
func TestRotationHooksIterations(t *testing.T) {
	transcript := iterationsTranscript(t, strings.ReplaceAll(advisorPasses, "\n", ""))
	root := rotationProject(t)
	if _, line := advice(inboxHook(t, root, "A", transcript)); line != "" {
		t.Errorf("rotation line at the summed size: %q", line)
	}
	// the size of a compaction is the reported one, not that of a request
	raw, err := os.ReadFile(transcript)
	if err != nil {
		t.Fatal(err)
	}
	afterCompaction(t, root, "A", transcriptLines(t, string(raw), boundaryLine(time.Now(), "auto", 183000)))
	if got := qrtx.CompactPoint(root, "m"); got != 183000 {
		t.Errorf("recorded %d, want 183000", got)
	}
}
