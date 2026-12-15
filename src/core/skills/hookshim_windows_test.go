//go:build windows

package skills

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestHookShimHelper is the program the launcher starts: it echoes stdin to
// stdout, writes a line to stderr and exits 3.
func TestHookShimHelper(t *testing.T) {
	if os.Getenv("QRTX_HOOKSHIM_HELPER") != "1" {
		return
	}
	in, _ := io.ReadAll(os.Stdin)
	os.Stdout.Write(append([]byte("got:"), in...))
	os.Stderr.WriteString("warn\n")
	os.Exit(3)
}

// S5, S6: a built launcher passes stdin, stdout, stderr and the exit code
// through, and exits 1 with a reason when its target cannot start. It builds
// with the real go tool, so it runs only on Windows.
func TestHookShim(t *testing.T) {
	dir := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	shim, err := BuildHookShim(dir, self, nil)
	if err != nil {
		t.Skipf("no go toolchain to build the launcher: %v", err)
	}
	cmd := exec.Command(shim, "-test.run=TestHookShimHelper")
	cmd.Env = append(os.Environ(), "QRTX_HOOKSHIM_HELPER=1")
	cmd.Stdin = strings.NewReader(`{"hook":"json"}`)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	ee, ok := err.(*exec.ExitError)
	if !ok || ee.ExitCode() != 3 {
		t.Fatalf("exit = %v, want 3", err)
	}
	if !strings.HasPrefix(out.String(), `got:{"hook":"json"}`) {
		t.Fatalf("stdout = %q", out.String())
	}
	if !strings.Contains(errb.String(), "warn") {
		t.Fatalf("stderr = %q", errb.String())
	}

	// A target that does not exist: exit 1 with the reason, no hang.
	gone, err := BuildHookShim(t.TempDir(), dir+`\no-such-qrtx.exe`, nil)
	if err != nil {
		t.Fatal(err)
	}
	bad := exec.Command(gone, "sync", "begin")
	var badErr bytes.Buffer
	bad.Stderr = &badErr
	err = bad.Run()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 1 || !strings.Contains(badErr.String(), "qrtx-hook:") {
		t.Fatalf("missing target: err=%v stderr=%q", err, badErr.String())
	}
}
