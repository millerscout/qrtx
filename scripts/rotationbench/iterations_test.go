package main

import (
	"strings"
	"testing"
)

// context-last-iteration S5: a request that ran the advisor is replayed at the
// size of its last message pass, not at the sum of its passes.
func TestRotationBenchIterations(t *testing.T) {
	body := `{"type":"assistant","uuid":"a1","timestamp":"2026-12-10T10:00:00Z","isSidechain":false,"message":{"content":[{"type":"tool_use","id":"t1","name":"Edit","input":{"file_path":"/p/sdd/changes/demo/change.sdd.md"}}],"usage":{"input_tokens":4,"cache_creation_input_tokens":1996,"cache_read_input_tokens":355000,"iterations":[{"type":"message","input_tokens":2,"cache_creation_input_tokens":998,"cache_read_input_tokens":176000},{"type":"advisor_message","input_tokens":238000},{"type":"message","input_tokens":2,"cache_creation_input_tokens":998,"cache_read_input_tokens":179000}]}}}` + "\n" +
		`{"type":"user","uuid":"u1","timestamp":"2026-12-10T10:01:00Z","isSidechain":false,"message":{"content":"next"}}` + "\n"
	out, errOut, code := runBench(t, "--dir", writeTree(t, map[string]string{"proj-a/c.jsonl": body}))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if got := strings.Join(row(t, out, "new"), " "); got != "0 0 1 0 of 0" {
		t.Errorf("new row %q\n%s", got, out)
	}
}
