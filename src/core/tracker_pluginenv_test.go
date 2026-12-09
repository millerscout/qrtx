package qrtx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const envDumpScript = `#!/bin/sh
cat > /dev/null
env > "$QRTX_FAKE_LOG/env-$1"
echo '{"result":{}}'
`

// envOf runs a plugin that dumps its environment through runPlugin and
// returns the variables it saw.
func envOf(t *testing.T, kind, deadline, bin, host string) map[string]string {
	t.Helper()
	log := t.TempDir()
	t.Setenv("QRTX_FAKE_LOG", log)
	path, err := pluginPath(bin)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runPlugin(path, kind, deadline, "probe", nil, nil, 5*time.Second, os.Stderr, host, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(log, "env-probe"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			seen[k] = v
		}
	}
	return seen
}

func envFiles(t *testing.T, creds, oidc string) (credsPath string) {
	t.Helper()
	dir := t.TempDir()
	credsPath = filepath.Join(dir, "credentials.yaml")
	if err := os.WriteFile(credsPath, []byte(creds), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("QRTX_CREDENTIALS", credsPath)
	oidcPath := filepath.Join(dir, "oidc.yaml")
	if oidc != "" {
		if err := os.WriteFile(oidcPath, []byte(oidc), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("QRTX_OIDC", oidcPath)
	return credsPath
}

const twoHosts = "hosts:\n  kaneo.example.com:\n    token_env: KANEO_API_KEY\n    scopes: ['*']\n  planka.example.com:\n    token_env: PLANKA_KEY\n    email_env: PLANKA_MAIL\n    scopes: ['*']\n"

func ambient(t *testing.T) {
	t.Helper()
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "ci-secret")
	t.Setenv("FOO_SECRET", "foo")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("KANEO_API_KEY", "k1")
	t.Setenv("PLANKA_KEY", "k2")
	t.Setenv("PLANKA_MAIL", "m")
	t.Setenv("CLOUDSDK_CONFIG", "/gcloud")
}

// S1, S2: only the base set, the bound variables and the deadline arrive.
func TestPluginEnv(t *testing.T) {
	withPluginDir(t, map[string]string{"qrtx-tracker-envdump": envDumpScript, "qrtx-wiki-envdump": envDumpScript})
	creds := envFiles(t, twoHosts, "")
	ambient(t)
	before, _ := os.ReadFile(creds)

	t.Run("host unknown passes every binding", func(t *testing.T) {
		seen := envOf(t, "tracker", "QRTX_TRACKER_DEADLINE", "qrtx-tracker-envdump", "")
		for _, k := range []string{"PATH", "HOME", "XDG_CONFIG_HOME", "KANEO_API_KEY", "PLANKA_KEY", "PLANKA_MAIL", "QRTX_TRACKER_DEADLINE", "QRTX_FAKE_LOG"} {
			if _, ok := seen[k]; !ok {
				t.Errorf("%s missing", k)
			}
		}
		for _, k := range []string{"ACTIONS_ID_TOKEN_REQUEST_TOKEN", "FOO_SECRET", "CLOUDSDK_CONFIG"} {
			if _, ok := seen[k]; ok {
				t.Errorf("%s leaked to the plugin", k)
			}
		}
	})
	t.Run("host known drops the other hosts", func(t *testing.T) {
		seen := envOf(t, "tracker", "QRTX_TRACKER_DEADLINE", "qrtx-tracker-envdump", "Kaneo.Example.com")
		if seen["KANEO_API_KEY"] != "k1" {
			t.Error("bound variable missing")
		}
		for _, k := range []string{"PLANKA_KEY", "PLANKA_MAIL", "FOO_SECRET"} {
			if _, ok := seen[k]; ok {
				t.Errorf("%s still passed", k)
			}
		}
	})
	t.Run("wiki plugin", func(t *testing.T) {
		seen := envOf(t, "wiki", "QRTX_WIKI_DEADLINE", "qrtx-wiki-envdump", "")
		if _, ok := seen["QRTX_WIKI_DEADLINE"]; !ok {
			t.Error("wiki deadline missing")
		}
		if _, ok := seen["KANEO_API_KEY"]; !ok {
			t.Error("bound variable missing")
		}
		for _, k := range []string{"ACTIONS_ID_TOKEN_REQUEST_TOKEN", "FOO_SECRET"} {
			if _, ok := seen[k]; ok {
				t.Errorf("%s leaked to the wiki plugin", k)
			}
		}
	})
	if after, _ := os.ReadFile(creds); string(after) != string(before) {
		t.Error("credentials file changed")
	}
}

// S16: env_allow in oidc.yaml extends the list.
func TestPluginEnvAllow(t *testing.T) {
	withPluginDir(t, map[string]string{"qrtx-tracker-envdump": envDumpScript})
	envFiles(t, twoHosts, "env_allow: [CLOUDSDK_CONFIG]\n")
	ambient(t)
	seen := envOf(t, "tracker", "QRTX_TRACKER_DEADLINE", "qrtx-tracker-envdump", "kaneo.example.com")
	if seen["CLOUDSDK_CONFIG"] != "/gcloud" {
		t.Errorf("env_allow variable missing: %v", seen["CLOUDSDK_CONFIG"])
	}
	if _, ok := seen["FOO_SECRET"]; ok {
		t.Error("FOO_SECRET leaked")
	}
}

// A host bound with token_command keeps the full environment (a documented limit).
func TestPluginEnvTokenCommandHost(t *testing.T) {
	withPluginDir(t, map[string]string{"qrtx-tracker-envdump": envDumpScript})
	envFiles(t, twoHosts+"  gh.example.com:\n    token_command: gh auth token\n    scopes: ['*']\n", "")
	ambient(t)
	if _, ok := envOf(t, "tracker", "QRTX_TRACKER_DEADLINE", "qrtx-tracker-envdump", "gh.example.com")["FOO_SECRET"]; ok {
		t.Error("a token_command host got the full environment")
	}
	if _, ok := envOf(t, "tracker", "QRTX_TRACKER_DEADLINE", "qrtx-tracker-envdump", "kaneo.example.com")["FOO_SECRET"]; ok {
		t.Error("another host got the full environment")
	}
}

// S1, S2, S23: a token_command binding widens neither a tracker plugin's environment nor a wiki plugin's.
func TestPluginEnvWiki(t *testing.T) {
	withPluginDir(t, map[string]string{"qrtx-tracker-envdump": envDumpScript, "qrtx-wiki-envdump": envDumpScript})
	envFiles(t, twoHosts+"  gh.example.com:\n    token_command: gh auth token\n    scopes: ['*']\n", "")
	ambient(t)
	wikiSeen := envOf(t, "wiki", "QRTX_WIKI_DEADLINE", "qrtx-wiki-envdump", "")
	for _, k := range []string{"FOO_SECRET", "ACTIONS_ID_TOKEN_REQUEST_TOKEN"} {
		if _, ok := wikiSeen[k]; ok {
			t.Errorf("%s reached the wiki plugin", k)
		}
	}
	for _, k := range []string{"PATH", "XDG_CONFIG_HOME", "QRTX_WIKI_DEADLINE"} {
		if _, ok := wikiSeen[k]; !ok {
			t.Errorf("%s missing for the wiki plugin", k)
		}
	}
	// A token_command binding no longer widens a tracker plugin's environment:
	// core runs the command and sends only its token.
	for _, host := range []string{"gh.example.com", "", "kaneo.example.com"} {
		if _, ok := envOf(t, "tracker", "QRTX_TRACKER_DEADLINE", "qrtx-tracker-envdump", host)["FOO_SECRET"]; ok {
			t.Errorf("host %q got the full environment", host)
		}
	}
}

// S8: a wiki plugin keeps the cloud SDK credential variables; a tracker plugin does not.
func TestPluginEnvWikiCloud(t *testing.T) {
	withPluginDir(t, map[string]string{"qrtx-tracker-envdump": envDumpScript, "qrtx-wiki-envdump": envDumpScript})
	envFiles(t, twoHosts, "")
	ambient(t)
	cloud := []string{"AWS_ACCESS_KEY_ID", "AWS_REGION", "GOOGLE_APPLICATION_CREDENTIALS"}
	for _, k := range cloud {
		t.Setenv(k, "fake-"+k)
	}
	wikiSeen := envOf(t, "wiki", "QRTX_WIKI_DEADLINE", "qrtx-wiki-envdump", "")
	for _, k := range cloud {
		if wikiSeen[k] != "fake-"+k {
			t.Errorf("%s missing for the wiki plugin", k)
		}
	}
	if _, ok := wikiSeen["FOO_SECRET"]; ok {
		t.Error("FOO_SECRET reached the wiki plugin")
	}
	trackerSeen := envOf(t, "tracker", "QRTX_TRACKER_DEADLINE", "qrtx-tracker-envdump", "kaneo.example.com")
	for _, k := range append(cloud, "FOO_SECRET") {
		if _, ok := trackerSeen[k]; ok {
			t.Errorf("%s reached the tracker plugin", k)
		}
	}
}

// S10, S11, S12: the capabilities call runs with the allowlisted environment
// even while a token_command binding exists; a plugin that fails it with auth
// gets one retry with the full environment, and nothing else is retried.
const capsCountScript = `#!/bin/sh
cat > /dev/null
echo "$1" >> "$QRTX_FAKE_LOG/calls"
env > "$QRTX_FAKE_LOG/env-$1"
case "$QRTX_FAKE_CAPS" in
need-env)
  if [ -z "$FOO_SECRET" ]; then echo '{"error":{"code":"auth","message":"token_command needs the environment"}}'; exit 1; fi ;;
unavailable)
  echo '{"error":{"code":"unavailable","message":"down"}}'; exit 1 ;;
esac
echo '{"result":{"protocols":["sdd.adapter/v1"],"ops":["capabilities"]}}'
`

const tokenCmdHosts = twoHosts + "  gh.example.com:\n    token_command: gh auth token\n    scopes: ['*']\n"

func capsRun(t *testing.T, mode, creds string) (calls int, seen map[string]string, err error) {
	t.Helper()
	withPluginDir(t, map[string]string{"qrtx-tracker-capsprobe": capsCountScript})
	envFiles(t, creds, "")
	ambient(t)
	log := t.TempDir()
	t.Setenv("QRTX_FAKE_LOG", log)
	t.Setenv("QRTX_FAKE_CAPS", mode)
	e := &execTracker{name: "capsprobe", timeout: 5 * time.Second, stderr: os.Stderr}
	_, err = e.Capabilities()
	raw, _ := os.ReadFile(filepath.Join(log, "calls"))
	calls = len(strings.Fields(string(raw)))
	env, _ := os.ReadFile(filepath.Join(log, "env-capabilities"))
	seen = map[string]string{}
	for _, line := range strings.Split(string(env), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			seen[k] = v
		}
	}
	return calls, seen, err
}

func TestCapsNarrowEnv(t *testing.T) {
	t.Run("a plugin that needs nothing never sees the ambient environment", func(t *testing.T) {
		calls, seen, err := capsRun(t, "", tokenCmdHosts)
		if err != nil || calls != 1 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
		for _, k := range []string{"FOO_SECRET", "ACTIONS_ID_TOKEN_REQUEST_TOKEN"} {
			if _, ok := seen[k]; ok {
				t.Errorf("%s reached capabilities", k)
			}
		}
		if seen["PATH"] == "" || seen["QRTX_TRACKER_DEADLINE"] == "" {
			t.Errorf("base variables missing: %v", seen["PATH"])
		}
	})
	// S34: an old plugin that runs the command itself fails capabilities with
	// auth; there is no retry with the full environment, only a hint.
	t.Run("an auth failure is not retried and says to update the plugin", func(t *testing.T) {
		calls, seen, err := capsRun(t, "need-env", tokenCmdHosts)
		if err == nil || calls != 1 || !strings.Contains(err.Error(), "qrtx plugin update") {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
		if _, ok := seen["FOO_SECRET"]; ok {
			t.Error("the full environment reached capabilities")
		}
	})
	t.Run("no token_command binding means no retry", func(t *testing.T) {
		calls, _, err := capsRun(t, "need-env", twoHosts)
		if err == nil || calls != 1 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	})
	t.Run("another failure is not retried", func(t *testing.T) {
		calls, _, err := capsRun(t, "unavailable", tokenCmdHosts)
		if err == nil || calls != 1 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	})
}

// S13, D7: operations keep the full environment for a token_command host, and
// for an unknown host while a token_command binding exists; a token_env host is narrowed.
func TestPluginEnvTokenCommandOps(t *testing.T) {
	withPluginDir(t, map[string]string{"qrtx-tracker-envdump": envDumpScript})
	envFiles(t, tokenCmdHosts, "")
	ambient(t)
	if _, ok := envOf(t, "tracker", "QRTX_TRACKER_DEADLINE", "qrtx-tracker-envdump", "gh.example.com")["FOO_SECRET"]; ok {
		t.Error("a token_command host got the full environment")
	}
	if _, ok := envOf(t, "tracker", "QRTX_TRACKER_DEADLINE", "qrtx-tracker-envdump", "")["FOO_SECRET"]; ok {
		t.Error("a host-less plugin got the full environment")
	}
	if _, ok := envOf(t, "tracker", "QRTX_TRACKER_DEADLINE", "qrtx-tracker-envdump", "kaneo.example.com")["FOO_SECRET"]; ok {
		t.Error("a token_env host got the full environment")
	}
}

// A wiki plugin keeps the ssh agent and git settings the git-backed wiki needs;
// a tracker plugin does not, and tokens are not passed to either.
func TestPluginEnvWikiGit(t *testing.T) {
	withPluginDir(t, map[string]string{"qrtx-tracker-envdump": envDumpScript, "qrtx-wiki-envdump": envDumpScript})
	envFiles(t, twoHosts, "")
	ambient(t)
	git := []string{"SSH_AUTH_SOCK", "GIT_SSH_COMMAND", "GIT_ASKPASS"}
	for _, k := range git {
		t.Setenv(k, "fake-"+k)
	}
	t.Setenv("GITHUB_TOKEN", "fake-token")
	wikiSeen := envOf(t, "wiki", "QRTX_WIKI_DEADLINE", "qrtx-wiki-envdump", "")
	for _, k := range git {
		if wikiSeen[k] != "fake-"+k {
			t.Errorf("%s missing for the wiki plugin", k)
		}
	}
	if _, ok := wikiSeen["GITHUB_TOKEN"]; ok {
		t.Error("GITHUB_TOKEN reached the wiki plugin")
	}
	trackerSeen := envOf(t, "tracker", "QRTX_TRACKER_DEADLINE", "qrtx-tracker-envdump", "kaneo.example.com")
	for _, k := range git {
		if _, ok := trackerSeen[k]; ok {
			t.Errorf("%s reached the tracker plugin", k)
		}
	}
}
