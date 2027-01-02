package cli

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	qrtx "github.com/millerscout/qrtx/src/core"
	kit "github.com/millerscout/qrtx/src/qrtx-kit"
	plankafake "github.com/millerscout/qrtx/src/qrtx-tracker-planka/provider/fakeapi"
)

// rawState is what the fake raw mode saw.
type rawState struct {
	asked int
	on    bool
}

// wizardKeys makes qrtx see a capable terminal that sends input.
func wizardKeys(t *testing.T, input string) *rawState {
	t.Helper()
	s := &rawState{}
	prevCap, prevRaw, prevTerm, prevIn, prevNull := wizardCapable, enterRaw, isTerminal, promptIn, stdinIsNull
	wizardCapable = func(io.Writer) bool { return true }
	enterRaw = func(io.Writer) (func(), func() (int, int), error) {
		s.asked, s.on = s.asked+1, true
		return func() { s.on = false }, func() (int, int) { return 100, 40 }, nil
	}
	isTerminal = func() bool { return true }
	stdinIsNull = func() bool { return false }
	promptIn, promptReader = strings.NewReader(input), nil
	t.Cleanup(func() {
		wizardCapable, enterRaw, isTerminal, promptIn, stdinIsNull, promptReader = prevCap, prevRaw, prevTerm, prevIn, prevNull, nil
	})
	return s
}

func enters(n int) string { return strings.Repeat(kEnter, n) }

// allSets gives every option with --set.
func allSets() []string {
	var args []string
	for _, kv := range []string{"pr_mode=change", "pr_sync=off", "diff_check=warn", "edit_guard=on", "handoff_in_app=false", "handoff_model=off", "handoff_effort=off", "handoff_chain=off", "handoff_close=always", "apply_builder=off", "apply_builder_model=sonnet", "pr_account=octocat", "session_rotate_at=off", "session_rotate_at_phase=off", "tracker.mirror=change"} {
		args = append(args, "--set", kv)
	}
	return args
}

func untouched(t *testing.T, root, sdd string) {
	t.Helper()
	got, _ := os.ReadFile(filepath.Join(root, qrtx.RepoConfigFile))
	if string(got) != sdd {
		t.Fatalf(".sdd.yaml changed: %q", got)
	}
	for _, p := range []string{".claude", "sdd", ".gitattributes"} {
		if _, err := os.Stat(filepath.Join(root, p)); err == nil {
			t.Fatalf("%s was created", p)
		}
	}
}

// S5, S6, S7: Enter everywhere keeps the tracker and writes only pr_mode and
// pr_sync, after the summary.
func TestWizardInitDefaults(t *testing.T) {
	_, file := configProject(t, "")
	raw := wizardKeys(t, enters(17))
	out, _ := mustRun(t, "init", "--no-skills")
	if got := file(); got != "pr_mode: change\npr_sync: off\n" {
		t.Fatalf("file %q\n%s", got, out)
	}
	if raw.asked != 17 || raw.on {
		t.Fatalf("%d questions, raw %v", raw.asked, raw.on)
	}
	for _, want := range []string{"Issue tracker: keep the file backend", "About to write", "tracker: unchanged", "  pr_mode: change", "Write this: Write", "set pr_sync: off"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	// A block that exists is kept, highlighted first.
	_, file = configProject(t, "tracker:\n  backend: file\n")
	wizardKeys(t, enters(17))
	out, _ = mustRun(t, "init", "--no-skills")
	if !strings.Contains(out, "keep current (file)") || !strings.HasPrefix(file(), "tracker:\n  backend: file\n") {
		t.Fatalf("%q\n%s", file(), out)
	}
}

// S5, S12: Cancel, Ctrl-C, Esc and the end of input write nothing.
func TestWizardInitCancel(t *testing.T) {
	for name, input := range map[string]string{
		"cancel row": enters(16) + kDown + kDown + kEnter,
		"ctrl-c":     enters(3) + kCtrlC,
		"esc":        enters(3) + "\x1b",
		"input ends": enters(3),
	} {
		t.Run(name, func(t *testing.T) {
			root, _ := configProject(t, "")
			raw := wizardKeys(t, input)
			_, _, err := run(t, "init")
			if !errors.Is(err, errCancelled) || !strings.Contains(err.Error(), "nothing was written") || raw.on {
				t.Fatalf("err %v, raw %v", err, raw.on)
			}
			untouched(t, root, "")
		})
	}
}

// S4: left returns the previous step with its answer highlighted; on the first
// step it does nothing. The summary's Back does the same.
func TestWizardInitBack(t *testing.T) {
	_, file := configProject(t, "")
	raw := wizardKeys(t, kLeft+kEnter+ // left on the first step
		kDown+kEnter+ // pr_mode: phase
		kLeft+kEnter+ // back from pr_sync; phase is still highlighted
		enters(14)+ // the other options
		kDown+kEnter+ // Back on the summary
		kDown+kDown+kEnter+ // the last option again: phases
		kEnter)
	out, _ := mustRun(t, "init", "--no-skills")
	if got := file(); got != "pr_mode: phase\npr_sync: off\ntracker:\n  mirror: phases\n" {
		t.Fatalf("file %q\n%s", got, out)
	}
	if raw.on {
		t.Fatal("left in raw mode")
	}
}

// S7: a number and a model id are typed, and a bad value is refused on the
// same step.
func TestWizardInitTypedValues(t *testing.T) {
	_, file := configProject(t, "")
	wizardKeys(t, enters(6)+ // backend and five options
		kDown+kDown+kDown+kEnter+"m1"+kEnter+ // handoff_model
		kEnter+ // handoff_effort
		kEnter+ // handoff_chain
		kEnter+ // handoff_close
		kEnter+ // apply_builder
		kEnter+ // apply_builder_model
		kEnter+ // pr_account
		kDown+kDown+kEnter+"abc"+kEnter+kBack+kBack+kBack+"500"+kEnter+ // session_rotate_at
		kDown+kEnter+ // session_rotate_at_phase: off
		kEnter+kEnter)
	out, _ := mustRun(t, "init", "--no-skills")
	want := "pr_mode: change\npr_sync: off\nhandoff_model: m1\nsession_rotate_at: 500\nsession_rotate_at_phase: off\n"
	if got := file(); got != want {
		t.Fatalf("file %q\n%s", got, out)
	}
	if !strings.Contains(out, "must be a share of the compaction point") {
		t.Fatalf("no refusal:\n%s", out)
	}
}

// S15: answers from flags and --set skip their steps, with no summary.
func TestWizardInitNothingToAsk(t *testing.T) {
	_, file := configProject(t, "")
	raw := wizardKeys(t, "")
	out, _ := mustRun(t, append([]string{"init", "--no-skills", "--tracker", "file"}, allSets()...)...)
	if raw.asked != 0 || strings.Contains(out, "About to write") || !strings.Contains(file(), "backend: file") || !strings.Contains(file(), "pr_mode: change") {
		t.Fatalf("asked %d\n%q\n%s", raw.asked, file(), out)
	}
}

// S16: a --set key gets no step and is in the summary.
func TestWizardInitSetKeys(t *testing.T) {
	_, file := configProject(t, "")
	raw := wizardKeys(t, enters(16))
	out, _ := mustRun(t, "init", "--no-skills", "--set", "pr_mode=phase")
	if raw.asked != 16 || strings.Contains(out, "Pull requests for a change") || !strings.Contains(out, "  pr_mode: phase\n") {
		t.Fatalf("asked %d:\n%s", raw.asked, out)
	}
	if got := file(); got != "pr_mode: phase\npr_sync: off\n" {
		t.Fatalf("file %q", got)
	}
}

// S17: an uneditable .sdd.yaml gives no option step and a note.
func TestWizardInitUneditable(t *testing.T) {
	_, file := configProject(t, "{project: x}\n")
	raw := wizardKeys(t, enters(2))
	out, _ := mustRun(t, "init", "--no-skills", "--no-constitution")
	if raw.asked != 2 || !strings.Contains(out, "options were not asked") || file() != "{project: x}\n" {
		t.Fatalf("asked %d, %q\n%s", raw.asked, file(), out)
	}
}

// S3, S9, S10, S11, S13: tracker setup with no backend opens the list, the
// project list filters, left returns to it without listing again, and the
// credential question defaults to No.
func TestWizardTrackerSetup(t *testing.T) {
	fake, root, creds := pickerRig(t)
	fake.ProjectID = "proj2" // the project the check reads
	args := []string{"tracker", "setup", "--url", fake.URL, "--token-env", "KANEO_API_KEY"}
	raw := wizardKeys(t, strings.Repeat(kDown, 4)+kEnter+ // kaneo
		"bill"+kEnter+
		kLeft+kEnter+ // back from the credential question; proj2 is highlighted
		kDown+kEnter) // Yes
	enter := enterRaw
	enterRaw = func(w io.Writer) (func(), func() (int, int), error) {
		if raw.on {
			t.Error("already in raw mode")
		}
		return enter(w)
	}
	out, _, err := run(t, args...)
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	sdd, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml"))
	bound, _ := os.ReadFile(creds)
	if !strings.Contains(string(sdd), "project: proj2") || !strings.Contains(string(bound), "token_env: KANEO_API_KEY") {
		t.Fatalf("%s\n%s\n%s", sdd, bound, out)
	}
	if strings.Contains(out, "kk\n") || strings.Count(out, "Looking up the projects") != 1 {
		t.Fatalf("output:\n%s", out)
	}
}

// S10, S18: flags skip their steps; a typed id survives Back; declining the
// binding (the default) writes the tracker block and no credentials.
func TestWizardTrackerSetupTypedIDAndDecline(t *testing.T) {
	fake, root, creds := pickerRig(t)
	fake.ProjectID = "proj3"
	raw := wizardKeys(t, "zzz"+kEnter+"proj3"+kEnter+
		kLeft+kEnter+ // back to the id; Enter gives proj3 again
		kEnter) // No
	out, _, err := run(t, "tracker", "setup", "kaneo", "--url", fake.URL, "--token-env", "KANEO_API_KEY")
	if err != nil {
		t.Fatalf("setup: %v\n%s", err, out)
	}
	sdd, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml"))
	if !strings.Contains(string(sdd), "project: proj3") || !strings.Contains(out, "not written. To bind it by hand") || raw.on {
		t.Fatalf("%s\n%s", sdd, out)
	}
	if _, err := os.Stat(creds); err == nil {
		t.Fatal("declined binding was written")
	}
}

// S12, S18: the credential question comes before the first write of init.
func TestWizardInitBindingBeforeWrites(t *testing.T) {
	fake, root, creds := pickerRig(t)
	wizardKeys(t, enters(15)+kEnter+kCtrlC) // options, Write, then Ctrl-C at the credential question
	out, _, err := run(t, "init", "--tracker", "kaneo", "--url", fake.URL, "--project", "proj2", "--token-env", "KANEO_API_KEY")
	if !errors.Is(err, errCancelled) {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "tracker: kaneo") || !strings.Contains(out, "will bind host") {
		t.Fatalf("output:\n%s", out)
	}
	untouched(t, root, "")
	if _, err := os.Stat(creds); err == nil {
		t.Fatal("credentials written")
	}
}

// S11: a switch asks with keep and "open only" highlighted; copying without
// its binding is refused before anything is written.
func TestWizardMigration(t *testing.T) {
	pluginPath(t, "qrtx-tracker-planka")
	fake := plankafake.New("pk")
	defer fake.Close()
	for _, l := range []string{"Backlog", "To do", "Doing"} {
		fake.AddList("active", l)
	}
	fake.AddList("closed", "Done")
	root := newGitRepo(t, nil)
	t.Setenv(qrtx.EnvRepo, root)
	creds := tempCreds(t)
	t.Setenv("PLANKA_API_KEY", "pk")
	if out, _, err := run(t, "tracker", "add", "one"); err != nil {
		t.Fatalf("add: %v %s", err, out)
	}
	setup := []string{"tracker", "setup", "planka", "--url", fake.URL, "--board", fake.BoardID, "--token-env", "PLANKA_API_KEY"}

	before := snapshotDir(t, root)
	wizardKeys(t, kDown+kEnter+kEnter+kEnter) // copy, open, No
	out, _, err := run(t, setup...)
	if err == nil || !strings.Contains(err.Error(), "needs its credentials binding") {
		t.Fatalf("%v\n%s", err, out)
	}
	if !sameMap(before, snapshotDir(t, root)) {
		t.Fatal("a declined copy changed the repository")
	}

	wizardKeys(t, kEnter+kDown+kEnter) // keep, Yes
	out, _, err = run(t, setup...)
	if err != nil || !strings.Contains(out, "Move the issues: keep") || !strings.Contains(out, "kept file readable") {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(creds); err != nil {
		t.Fatal(err)
	}
}

// S11: a former [Y/n] highlights Yes, and a declined resume is remembered
// though no flag says it.
func TestWizardResume(t *testing.T) {
	rep := qrtx.SwitchReport{Resume: "1", To: "planka"}
	wizardKeys(t, kEnter)
	w := newWizard(io.Discard)
	mode := ""
	if err := w.run(func() (err error) { mode, err = w.migration("planka", rep); return err }); err != nil || mode != qrtx.MigrateCopy {
		t.Fatalf("%q %v", mode, err)
	}
	wizardKeys(t, kUp+kEnter+kEnter+kLeft+kEnter+kEnter) // No, keep, back from the next step
	w = newWizard(io.Discard)
	passes := 0
	err := w.run(func() (err error) {
		passes++
		if mode, err = w.migration("planka", rep); err != nil {
			return err
		}
		_, err = w.confirm("next", "Next?", false)
		return err
	})
	if err != nil || mode != qrtx.MigrateKeep || passes != 2 {
		t.Fatalf("%q %d %v", mode, passes, err)
	}
}

// S10: left on a step after the plan does not plan again.
func TestWizardPlanReused(t *testing.T) {
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	wizardKeys(t, kEnter+kLeft+kEnter+kEnter)
	w := newWizard(io.Discard)
	var plans []*setupPlan
	err := w.run(func() error {
		p, err := w.plan(func() (*setupPlan, error) { return planSetup(root, []string{"file"}, w) })
		if err != nil {
			return err
		}
		plans = append(plans, p)
		if _, err := w.confirm("a", "A?", false); err != nil {
			return err
		}
		_, err = w.confirm("b", "B?", false)
		return err
	})
	if err != nil || len(plans) != 2 || plans[0] != plans[1] {
		t.Fatalf("%v %v", plans, err)
	}
}

// S11, S18: the oidc, login and Google IAP questions default to No and only
// ask: nothing is written.
func TestWizardBindingQuestions(t *testing.T) {
	dir := t.TempDir()
	tempCreds(t)
	t.Setenv("QRTX_OIDC", filepath.Join(dir, "oidc.yaml"))
	t.Setenv("QRTX_LOGIN", filepath.Join(dir, "login.yaml"))
	for name, p := range map[string]*setupPlan{
		"oidc":   {oidc: &kit.OIDCBinding{}},
		"login":  {login: &kit.LoginBinding{}},
		"google": {login: &kit.LoginBinding{}, googleIAP: true},
	} {
		p.backend, p.host, p.scope = "kaneo", "example.invalid", "p1"
		raw := wizardKeys(t, kEnter)
		w := newWizard(io.Discard)
		err := w.run(func() error { return askBinding(p, nil, w) })
		if err != nil || raw.asked != 1 || p.confirmed == nil || *p.confirmed {
			t.Fatalf("%s: %v, asked %d", name, err, raw.asked)
		}
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("written: %v", left)
	}
}

// A backend the list does not offer is highlighted as "keep current".
func TestWizardKeepsOtherBackend(t *testing.T) {
	const sdd = "tracker:\n  backend: linear\n  config:\n    team: x\n"
	_, file := configProject(t, sdd)
	raw := wizardKeys(t, kEnter)
	out, _ := mustRun(t, "tracker", "setup")
	if file() != sdd || raw.asked != 1 || !strings.Contains(out, "Issue tracker: keep current (linear)") || !strings.Contains(out, "unchanged  .sdd.yaml tracker block (linear)") {
		t.Fatalf("%q\n%s", file(), out)
	}
}

// "keep current" chosen after Back drops the plan an earlier pass made.
func TestWizardKeepAfterBackDropsThePlan(t *testing.T) {
	const sdd = "tracker:\n  backend: linear\n  config:\n    team: x\n"
	_, file := configProject(t, sdd)
	creds := tempCreds(t)
	raw := wizardKeys(t, strings.Repeat(kDown, 5)+kEnter+ // kaneo
		kLeft+strings.Repeat(kUp, 5)+kEnter) // back from the credential question; keep
	out, _ := mustRun(t, "tracker", "setup", "--url", "http://127.0.0.1:1", "--project", "p", "--token-env", "K")
	if file() != sdd || raw.asked != 3 {
		t.Fatalf("%d questions, %q\n%s", raw.asked, file(), out)
	}
	if _, err := os.Stat(creds); err == nil {
		t.Fatal("credentials written")
	}
}

// S8: a key a `<<` merge supplies is not offered "use default", which Write
// would refuse, and the other edits are written.
func TestWizardConfigEditMergedKey(t *testing.T) {
	const sdd = "base: &b\n  pr_mode: phase\n<<: *b\n"
	_, file := configProject(t, sdd)
	// pr_mode: the first row is not "use default"; pr_sync: rebase.
	wizardKeys(t, kUp+kUp+kEnter+kDown+kDown+kEnter+enters(14)+kEnter)
	out, _ := mustRun(t, "config", "edit")
	if !strings.Contains(out, `"use default" is not offered`) || file() != "base: &b\n  pr_mode: phase\n<<: *b\npr_mode: change\npr_sync: rebase\n" {
		t.Fatalf("%q\n%s", file(), out)
	}
}

// An apply that fails says what was already written.
func TestWizardApplyErrorListsWritten(t *testing.T) {
	skipOnWindows(t, "directory permissions")
	if os.Geteuid() == 0 {
		t.Skip("root writes read-only directories")
	}
	pluginPath(t, "qrtx-tracker-kaneo")
	for name, args := range map[string][]string{"setup": {"tracker", "setup", "kaneo"}, "init": {"init", "--no-skills", "--tracker", "kaneo"}} {
		configProject(t, "")
		locked := t.TempDir()
		t.Setenv("QRTX_CREDENTIALS", filepath.Join(locked, "sub", "credentials.yaml"))
		if err := os.Chmod(locked, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
		args = append(args, "--url", "http://127.0.0.1:1", "--project", "p", "--token-env", "K")
		input := kDown + kEnter // Yes
		if name == "init" {
			input = enters(15) + kEnter + input // the options and Write
		}
		wizardKeys(t, input)
		out, _, err := run(t, args...)
		if err == nil || !strings.Contains(err.Error(), "already written: ") || !strings.Contains(err.Error(), "updated .sdd.yaml tracker block (kaneo)") {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		if name == "init" && !strings.Contains(err.Error(), "created constitution") {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

// An empty required field stays on its step.
func TestWizardRequiredField(t *testing.T) {
	raw := wizardKeys(t, kEnter+"v"+kEnter)
	w := newWizard(io.Discard)
	got := ""
	err := w.run(func() (err error) { got, err = need(nil, "--url", "URL", w); return err })
	if err != nil || got != "v" || raw.asked != 1 {
		t.Fatalf("%q %v", got, err)
	}
}

// S8: config edit marks the current values and writes only what changed.
func TestWizardConfigEdit(t *testing.T) {
	const start = "pr_mode: phase # why\nx:   'kept'\nsession_rotate_at: 500\ncleanup_ignore: [target/, .env]\n"
	_, file := configProject(t, start)
	raw := wizardKeys(t, enters(16))
	out, _ := mustRun(t, "config", "edit")
	if file() != start || !strings.Contains(out, "nothing changed") || raw.asked != 16 {
		t.Fatalf("%d %q\n%s", raw.asked, file(), out)
	}
	// Enter on a set key keeps it: the highlight is on the current value.
	flat := strings.Join(strings.Fields(out), " ")
	for _, want := range []string{"one PR per phase: phase", "hand off: keep 500", "keep target/,.env", "by rebase, or by merge: use default (off)"} {
		if !strings.Contains(flat, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	wizardKeys(t, kUp+kUp+kEnter+ // pr_mode: use default
		kEnter+
		kDown+kDown+kEnter+ // diff_check: fail
		enters(13)+kEnter)
	out, _ = mustRun(t, "config", "edit")
	if got := file(); got != "x:   'kept'\nsession_rotate_at: 500\ncleanup_ignore: [target/, .env]\ndiff_check: fail\n" {
		t.Fatalf("file %q\n%s", got, out)
	}
	for _, want := range []string{"About to change", "  pr_mode: use default", "unset pr_mode", "set diff_check: fail"} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
}

// S8: without a capable terminal config edit names config set.
func TestWizardConfigEditPlain(t *testing.T) {
	configProject(t, "")
	if _, _, err := run(t, "config", "edit"); err == nil || !strings.Contains(err.Error(), "config set") {
		t.Fatalf("%v", err)
	}
}

// S9: without a capable terminal no backend is today's usage error.
func TestWizardNotCapableNamesBackend(t *testing.T) {
	t.Setenv(qrtx.EnvRepo, t.TempDir())
	noTerminal(t)
	if _, _, err := run(t, "tracker", "setup"); err == nil || !strings.Contains(err.Error(), "name a backend") {
		t.Fatalf("%v", err)
	}
}

func TestWizardFlagValuesAreNotABackend(t *testing.T) {
	args := []string{"--oidc-helper", "gcloud", "--login-issuer", "https://x", "--audience", "a", "--oauth-client", "f", "--login-scope", "s"}
	if got := positionals(args); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}
