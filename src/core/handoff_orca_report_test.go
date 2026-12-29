package qrtx

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// busyRepo is a free folder with the plan of demo, inside Orca with the steps
// on, and a fake Orca CLI.
func busyRepo(t *testing.T, config string) (string, fakeOrca) {
	t.Helper()
	root := pickRepo(t)
	writeAt(t, filepath.Join(root, RepoConfigFile), "handoff_in_app: true\n"+config)
	gitIn(t, root, "commit", "-q", "-am", "config")
	orcaPlan(t, root, "planning")
	t.Setenv("CLAUDE_CODE_ENTRYPOINT", "")
	t.Setenv(orcaSessionEnv, "me")
	return root, newFakeOrca(t, root)
}

// delegate runs the handoff of demo as the command does and returns it with
// its steps joined.
func delegate(t *testing.T, root string, opt HandoffOptions) (Handoff, string) {
	t.Helper()
	opt.Record = true
	h, err := WriteHandoffRole(root, "demo", "A", HandoffRoleBuild, true, false, time.Now(), opt)
	if err != nil {
		t.Fatal(err)
	}
	if h.App == nil {
		t.Fatalf("no steps: %s", h.NoSteps)
	}
	return h, strings.Join(h.App.Steps, "\n")
}

func wantMoveSteps(t *testing.T, root string, h Handoff, steps, reason string) {
	t.Helper()
	wantAll(t, "steps", steps, reason, "qrtx workspace move demo", "cd <new folder> && qrtx change handoff --change demo --delegate")
	if strings.Contains(steps, "agent launch") || !h.Held || len(h.Launch) != 0 {
		t.Errorf("a busy folder launches: held %v, launch %v\n%s", h.Held, h.Launch, steps)
	}
	if got := handoffBuildFolderOf(root, "demo"); got != "" {
		t.Errorf("recorded %q for a held handoff", got)
	}
}

// change-workspace S1.
func TestHandoffBusySignals(t *testing.T) {
	for _, state := range []string{"working", "blocked", "waiting"} {
		t.Run("agent "+state, func(t *testing.T) {
			root, f := busyRepo(t, "")
			f.agents(state, root)
			h, steps := delegate(t, root, HandoffOptions{})
			wantMoveSteps(t, root, h, steps, "an agent is "+state+" here")
		})
	}
	t.Run("another change's claim", func(t *testing.T) {
		root, _ := busyRepo(t, "")
		claimIn(t, root, "B", "other/1.1")
		h, steps := delegate(t, root, HandoffOptions{})
		wantMoveSteps(t, root, h, steps, "session B claims other/1.1 here")
	})
	t.Run("another change built here", func(t *testing.T) {
		root, _ := busyRepo(t, "")
		pickChangeAt(t, root, "other")
		writeAt(t, filepath.Join(changeDir(root, "other"), HandoffFile), "# H\n\n"+handoffBuildFolderPrefix+root+"\n")
		h, steps := delegate(t, root, HandoffOptions{})
		wantMoveSteps(t, root, h, steps, "change other is built here")
	})
	t.Run("unmerged commits of another branch", func(t *testing.T) {
		root, _ := busyRepo(t, "")
		gitIn(t, root, "checkout", "-q", "-b", "other")
		writeAt(t, filepath.Join(root, "work.txt"), "x\n")
		gitIn(t, root, "add", "work.txt")
		gitIn(t, root, "commit", "-q", "-m", "work")
		h, steps := delegate(t, root, HandoffOptions{})
		wantMoveSteps(t, root, h, steps, "branch other has commits that are not merged into main")

		// Squashed into main, the branch holds nothing more (R7).
		gitIn(t, root, "checkout", "-q", "main")
		gitIn(t, root, "merge", "-q", "--squash", "other")
		gitIn(t, root, "commit", "-q", "-m", "squashed")
		writeAt(t, filepath.Join(root, "later.txt"), "y\n")
		gitIn(t, root, "add", "later.txt")
		gitIn(t, root, "commit", "-q", "-m", "later")
		gitIn(t, root, "checkout", "-q", "other")
		if h, steps := delegate(t, root, HandoffOptions{}); h.Held {
			t.Errorf("a squash-merged branch is busy:\n%s", steps)
		}
	})
}

// change-workspace S2: this chat, idle chats, uncommitted files and the claims
// of this change leave the folder free.
func TestHandoffBusyFree(t *testing.T) {
	for _, config := range []string{"", "handoff_chain: on\n"} {
		root, f := busyRepo(t, config)
		f.answer("agent_list", map[string]any{"agents": []any{
			map[string]any{"orcaSessionId": "me", "state": "working"},
			map[string]any{"orcaSessionId": "idle", "state": "idle"},
		}})
		writeAt(t, filepath.Join(root, "work.txt"), "x\n")
		claimIn(t, root, "B", "demo/plan")
		claimIn(t, root, "C", "kaneo:x1")
		h, steps := delegate(t, root, HandoffOptions{})
		want := "agent launch"
		if config != "" {
			want = "qrtx change chain --change demo"
		}
		if h.Held || !strings.Contains(steps, want) {
			t.Errorf("held %v, want %q:\n%s", h.Held, want, steps)
		}
		if got := handoffBuildFolderOf(root, "demo"); got != root {
			t.Errorf("build folder %q, want %q", got, root)
		}
	}
}

// move-keeps-build S1: a build under way starts nothing and offers --here.
func TestHandoffBusyBuildUnderWay(t *testing.T) {
	root, f := busyRepo(t, "")
	f.agents("working", root)
	writeAt(t, filepath.Join(changeDir(root, "demo"), "phases", "01.md"), "- [x] 1.1 write `code.go`\n")
	writeAt(t, filepath.Join(root, "code.go"), "x\n")
	h, steps := delegate(t, root, HandoffOptions{})
	wantAll(t, "steps", steps, "cannot move to a workspace of its own", "code.go", "Start nothing", "--here")
	if strings.Contains(steps, "workspace move") || strings.Contains(steps, "agent launch") || !h.Held || len(h.Launch) != 0 {
		t.Errorf("held %v, launch %v\n%s", h.Held, h.Launch, steps)
	}
}

// change-workspace S3.
func TestHandoffBusyAgentsUnknown(t *testing.T) {
	root, f := busyRepo(t, "")
	f.file("agent_list.exit", "1")
	h, _ := delegate(t, root, HandoffOptions{})
	if h.Held || len(h.Warnings) != 1 || !strings.Contains(h.Warnings[0], "agents could not be checked") {
		t.Fatalf("held %v warnings %q", h.Held, h.Warnings)
	}
	claimIn(t, root, "B", "other/1.1")
	if err := os.Remove(filepath.Join(changeDir(root, "demo"), HandoffFile)); err != nil {
		t.Fatal(err)
	}
	if h, _ := delegate(t, root, HandoffOptions{}); !h.Held {
		t.Error("the other signals did not decide")
	}
}

// change-workspace S4, S15.
func TestHandoffBusyNothingMoves(t *testing.T) {
	root, f := busyRepo(t, "")
	f.agents("working", root)
	for _, c := range []struct {
		role     string
		delegate bool
	}{{HandoffRoleBuild, false}, {HandoffRoleValidate, true}} {
		h, err := WriteHandoffRole(root, "demo", "A", c.role, c.delegate, false, time.Now())
		if err != nil || h.Held {
			t.Fatalf("%s: held %v %v", c.role, h.Held, err)
		}
	}
	// Neither a rewrite after a compaction nor a validate handoff adds the line.
	if _, err := WriteHandoff(root, "demo", "A", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteHandoffRole(root, "demo", "A", HandoffRoleValidate, true, false, time.Now(), HandoffOptions{Record: true}); err != nil {
		t.Fatal(err)
	}
	if got := handoffBuildFolderOf(root, "demo"); got != "" {
		t.Fatalf("recorded %q", got)
	}
	writeAt(t, filepath.Join(changeDir(root, "demo"), HandoffFile), "# H\n\n"+handoffBuildFolderPrefix+"/elsewhere\n\n## Open tasks\n")
	if h, steps := delegate(t, root, HandoffOptions{}); h.Held {
		t.Fatalf("a later handoff moves:\n%s", steps)
	}
	if _, err := WriteHandoff(root, "demo", "A", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := handoffBuildFolderOf(root, "demo"); got != "/elsewhere" {
		t.Fatalf("the line did not stay: %q", got)
	}
}

// change-workspace S4: a handoff without --delegate, as a planning chat's for
// a full context is, names a build folder only once a phase is accepted.
func TestHandoffBusyRecordsAcceptedBuilds(t *testing.T) {
	for status, want := range map[string]bool{"review": false, "accepted": true} {
		t.Run(status, func(t *testing.T) {
			root, f := busyRepo(t, "")
			writeAt(t, changeFilePath(root, "demo"), "```change\nname: demo\nstatus: planning\n```\n\n## Tasks\n\n### Phase one\n{: id=\"phase-01\" status=\""+status+"\" file=\"phases/01.md\"}\n")
			if _, err := WriteHandoffRole(root, "demo", "A", HandoffRoleBuild, false, false, time.Now(), HandoffOptions{Record: true}); err != nil {
				t.Fatal(err)
			}
			if got := handoffBuildFolderOf(root, "demo") != ""; got != want {
				t.Fatalf("recorded %v, want %v", got, want)
			}
			f.agents("working", root)
			if h, steps := delegate(t, root, HandoffOptions{}); h.Held == want {
				t.Errorf("held %v:\n%s", h.Held, steps)
			}
		})
	}
}

// change-workspace S1: the caller's own claim, by its chat, holds nothing back
// when its session id is not known.
func TestHandoffBusyOwnChatClaim(t *testing.T) {
	root, f := busyRepo(t, "")
	mine := who("B")
	mine.Worktree, mine.OrcaChat = root, "me"
	if err := Claim(root, mine, "kaneo:x1", false, time.Now(), false); err != nil {
		t.Fatal(err)
	}
	f.agents("working", root)
	h, err := WriteHandoffRole(root, "demo", "", HandoffRoleBuild, true, false, time.Now())
	if err != nil || h.App == nil {
		t.Fatal(h.NoSteps, err)
	}
	wantAll(t, "steps", strings.Join(h.App.Steps, "\n"), "qrtx workspace move demo")
}

// change-workspace S11.
func TestHandoffBusyFolderNamed(t *testing.T) {
	root, _ := busyRepo(t, "")
	_, steps := delegate(t, root, HandoffOptions{})
	cd := "cd " + shellQuote(root) + " && "
	wantAll(t, "steps", steps, cd+"qrtx change status", cd+"git status --short", cd+"qrtx change handoff --change demo --delegate",
		"from the main checkout", "removes the change's workspace", "may close a chat in it")
}

// change-workspace S14.
func TestHandoffBusyCannotMove(t *testing.T) {
	for _, config := range []string{"", "handoff_chain: on\n"} {
		root, f := busyRepo(t, config)
		f.agents("working", root)
		gitIn(t, root, "branch", "demo")
		h, steps := delegate(t, root, HandoffOptions{})
		wantAll(t, "steps", steps, "an agent is working here", "branch demo exists", "qrtx change handoff --change demo --delegate --here")
		if !h.Held || len(h.Launch) != 0 || strings.Contains(steps, "agent launch") || strings.Contains(steps, "change chain") {
			t.Errorf("launches: %v\n%s", h.Launch, steps)
		}

		// --here builds in this folder, by hand even with the chain on,
		// which would refuse beside the agent.
		h, steps = delegate(t, root, HandoffOptions{Here: true})
		if h.Held || !strings.Contains(steps, "agent launch") || strings.Contains(steps, "change chain") {
			t.Errorf("--here: held %v\n%s", h.Held, steps)
		}
		if got := handoffBuildFolderOf(root, "demo"); got != root {
			t.Errorf("build folder %q, want %q", got, root)
		}
	}
}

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
		"check cd /w && qrtx change status, cd /w && git status --short and the verify: commands", "check only cd /w && git status --short",
		"start nothing and send what failed", "<<'REPORT'\n<what failed>\nREPORT\norca agent send orca_session_id:<its id> \"$(cat \"$f\")\" --json\n",
		"until it no longer says that session is working", "at most 10 minutes",
		`agent send orca_session_id:<its id> "CLOSE: demo"`,
		"cd /w && qrtx change handoff --change demo --delegate", "cd /w && qrtx change handoff --change demo --role validate --delegate when none is",
		"Commit, push and open the pull request of change demo")
	wantAll(t, "step 6", orcaStep(t, steps, "6. "), "tasks are still open", "do not run step 7", "do not release the chat that sent the link yet",
		"Send a CI failure of its PR back to it", `Once that CI passes or the PR is merged: Release it`, `"CLOSE: demo"`)
	wantAll(t, "step 7", orcaStep(t, steps, "7. "), "no task is open", "worktree set", "Check CI", "until CI passes or the PR is merged",
		`"CLOSE: demo"`, "Cleanup is the user's command", "change cleanup demo to run from the main checkout when they are done with this chat",
		"it removes the change's workspace, when it has one, and may close a chat in it", "refuses while a chat was active in that worktree in the last 15 minutes")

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
		wantAll(t, "chain", strings.Join(chain, "\n"), "1. Run cd /w && qrtx change chain --change demo", "in the change's folder, /w,", "cd /w && qrtx change chain --change demo --resume",
			"change cleanup demo to run from the main checkout", "may close a chat in it", "send no report to this one")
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
	line := strings.TrimSuffix(strings.TrimPrefix(launch, "1. Start the session in the change's folder, /w, as a chat: run "), " --json. It starts no new worktree.")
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
