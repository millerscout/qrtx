package qrtx

import (
	"strings"
	"testing"
)

// S14, S5, handoff-closes-old-chat S2 to S7: no Orca step says a session cannot
// be closed, and the step that closes this chat follows handoff_close: always
// closes with no go-ahead, ask keeps the go-ahead, never leaves the chat open.
func TestHandoffOrcaCloseStep(t *testing.T) {
	for _, c := range []struct {
		role  string
		chain bool
	}{{HandoffRoleBuild, false}, {HandoffRoleBuild, true}, {HandoffRoleValidate, false}} {
		for _, mode := range []string{HandoffCloseAlways, HandoffCloseAsk, HandoffCloseNever} {
			steps := handoffOrcaSteps("orca", "demo", "/w", "p", "m", "high", c.role, false, c.chain, mode, "r1")
			closes := 0
			for _, s := range steps {
				if strings.Contains(s, "way to "+"close") {
					t.Errorf("%+v %s: %q", c, mode, s)
				}
				if !strings.Contains(s, "orca close-self") || strings.Contains(s, "agent launch") {
					continue
				}
				closes++
				if !strings.Contains(s, "background") {
					t.Errorf("%+v %s: close not in the background %q", c, mode, s)
				}
				asks := strings.Contains(s, "go-ahead named archiving")
				if asks != (mode == HandoffCloseAsk) {
					t.Errorf("%+v %s: go-ahead condition is %v in %q", c, mode, asks, s)
				}
			}
			want := 1
			if mode == HandoffCloseNever {
				want = 0
			}
			if closes != want {
				t.Errorf("%+v %s: %d close steps in %q", c, mode, closes, steps)
			}
		}
	}
}

// S2, S5: step 3 waits for the launch and tolerates a skipped rename; the
// validate chat closes only after the PR is linked.
func TestHandoffOrcaCloseConditions(t *testing.T) {
	build := strings.Join(handoffOrcaSteps("orca", "demo", "/w", "p", "m", "high", HandoffRoleBuild, false, false, HandoffCloseAlways, "r1"), "\n")
	if !strings.Contains(build, "3. Only when step 1 succeeded and step 2 succeeded or was skipped, close this chat: run qrtx orca close-self --handed-off") {
		t.Errorf("step 3 of the build handoff:\n%s", build)
	}
	chain := handoffOrcaSteps("orca", "demo", "/w", "p", "m", "high", HandoffRoleBuild, false, true, HandoffCloseAlways, "r1")
	if !strings.Contains(chain[2], "run qrtx orca close-self --change demo ") || !strings.Contains(chain[2], handoffPendingClose) {
		t.Errorf("chain step 3: %q", chain[2])
	}
	validate := handoffOrcaSteps("orca", "demo", "/w", "p", "m", "high", HandoffRoleValidate, false, false, HandoffCloseAlways, "r1")
	if s := orcaStep(t, validate, "3. "); !strings.HasPrefix(s, "3. Do not close this chat yet") {
		t.Errorf("validate step 3: %q", s)
	}
	last := validate[len(validate)-1]
	if !strings.HasPrefix(last, "5. Only when step 4 is done and steps 1 and 2 succeeded, close this chat: run qrtx orca close-self --handed-off ") {
		t.Errorf("validate last step: %q", last)
	}
}

// S8: the prompt of the started session ends with the closing sentence under
// always only, and HandoffPrompt itself never holds it.
func TestHandoffOrcaStartedPromptCloses(t *testing.T) {
	for mode, want := range map[string]bool{HandoffCloseAlways: true, HandoffCloseAsk: false, HandoffCloseNever: false} {
		steps := strings.Join(handoffOrcaSteps("orca", "demo", "/w", HandoffPrompt("demo"), "m", "high", HandoffRoleBuild, false, false, mode, "r1"), "\n")
		if got := strings.Contains(steps, "close this chat: run qrtx orca close-self --change demo as a background command, as your last tool call. When it says something is pending, "+handoffPendingClose+". Printed handoff steps take precedence over this.'"); got != want {
			t.Errorf("%s: closing sentence in the launch prompt is %v, want %v:\n%s", mode, got, want, steps)
		}
	}
	if strings.Contains(HandoffPrompt("demo"), "close-self") {
		t.Errorf("HandoffPrompt holds the closing sentence: %q", HandoffPrompt("demo"))
	}
	for _, role := range HandoffRoles {
		if p, _ := HandoffPromptFor("demo", role); strings.Contains(p, "close-self") {
			t.Errorf("the %s prompt holds the closing sentence: %q", role, p)
		}
	}
}
