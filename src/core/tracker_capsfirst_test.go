package qrtx

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// S10 (4.1): every first-party tracker plugin answers capabilities under the
// allowlisted environment, with a token_command binding present and an
// ambient FOO_SECRET it must not need.
func TestCapsNarrowEnvFirstParty(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the first-party plugins")
	}
	dir := t.TempDir()
	configs := map[string]string{
		"github": `{"repo":"owner/name"}`,
		"jira":   `{"url":"https://fake.atlassian.net","project":"FAKE"}`,
		"kaneo":  `{"url":"http://localhost:5173","project":"fake"}`,
		"planka": `{"url":"http://localhost:3000","board":"1"}`,
	}
	names := []string{"github", "jira", "kaneo", "planka"}
	for _, n := range names {
		out, err := exec.Command("go", "build", "-o", filepath.Join(dir, "qrtx-tracker-"+n), "github.com/millerscout/qrtx/src/qrtx-tracker-"+n).CombinedOutput()
		if err != nil {
			t.Fatalf("build %s: %v\n%s", n, err, out)
		}
	}
	old := pluginDirs
	pluginDirs = func() []string { return []string{dir} }
	t.Cleanup(func() { pluginDirs = old })
	envFiles(t, tokenCmdHosts, "")
	ambient(t)
	for _, n := range names {
		t.Run(n, func(t *testing.T) {
			path, err := pluginPath("qrtx-tracker-" + n)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := runPluginEnv(path, "tracker", "QRTX_TRACKER_DEADLINE", OpCapabilities, json.RawMessage(configs[n]), struct{}{}, 20*time.Second, os.Stderr, "", nil, true)
			if err != nil {
				t.Fatalf("capabilities under the narrowed environment: %v", err)
			}
			var caps TrackerCaps
			if err := json.Unmarshal(raw, &caps); err != nil || len(caps.Ops) == 0 {
				t.Fatalf("caps %s: %v", raw, err)
			}
		})
	}
}
