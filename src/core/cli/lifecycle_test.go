package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// uncheckedCommands are commands the workflow diagrams may name whose usage
// this test cannot read from changeUsage or syncUsage. Naming one here is the
// only way for it to appear in a diagram without being checked.
var uncheckedCommands = map[string]bool{"qrtx docs preview": true}

// S5, S10: every `qrtx change`, `qrtx sync`, `qrtx tracker` and `qrtx
// constitution` command the workflow diagrams name is in the usage line of that
// command; any other `qrtx` command must be listed in uncheckedCommands.
func TestWorkflowCommands(t *testing.T) {
	re := regexp.MustCompile(`^qrtx (\S+)(?: (\S+))?`)
	usage := map[string]string{
		"change": changeUsage, "sync": syncUsage, "tracker": trackerUsage,
		"constitution": strings.ReplaceAll(constitutionUsage, "%[1]s", "%s"),
	}
	named := map[string]bool{}
	checked := 0
	for _, s := range qrtx.WorkflowSpecs() {
		for _, n := range s.Nodes {
			m := re.FindStringSubmatch(n.Label)
			if m == nil {
				continue // a skill, a file or an actor, not a command
			}
			group, sub := m[1], m[2]
			u, ok := usage[group]
			if !ok {
				if !uncheckedCommands[n.Label] {
					t.Errorf("%s: %q is a command this test cannot read; add it to uncheckedCommands", s.ID, n.Label)
				}
				continue
			}
			word := regexp.MustCompile(`(?:^|[ |])` + regexp.QuoteMeta(sub) + `(?: |\n|$)`)
			if sub == "" || !word.MatchString(strings.TrimPrefix(u, "Usage: %s "+group+" ")) {
				t.Errorf("%s: %q is not in the usage of `qrtx %s`", s.ID, n.Label, group)
			}
			for _, flag := range regexp.MustCompile(`--[a-z][a-z-]*`).FindAllString(n.Label, -1) {
				if !strings.Contains(u, flag) {
					t.Errorf("%s: %q names %s, which is not in the usage of `qrtx %s`", s.ID, n.Label, flag, group)
				}
			}
			checked++
			named[n.Label] = true
		}
	}
	for _, want := range []string{"qrtx change run-validate", "qrtx constitution show", "qrtx tracker outbox", "qrtx tracker land"} {
		if !named[want] {
			t.Errorf("the diagrams do not name %q, which sdd-archive runs", want)
		}
	}
	if checked < 8 {
		t.Errorf("only %d commands were checked", checked)
	}
}
