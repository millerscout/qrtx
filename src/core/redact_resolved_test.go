package qrtx

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

const echoBoundScript = `#!/bin/sh
cat > /dev/null
printf 'debug %s here\n' "$FAKE_BOUND_KEY" >&2
printf '{"error":{"code":"auth","message":"server said %s"}}\n' "$FAKE_BOUND_KEY"
`

// S22: a bound token_env value a plugin echoes is redacted from its stderr and
// from the error shown (and so from an outbox LastError).
func TestRedactResolvedCredentials(t *testing.T) {
	skipOnWindows(t, "uses sh")
	withPluginDir(t, map[string]string{"qrtx-tracker-echobound": echoBoundScript})
	envFiles(t, "hosts:\n  h.example.test:\n    token_env: FAKE_BOUND_KEY\n    scopes: ['*']\n", "")
	t.Setenv("FAKE_BOUND_KEY", "fake-bound-value-1234")
	path, err := pluginPath("qrtx-tracker-echobound")
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	_, err = runPlugin(path, "tracker", "QRTX_TRACKER_DEADLINE", "probe", nil, nil, 5*time.Second, &stderr, "h.example.test", nil)
	if err == nil {
		t.Fatal("want the plugin's error")
	}
	for name, got := range map[string]string{"stderr": stderr.String(), "error": err.Error()} {
		if strings.Contains(got, "fake-bound-value-1234") || !strings.Contains(got, "[redacted]") {
			t.Errorf("%s not redacted: %q", name, got)
		}
	}
}
