package skills

import (
	"strings"
	"testing"
)

// handoff-start-clarity S9,S10: the skills send an agent to the handoff
// command and its reason before it concludes that no session can be started.
func TestSkillsStartSession(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"sdd-apply": {skillText(t, "sdd-apply"), []string{
			"Before you say no session can be started",
			"until you have run `qrtx change handoff --change <slug> --delegate` and read all of its output",
			"`No start steps:`",
			"ask the user once whether to start the session with that line",
			"say in one line which reason applied",
			"never build or review in this session for that reason",
			"Inside Orca the same root and child rules hold",
		}},
		"sdd-propose": {skillText(t, "sdd-propose"), []string{
			"never conclude that no session can be started before you have run the command and read all of its output",
			"`No start steps:` reason",
			"ask the user once whether to run it",
			"say in one line why",
			"Inside Orca the chat you planned in stays open as the root",
		}},
	} {
		for _, w := range c.want {
			if !strings.Contains(c.text, w) {
				t.Errorf("%s lacks %q", name, w)
			}
		}
	}
}
