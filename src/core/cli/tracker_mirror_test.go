package cli

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core"
	kaneofake "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

const mirrorPhase2 = "\n### Phase second\n{: id=\"phase-02\" status=\"accepted\" file=\"phases/02-second.md\"}\n"

// mirrorPlanFile writes change slug: two roadmap phases, linked to refs.
func mirrorPlanFile(t *testing.T, root, slug string, refs ...string) string {
	t.Helper()
	dir := filepath.Join(root, "sdd", "changes", slug)
	quoted := make([]string, len(refs))
	for i, r := range refs {
		quoted[i] = `"` + r + `"`
	}
	writeFile(t, filepath.Join(dir, "change.sdd.md"), "```change\nname: "+slug+"\nstatus: planning\npackages: []\nissues: ["+strings.Join(quoted, ", ")+"]\n```\n\n"+
		"## Why\n\nDemo.\n\n## User request\n\nShip demo.\n\n## Acceptance\n\n- demo works.\n\n## Observed\n\nNothing yet.\n\n"+
		"## Tasks\n\n### Phase first\n{: id=\"phase-01\" status=\"accepted\" file=\"phases/01-first.md\"}\n"+mirrorPhase2+
		"\n## Validate\n\n- [ ] V1.1 manual: look\n\n## Non-goals\n\n- None.\n")
	writeFile(t, filepath.Join(dir, "phases", "01-first.md"), "# Phase first\n\n- [ ] 1.1 Draw the board\n- [ ] 1.2 Score a game\n")
	writeFile(t, filepath.Join(dir, "phases", "02-second.md"), "# Phase second\n\n- [ ] 2.1 Save the winner\n")
	return dir
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func editFile(t *testing.T, path, old, new string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), old) {
		t.Fatalf("edit %s: %q not found (%v)", path, old, err)
	}
	writeFile(t, path, strings.ReplaceAll(string(raw), old, new))
}

// mirrorRepo is a repository on a fake Kaneo with mirror set (empty for none)
// and one issue to link a change to.
func mirrorRepo(t *testing.T, mirror string) (fake *kaneofake.Server, root, ref string) {
	t.Helper()
	fake = kaneoRepo(t, 30)
	root = os.Getenv(qrtx.EnvRepo)
	if mirror != "" {
		editFile(t, filepath.Join(root, ".sdd.yaml"), "  backend: kaneo\n", "  backend: kaneo\n  mirror: "+mirror+"\n")
	}
	return fake, root, "kaneo:" + fake.AddTask("to-do", "the change", "").ID
}

// subtaskState is "title|status" of every subtask of parent, in task order.
func subtaskState(fake *kaneofake.Server, parent string) string {
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	var out []string
	for _, task := range fake.Tasks {
		for _, r := range fake.Relations {
			if r.Type == "subtask" && r.Source == bareID(parent) && r.Target == task.ID {
				out = append(out, task.Title+"|"+task.Status)
			}
		}
	}
	return strings.Join(out, ",")
}

func descriptionOf(fake *kaneofake.Server, title string) string {
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	for _, task := range fake.Tasks {
		if task.Title == title {
			return task.Description
		}
	}
	return ""
}

func taskTotal(fake *kaneofake.Server) int {
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	return len(fake.Tasks)
}

func requestCount(fake *kaneofake.Server) int { return len(fake.RequestLog()) }

func writesAfter(fake *kaneofake.Server, from int) (out []string) {
	for _, r := range fake.RequestLog()[from:] {
		if !strings.HasPrefix(r, "GET ") {
			out = append(out, r)
		}
	}
	return out
}

func kaneoDown(fake *kaneofake.Server, down bool) {
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	fake.Fault = nil
	if down {
		fake.Fault = func(w http.ResponseWriter, r *http.Request) bool { w.WriteHeader(500); return true }
	}
}

const bothUnstarted = "Phase first|to-do,Phase second|to-do"

// S4 and S6: proposing mirrors each phase once, and a backend that is down only
// warns.
func TestMirrorProposeTwice(t *testing.T) {
	fake, root, ref := mirrorRepo(t, "phases")
	mirrorPlanFile(t, root, "demo", ref)
	kaneoDown(fake, true)
	_, errOut := mustRun(t, "change", "finish-propose", "--change", "demo")
	if !strings.Contains(errOut, "warning: tracker mirror:") || !strings.Contains(errOut, "tracker mirror --change demo") {
		t.Fatalf("down: %q", errOut)
	}
	if _, errOut := mustRun(t, "tracker", "mirror", "--change", "demo"); !strings.Contains(errOut, "warning: tracker mirror:") {
		t.Fatalf("mirror while down: %q", errOut)
	}
	kaneoDown(fake, false)
	_, errOut = mustRun(t, "tracker", "mirror", "--change", "demo")
	if !strings.Contains(errOut, "2 created") || subtaskState(fake, ref) != bothUnstarted || taskTotal(fake) != 3 {
		t.Fatalf("recovered: %q %s, %d tasks", errOut, subtaskState(fake, ref), taskTotal(fake))
	}
	before := requestCount(fake)
	for i := 0; i < 2; i++ {
		_, errOut = mustRun(t, "change", "finish-propose", "--change", "demo")
		if !strings.Contains(errOut, "0 created, 0 updated, 0 canceled") {
			t.Fatalf("again: %q", errOut)
		}
	}
	if w := writesAfter(fake, before); len(w) != 0 || taskTotal(fake) != 3 {
		t.Fatalf("an unchanged run wrote %v", w)
	}
	desc := descriptionOf(fake, "Phase first")
	if !strings.Contains(desc, "phase `phase-01` of change `demo`") || !strings.Contains(desc, "- [ ] 1.1 Draw the board\n- [ ] 1.2 Score a game") {
		t.Fatalf("description:\n%s", desc)
	}
	var phaseRefs int
	for _, is := range listJSON(t, "--change", "demo") {
		for _, r := range is.Refs {
			if r.Role == "phase" && r.Change == "demo" && strings.HasPrefix(r.Phase, "phase-0") && r.Repo != "" {
				phaseRefs++
			}
		}
	}
	if phaseRefs != 2 {
		t.Fatalf("%d phase refs", phaseRefs)
	}
}

// S4: a change with no issue mirrors nothing and says so.
func TestMirrorNoIssue(t *testing.T) {
	fake, root, _ := mirrorRepo(t, "phases")
	// With auto_card on, finish-propose would give the change a card; this test
	// is about a change that has none.
	editFile(t, filepath.Join(root, ".sdd.yaml"), "  backend: kaneo\n", "  backend: kaneo\n  auto_card: false\n")
	mirrorPlanFile(t, root, "demo")
	_, errOut := mustRun(t, "change", "finish-propose", "--change", "demo")
	if !strings.Contains(errOut, "tracker mirror: skipped: change demo lists no issue") || taskTotal(fake) != 1 {
		t.Fatalf("%q, %d tasks", errOut, taskTotal(fake))
	}
	if _, _, err := run(t, "tracker", "mirror", "--change", "nope"); err == nil {
		t.Fatal("an unknown change accepted")
	}
}

// S5: subtasks follow the checkboxes, editor rewrites cost no write, a plan
// that cannot be read changes nothing, and a removed phase is canceled.
func TestMirrorFollowsPlan(t *testing.T) {
	fake, root, ref := mirrorRepo(t, "phases")
	dir := mirrorPlanFile(t, root, "demo", ref)
	phase1 := filepath.Join(dir, "phases", "01-first.md")
	plan := filepath.Join(dir, "change.sdd.md")
	mirror := func() string {
		t.Helper()
		_, errOut := mustRun(t, "tracker", "mirror", "--change", "demo")
		return errOut
	}
	mirror()
	editFile(t, phase1, "- [ ] 1.1", "- [x] 1.1")
	// finish-apply mirrors too.
	if _, errOut := mustRun(t, "change", "finish-apply", "--change", "demo"); !strings.Contains(errOut, "1 updated") {
		t.Fatalf("finish-apply: %q", errOut)
	}
	if got := subtaskState(fake, ref); got != "Phase first|in-progress,Phase second|to-do" {
		t.Fatalf("one checked: %s", got)
	}
	editFile(t, phase1, "- [ ] 1.2", "- [x] 1.2")
	mirror()
	if got := subtaskState(fake, ref); got != "Phase first|done,Phase second|to-do" || !strings.Contains(descriptionOf(fake, "Phase first"), "- [x] 1.2 Score a game") {
		t.Fatalf("all checked: %s\n%s", got, descriptionOf(fake, "Phase first"))
	}
	fake.Mu.Lock()
	var ids []string
	for _, task := range fake.Tasks {
		ids = append(ids, task.ID)
	}
	fake.Mu.Unlock()
	for _, id := range ids[1:] {
		fake.EditInEditor(id)
	}
	before := requestCount(fake)
	if errOut := mirror(); !strings.Contains(errOut, "0 created, 0 updated") || len(writesAfter(fake, before)) != 0 {
		t.Fatalf("after the editor: %q %v", errOut, writesAfter(fake, before))
	}
	// A renamed phase keeps its subtask.
	editFile(t, plan, "### Phase first", "### Phase opening")
	mirror()
	if got := subtaskState(fake, ref); got != "Phase opening|done,Phase second|to-do" {
		t.Fatalf("renamed: %s", got)
	}
	editFile(t, plan, `file="phases/02-second.md"`, `file="phases/gone.md"`)
	editFile(t, phase1, "- [x] 1.2", "- [ ] 1.2")
	before = requestCount(fake)
	if errOut := mirror(); !strings.Contains(errOut, "cannot read the phases") || len(writesAfter(fake, before)) != 0 {
		t.Fatalf("unreadable phase: %q %v", errOut, writesAfter(fake, before))
	}
	editFile(t, plan, `{: id="phase-02" status="accepted" file="phases/gone.md"}`, "")
	if errOut := mirror(); !strings.Contains(errOut, "cannot read the phases") || len(writesAfter(fake, before)) != 0 {
		t.Fatalf("phase without id: %q %v", errOut, writesAfter(fake, before))
	}
	editFile(t, plan, "\n### Phase second\n\n", "")
	if errOut := mirror(); !strings.Contains(errOut, "1 updated, 1 canceled") {
		t.Fatalf("removed: %q", errOut)
	}
	if got := subtaskState(fake, ref); got != "Phase opening|in-progress,Phase second|archived" {
		t.Fatalf("removed: %s", got)
	}
}

// S4: subtasks copied from another tracker are found by their sdd ref.
func TestMirrorAfterMigrate(t *testing.T) {
	noTerminal(t)
	pluginPath(t, "qrtx-tracker-kaneo")
	root := newGitRepo(t, nil)
	t.Setenv(qrtx.EnvRepo, root)
	tempCreds(t)
	t.Setenv("T_COPY", "tok")
	writeFile(t, filepath.Join(root, ".sdd.yaml"), "tracker:\n  backend: file\n  mirror: phases\n")
	ref := addIssue(t, "the change")
	mirrorPlanFile(t, root, "demo", ref)
	if _, errOut := mustRun(t, "tracker", "mirror", "--change", "demo"); !strings.Contains(errOut, "2 created") {
		t.Fatalf("file: %q", errOut)
	}
	kn := kaneofake.New("tok")
	defer kn.Close()
	mustRun(t, "tracker", "setup", "kaneo", "--url", kn.URL, "--project", kn.ProjectID, "--token-env", "T_COPY", "--migrate", "copy", "--yes")
	// S9: a rerun keeps mirror: phases.
	mustRun(t, "tracker", "setup", "kaneo", "--url", kn.URL, "--project", kn.ProjectID, "--token-env", "T_COPY", "--yes")
	if raw, _ := os.ReadFile(filepath.Join(root, ".sdd.yaml")); !strings.Contains(string(raw), "mirror: phases") {
		t.Fatalf("setup dropped mirror:\n%s", raw)
	}
	_, errOut := mustRun(t, "tracker", "mirror", "--change", "demo")
	if !strings.Contains(errOut, "0 created") || taskTotal(kn) != 3 {
		t.Fatalf("after copy: %q, %d tasks", errOut, taskTotal(kn))
	}
}

// S6: archive moves the subtasks before it completes their issue.
func TestMirrorArchive(t *testing.T) {
	fake, root, ref := mirrorRepo(t, "phases")
	dir := mirrorPlanFile(t, root, "demo", ref)
	mustRun(t, "tracker", "mirror", "--change", "demo")
	finishMirrorPlan(t, dir)
	before := requestCount(fake)
	mustRun(t, "change", "archive", "demo")
	if got := subtaskState(fake, ref); got != "Phase first|done,Phase second|done" || fake.Task(bareID(ref)).Status != "done" {
		t.Fatalf("archived: %s, parent %s", got, fake.Task(bareID(ref)).Status)
	}
	var order []string
	for _, w := range writesAfter(fake, before) {
		if strings.HasPrefix(w, "PUT /api/task/status/") {
			order = append(order, strings.TrimPrefix(w, "PUT /api/task/status/"))
		}
	}
	if len(order) != 3 || order[2] != bareID(ref) {
		t.Fatalf("status writes %v: the issue %s must be last", order, bareID(ref))
	}
	before = requestCount(fake)
	if _, errOut := mustRun(t, "tracker", "mirror", "--change", "demo"); !strings.Contains(errOut, "0 created, 0 updated") || len(writesAfter(fake, before)) != 0 {
		t.Fatalf("archived again: %q %v", errOut, writesAfter(fake, before))
	}
}

// S6: mirroring that failed before an archive is completed on the archived
// change.
func TestMirrorArchivedLater(t *testing.T) {
	fake, root, ref := mirrorRepo(t, "phases")
	finishMirrorPlan(t, mirrorPlanFile(t, root, "demo", ref))
	kaneoDown(fake, true)
	_, errOut := mustRun(t, "change", "archive", "demo")
	if !strings.Contains(errOut, "tracker mirror --change demo") || taskTotal(fake) != 1 {
		t.Fatalf("down: %q", errOut)
	}
	kaneoDown(fake, false)
	if _, errOut := mustRun(t, "tracker", "mirror", "--change", "demo"); !strings.Contains(errOut, "2 created") {
		t.Fatalf("later: %q", errOut)
	}
	if got := subtaskState(fake, ref); got != "Phase first|done,Phase second|done" {
		t.Fatalf("later: %s", got)
	}
}

func finishMirrorPlan(t *testing.T, dir string) {
	t.Helper()
	editFile(t, filepath.Join(dir, "phases", "01-first.md"), "- [ ]", "- [x]")
	editFile(t, filepath.Join(dir, "phases", "02-second.md"), "- [ ]", "- [x]")
	editFile(t, filepath.Join(dir, "change.sdd.md"), "- [ ] V1.1", "- [x] V1.1")
	editFile(t, filepath.Join(dir, "change.sdd.md"), "status: planning", "status: complete")
}

// S7: phase subtasks stay out of the backlog without hiding blockers.
func TestMirrorBacklogLeavesOutPhases(t *testing.T) {
	noTerminal(t)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	tr, err := qrtx.OpenTracker(root)
	if err != nil {
		t.Fatal(err)
	}
	create := func(title string, refs []qrtx.SDDRef) string {
		t.Helper()
		is, err := tr.CreateIssue(qrtx.CreateIssueInput{Title: title, Refs: refs, ClientRef: title + time.Now().String()})
		if err != nil {
			t.Fatal(err)
		}
		return "file:" + is.ID
	}
	var others []string
	for i := 0; i < 22; i++ {
		others = append(others, create(fmt.Sprintf("other %02d", i), nil))
	}
	var phases []string
	for i := 0; i < 30; i++ {
		phases = append(phases, create(fmt.Sprintf("subtask %02d", i), []qrtx.SDDRef{{Repo: "r", Change: "demo", Role: "phase", Phase: fmt.Sprint("p", i)}}))
	}
	out, _ := mustRun(t, "tracker", "list")
	if strings.Contains(out, "subtask") || strings.Count(out, "other ") != 22 {
		t.Fatalf("list:\n%s", out)
	}
	if out, _ := mustRun(t, "tracker", "list", "--status", "backlog"); strings.Contains(out, "subtask") {
		t.Fatalf("list --status:\n%s", out)
	}
	for _, args := range [][]string{{"--all"}, {"--change", "demo"}} {
		if got := listJSON(t, args...); strings.Count(strings.Join(titles(got), ","), "subtask") != 30 {
			t.Fatalf("list %v: %v", args, titles(got))
		}
	}
	if err := qrtx.NewChange(root, "fresh"); err != nil {
		t.Fatal(err)
	}
	rep, err := qrtx.ProposeContext(root, "fresh", qrtx.ProposeContextOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Backlog) != 20 || strings.Contains(strings.Join(titles(rep.Backlog), ","), "subtask") {
		t.Fatalf("backlog %v", titles(rep.Backlog))
	}
	mustRun(t, "tracker", "link", phases[0], "blocks", others[0])
	if out, _ := mustRun(t, "tracker", "list"); !strings.Contains(out, "blocked by "+phases[0]) {
		t.Fatalf("blocker not shown:\n%s", out)
	}
	if _, _, err := run(t, "tracker", "start", others[0], "blocked-work"); err == nil || !strings.Contains(err.Error(), "blocked by "+phases[0]) {
		t.Fatalf("start: %v", err)
	}
}

// S9: without mirror: phases a change command makes no mirror request.
func TestMirrorOff(t *testing.T) {
	for _, mirror := range []string{"", "change"} {
		t.Run("mirror="+mirror, func(t *testing.T) {
			fake, root, ref := mirrorRepo(t, mirror)
			dir := mirrorPlanFile(t, root, "demo", ref)
			before := requestCount(fake)
			_, errOut := mustRun(t, "change", "finish-apply", "--change", "demo")
			if strings.Contains(errOut, "mirror") || requestCount(fake) != before {
				t.Fatalf("finish-apply: %q, %d requests", errOut, requestCount(fake)-before)
			}
			_, errOut = mustRun(t, "change", "finish-propose", "--change", "demo")
			if strings.Contains(errOut, "mirror") || len(writesAfter(fake, before)) != 0 {
				t.Fatalf("finish-propose: %q %v", errOut, writesAfter(fake, before))
			}
			if _, errOut := mustRun(t, "tracker", "mirror", "--change", "demo"); !strings.Contains(errOut, "mirroring is off") {
				t.Fatalf("mirror: %q", errOut)
			}
			finishMirrorPlan(t, dir)
			_, errOut = mustRun(t, "change", "archive", "demo")
			if strings.Contains(errOut, "mirror") || taskTotal(fake) != 1 {
				t.Fatalf("archive: %q", errOut)
			}
		})
	}
}
