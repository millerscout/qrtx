package skills

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core/testroot"
)

func TestInstall(t *testing.T) {
	dir := t.TempDir()
	res, err := Install(dir, false)
	if err != nil || len(res) != len(Names) || res[0].Action != "created" {
		t.Fatalf("first install: %+v %v", res, err)
	}
	res, err = Install(dir, false)
	if err != nil || res[0].Action != "unchanged" {
		t.Fatalf("second install: %+v %v", res, err)
	}
	edited := filepath.Join(dir, "sdd-apply", "SKILL.md")
	if err := os.WriteFile(edited, []byte("local edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(dir, false); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("edited file should need --force: %v", err)
	}
	if got, _ := os.ReadFile(edited); string(got) != "local edit\n" {
		t.Fatal("edited file was overwritten without --force")
	}
	res, err = Install(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		if r.Name == "sdd-apply" && r.Action != "updated" {
			t.Fatalf("force: %+v", r)
		}
	}
}

func TestInstallRefusesSymlinkedSkillDir(t *testing.T) {
	dir := t.TempDir()
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "SKILL.md"), []byte("host overlay\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	skipOnWindows(t, "symlinks")
	if err := os.Symlink(target, filepath.Join(dir, "sdd-propose")); err != nil {
		t.Fatal(err)
	}
	if _, err := Install(dir, true); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("want symlink refusal, got %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(target, "SKILL.md")); string(got) != "host overlay\n" {
		t.Fatal("wrote through the symlink")
	}
}

var hostWordRE = regexp.MustCompile(`(?i)\b(aurora|aurora-llm|laya|zed|playbook)\b|` + "`terminal`")

// skillText is a skill's core SKILL.md followed by its reference files, for
// the tests whose promises hold wherever the text sits.
func skillText(t *testing.T, name string) string {
	t.Helper()
	raw, err := Read(name)
	if err != nil {
		t.Fatal(err)
	}
	refs, err := filepath.Glob(filepath.Join(name, "references", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range refs {
		more, err := os.ReadFile(ref)
		if err != nil {
			t.Fatal(err)
		}
		raw = append(append(raw, '\n'), more...)
	}
	return string(raw)
}

func TestSkillsHaveFrontmatterAndNoHostNames(t *testing.T) {
	for _, name := range Names {
		text := skillText(t, name)
		if !strings.HasPrefix(text, "---\nname: "+name+"\n") {
			t.Fatalf("%s: frontmatter must start with name: %s", name, name)
		}
		if m := hostWordRE.FindString(text); m != "" {
			t.Fatalf("%s mentions %q", name, m)
		}
	}
}

// session-rotation S16: the skills say when to write a handoff, to read one
// first, and to start the next change in a new session.
func TestSkillsMentionHandoff(t *testing.T) {
	for name, wants := range map[string][]string{
		"sdd-apply": {
			"when `sdd/changes/<slug>/handoff.md` exists, read it before anything else",
			"`qrtx: this session's context is about`",
			"`qrtx change handoff --change <slug>`",
			"then follow the output of the handoff command. When it lists steps for starting the session, do them in order and obey their conditions",
			"When it lists none, give the user the prompt and the launch lines it printed",
			"**Prepare** (\"Prepare the handoff now\"): run `qrtx change handoff --change <slug>`",
			"keep the Notes current whenever something is decided outside the plan, and carry on",
			"**Phase** (a phase is finished and the next one is not started) and **ceiling**",
			"do not start the next task or phase",
			"`qrtx: this conversation was compacted`",
			"read `sdd/changes/<slug>/handoff.md` and the open phase file it names again",
			"right after you tick a task or edit any file of the project",
			// minimal-handoff S5
			"replace the Notes, do not append to them: keep them to 15 lines and leave out history and whatever the plan, the phase file or git already hold",
		},
		"sdd-archive": {"start the next change in a new session", "`handoff.md`"},
	} {
		text := skillText(t, name)
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
	apply := skillText(t, "sdd-apply")
	for _, gone := range []string{"The user starts the fresh session", "do not start one yourself"} {
		if strings.Contains(apply, gone) {
			t.Errorf("sdd-apply still says %q", gone)
		}
	}
}

// lean-build-sessions S8: the bundled agent file.
func TestBuilderAgentFile(t *testing.T) {
	text := string(ReadAgent())
	front, body, ok := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---\n")
	if !ok || !strings.HasPrefix(text, "---\n") {
		t.Fatalf("no frontmatter:\n%s", text)
	}
	lines := strings.Split(front, "\n")
	for _, want := range []string{"name: qrtx-builder", "tools: Read, Edit, Write, Bash, Grep, Glob"} {
		if !slices.Contains(lines, want) {
			t.Errorf("frontmatter lacks %q:\n%s", want, front)
		}
	}
	if !strings.Contains(front, "\ndescription: ") {
		t.Errorf("no description:\n%s", front)
	}
	for _, l := range lines {
		if strings.HasPrefix(l, "model:") {
			t.Errorf("a model is set: %s", l)
		}
	}
	for _, want := range []string{
		"Edit tool", "Never chain an edit with a test, commit or push",
		"Never tick a task, never commit and never push", "read the lines around it",
		"files you changed", "commands you ran", "left undone",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q", want)
		}
	}
}

// lean-build-sessions S8, S9: created, unchanged, kept, stale and edited.
func TestBuilderAgentState(t *testing.T) {
	cfg := t.TempDir()
	if _, err := Install(filepath.Join(cfg, "skills"), false); err != nil {
		t.Fatal(err)
	}
	state := func(want string) {
		t.Helper()
		got, err := AgentState(cfg)
		if err != nil || got != want {
			t.Fatalf("state %q, want %q (%v)", got, want, err)
		}
	}
	write := func(create bool, want string) {
		t.Helper()
		got, err := WriteAgent(cfg, "v1", create)
		if err != nil || got != want {
			t.Fatalf("write %q, want %q (%v)", got, want, err)
		}
	}
	state(AgentMissing)
	write(false, "")
	state(AgentMissing)
	write(true, "created")
	state(AgentOK)
	write(true, "unchanged")
	// an older bundled copy: the stamp holds its hash
	old := []byte("an older bundle\n")
	if err := os.WriteFile(AgentPath(cfg), old, 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(cfg, "skills")
	st := readStamp(dir)
	st.Agents[AgentName] = hashOf(old)
	if err := writeStamp(dir, "v0", st); err != nil {
		t.Fatal(err)
	}
	// a skills refresh keeps the record
	if _, err := Refresh(dir, "v1", nil); err != nil {
		t.Fatal(err)
	}
	state(AgentStale)
	write(false, "updated")
	state(AgentOK)
	if err := os.WriteFile(AgentPath(cfg), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	state(AgentEdited)
	write(true, "kept")
	if raw, _ := os.ReadFile(AgentPath(cfg)); string(raw) != "mine\n" {
		t.Fatalf("an edited copy was replaced: %q", raw)
	}
}

// lean-build-sessions S12: one paragraph hands phases to the builder, only
// where apply_builder is phase.
func TestSkillApplyBuilder(t *testing.T) {
	var paras []string
	for _, l := range strings.Split(skillText(t, "sdd-apply"), "\n") {
		if strings.Contains(l, AgentName) || strings.Contains(l, "apply_builder") {
			paras = append(paras, l)
		}
	}
	if len(paras) != 1 || !strings.HasPrefix(paras[0], "**Builder per phase:**") {
		t.Fatalf("want one builder paragraph, got %q", paras)
	}
	for _, want := range []string{
		"`qrtx config get apply_builder`", "Unless it prints `phase`", "an error included", "skip this paragraph",
		"`qrtx-builder` agent", "one builder at a time", "`qrtx config get apply_builder_model`", "when that is `inherit`, pass no model",
		"`git status --short`", "run the test the phase names", "tick the tasks only when it passes",
		"the builder fails", "the test fails", "no agent named `qrtx-builder` is available", "build the phase in this session", "`qrtx install`",
	} {
		if !strings.Contains(paras[0], want) {
			t.Errorf("builder paragraph lacks %q", want)
		}
	}
	// The model is the project's choice, so the user-wide agent file names none.
	agent, err := os.ReadFile(filepath.Join("agents", AgentName+".md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(agent), "\nmodel:") {
		t.Error("the builder agent file names a model")
	}
}

// slim-skills S1, S2, S3, S10: the cores stay small and free of the conditional
// text, send a project to the reference file by its setting, and the moved
// paragraphs are there word for word.
func TestSkillsSlim(t *testing.T) {
	// One limit per core, so a change to one skill never draws on the margin of
	// the other. Raising a limit is a visible edit here.
	limits := map[string]int{"sdd-propose": 27500, "sdd-apply": 19000}
	for _, name := range []string{"sdd-propose", "sdd-apply"} {
		raw, err := Read(name)
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) > limits[name] {
			t.Errorf("%s core is %d B, want at most %d", name, len(raw), limits[name])
		}
		core := string(raw)
		// A sentence cut at the end of a line can take the newline with it.
		if m := regexp.MustCompile(`\.[ \t]{2,}- .{0,30}|\.[0-9]\. \S.{0,30}`).FindString(core); m != "" {
			t.Errorf("%s core runs two bullets together: %q", name, m)
		}
		for _, gone := range []string{"Hand-back:", "Phases as Orca workers", "Sessions by role"} {
			if strings.Contains(core, gone) {
				t.Errorf("%s core holds %q", name, gone)
			}
		}
		pointer := false
		for _, line := range strings.Split(core, "\n") {
			pointer = pointer || strings.Contains(line, "`handoff_in_app: true`") &&
				strings.Contains(line, "`references/handoff.md`") && strings.Contains(line, "before")
		}
		if !pointer {
			t.Errorf("%s core does not send handoff_in_app to references/handoff.md", name)
		}
	}
	// SHA-256 of each moved line as it was before the move. Update one only
	// when its paragraph is changed on purpose.
	for name, hashes := range map[string][]string{
		"sdd-apply": {
			"67a8be17425414c999fed225499fa29d290e22ddfc6f4eac737b45d1158cc8e5", // sessions by role (--from-chain, chain-chat-closes)
			"13c98b7414535b82b3210f10eb5fcdef5299ec548bf341d5e20a5cf2837c2782", // hand-back (chain chats wait for the merge, chain-chat-closes)
			"5a89e001c3e7aff70554da0363bba2b7d977138eb5e244708049b4177cbf64db", // no session can be started
			"3942ed8e5ee625eec66a83aa22864e746ef44651c0e0a07a7288cbdf9fe5382d", // child
			"33bdb688c05eb1c1e30ba4e8a5f4ef8eb7bbdcfd355954eeb27d168dfcad5d77", // parent
			"153515379408d61e02af001846f2327e3bc4c64badf4a40d3615c2787e24c51f", // Orca workers
		},
		"sdd-propose": {
			"d333ce1abd53d6be1b75220861d73e39a079510f37c0bdc504bdfb5d9babf721", // step 10 (a busy folder gets a workspace, change-workspace)
		},
	} {
		ref, err := os.ReadFile(filepath.Join(name, "references", "handoff.md"))
		if err != nil {
			t.Fatal(err)
		}
		have := map[string]bool{}
		for _, line := range strings.Split(string(ref), "\n") {
			have[fmt.Sprintf("%x", sha256.Sum256([]byte(line)))] = true
		}
		for _, h := range hashes {
			if !have[h] {
				t.Errorf("%s reference lacks the moved line %s", name, h[:12])
			}
		}
	}
	// Sentences moved out of paragraphs that stayed.
	apply, err := os.ReadFile(filepath.Join("sdd-apply", "references", "handoff.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Where the project sets `handoff_in_app: true` in `.sdd.yaml`, a child stops after its phase, even when no rotation line came (see **Hand-back**); this replaces going on to the next open phase for a child only.",
		"Where `handoff_in_app` is on, it also covers starting a session for each phase that needs one and one for validation. Where `handoff_in_app` is on, a go-ahead that named archiving also covers archiving each child that hands back (and a session replaced because its context is full), so do not ask again.",
		"Where the command lists steps, only the root starts sessions: a child runs the handoff and writes the Notes as above, then reports as **Hand-back** says and stops, and a root whose child is still working waits for that child's report instead of handing off.",
	} {
		if !strings.Contains(string(apply), want) {
			t.Errorf("sdd-apply reference lacks %q", want)
		}
	}
}

// change-workspace S13: the references and docs name the new workspace of a
// busy folder, and planning is told to create or switch no branch.
func TestSkillsBusyFolder(t *testing.T) {
	read := func(path ...string) string {
		b, err := os.ReadFile(filepath.Join(path...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for name, c := range map[string]struct{ text, want string }{
		"propose planning":  {skillText(t, "sdd-propose"), "Create and switch no branch while planning"},
		"propose go-ahead":  {read("sdd-propose", "references", "handoff.md"), "a new Orca workspace for the change when this folder is busy"},
		"apply go-ahead":    {read("sdd-apply", "references", "handoff.md"), "The go-ahead question names that new workspace"},
		"apply move":        {read("sdd-apply", "references", "handoff.md"), "`qrtx workspace move <slug>`"},
		"orca doc":          {repoDoc(t, "orca.md"), "qrtx workspace move <slug>"},
		"orca doc planning": {repoDoc(t, "orca.md"), "Planning creates and switches no branch"},
		"sync doc":          {repoDoc(t, "sync.md"), "--here"},
	} {
		if !strings.Contains(c.text, c.want) {
			t.Errorf("%s lacks %q", name, c.want)
		}
	}
}

// wait-for-blockers S10: step 1 of the apply skill checks the blockers once and
// stops when one has not landed; only `change chain` polls.
func TestSkillApplyWait(t *testing.T) {
	raw, err := Read("sdd-apply")
	if err != nil {
		t.Fatal(err)
	}
	var para string
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "- **Blockers:**") {
			para = l
		}
	}
	if para == "" {
		t.Fatal("the apply skill has no Blockers line")
	}
	for _, want := range []string{
		"`qrtx change wait --change <slug>`", "once", "`no blockers open`", "exit 1", "or 2", "edit nothing",
		"do not loop it", "`qrtx change chain` is the command that waits", "older `qrtx`",
	} {
		if !strings.Contains(para, want) {
			t.Errorf("Blockers line lacks %q", want)
		}
	}
	// It comes before the claim, so no claim is taken for a blocked change.
	if strings.Index(string(raw), "- **Blockers:**") > strings.Index(string(raw), "- **Claim the work**") {
		t.Error("the blockers check must come before the claim")
	}
}

// repoDoc is a page of the repository's docs folder.
func repoDoc(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(testroot.Dir(t), "docs", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// handoff-closes-old-chat S12: the apply and archive skills name handoff_close
// and its default, and say that always needs no go-ahead naming archiving.
func TestSkillsNameHandoffClose(t *testing.T) {
	ref, err := os.ReadFile(filepath.Join("sdd-apply", "references", "handoff.md"))
	if err != nil {
		t.Fatal(err)
	}
	archive := skillText(t, "sdd-archive")
	propose, err := os.ReadFile(filepath.Join("sdd-propose", "references", "handoff.md"))
	if err != nil {
		t.Fatal(err)
	}
	// handoff-closes-planning-chat S1 to S5: the planning chat follows it too.
	if strings.Contains(string(propose), "(this session stays open as the build session's parent;") {
		t.Error("propose: an Orca planning chat is still told to stay open as the parent")
	}
	for name, c := range map[string]struct{ text, want string }{
		"propose default":   {string(propose), "`always`, the default, closes it with `qrtx orca close-self --handed-off` once the new session has started, as the printed close step says, with no question about archiving"},
		"propose ask":       {string(propose), "`ask` closes it only when the go-ahead named archiving; `never` leaves it open"},
		"propose no phases": {string(propose), "for a change with phases and for a handoff the user asks for on a change without them"},
		"propose outside":   {string(propose), "outside Orca this session stays open as the build session's parent"},
		"apply default":     {string(ref), "`always`, the default, closes it with `qrtx orca close-self --handed-off` once the new session has started, with no question about archiving"},
		"apply ask":         {string(ref), "`ask` closes it only when the go-ahead named archiving; `never` leaves it open"},
		// keep-root-chat S8: only the user closes the root, and a chat closes
		// itself after finishing only when its own launch prompt says so.
		"apply keeps root": {string(ref), "Only the user closes the root, under every `handoff_close` value, a replacement that took over as the root included."},
		"apply own prompt": {string(ref), "A chat closes itself after finishing only when its own launch prompt says so"},
		"apply merge":      {string(ref), "keeps it open until the change is archived and merged into origin's default branch"},
		// chain-chat-closes S15: which chats wait, and what a chain validation
		// chat adds when it hands off.
		"apply waits":        {string(ref), "Such a chat runs `qrtx orca close-self --change <slug> --wait`"},
		"apply who waits":    {string(ref), "Only the chats the chain started and the replacements of its validation chat wait"},
		"apply from chain":   {string(ref), "adds `--from-chain` to `qrtx change handoff --role validate`"},
		"docs who waits":     {repoDoc(t, "orca.md"), "The chats that wait are the ones the chain starts, and a chat that replaces the chain's validation chat"},
		"docs from chain":    {repoDoc(t, "orca.md"), "qrtx change handoff --change <slug> --role validate --from-chain"},
		"docs config":        {repoDoc(t, "config.md"), "close itself with `--change <slug> --wait`"},
		"propose keeps root": {string(propose), "Only the user closes the root, after the merge too, and a chat closes itself after finishing only when its own launch prompt says so."},
		"archive skill":      {archive, "`handoff_close` (default `always`; see the sdd-apply skill) says when a replaced chat and a checked child close"},
		"archive keeps root": {archive, "Only the user closes the root. A chat closes itself after finishing only when its own launch prompt says so."},
		// orca-report-to-root S11: the planning chat stays open and hears back.
		"apply root":   {string(ref), "the root is the chat that ran the handoff with `--delegate`, it stays open and receives the reports"},
		"apply close":  {string(ref), "closes its chat only when the root sends `CLOSE: <slug>`"},
		"propose root": {string(propose), "Inside Orca the chat you planned in stays open as the root after a `--delegate` handoff and receives the reports"},
		"archive root": {archive, "There the planning chat stays open as the root and receives the reports"},
	} {
		if !strings.Contains(c.text, c.want) {
			t.Errorf("%s: lacks %q", name, c.want)
		}
	}
}

// lean-build-sessions S6, S7: the apply skill reads source by search and
// range, leaves the next session a list of where to look, and says that a
// go-ahead which named archiving covers archiving each child that hands back and
// a session replaced for a full context.
func TestSkillApplyReadRules(t *testing.T) {
	text := skillText(t, "sdd-apply")
	for name, want := range map[string]string{
		"read rule":  "find a symbol with a search and read the lines around it; read a whole file only when it is short (about 300 lines) or about to be rewritten, and do not print several files with one command",
		"Notes rule": "the files and symbols the next open phase touches, so the next session searches for them instead of reading around",
		"archiving":  "Where `handoff_in_app` is on, a go-ahead that named archiving also covers archiving each child that hands back (and a session replaced because its context is full)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s: sdd-apply lacks %q", name, want)
		}
	}
}

// propose-read-rule S1: planning and building sessions get the same
// source-reading sentence, word for word.
func TestSkillsCarryReadRule(t *testing.T) {
	const rule = "Read source by search and range: find a symbol with a search and read the lines around it; read a whole file only when it is short (about 300 lines) or about to be rewritten, and do not print several files with one command."
	for _, name := range []string{"sdd-apply", "sdd-propose"} {
		raw, err := Read(name)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), rule) {
			t.Errorf("%s lacks the read rule", name)
		}
	}
}

// sessions-by-role S8, S9, S10, S12, S13, S14: the skills hand a phased change
// from planning to build to validate by following the handoff command's output,
// and name no host tool.
func TestSkillsHandoffToggle(t *testing.T) { // handoff-toggle S7
	for _, name := range []string{"sdd-apply", "sdd-propose"} {
		text := skillText(t, name)
		for _, want := range []string{"`handoff_in_app: true` in `.sdd.yaml`", "Where the project does not set `handoff_in_app: true` in `.sdd.yaml` (the default)", "lists none", "lists no steps"} {
			if name == "sdd-apply" && want == "lists no steps" || name == "sdd-propose" && want == "lists none" {
				continue
			}
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
}

func TestSkillsByRole(t *testing.T) {
	const release = "release this session's claims (`qrtx sync claim <key> --release` for each task key and each issue ref it holds) because the next session claims the same keys while this one is still alive"
	read := func(name string) string { return skillText(t, name) }
	check := func(name string, wants ...string) {
		text := read(name)
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
	check("sdd-apply",
		"**Sessions by role:**",
		"When it lists none, or the change has no phases, ignore the rest of that output and go on to step 5 in this session",
		"does steps 5 to 7: the critic, `finish-apply`, `/sdd-archive`, and then the base sync, push and PR",
		"always follows the steps its output lists",
		"adds `--role validate` to the handoff command when a rotation line asks it to hand off",
		// root-starts-phases S3, S4, S12, S15: only the root starts sessions
		"a build session that is a child reports to the root and stops",
		"any other session that built the last task, the root included, runs `qrtx change handoff --change <slug> --role validate --delegate`",
		"once the change is archived, the child only releases its claims",
		"**Hand-back:**",
		"Where the project sets `handoff_in_app: true` in `.sdd.yaml`, a child stops after its phase, even when no rotation line came",
		"only the root of a change starts sessions",
		"A child starts, moves and archives no session",
		"one started to plan it, or to replace the root, is not",
		"also when the user types \"continue\" there",
		"runs `qrtx change handoff --change <slug>`, fills the Notes and releases its claims",
		"`PHASE DONE: <slug> <phase>`",
		"`CONTEXT FULL: <slug> <next task>`",
		"`BUILT: <slug>`",
		"send the parent the same report as a message",
		"`qrtx change status`, `git status --short` and the `verify:` commands of the tasks ticked since the last report",
		"tell the user the result before anything starts",
		"send what failed to the same child and start nothing",
		"A child asked to validate does not stop for built tasks and reports only `CONTEXT FULL` or the PR link",
		"Once the change is archived, skip those checks and that command",
		"starting a session for each phase that needs one and one for validation",
		"archiving the first one removes them",
		"your last message starts with the PR link and then lists the follow-ups left",
		"Archive nothing, yourself included",
		"only when the go-ahead named archiving (a refused or unanswered archive leaves it open)",
		// archive-confirmed-phases S6 (S1 to S4)
		"Once the next session has started (a card alone does not count), archive the reporting child, a replaced one included",
		"Never archive a child whose check failed",
		"read the child's state and leave one that is working or waits for input",
		"will not archive yet (working, or open on screen) is archived the next time you act on a report, which is not a retry",
		"leave that child open and do not ask for it again",
		"leave open the child that handed back the PR",
		"archive each child still open, except one whose archive the user denied or left unanswered",
		"never one whose check failed, and read each child's state first, leaving one that is working or waits for input",
		"hands off to a build session as `sdd-propose` step 10 says instead of building here",
		"archive this session only after the new session has started and was moved to top level",
		"report a refused step in one line without retrying it",
		release,
	)
	check("sdd-propose",
		"names, next to push and PR, starting a session for each phase that needs one and one for validation, and archiving each child that hands back",
		"This session is the root of the change: only it starts sessions, and each child reports to it and stops",
		// archive-confirmed-phases S6 (S1 to S4)
		"once that session has started (a card alone does not count), archive the child that reported, a replaced one included, only when the go-ahead named archiving",
		"never one whose check failed or that is working or waits for input",
		"A child left open because it was working or waiting, because the start only showed a card, or because the app will not archive it yet (working, or open on screen), is archived at a later report",
		"one whose archive the user denied or did not answer stays open and is not asked about again",
		"leaving open the child that handed back the PR",
		"archiving each child still open except those denied or unanswered",
		"and any that failed its check, is working or waits for input",
		"write `accepted` on each roadmap line, run `qrtx change handoff --change <slug> --delegate`",
		"the go-ahead was given, the date, and what it named",
		"ignore the rest of that output and suggest `/sdd-apply` as above",
		"this session stays open as the build session's parent",
		"report a refused step in one line without retrying it",
		"Release this session's claims first (`qrtx sync claim <key> --release` for each task key and each issue ref it holds)",
	)
	check("sdd-archive",
		"only the root starts sessions, one for each phase that needs one and one for validation, under the one go-ahead",
		"reports to the root and stops",
	)
	for _, name := range Names {
		text := strings.ToLower(read(name))
		for _, bad := range []string{"mcp__", "desktop", "sendmessage"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s holds %q", name, bad)
			}
		}
	}
}

// S5: the shipped sdd-apply no longer routes phases to models, and keeps the
// rules around claims, scenarios and finish-apply.
func TestSkillApplyHasNoRouting(t *testing.T) {
	raw, err := Read("sdd-apply")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, gone := range []string{"qrtx change route", "route-log", "models.strong", "subagent", "--model", "routing"} {
		if strings.Contains(text, gone) {
			t.Errorf("still mentions %q", gone)
		}
	}
	for rule, want := range map[string]string{
		"claims":       "qrtx sync claim <slug>/<task id>",
		"scenarios":    "`finish-apply` fails with `scenarios not covered by a checked task: S…`",
		"decisions":    "never use an approach the Decision lists as `Rejected:`",
		"finish apply": "`qrtx change finish-apply --change <slug>`",
		"phase test":   "Run the test named in the phase, then mark its tasks `- [x]`",
		"failed phase": "A failed test stays on that phase",
		"critic":       "`qrtx change critic-packet --change <slug> --out`",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s: missing %q", rule, want)
		}
	}
}

// S4, S5, S6: both skills carry a PR split bullet that names pr_mode, falls
// back to .sdd.yaml when propose-context prints no pr_mode line, and treats no
// key as change.
func TestSkillsCleanup(t *testing.T) {
	for _, name := range []string{"sdd-apply", "sdd-archive"} {
		text := skillText(t, name)
		for _, want := range []string{"`qrtx change cleanup <slug>` from the main checkout", "have ended their turns", "do not work around it by hand"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not say %q", name, want)
			}
		}
		if strings.Contains(text, "clean up the merged branch and worktree") {
			t.Errorf("%s tells a second cleanup procedure", name)
		}
	}
}

// audit-token-trims S12: the archive and apply skills name the archived line.
func TestSkillArchivedLine(t *testing.T) {
	for _, name := range []string{"sdd-archive", "sdd-apply"} {
		if !strings.Contains(skillText(t, name), "This session archived") {
			t.Errorf("%s: no mention of the archived line", name)
		}
	}
}

// audit-token-trims S12: the packets go to a file and pr_mode comes from
// config.
func TestSkillPacketOut(t *testing.T) {
	for name, wants := range map[string][]string{
		"sdd-propose": {"qrtx change review-packet --change <slug> --out", "packet's path"},
		"sdd-apply":   {"qrtx change critic-packet --change <slug> --out", "`qrtx config get pr_mode`"},
	} {
		text := skillText(t, name)
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s: missing %q", name, want)
			}
		}
	}
}

func TestSkillsPRSplit(t *testing.T) {
	for name, wants := range map[string][]string{
		"sdd-propose": {"`pr_mode:`", "mergeable alone", "`PRs:`"},
		"sdd-apply":   {"one PR", "default branch", "last phase"},
	} {
		text := skillText(t, name)
		i := strings.Index(text, "**PR split:**")
		if i < 0 {
			t.Errorf("%s: no PR split bullet", name)
			continue
		}
		bullet := text[i:]
		if j := strings.Index(bullet, "\n"); j >= 0 {
			bullet = bullet[:j]
		}
		for _, want := range wants {
			if !strings.Contains(bullet, want) {
				t.Errorf("%s: PR split bullet lacks %q", name, want)
			}
		}
		for _, want := range []string{"`.sdd.yaml`", "no key means `change`", "other than `change` or `phase`"} {
			if !strings.Contains(bullet, want) {
				t.Errorf("%s: PR split bullet lacks %q", name, want)
			}
		}
	}
}

func TestInstallKeep(t *testing.T) {
	dir := t.TempDir()
	if _, err := InstallKeep(dir); err != nil {
		t.Fatal(err)
	}
	edited := filepath.Join(dir, "sdd-propose", "SKILL.md")
	_ = os.WriteFile(edited, []byte("local\n"), 0o644)
	_ = os.RemoveAll(filepath.Join(dir, "sdd-archive"))
	res, err := InstallKeep(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range res {
		got[r.Name] = r.Action
	}
	if got["sdd-propose"] != "skipped" || got["sdd-apply"] != "unchanged" || got["sdd-archive"] != "created" {
		t.Fatalf("%v", got)
	}
	if b, _ := os.ReadFile(edited); string(b) != "local\n" {
		t.Fatal("local edit overwritten")
	}
}

func TestHooksInstall(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".claude", "settings.local.json")
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	orig := `{"permissions":{"allow":["Bash(go test:*)"]},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"echo pre"}]}]}}`
	_ = os.WriteFile(path, []byte(orig), 0o644)
	changed, err := InstallHooks(path, "qrtx")
	if err != nil || !changed {
		t.Fatalf("%v %v", changed, err)
	}
	raw, _ := os.ReadFile(path)
	var s map[string]any
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	if s["permissions"] == nil || !strings.Contains(string(raw), "echo pre") {
		t.Fatalf("lost existing settings:\n%s", raw)
	}
	for _, want := range []string{`"SessionStart"`, `"UserPromptSubmit"`, `"PostToolUse"`, `"SessionEnd"`, "qrtx sync begin --hook", "qrtx sync heartbeat --hook --quiet", "qrtx sync inbox --hook --brief", "qrtx sync end --hook", `"async": true`, `"matcher": "*"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("missing %s:\n%s", want, raw)
		}
	}
	if strings.Count(string(raw), "qrtx sync heartbeat --hook --quiet") != 2 {
		t.Fatalf("heartbeat should appear for two events:\n%s", raw)
	}
	changed, err = InstallHooks(path, "qrtx")
	if err != nil || changed {
		t.Fatalf("re-run: %v %v", changed, err)
	}
	if again, _ := os.ReadFile(path); string(again) != string(raw) {
		t.Fatal("re-run rewrote the file")
	}
}

func TestHooksInstallKeepsSddHooks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.local.json")
	orig := `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"sdd sync begin --hook"}]}],` +
		`"UserPromptSubmit":[{"hooks":[{"type":"command","command":"\"/x/sdd\" sync heartbeat --hook --quiet"}]}]}}`
	_ = os.WriteFile(path, []byte(orig), 0o644)
	if changed, err := InstallHooks(path, "qrtx"); err != nil || !changed {
		t.Fatalf("%v %v", changed, err)
	}
	raw, _ := os.ReadFile(path)
	got := string(raw)
	for _, want := range []string{`"sdd sync begin --hook"`, `\"/x/sdd\" sync heartbeat --hook --quiet`, "qrtx sync begin --hook", "qrtx sync heartbeat --hook --quiet"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s:\n%s", want, got)
		}
	}
	if changed, err := InstallHooks(path, "qrtx"); err != nil || changed {
		t.Fatalf("re-run: %v %v", changed, err)
	}
}

// S3, S18: RemoveHooks takes out the qrtx sync hooks only, prunes what it
// empties, and leaves every other key and the legacy sdd hooks alone.
func TestRemoveHooks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	orig := `{"model":"sonnet","permissions":{"allow":["Bash(go test:*)"]},"hooks":{` +
		`"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"echo pre"}]}],` +
		`"SessionStart":[{"hooks":[{"type":"command","command":"sdd sync begin --hook"}]}],` +
		`"UserPromptSubmit":[{"hooks":[{"type":"command","command":"\"/x/sdd\" sync heartbeat --hook --quiet"}]}]}}`
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := InstallHooks(path, "qrtx"); err != nil || !changed {
		t.Fatalf("install: %v %v", changed, err)
	}
	changed, err := RemoveHooks(path)
	if err != nil || !changed {
		t.Fatalf("remove: %v %v", changed, err)
	}
	raw, _ := os.ReadFile(path)
	got := string(raw)
	if strings.Contains(got, "qrtx sync") {
		t.Fatalf("qrtx hooks left:\n%s", got)
	}
	for _, want := range []string{`"model": "sonnet"`, "Bash(go test:*)", "echo pre", `"sdd sync begin --hook"`, `\"/x/sdd\" sync heartbeat --hook --quiet`} {
		if !strings.Contains(got, want) {
			t.Fatalf("lost %s:\n%s", want, got)
		}
	}
	for _, event := range []string{"PostToolUse", "SessionEnd"} {
		if strings.Contains(got, event) {
			t.Fatalf("empty event %s not pruned:\n%s", event, got)
		}
	}
	if changed, err := RemoveHooks(path); err != nil || changed {
		t.Fatalf("second remove: %v %v", changed, err)
	}
	if again, _ := os.ReadFile(path); string(again) != got {
		t.Fatal("second remove rewrote the file")
	}
}

func TestRemoveHooksOnlyQrtx(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"hooks":{"SessionEnd":[{"hooks":[{"type":"command","command":"qrtx sync end --hook"}]}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := RemoveHooks(path); err != nil || !changed {
		t.Fatalf("%v %v", changed, err)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), "hooks") {
		t.Fatalf("empty hooks object not dropped:\n%s", raw)
	}
	if changed, err := RemoveHooks(filepath.Join(t.TempDir(), "missing.json")); err != nil || changed {
		t.Fatalf("missing file: %v %v", changed, err)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	_ = os.WriteFile(bad, []byte("{nope"), 0o644)
	if changed, err := RemoveHooks(bad); err == nil || changed {
		t.Fatalf("invalid JSON must fail: %v %v", changed, err)
	}
}

func TestHasSyncHooks(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]bool{
		`{"hooks":{"SessionEnd":[{"hooks":[{"type":"command","command":"qrtx sync end --hook"}]}]}}`:                           true,
		`{"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"\"/x/sdd\" sync heartbeat --hook --quiet"}]}]}}`: false,
		`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"sdd change list"}]}]}}`:                              false,
		`{"permissions":{}}`: false,
		``:                   false,
	}
	i := 0
	for body, want := range cases {
		i++
		path := filepath.Join(dir, fmt.Sprintf("s%d.json", i))
		_ = os.WriteFile(path, []byte(body), 0o644)
		if got, err := HasSyncHooks(path); err != nil || got != want {
			t.Fatalf("%s: got %v %v, want %v", body, got, err, want)
		}
	}
	if got, err := HasSyncHooks(filepath.Join(dir, "missing.json")); err != nil || got {
		t.Fatalf("missing file: %v %v", got, err)
	}
}

// skipOnWindows skips a test that needs a Unix-only feature.
func skipOnWindows(t testing.TB, feature string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skipf("windows: needs %s", feature)
	}
}

func TestSkillDiffCheck(t *testing.T) {
	raw, err := Read("sdd-apply")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"**Diff check:**", "`diff check:`", "`{: nodiff}`", "`diff_check: warn|fail|off`"} {
		if !strings.Contains(text, want) {
			t.Fatalf("sdd-apply skill lacks %q", want)
		}
	}
	doc, err := os.ReadFile(filepath.Join(testroot.Dir(t), "docs", "config.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"| `diff_check` |", "| `warn` |", "| `fail` |", "| `off` |"} {
		if !strings.Contains(string(doc), want) {
			t.Fatalf("docs/config.md lacks %q", want)
		}
	}
}

func TestSkillProposeReadsComponents(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("sdd-propose", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Read `components`") {
		t.Error("sdd-propose does not tell the planner to read components")
	}
}

func TestSkillApplyAgentHabits(t *testing.T) {
	raw, err := Read("sdd-apply")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for rule, want := range map[string]string{
		"edit tool":    "Edit files with the Edit tool, not with scripted find-and-replace heredocs",
		"mass edits":   "Use a proper tool for mass edits and renames",
		"no chain":     "Never chain an edit with a test run, `git commit` or `git push` in one command",
		"background":   "Run a test run longer than about a minute in the background",
		"one go-ahead": "A change needs at most one go-ahead between its accepted plan and its pull request",
		"stands in":    "stands in for `accepted` on every roadmap line",
		"anchored":     "Anchor a `-run` filter to the tests you mean",
		"critic wait":  "While the reviewer reads, write what does not depend on its answer",
		"suite once":   "once, in the background, after the last code edit",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s: missing %q", rule, want)
		}
	}
	if strings.Contains(text, "While iterating, `go test -short ./...` is the fast whole-tree check") {
		t.Error("the whole-tree check is still described as an iterating step")
	}
}

// faster-test-suite S12: both skills run the project's local check and leave
// its whole suite to CI.
func TestSkillApplyAndArchiveLocalCheck(t *testing.T) {
	for name, wants := range map[string][]string{
		"sdd-apply":   {"Run the local check the constitution or docs name", "never a suite left to CI"},
		"sdd-archive": {"Run the project's local check, as its constitution or contributor docs name it", "do not run a whole suite that they leave to CI", "re-run the local check of step 3"},
	} {
		raw, err := Read(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s: missing %q", name, want)
			}
		}
	}
}

// session-flow-fixes S12: both skills name the PR account in the go-ahead, run
// `gh` with its token for one command and never switch the active account.
func TestSkillsPRAccount(t *testing.T) {
	for name, wants := range map[string][]string{
		"sdd-apply": {
			"the go-ahead names it (see **PR account**)",
			"open its PR as **PR account** says",
			"the go-ahead question names that account",
			"Never run `gh auth switch`, and never print the token",
			"is not logged in (the command fails) or is not the one the user approved, ask the user",
			"The root and each child make their `gh` writes as **PR account** says",
		},
		"sdd-propose": {
			"the go-ahead (plan approval or question) also names that account",
			"never runs `gh auth switch` and never prints the token",
			"asks the user when the account is not logged in or is not the one approved",
		},
	} {
		text := skillText(t, name)
		wants = append(wants, "`qrtx config get pr_account`", "`t=$(gh auth token -u <login>) && GH_TOKEN=\"$t\" gh …`", "the setting alone is not approval")
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
		if strings.Contains(text, "GH_TOKEN=$(") {
			t.Errorf("%s gives the short form, which falls back to the active account", name)
		}
	}
}

// session-flow-fixes S13: a child waits inside its turn.
func TestSkillsQuietChild(t *testing.T) {
	text := skillText(t, "sdd-apply")
	for prefix, want := range map[string]string{
		"- While a test run is in the background": "A child (see **Hand-back**) does not end its turn to wait for it: once nothing else is left, it waits in the same turn, at most 10 minutes per wait.",
		"- While the reviewer reads":              "A child does not end its turn to wait for the reviewer: once nothing else is left, it waits in the same turn, at most 10 minutes per wait.",
		"- **Child:** when you start":             "Do not end your turn to wait for a long run or a reviewer: keep it in the background, work on, and once nothing else is left wait for it in the same turn, at most 10 minutes per wait, again while it still runs. End your turn only with `PHASE DONE`, `CONTEXT FULL`, `BUILT`, the PR link or a question.",
	} {
		found := false
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, prefix) {
				found = strings.Contains(line, want)
			}
		}
		if !found {
			t.Errorf("the %q line lacks %q", prefix, want)
		}
	}
}

func TestSkillArchiveNoRepeatSuite(t *testing.T) {
	raw, err := Read("sdd-archive")
	if err != nil {
		t.Fatal(err)
	}
	if want := "a whole-tree run that passed in this session after the last code edit is not repeated"; !strings.Contains(string(raw), want) {
		t.Errorf("missing %q", want)
	}
}

const fiveSyncHooks = `{"hooks":{` +
	`"SessionStart":[{"hooks":[{"type":"command","command":"qrtx sync begin --hook"}]}],` +
	`"UserPromptSubmit":[{"hooks":[{"type":"command","command":"qrtx sync heartbeat --hook --quiet"}]},{"hooks":[{"type":"command","command":"qrtx sync inbox --hook --brief"}]}],` +
	`"PostToolUse":[{"matcher":"*","hooks":[{"type":"command","command":"qrtx sync heartbeat --hook --quiet","async":true}]},{"matcher":"Bash","hooks":[{"type":"command","command":"echo other"}]}],` +
	`"SessionEnd":[{"hooks":[{"type":"command","command":"qrtx sync end --hook"}]}]}}`

func TestHooksEditGuard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(fiveSyncHooks), 0o644); err != nil {
		t.Fatal(err)
	}
	if have, want, err := CountSyncHooks(path); err != nil || have != 5 || want != 8 {
		t.Fatalf("before: %d of %d %v", have, want, err)
	}
	if changed, err := InstallHooks(path, "qrtx"); err != nil || !changed {
		t.Fatalf("install: %v %v", changed, err)
	}
	if have, want, err := CountSyncHooks(path); err != nil || have != 8 || want != 8 {
		t.Fatalf("after: %d of %d %v", have, want, err)
	}
	var settings struct {
		Hooks map[string][]struct {
			Matcher string `json:"matcher"`
			Hooks   []struct {
				Command string `json:"command"`
				Async   bool   `json:"async"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	raw, _ := os.ReadFile(path)
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	groups := settings.Hooks["PostToolUse"]
	if len(groups) != 4 {
		t.Fatalf("PostToolUse groups = %d:\n%s", len(groups), raw)
	}
	last := groups[2]
	if last.Matcher != "Bash" || len(last.Hooks) != 1 || last.Hooks[0].Command != "qrtx sync edit-guard --hook" || last.Hooks[0].Async {
		t.Fatalf("edit-guard entry = %+v", last)
	}
	if changed, err := InstallHooks(path, "qrtx"); err != nil || changed {
		t.Fatalf("second install: %v %v", changed, err)
	}
	if changed, err := RemoveHooks(path); err != nil || !changed {
		t.Fatalf("remove: %v %v", changed, err)
	}
	raw, _ = os.ReadFile(path)
	if strings.Contains(string(raw), "edit-guard") || !strings.Contains(string(raw), "echo other") {
		t.Fatalf("after remove:\n%s", raw)
	}
}

// rotation-phase-boundary S16: a settings file with the six earlier hooks
// gains the rotate and compact hooks and keeps the rest; a second merge
// changes nothing.
func TestSyncHooksRotate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(fiveSyncHooks), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallHooks(path, "qrtx"); err != nil {
		t.Fatal(err)
	}
	// Take the two new hooks out again: what is left is the earlier six.
	raw, _ := os.ReadFile(path)
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	hooks := settings["hooks"].(map[string]any)
	delete(hooks, "PreCompact")
	post := hooks["PostToolUse"].([]any)
	hooks["PostToolUse"] = post[:len(post)-1]
	raw, _ = json.Marshal(settings)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if have, want, err := CountSyncHooks(path); err != nil || have != 6 || want != 8 {
		t.Fatalf("earlier install: %d of %d %v", have, want, err)
	}
	if changed, err := InstallHooks(path, "qrtx"); err != nil || !changed {
		t.Fatalf("install: %v %v", changed, err)
	}
	raw, _ = os.ReadFile(path)
	for _, want := range []string{`"matcher": "Edit|Write"`, "qrtx sync rotate --hook", `"PreCompact"`, "qrtx sync compact --hook", "echo other", "qrtx sync edit-guard --hook"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("settings lack %q:\n%s", want, raw)
		}
	}
	if have, want, err := CountSyncHooks(path); err != nil || have != 8 || want != 8 {
		t.Fatalf("after: %d of %d %v", have, want, err)
	}
	if changed, err := InstallHooks(path, "qrtx"); err != nil || changed {
		t.Fatalf("second install: %v %v", changed, err)
	}
	if changed, err := RemoveHooks(path); err != nil || !changed {
		t.Fatalf("remove: %v %v", changed, err)
	}
	raw, _ = os.ReadFile(path)
	if strings.Contains(string(raw), "sync rotate") || strings.Contains(string(raw), "sync compact") {
		t.Fatalf("remove left the new hooks:\n%s", raw)
	}
}

func TestSkillEditRule(t *testing.T) {
	for skill, wants := range map[string][]string{
		"sdd-propose": {
			"with the Write or Edit tool, never a shell heredoc or `sed`",
			"run `finish-propose` as its own call",
		},
		"sdd-apply": {"tick tasks with `qrtx change tick --change <slug> <id>"},
	} {
		raw, err := Read(skill)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s: missing %q", skill, want)
			}
		}
	}
}

func TestSkillApplyProposalProcedure(t *testing.T) {
	raw, err := Read("sdd-apply")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{
		"`Constitution proposals waiting:`",
		"one accept, reject or edit question per proposal",
		"--answer \"<the user's reply>\"",
		"Never answer for the user",
		"Never cite a proposal by ID alone",
		"the ID, the title and the rule text",
		"qrtx constitution edit <id>",
		"qrtx constitution propose",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("skill lacks %q", want)
		}
	}
}

// The apply skill asks the go-ahead, each constitution proposal and the launch-line
// question with AskUserQuestion, and falls back to prose.
func TestSkillApplyNativeQuestions(t *testing.T) {
	raw, err := Read("sdd-apply")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := ReadFile("sdd-apply", "references/handoff.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{
		"or ask once naming both, with `AskUserQuestion` (options Yes, No)",
		"each with `AskUserQuestion` (options Accept, Reject, Edit; up to four proposals per call)",
		"a Reject asks one more question for the reason",
		"qrtx constitution edit <id> --body \"<the user's text>\"",
		"Where the host has no `AskUserQuestion`, ask in prose",
		"a question with no fixed options",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("sdd-apply lacks %q", want)
		}
	}
	if want := "**Launch-line question:** ask it with `AskUserQuestion` (options Yes, No)"; !strings.Contains(string(ref), want) {
		t.Errorf("references/handoff.md lacks %q", want)
	}
}

// The propose skill asks its fixed-choice questions with AskUserQuestion, takes
// the ExitPlanMode approval as the go-ahead in plan mode, and falls back to prose.
func TestSkillProposeNativeQuestions(t *testing.T) {
	raw, err := Read("sdd-propose")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for rule, want := range map[string]string{
		"next task":     "Ask one question with `AskUserQuestion` (Yes, No): \"Plan `<ref>` <title>?\"",
		"clarify":       "(`AskUserQuestion`, one option per split)",
		"plan go-ahead": "in plan mode the `ExitPlanMode` approval is the go-ahead",
		"no second ask": "you ask no go-ahead question after it",
		"simple band":   "In the `simple` band ask it with `AskUserQuestion`",
		"safe config":   "`constitution show`, `config get <key>`, `verify-ast`",
		"read account":  "run `qrtx config get pr_account` and read `handoff_in_app` first",
		"slug prose":    "Asking for a slug or description stays in prose",
		"fallback":      "where the host has no `AskUserQuestion`, ask in prose",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s: missing %q", rule, want)
		}
	}
}

// The propose skill tells a planner which commands may run while it can only
// read, and that docs gen is not one of them.
func TestSkillProposePlanMode(t *testing.T) {
	raw, err := Read("sdd-propose")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for rule, want := range map[string]string{
		"plan mode section": "**Plan mode:**",
		"preview":           "qrtx docs preview --page architecture",
		"stdin lint":        "qrtx docs lint --hand -",
		"safe list":         "`docs status --graph`, `docs lint`, `docs preview`",
		"writers":           "`change new`, `tracker start`, `sync claim`, `docs gen`, `propose-context --refresh-graph`",
		"gen not planning":  "so it is not for planning",
		"skip plan mode":    "Skip plan mode when the request names one file and one check",
		"install rules":     "`qrtx install` lets `change list`",
		"inbox not safe":    "`sync inbox` consumes events",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s: missing %q", rule, want)
		}
	}
}

// S8: the propose skill has the gap check write `## Gaps`, re-run finish-propose,
// and re-run review-packet when a fix adds a claim.
func TestSkillProposeGaps(t *testing.T) {
	raw, err := Read("sdd-propose")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for rule, want := range map[string]string{
		"section":      "a `## Gaps` section placed after `## Review`",
		"line format":  "`- G<n> <section> <finding> → applied:",
		"warning":      "`gap check not recorded`",
		"rerun":        "run `qrtx change finish-propose --change <slug>` again",
		"review again": "running `qrtx change review-packet --change <slug> --out` again",
		"summary":      "the `## Gaps` lines",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s: missing %q", rule, want)
		}
	}
}

// S13: the propose skill batches its reads, writes the plan whole, repairs
// every listed fault at once and works while the reviewer reads.
func TestSkillProposeFast(t *testing.T) {
	raw, err := Read("sdd-propose")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for rule, want := range map[string]string{
		"one read message": "in one message: read `sdd/changes/<slug>/change.sdd.md`, run `qrtx change propose-context --change <slug>` and run `qrtx constitution show`",
		"write whole":      "write `change.sdd.md` and the phase files whole, in one message",
		"all faults":       "lists every fault; repair all of them before the next run",
		"while reading":    "while the reviewer reads, run `qrtx change finish-propose --change <slug>`",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s: missing %q", rule, want)
		}
	}
}

// A diagram of existing code is drawn from the code, and reported items say so.
// S10: the propose skill's no-argument path asks before it claims and falls
// back to asking for a slug.
func TestProposeNoArg(t *testing.T) {
	raw, err := Read("sdd-propose")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	i := strings.Index(text, "**With no argument:**")
	if i < 0 {
		t.Fatal("no no-argument paragraph")
	}
	para := text[i:]
	if j := strings.Index(para[2:], "\n\n"); j >= 0 {
		para = para[:j+2]
	}
	next, claim, start := strings.Index(para, "qrtx tracker next"), strings.Index(para, "qrtx sync claim"), strings.Index(para, "qrtx tracker start")
	ask := strings.Index(para, "one question")
	if next < 0 || ask < next || claim < ask || start < claim {
		t.Errorf("order must be next, question, claim, start: %d %d %d %d", next, ask, claim, start)
	}
	for _, want := range []string{"Only on yes", "another session holds it", "ask the user for a slug or description"} {
		if !strings.Contains(para, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestSkillProposeFromCode(t *testing.T) {
	raw, err := Read("sdd-propose")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for rule, want := range map[string]string{
		"from the code":   "drawn from the code after reading it",
		"one per":         "one flow per behaviour a scenario names",
		"reported":        "marked `reported`",
		"mermaid in plan": "fenced `mermaid` block",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s: missing %q", rule, want)
		}
	}
}

// orca-close-chat S7, S9, S10: the apply skill drives phase workers with
// `change advance` and ticks only after its own test.
func TestSkillApplyAdvance(t *testing.T) {
	text := skillText(t, "sdd-apply")
	for _, want := range []string{
		"only when the user asks for the phases to run as Orca workers",
		"qrtx change advance --change <slug>", "--watch", "--release <n>", "worker_done",
		"git merge --abort", "tick its tasks only when it passes", "build it in this session",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("sdd-apply: missing %q", want)
		}
	}
	if strings.Contains(text, "orca agent wait") {
		t.Error("sdd-apply still waits with `orca agent wait`")
	}
}

// S26: the propose and apply skills tell an agent to check diagrams with
// `docs gen --local-only` and to show the user the files it reports, while the
// plan-mode rule that docs gen is a writer stays.
func TestSkillDocsGenLocalOnly(t *testing.T) {
	for _, name := range []string{"sdd-propose", "sdd-apply"} {
		raw, err := Read(name)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, want := range []string{"qrtx docs gen --local-only --no-llm", "`file://` address", "leaves the wiki alone"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: missing %q", name, want)
			}
		}
	}
}
