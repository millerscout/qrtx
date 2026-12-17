package kit

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
)

// S6: the command gets the env it is given, stdout and stderr stay apart, and
// a command past its limit (even with a child holding the pipe) is cut off.
func TestRunSecretCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("sh syntax")
	}
	out, errb, err := RunSecretCommand(`printf '%s' "$QRTX_CRED_HOST"; echo oops >&2`, append(os.Environ(), "QRTX_CRED_HOST=h.example"), 5*time.Second)
	if err != nil || out != "h.example" || strings.TrimSpace(errb) != "oops" {
		t.Fatalf("out=%q err=%q %v", out, errb, err)
	}
	if _, _, err := RunSecretCommand("exit 3", os.Environ(), 5*time.Second); err == nil {
		t.Fatal("exit 3 should fail")
	}
	start := time.Now()
	_, _, err = RunSecretCommand("sleep 30 & sleep 30", os.Environ(), 300*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("timeout: %v", err)
	}
	if d := time.Since(start); d > 8*time.Second {
		t.Fatalf("took %s", d)
	}
}
