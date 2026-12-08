package qrtx

import (
	"slices"
	"strings"
	"testing"
)

// S28: an OIDC helper failure names the helper and the host, never its arguments.
func TestOIDCHelperHidesArgs(t *testing.T) {
	skipOnWindows(t, "uses false and true")
	for name, argv := range map[string][]string{
		"fails":    {"false", "--secret-arg=fake-arg"},
		"no token": {"true", "--secret-arg=fake-arg"},
	} {
		_, err := runOIDCHelper(argv, "h.example.test", "p")
		if err == nil {
			t.Fatalf("%s: want an error", name)
		}
		msg := err.Error()
		if strings.Contains(msg, "fake-arg") || !strings.Contains(msg, argv[0]) || !strings.Contains(msg, "h.example.test") {
			t.Errorf("%s: %s", name, msg)
		}
	}
}

// S29: the go list and go install children keep paths and Go settings and
// nothing else of the caller's environment.
func TestChildEnvAllowlist(t *testing.T) {
	t.Setenv("FAKE_UNRELATED_SECRET", "fake-secret")
	t.Setenv("PATH", "/usr/bin")
	t.Setenv("HOME", "/home/fake")
	t.Setenv("XDG_CONFIG_HOME", "/home/fake/.config")
	t.Setenv("GOPROXY", "https://proxy.example.test")
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOBIN", "/elsewhere")
	env := childEnv("/new/bin")
	has := func(kv string) bool { return slices.Contains(env, kv) }
	for _, want := range []string{"PATH=/usr/bin", "HOME=/home/fake", "XDG_CONFIG_HOME=/home/fake/.config", "GOPROXY=https://proxy.example.test", "GOBIN=/new/bin", "GOWORK=off", "GOFLAGS=", "GOTOOLCHAIN=auto"} {
		if !has(want) {
			t.Errorf("missing %s in %v", want, env)
		}
	}
	for _, kv := range env {
		if strings.HasPrefix(kv, "FAKE_UNRELATED_SECRET") || kv == "GOFLAGS=-mod=mod" || kv == "GOBIN=/elsewhere" {
			t.Errorf("leaked %s", kv)
		}
	}
}
