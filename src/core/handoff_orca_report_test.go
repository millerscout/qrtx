package qrtx

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func orcaDelegate(role, mode string) []string {
	return handoffOrcaSteps("orca", "demo", "/w", HandoffPrompt("demo"), "m", "high", role, true, false, false, mode, "r1")
}

func wantAll(t *testing.T, what, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s lacks %q:\n%s", what, want, text)
		}
	}
}

func orcaStep(t *testing.T, steps []string, prefix string) string {
	t.Helper()
	for _, s := range steps {
		if strings.HasPrefix(s, prefix) {
			return s
		}
	}
	t.Fatalf("no step %q in %q", prefix, steps)
	return ""
}

// S1, S2, S3, S6: the chat that delegates stays open, and the prompt it launches
// names it as the root and holds the report command and the close rule.
func TestHandoffOrcaDelegate(t *testing.T) {
	for _, role := range HandoffRoles {
		for _, mode := range []string{HandoffCloseAlways, HandoffCloseAsk, HandoffCloseNever} {
			steps := orcaDelegate(role, mode)
			all := strings.Join(steps, "\n")
			wantAll(t, "steps", all, "this session is the root for starting sessions", "wait for the report", "when your first message says you are a child")
			// No step closes this chat: only the user closes the root.
			for _, s := range steps {
				if !strings.HasPrefix(s, "1. ") && strings.Contains(s, "orca close-self") {
					t.Errorf("%s %s: closes this chat: %q", role, mode, s)
				}
			}
			launch := orcaStep(t, steps, "1. ")
			wantAll(t, "launch", launch,
				"You are a child of the root session orca_session_id:r1",
				`orca agent send orca_session_id:r1 "$(cat "$f")" --json`,
				`cat > "$f" <<`,
				"Its next line is your own session ID",
				"run qrtx change handoff --change demo, fill its Notes and release your claims (once the change is archived, only release your claims)",
				"Close this chat only when the root sends CLOSE: demo, with qrtx orca close-self --handed-off",
				"When the send exits non-zero, keep this chat open, end with the report and say in one line that it was not delivered",
				"Start no session.")
			if strings.Contains(launch, "close-self --change") {
				t.Errorf("%s: the self-close sentence is in the prompt:\n%s", role, launch)
			}
		}
	}
	build := orcaStep(t, orcaDelegate(HandoffRoleBuild, HandoffCloseAlways), "1. ")
	wantAll(t, "build prompt", build, "PHASE DONE: demo <phase>", "BUILT: demo", "CONTEXT FULL: demo", "the PR link")
	validate := orcaStep(t, orcaDelegate(HandoffRoleValidate, HandoffCloseAlways), "1. ")
	wantAll(t, "validate prompt", validate, "Its first line is CONTEXT FULL: demo", "the PR link")
	if strings.Contains(validate, "PHASE DONE") || strings.Contains(validate, "BUILT:") {
		t.Errorf("a validate child is offered a build report:\n%s", validate)
	}
}

// S4, S5, S7, S8, S12, S13: how the root checks a report, releases the child and
// stays open.
func TestHandoffOrcaRootSteps(t *testing.T) {
	steps := orcaDelegate(HandoffRoleBuild, HandoffCloseAlways)
	wantAll(t, "step 3", orcaStep(t, steps, "3. "), "terminal or there was no sessionId", "cannot be sent messages and stays open", "told to the user and nothing starts")
	wantAll(t, "step 4", orcaStep(t, steps, "4. "), "not a go-ahead", "agent read")
	wantAll(t, "step 5", orcaStep(t, steps, "5. "),
		"qrtx change status, git status --short and the verify: commands", "check only git status --short",
		"start nothing and send what failed", "<<'REPORT'\n<what failed>\nREPORT\norca agent send orca_session_id:<its id> \"$(cat \"$f\")\" --json\n",
		"until it no longer says that session is working", "at most 10 minutes",
		`agent send orca_session_id:<its id> "CLOSE: demo"`,
		"change handoff --change demo --delegate", "--role validate --delegate when none is",
		"Commit, push and open the pull request of change demo")
	wantAll(t, "step 6", orcaStep(t, steps, "6. "), "tasks are still open", "do not run step 7", "do not release the chat that sent the link yet",
		"Send a CI failure of its PR back to it", `Once that CI passes or the PR is merged: Release it`, `"CLOSE: demo"`)
	wantAll(t, "step 7", orcaStep(t, steps, "7. "), "no task is open", "worktree set", "Check CI", "until CI passes or the PR is merged",
		`"CLOSE: demo"`, "Cleanup is the user's command", "change cleanup demo to run from the main checkout when they are done with this chat",
		"refuses while a chat was active in the worktree in the last 15 minutes", "removing the worktree may close this chat")

	ask := orcaDelegate(HandoffRoleBuild, HandoffCloseAsk)
	for _, n := range []string{"5. ", "7. "} {
		wantAll(t, "ask step "+n, orcaStep(t, ask, n), "go-ahead named archiving")
	}
	never := orcaDelegate(HandoffRoleBuild, HandoffCloseNever)
	for _, n := range []string{"5. ", "6. ", "7. "} {
		s := orcaStep(t, never, n)
		wantAll(t, "never step "+n, s, "send it no CLOSE")
		if strings.Contains(s, `"CLOSE: demo"`) {
			t.Errorf("never sends CLOSE: %q", s)
		}
	}
	for _, mode := range []string{HandoffCloseAlways, HandoffCloseAsk, HandoffCloseNever} {
		if s := orcaStep(t, orcaDelegate(HandoffRoleBuild, mode), "8. "); s != "8. Keep this chat open: only the user closes it, after the merge too." {
			t.Errorf("%s: step 8: %q", mode, s)
		}
	}
}

// The id comes from the environment, so the command the child runs quotes it.
func TestHandoffOrcaRootIDQuoted(t *testing.T) {
	steps := handoffOrcaSteps("orca", "demo", "/w", "p", "m", "high", HandoffRoleBuild, true, false, false, HandoffCloseAlways, "a$(b)")
	brief := handoffOrcaChildBrief("orca", "demo", HandoffRoleBuild, handoffOrcaRootID("a$(b)"))
	wantAll(t, "brief", brief, "agent send 'orca_session_id:a$(b)' ")
	wantAll(t, "steps", orcaStep(t, steps, "1. "), "agent send ")
}

// chain-chat-closes S12: a chain validation chat that is replaced closes right
// after the launch, and the new one is not told that it is the root.
func TestHandoffOrcaFromChain(t *testing.T) {
	for _, mode := range []string{HandoffCloseAlways, HandoffCloseAsk, HandoffCloseNever} {
		prompt := "p" + handoffChainCloseSentence("demo", HandoffRoleValidate, mode)
		steps := handoffOrcaSteps("orca", "demo", "/w", prompt, "m", "high", HandoffRoleValidate, false, true, true, mode, "r1")
		all := strings.Join(steps, "\n")
		for _, not := range []string{"only the user closes", "root of this change", "takes over as the root", "Do not close this chat yet", "worktree set", "\n4. "} {
			if strings.Contains(all, not) {
				t.Errorf("%s: the steps hold %q:\n%s", mode, not, all)
			}
		}
		step := orcaStep(t, steps, "3. ")
		if got := strings.Contains(step, "close-self --handed-off"); got != (mode != HandoffCloseNever) {
			t.Errorf("%s: step 3 closes is %v: %q", mode, got, step)
		}
		if got := strings.Contains(step, "go-ahead named archiving"); got != (mode == HandoffCloseAsk) {
			t.Errorf("%s: step 3 asks is %v: %q", mode, got, step)
		}
		launch := orcaStep(t, steps, "1. ")
		for _, want := range []string{"close-self --change demo --wait", "add --from-chain"} {
			if got := strings.Contains(launch, want); got != (mode != HandoffCloseNever) {
				t.Errorf("%s: %q in the prompt is %v: %q", mode, want, got, launch)
			}
		}
	}
}

// S9, S10, S14: without --delegate the steps replace this chat and open with the
// child and waiting-root rules; the chain keeps its steps.
func TestHandoffOrcaReplaceSteps(t *testing.T) {
	plain := handoffOrcaSteps("orca", "demo", "/w", "p", "m", "high", HandoffRoleBuild, false, false, false, HandoffCloseAlways, "r1")
	wantAll(t, "first", plain[0], "you are a child", "start no session", "report to the root")
	wantAll(t, "second", plain[1], "has not finished does not hand off")
	all := strings.Join(plain, "\n")
	wantAll(t, "plain", all, "takes over as the root of change demo", "close-self --handed-off")
	if strings.Contains(all, "close-self --change") {
		t.Errorf("a plain step closes the root:\n%s", all)
	}
	for _, delegate := range []bool{false, true} {
		chain := handoffOrcaSteps("orca", "demo", "/w", "p", "m", "high", HandoffRoleBuild, delegate, true, false, HandoffCloseAlways, "r1")
		wantAll(t, "chain", strings.Join(chain, "\n"), "1. Run qrtx change chain", "send no report to this one")
		if !strings.HasPrefix(chain[0], "1. ") {
			t.Errorf("chain steps gained a preamble: %q", chain[0])
		}
		all += "\n" + strings.Join(chain, "\n")
	}
	all += strings.Join(orcaDelegate(HandoffRoleBuild, HandoffCloseAlways), "\n")
	if strings.Contains(all, "does not relay") {
		t.Errorf("a step still says Orca relays no reports:\n%s", all)
	}
}

// S2, S3: the printed launch line is one argument to a shell, and the report
// command inside it keeps its quoted heredoc.
func TestHandoffOrcaLaunchLineParses(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell quoting")
	}
	launch := orcaStep(t, orcaDelegate(HandoffRoleBuild, HandoffCloseAlways), "1. ")
	line := strings.TrimSuffix(strings.TrimPrefix(launch, "1. Start the session in this checkout, as a chat: run "), " --json. It starts no new worktree.")
	out, err := exec.Command("sh", "-c", `orca() { for a; do last=$a; done; printf %s "$last"; }; `+line).Output()
	if err != nil {
		t.Fatalf("%v: %s", err, line)
	}
	wantAll(t, "parsed prompt", string(out), HandoffPrompt("demo"), "cat > \"$f\" <<'REPORT'\n<your report>\nREPORT\norca agent send orca_session_id:r1 \"$(cat \"$f\")\" --json")

	// The command the child is told to run passes its report untouched.
	// The same holds for the failure the root sends back.
	step5 := orcaStep(t, orcaDelegate(HandoffRoleBuild, HandoffCloseAlways), "5. ")
	for _, c := range []struct{ text, placeholder string }{{string(out), "<your report>"}, {step5, "<what failed>"}} {
		start := strings.Index(c.text, "f=$(mktemp)")
		end := start + strings.Index(c.text[start:], "--json\n") + len("--json")
		const body = "a `b` $(c) 'd' it's 1) \"e"
		cmd := strings.Replace(c.text[start:end], c.placeholder, body, 1)
		cmd = strings.Replace(cmd, "<its id>", "r2", 1)
		got, err := exec.Command("sh", "-c", `orca() { printf %s "$4"; }; `+cmd).Output()
		if err != nil || string(got) != body {
			t.Errorf("the text reached agent send as %q (%v) by:\n%s", got, err, cmd)
		}
	}
}
