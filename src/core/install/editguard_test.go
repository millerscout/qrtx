package install

import (
	"os"
	"path/filepath"
	"testing"
)

// S12: a machine installed before the edit-guard hook has five of eight hooks;
// `install --check` reports it and a new install ends the report.
func TestCheckEditGuard(t *testing.T) {
	e := env(t)
	if err := os.MkdirAll(filepath.Dir(e.settingsPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	five := `{"hooks":{` +
		`"SessionStart":[{"hooks":[{"type":"command","command":"qrtx sync begin --hook"}]}],` +
		`"UserPromptSubmit":[{"hooks":[{"type":"command","command":"qrtx sync heartbeat --hook --quiet"}]},{"hooks":[{"type":"command","command":"qrtx sync inbox --hook --brief"}]}],` +
		`"PostToolUse":[{"matcher":"*","hooks":[{"type":"command","command":"qrtx sync heartbeat --hook --quiet","async":true}]}],` +
		`"SessionEnd":[{"hooks":[{"type":"command","command":"qrtx sync end --hook"}]}]}}`
	if err := os.WriteFile(e.settingsPath(), []byte(five), 0o644); err != nil {
		t.Fatal(err)
	}
	items, ok, err := CheckClaude(e)
	if err != nil || ok {
		t.Fatalf("check: ok=%v err=%v", ok, err)
	}
	found := false
	for _, it := range items {
		if it.Name == "hooks" && it.Action == "missing" && it.Note == "5 of 8" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no `5 of 8` hooks item: %+v", items)
	}
}
