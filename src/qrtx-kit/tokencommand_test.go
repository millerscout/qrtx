package kit_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// S21: a failing token_command shows at most the first stderr line, cut to 200
// characters, with what it printed on stdout redacted.
func TestTokenCommandStderr(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	cmd := `echo fake-secret-value; { echo "boom fake-secret-value ` + strings.Repeat("x", 300) + `"; echo second-line-detail; } >&2; exit 1`
	credsFile(t, "hosts:\n  h.example.test:\n    token_command: '"+cmd+"'\n    scopes: ['*']\n")
	_, err := kit.Credentials("h.example.test", "p")
	if err == nil {
		t.Fatal("want an error")
	}
	msg := err.Error()
	if strings.Contains(msg, "fake-secret-value") || strings.Contains(msg, "second-line-detail") {
		t.Fatalf("leaked: %s", msg)
	}
	if !strings.Contains(msg, "[redacted]") {
		t.Fatalf("no redaction: %s", msg)
	}
	detail := msg[strings.Index(msg, "boom"):]
	if len([]rune(detail)) > 200 {
		t.Fatalf("detail too long (%d): %s", len(detail), msg)
	}
}
