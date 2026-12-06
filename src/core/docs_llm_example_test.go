package qrtx

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	wikifs "github.com/millerscout/qrtx/src/core/wiki/fs"
)

// The example script of examples/docs-llm must keep speaking the docs.llm
// protocol, so these tests run it for real.

func exampleScript(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("the example script needs jq")
	}
	p, err := filepath.Abs(filepath.Join("..", "..", "examples", "docs-llm", "llm.sh"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// runExample runs the script with a request on stdin and the given variables.
func runExample(t *testing.T, script, req string, env ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := exec.Command("sh", script)
	cmd.Stdin = strings.NewReader(req)
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "QRTX_LLM_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, env...)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err = cmd.Run()
	return o.String(), e.String(), err
}

const (
	exampleProseReq = `{"task":"prose","view":"architecture","specs":[{"id":"a","title":"A","nodes":[]}]}`
	exampleCompReq  = `{"task":"name_component","view":"bdd-demo","scenario":{"id":"S2","when":"nothing maps","then":"a flow"},"packages":["cli","wiki"]}`
)

// S1, S2: stub mode answers both tasks without a model.
func TestLLMExampleStub(t *testing.T) {
	script := exampleScript(t)
	out, _, err := runExample(t, script, exampleProseReq, "QRTX_LLM_STUB=1")
	if err != nil || !strings.Contains(out, `"text": "Stub prose for the architecture page."`) {
		t.Fatalf("prose: %v\n%s", err, out)
	}
	out, _, err = runExample(t, script, exampleCompReq, "QRTX_LLM_STUB=1")
	if err != nil || !strings.Contains(out, `"text": "cli"`) {
		t.Fatalf("component: %v\n%s", err, out)
	}
}

// A component request with no packages, or no view, fails in both modes
// instead of printing an empty reply.
func TestLLMExampleEmptyRequests(t *testing.T) {
	script := exampleScript(t)
	noPkgs := `{"task":"name_component","view":"bdd-demo","scenario":{"id":"S2","when":"w","then":"t"},"packages":[]}`
	for name, env := range map[string][]string{"stub": {"QRTX_LLM_STUB=1"}, "real": {"QRTX_LLM_CMD=echo cli"}} {
		t.Run(name, func(t *testing.T) {
			out, errOut, err := runExample(t, script, noPkgs, env...)
			if err == nil || out != "" || !strings.Contains(errOut, "no packages") {
				t.Fatalf("%v stdout %q stderr %q", err, out, errOut)
			}
		})
	}
	out, errOut, err := runExample(t, script, `{"task":"prose","specs":[]}`, "QRTX_LLM_STUB=1")
	if err == nil || out != "" || !strings.Contains(errOut, "no view") {
		t.Fatalf("no view: %v stdout %q stderr %q", err, out, errOut)
	}
	out, errOut, err = runExample(t, script, exampleCompReq, "QRTX_LLM_CMD=echo")
	if err == nil || out != "" || !strings.Contains(errOut, "empty") {
		t.Fatalf("empty pick: %v stdout %q stderr %q", err, out, errOut)
	}
}

// S4: with no stub and no command the script says what to set.
func TestLLMExampleNeedsCommand(t *testing.T) {
	script := exampleScript(t)
	out, errOut, err := runExample(t, script, exampleProseReq)
	if err == nil || out != "" || !strings.Contains(errOut, "QRTX_LLM_CMD") {
		t.Fatalf("%v stdout %q stderr %q", err, out, errOut)
	}
}

// S3, S8: a component reply is trimmed to its first line and must be listed.
func TestLLMExampleComponentReply(t *testing.T) {
	script := exampleScript(t)
	out, _, err := runExample(t, script, exampleCompReq, "QRTX_LLM_CMD=printf '  wiki  \\nignored\\n'")
	if err != nil || !strings.Contains(out, `"text": "wiki"`) {
		t.Fatalf("trimmed reply: %v\n%s", err, out)
	}
	out, errOut, err := runExample(t, script, exampleCompReq, "QRTX_LLM_CMD=echo nosuchpkg")
	if err == nil || out != "" || !strings.Contains(errOut, "nosuchpkg") {
		t.Fatalf("unlisted package: %v stdout %q stderr %q", err, out, errOut)
	}
}

// S7: a prose reply that docs gen would reject makes the script fail.
func TestLLMExampleBadProse(t *testing.T) {
	script := exampleScript(t)
	for name, cmd := range map[string]string{
		"empty":  "true",
		"marker": "echo '<!-- qrtx:begin x -->'",
		"long":   "head -c 9000 /dev/zero | tr '\\0' x",
	} {
		t.Run(name, func(t *testing.T) {
			out, errOut, err := runExample(t, script, exampleProseReq, "QRTX_LLM_CMD="+cmd)
			if err == nil || out != "" || errOut == "" {
				t.Fatalf("%v stdout %q stderr %q", err, out, errOut)
			}
		})
	}
	out, _, err := runExample(t, script, exampleProseReq, "QRTX_LLM_CMD=echo A short paragraph.")
	if err != nil || !strings.Contains(out, `"text": "A short paragraph."`) {
		t.Fatalf("good reply: %v\n%s", err, out)
	}
}

// S5: docs gen with the example in stub mode writes its prose chunk.
func TestLLMExample(t *testing.T) {
	script := exampleScript(t)
	root, _ := llmFixture(t, "ok", "cli")
	cfg := "docs:\n  llm:\n    command: [sh, " + script + "]\n"
	if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_LLM_STUB", "1")
	out, err := GenerateDocs(root, []string{"demo"})
	if err != nil || len(out.LLMWarnings) != 0 {
		t.Fatalf("%v warnings %v", err, out.LLMWarnings)
	}
	store, _ := wikifs.New(t.TempDir())
	if _, err := PublishDocs(store, out); err != nil {
		t.Fatal(err)
	}
	p, err := store.GetPage("generated/architecture.md")
	if err != nil || !strings.Contains(p.Body, chunkBegin("architecture-prose")+"\nStub prose for the architecture page.\n"+chunkEnd("architecture-prose")) {
		t.Fatalf("page: %v\n%s", err, p.Body)
	}
}
