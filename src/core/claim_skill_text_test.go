package qrtx

import (
	"os"
	"strings"
	"testing"
)

// claim-aware-next S10, S11, S12, S14 and S15: what the skills say about the
// planning claim and about a held change.
func TestClaimAwareSkillText(t *testing.T) {
	for file, wants := range map[string][]string{
		"skills/sdd-propose/SKILL.md": {
			// S10
			"**Planning claim:** before `qrtx change new` or `qrtx tracker start`",
			"run `qrtx sync claim <slug>/plan`",
			"in plan mode, once the plan is accepted",
			"A session that continues a plan claims it again",
			"qrtx sync claim <slug>/plan\n   qrtx change new <slug>",
			// S12
			"stop before the scaffold, name the holder and write no plan files",
			// S11
			"when the plan is dropped, before any next session starts (a rotation one included), and otherwise at a yes to the go-ahead",
			"in plan mode, after `finish-propose` passes",
			"Keep them while the user asks for changes",
		},
		"skills/sdd-propose/references/handoff.md": {
			"the releases before a next session starts include `<slug>/plan`",
		},
		"skills/sdd-apply/SKILL.md": {
			"With no slug named, run `qrtx change list --claims` first",
			"when every one is held, say so and start none",
			// S14
			"another session holding `<slug>/plan`, stop before editing",
			"answer in the planning chat, or `qrtx sync claim <slug>/plan --release --session <id>`",
			// S15
			"Other keys in `claimed_by` do not stop you: the claim step below decides",
		},
	} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s lacks %q", file, want)
			}
		}
	}
}
