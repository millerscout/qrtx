package qrtx

import (
	"strings"
	"testing"
)

// S14, S5, handoff-closes-old-chat S2 to S7: no Orca step says a session cannot
// be closed, and the step that closes a replaced chat follows handoff_close:
// always closes with no go-ahead, ask keeps the go-ahead, never leaves it open.
func TestHandoffOrcaCloseStep(t *testing.T) {
	for _, c := range []struct {
		role  string
		chain bool
	}{{HandoffRoleBuild, false}, {HandoffRoleBuild, true}, {HandoffRoleValidate, false}} {
		for _, mode := range []string{HandoffCloseAlways, HandoffCloseAsk, HandoffCloseNever} {
			steps := handoffOrcaSteps("orca", "demo", "/w", "p", "m", "high", c.role, false, c.chain, false, mode, "r1")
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
			// The chain keeps the chat that ran it open.
			want := 1
			if mode == HandoffCloseNever || c.chain {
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
	build := strings.Join(handoffOrcaSteps("orca", "demo", "/w", "p", "m", "high", HandoffRoleBuild, false, false, false, HandoffCloseAlways, "r1"), "\n")
	if !strings.Contains(build, "3. Only when step 1 succeeded and step 2 succeeded or was skipped, close this chat: run qrtx orca close-self --handed-off") {
		t.Errorf("step 3 of the build handoff:\n%s", build)
	}
	// keep-root-chat S4: the chain never closes the chat that ran it.
	for _, mode := range []string{HandoffCloseAlways, HandoffCloseAsk, HandoffCloseNever} {
		chain := handoffOrcaSteps("orca", "demo", "/w", "p", "m", "high", HandoffRoleBuild, false, true, false, mode, "r1")
		if !strings.HasPrefix(chain[2], "3. Keep this chat open: only the user closes it") {
			t.Errorf("%s: chain step 3: %q", mode, chain[2])
		}
		if all := strings.Join(chain, "\n"); strings.Contains(all, "close-self") {
			t.Errorf("%s: a chain step closes a chat:\n%s", mode, all)
		}
	}
	validate := handoffOrcaSteps("orca", "demo", "/w", "p", "m", "high", HandoffRoleValidate, false, false, false, HandoffCloseAlways, "r1")
	if s := orcaStep(t, validate, "3. "); !strings.HasPrefix(s, "3. Do not close this chat yet") {
		t.Errorf("validate step 3: %q", s)
	}
	last := validate[len(validate)-1]
	if !strings.HasPrefix(last, "5. Only when step 4 is done and steps 1 and 2 succeeded, close this chat: run qrtx orca close-self --handed-off ") {
		t.Errorf("validate last step: %q", last)
	}
}

// keep-root-chat S3: a replacement is told under every mode that it is the root
// that only the user closes, never to close itself, and HandoffPrompt itself
// holds neither.
func TestHandoffOrcaReplacementPromptKeepsRoot(t *testing.T) {
	for _, role := range HandoffRoles {
		for _, mode := range []string{HandoffCloseAlways, HandoffCloseAsk, HandoffCloseNever} {
			steps := handoffOrcaSteps("orca", "demo", "/w", HandoffPrompt("demo"), "m", "high", role, false, false, false, mode, "r1")
			launch := orcaStep(t, steps, "1. ")
			wantAll(t, role+" "+mode+" prompt", launch, handoffRootSentence+"'")
			if strings.Contains(launch, "close-self") {
				t.Errorf("%s %s: the prompt closes itself:\n%s", role, mode, launch)
			}
			all := strings.Join(steps, "\n")
			wantAll(t, role+" "+mode+" steps", all, "takes over as the root of change demo, which only the user closes")
			if got := strings.Contains(all, "close-self --handed-off"); got != (mode != HandoffCloseNever) {
				t.Errorf("%s %s: the old chat closes is %v", role, mode, got)
			}
		}
		if p, _ := HandoffPromptFor("demo", role); strings.Contains(p, "close-self") || strings.Contains(p, handoffRootSentence) {
			t.Errorf("the %s prompt holds the closing text: %q", role, p)
		}
	}
	if !strings.Contains(handoffRootSentence, "only the user closes this chat") || strings.ContainsAny(handoffRootSentence, "'\"`") {
		t.Errorf("root sentence: %q", handoffRootSentence)
	}
}
