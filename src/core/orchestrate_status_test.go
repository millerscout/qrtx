package qrtx

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// S12: one view holds the changes, their holders, the agents, the level and
// every refusal with its reason.
func TestOrchestrateStatus(t *testing.T) {
	root, f := launchFixture(t, "demo", "other")
	writeAt(t, filepath.Join(root, "sdd", "changes", "other", changeFileName),
		"```change\nname: other\nstatus: planning\nissues: []\n```\n\n## Tasks\n\n- [x] 1.1 a\n- [ ] 1.2 b\n")
	claimAs(t, root, "someone", "other/1.2", false, time.Now())
	setLevel(t, root, OrchestrateAuto, 3)
	if out, err := launchAs(root, "demo", false); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	_, err := launchAs(root, "other", false)
	wantErr(t, err, "someone")
	f.answer("agent_list", map[string]any{"agents": []any{
		map[string]any{"orcaSessionId": "sess-1", "state": "idle", "title": "demo · build", "worktreeId": "id1::" + root},
		map[string]any{"orcaSessionId": "far", "state": "working", "title": "elsewhere", "worktreeId": "id2::/nowhere"},
	}})
	before := len(f.called("agent|list|"))

	s, err := ReadOrchestrateStatus(root, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got := len(f.called("agent|list|")) - before; got != 1 {
		t.Errorf("agent list calls %d", got)
	}
	if s.Level != OrchestrateAuto || s.Cap != 3 || s.Used != 1 || s.Left != 2 {
		t.Errorf("level %+v", s)
	}
	if len(s.Changes) != 2 || s.Changes[1].Slug != "other" || s.Changes[1].TasksDone != 1 || s.Changes[1].TasksTotal != 2 ||
		len(s.Changes[1].Holders) != 1 || s.Changes[1].Holders[0] != "someone" {
		t.Errorf("changes %+v", s.Changes)
	}
	if len(s.Agents) != 1 || s.Agents[0].Session != "sess-1" {
		t.Errorf("agents %+v", s.Agents)
	}
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"reason":"claimed"`, `"state":"started"`, `"approved":false`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("json lacks %s: %s", want, b)
		}
	}
	var text strings.Builder
	s.Write(&text)
	for _, want := range []string{"level auto, 2 of 3 launches left", "other", "1/2", "someone", "demo · build", "refused: claimed"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("text lacks %q:\n%s", want, text.String())
		}
	}

	f.file("agent_list.exit", "1")
	if s, err = ReadOrchestrateStatus(root, time.Now()); err != nil || s.OrcaError == "" || len(s.Changes) != 2 {
		t.Errorf("with Orca failing: %+v %v", s, err)
	}
}
