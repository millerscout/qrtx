package qrtx

import (
	"strings"
	"testing"
)

// S14, S5: no Orca step says a session cannot be closed, and every step that
// closes this chat waits for the go-ahead.
func TestHandoffOrcaCloseStep(t *testing.T) {
	for _, c := range []struct {
		role  string
		chain bool
	}{{HandoffRoleBuild, false}, {HandoffRoleBuild, true}, {HandoffRoleValidate, false}} {
		steps := handoffOrcaSteps("orca", "demo", "/w", "p", "m", "high", c.role, false, c.chain)
		closes := 0
		for _, s := range steps {
			if strings.Contains(s, "way to "+"close") {
				t.Errorf("%+v: %q", c, s)
			}
			if strings.Contains(s, "orca close-self") {
				closes++
				if !strings.Contains(s, "go-ahead named archiving") || !strings.Contains(s, "background") {
					t.Errorf("%+v: unconditioned close %q", c, s)
				}
			}
		}
		if closes != 1 {
			t.Errorf("%+v: %d close steps in %q", c, closes, steps)
		}
	}
}
