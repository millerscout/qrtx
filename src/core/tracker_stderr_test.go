package qrtx

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const stderrCredScript = `#!/bin/sh
cat > /dev/null
printf 'before SECRET-ABC123 and GW-XYZ after\n' >&2
printf 'a SECRET-AB' >&2
sleep 0.2
printf 'C123 b\n' >&2
printf 'keep this line\n' >&2
printf 'tail SECRET-ABC123' >&2
echo '{"result":{}}'
`

const stderrLongScript = `#!/bin/sh
cat > /dev/null
printf 'short line\n' >&2
printf 'xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx SECRET-ABC123\n' >&2
printf 'last line\n' >&2
echo '{"result":{}}'
`

const stderrPartialScript = `#!/bin/sh
cat > /dev/null
printf 'partial' >&2
i=0
while [ ! -e "$QRTX_FAKE_LOG/release" ] && [ $i -lt 100 ]; do sleep 0.1; i=$((i+1)); done
echo '{"result":{}}'
`

func runStderrPlugin(t *testing.T, bin string, cred *AdapterCredential, stderr io.Writer) {
	t.Helper()
	t.Setenv("QRTX_FAKE_LOG", t.TempDir())
	path, err := pluginPath(bin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runPlugin(path, "tracker", "QRTX_TRACKER_DEADLINE", "probe", nil, nil, 10*time.Second, stderr, "", cred); err != nil {
		t.Fatal(err)
	}
}

// S7, S8: the minted strings are scrubbed from stderr, whole or split across writes, and an unfinished line is flushed.
func TestPluginStderrRedact(t *testing.T) {
	withPluginDir(t, map[string]string{"qrtx-tracker-errcred": stderrCredScript, "qrtx-tracker-errlong": stderrLongScript, "qrtx-tracker-errpartial": stderrPartialScript})
	cred := &AdapterCredential{Token: "SECRET-ABC123", Gateway: "GW-XYZ"}

	t.Run("whole, split and unfinished", func(t *testing.T) {
		var buf bytes.Buffer
		runStderrPlugin(t, "qrtx-tracker-errcred", cred, &buf)
		want := "before [redacted] and [redacted] after\na [redacted] b\nkeep this line\ntail [redacted]"
		if buf.String() != want {
			t.Fatalf("stderr %q\nwant   %q", buf.String(), want)
		}
	})

	t.Run("an overlong line is withheld", func(t *testing.T) {
		old := redactLineMax
		redactLineMax = 64
		defer func() { redactLineMax = old }()
		var buf bytes.Buffer
		runStderrPlugin(t, "qrtx-tracker-errlong", cred, &buf)
		want := "short line\n[line too long, withheld]\nlast line\n"
		if buf.String() != want {
			t.Fatalf("stderr %q\nwant   %q", buf.String(), want)
		}
	})

	// S9: with no credential the plugin's bytes stream through unwrapped.
	t.Run("no credential streams a partial line", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		t.Setenv("QRTX_FAKE_LOG", t.TempDir())
		path, err := pluginPath("qrtx-tracker-errpartial")
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			_, err := runPlugin(path, "tracker", "QRTX_TRACKER_DEADLINE", "probe", nil, nil, 10*time.Second, w, "", nil)
			w.Close()
			done <- err
		}()
		got := make(chan string, 1)
		go func() {
			b := make([]byte, 16)
			n, _ := r.Read(b)
			got <- string(b[:n])
		}()
		select {
		case s := <-got:
			if !strings.HasPrefix(s, "partial") {
				t.Errorf("got %q", s)
			}
		case <-time.After(5 * time.Second):
			t.Error("the partial line was held back")
		}
		if err := os.WriteFile(filepath.Join(os.Getenv("QRTX_FAKE_LOG"), "release"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}
