package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	qrtx "github.com/millerscout/qrtx/src/core"
)

// The reasons a handoff lists no steps, as the command prints them.
const (
	noStepsToggleOff = "handoff_in_app is off in .sdd.yaml; run `qrtx config set handoff_in_app true` to get steps that start the session"
	noStepsNotInOrca = "this session is not inside Orca (ORCA_AGENT_SESSION_ID is unset) or the Claude desktop app, so there is no host to start a session in"
)

// dropReason removes the "No start steps:" line of a text handoff.
func dropReason(out string) string {
	var keep []string
	for _, l := range strings.Split(out, "\n") {
		if !strings.HasPrefix(l, "No start steps: ") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "\n")
}

// dropReasonJSON removes no_steps from a --json handoff and returns the rest
// in a stable form.
func dropReasonJSON(t *testing.T, out string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(out), &m); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	delete(m, "no_steps")
	b, _ := json.Marshal(m)
	return string(b)
}

// handoff-start-clarity S1-S6,S8: the reason a handoff lists no start steps.
func TestHandoffNoSteps(t *testing.T) {
	noSteps := func(t *testing.T, args ...string) (text, jsonNoSteps string, h qrtx.Handoff) {
		t.Helper()
		base := append([]string{"change", "handoff", "--change", "demo", "--session", "s1"}, args...)
		text, _ = mustRun(t, base...)
		js, _ := mustRun(t, append(base, "--json")...)
		if err := json.Unmarshal([]byte(js), &h); err != nil {
			t.Fatalf("json: %v\n%s", err, js)
		}
		return text, h.NoSteps, h
	}
	wantReason := func(t *testing.T, text, js string, parts ...string) {
		t.Helper()
		if !strings.Contains(text, "No start steps: ") {
			t.Fatalf("no reason line:\n%s", text)
		}
		if js == "" || !strings.Contains(text, js) {
			t.Fatalf("json no_steps %q is not the printed reason:\n%s", js, text)
		}
		for _, p := range parts {
			if !strings.Contains(js, p) {
				t.Errorf("the reason lacks %q: %s", p, js)
			}
		}
	}

	t.Run("toggle off", func(t *testing.T) {
		orcaHandoff(t, "")
		text, js, _ := noSteps(t)
		wantReason(t, text, js, "handoff_in_app is off", "qrtx config set handoff_in_app true")
	})
	t.Run("not inside Orca or the desktop app", func(t *testing.T) {
		orcaHandoff(t, "handoff_in_app: true\n")
		t.Setenv("ORCA_AGENT_SESSION_ID", "")
		text, js, _ := noSteps(t)
		wantReason(t, text, js, "not inside Orca", "ORCA_AGENT_SESSION_ID is unset")
	})
	t.Run("no Orca CLI", func(t *testing.T) {
		root := handoffProject(t, false)
		noAgentCLIs(t)
		write(t, filepath.Join(root, qrtx.RepoConfigFile), "handoff_in_app: true\n")
		t.Setenv("ORCA_AGENT_SESSION_ID", "sess-orca")
		t.Setenv("CLAUDE_CODE_ENTRYPOINT", "orca")
		text, js, _ := noSteps(t)
		wantReason(t, text, js, "Orca CLI was not found", "looked:")
	})
	t.Run("unreadable config", func(t *testing.T) {
		root := orcaHandoff(t, "handoff_in_app: true\n")
		write(t, filepath.Join(root, qrtx.RepoConfigFile), "handoff_in_app: [\n")
		text, js, _ := noSteps(t)
		wantReason(t, text, js, "could not be read", "reads as off")
	})
	t.Run("steps listed print no reason", func(t *testing.T) {
		orcaHandoff(t, "handoff_in_app: true\n")
		text, js, h := noSteps(t)
		if strings.Contains(text, "No start steps") || js != "" || h.App == nil {
			t.Fatalf("a reason next to steps:\n%s\napp %+v", text, h.App)
		}
		raw, _ := mustRun(t, "change", "handoff", "--change", "demo", "--session", "s1", "--json")
		if strings.Contains(raw, "no_steps") {
			t.Errorf("no_steps key with steps listed:\n%s", raw)
		}
		for _, key := range []string{`"slug"`, `"path"`, `"prompt"`, `"launch"`, `"model"`, `"app"`} {
			if !strings.Contains(raw, key) {
				t.Errorf("--json lost %s:\n%s", key, raw)
			}
		}
	})
}

// orca-report-to-root S1, S9: a replacing Orca handoff says the new session
// takes over as the root, a delegating one that this session stays it, and none
// says that Orca relays no reports.
func TestHandoffOrcaRoot(t *testing.T) {
	orcaHandoff(t, "handoff_in_app: true\n")
	for _, c := range []struct {
		args []string
		want []string
	}{
		{nil, []string{"takes over as the root of change demo", "does not hand off"}},
		{[]string{"--role", "validate"}, []string{"takes over as the root of change demo", "does not hand off"}},
		{[]string{"--delegate"}, []string{"this session is the root for starting sessions", "wait for the report"}},
	} {
		out, _ := mustRun(t, append([]string{"change", "handoff", "--change", "demo", "--session", "s1"}, c.args...)...)
		for _, want := range c.want {
			if !strings.Contains(out, want) {
				t.Errorf("handoff %v lacks %q:\n%s", c.args, want, out)
			}
		}
		if strings.Contains(out, "does not relay") {
			t.Errorf("handoff %v still says Orca relays no reports:\n%s", c.args, out)
		}
	}
}
