package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
)

// With rotation off the edit hook has no line to give, so it picks no change.
func TestMidTurnLineRotationOff(t *testing.T) {
	root := rotationProject(t)
	picks := 0
	prev := sessionChange
	sessionChange = func(r string, who qrtx.SessionInfo) (string, string, bool) {
		picks++
		return prev(r, who)
	}
	t.Cleanup(func() { sessionChange = prev })
	hook := hookInput{SessionID: "sess-1", Cwd: root, TranscriptPath: transcriptOf(t, 1000), ToolName: "Edit"}
	midTurnLine(hook, "", "")
	if picks != 1 {
		t.Fatalf("rotation on: %d picks", picks)
	}
	if err := os.WriteFile(filepath.Join(root, qrtx.RepoConfigFile), []byte("session_rotate_at: off\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	midTurnLine(hook, "", "")
	if picks != 1 {
		t.Errorf("rotation off: the change was picked")
	}
}

func TestConfigKeyTokenNotShown(t *testing.T) {
	// Built from two parts so that no secret scanner reads it as a token.
	token := "gh" + "p_" + strings.Repeat("z9", 18)
	configProject(t, "")
	for _, args := range [][]string{
		{"config", "set", token, "x"},
		{"config", "get", token},
		{"config", "unset", token},
		{"init", "--no-skills", "--set", token + "=x"},
	} {
		out, errOut, err := run(t, args...)
		if all := fmt.Sprint(out, errOut, err); err == nil || strings.Contains(all, token) {
			t.Errorf("%v: %s", args[:2], strings.ReplaceAll(all, token, "<TOKEN>"))
		}
	}
}
