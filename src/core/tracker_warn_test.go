package qrtx

import (
	"strings"
	"testing"
	"time"
)

// S33: a minted token with more than 24 hours left is warned about, a short one
// is not, and the warning names the host and no token.
func TestLongTokenWarn(t *testing.T) {
	resetTokenCache(t)
	now := time.Now()
	storeCredential(tokenKey("long.example.test", "p"), AdapterCredential{Token: "fake-long-token"}, now.Add(72*time.Hour))
	storeCredential(tokenKey("short.example.test", "p"), AdapterCredential{Token: "fake-short-token"}, now.Add(time.Hour))
	envFiles(t, "hosts: {}\n", "")
	got := strings.Join(CredentialWarnings(now), "\n")
	if !strings.Contains(got, "long.example.test") || strings.Contains(got, "short.example.test") || strings.Contains(got, "fake-") {
		t.Fatalf("warnings:\n%s", got)
	}
}
