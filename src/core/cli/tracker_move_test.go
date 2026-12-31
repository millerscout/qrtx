package cli

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/core"
	ghfake "github.com/millerscout/qrtx/src/qrtx-tracker-github/provider/fakeapi"
	kaneofake "github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

func moveStored(fake *kaneofake.Server, id string) string {
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	for _, t := range fake.Tasks {
		if t.ID == id {
			return t.Status
		}
	}
	return ""
}

func moveStatusWrites(fake *kaneofake.Server) (n int) {
	for _, r := range fake.RequestLog() {
		if strings.HasPrefix(r, "PUT /api/task/status/") {
			n++
		}
	}
	return n
}

// moveFault answers the status writes of task id, or of every task when id is
// "", with code and stores nothing.
func moveFault(fake *kaneofake.Server, id string, code int) {
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	fake.Fault = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method != "PUT" || !strings.HasPrefix(r.URL.Path, "/api/task/status/"+id) {
			return false
		}
		w.WriteHeader(code)
		if code == 200 {
			_, _ = w.Write([]byte("{}"))
		}
		return true
	}
}

// S1, S2: the board stores the status each --to names.
func TestTrackerMove(t *testing.T) {
	fake := kaneoRepo(t, 30)
	a := fake.AddTask("in-progress", "first", "").ID
	b := fake.AddTask("to-do", "second", "").ID

	out, errOut := mustRun(t, "tracker", "move", "kaneo:"+a, "--to", "planned")
	if moveStored(fake, a) != "planned" || !strings.Contains(out, "kaneo:"+a+" In Progress -> Planned") {
		t.Fatalf("planned: stored %q\n%s%s", moveStored(fake, a), out, errOut)
	}
	if out, _ := mustRun(t, "tracker", "get", "kaneo:"+a); !strings.Contains(out, "[backlog]") {
		t.Fatalf("get:\n%s", out)
	}
	for _, step := range []struct{ to, stored string }{{"In Review", "in-review"}, {"completed", "done"}} {
		mustRun(t, "tracker", "move", "kaneo:"+a, "kaneo:"+b, "--to", step.to)
		if moveStored(fake, a) != step.stored || moveStored(fake, b) != step.stored {
			t.Fatalf("%s: stored %q and %q", step.to, moveStored(fake, a), moveStored(fake, b))
		}
	}
}

// S3: a card already there, by name or column slug, gets no write.
func TestTrackerMoveStays(t *testing.T) {
	fake := kaneoRepo(t, 30)
	a := fake.AddTask("in-progress", "first", "").ID
	stays := func(to, name string) {
		t.Helper()
		out, _ := mustRun(t, "tracker", "move", "kaneo:"+a, "--to", to)
		if !strings.Contains(out, "kaneo:"+a+" stays "+name) || moveStatusWrites(fake) != 0 {
			t.Fatalf("--to %s: %d writes\n%s", to, moveStatusWrites(fake), out)
		}
	}
	stays("In Progress", "In Progress")
	stays("in-progress", "In Progress")
	stays("started", "In Progress")
	fake.Mu.Lock()
	for _, c := range fake.Columns {
		if c.Slug == "in-progress" {
			c.Name = "Doing"
		}
	}
	fake.Mu.Unlock()
	stays("in-progress", "Doing")
}

// S4: the file backend takes a category word.
func TestTrackerMoveFile(t *testing.T) {
	noTerminal(t)
	t.Setenv(qrtx.EnvRepo, t.TempDir())
	ref := addIssue(t, "card")
	mustRun(t, "tracker", "move", ref, "--to", "started")
	mustRun(t, "tracker", "move", ref, "--to", "backlog")
	if out, _ := mustRun(t, "tracker", "get", ref); !strings.Contains(out, "[backlog]") {
		t.Fatalf("get:\n%s", out)
	}
}

// S5: a bad command or an unreadable card writes nothing.
func TestTrackerMoveRefused(t *testing.T) {
	fake := kaneoRepo(t, 30)
	a := fake.AddTask("in-progress", "first", "").ID
	ref := "kaneo:" + a
	for _, args := range [][]string{
		{ref},
		{ref, "--to"},
		{ref, "--to", ""},
		{ref, "planned"},
		{"--to", "planned"},
		{ref, "--to", "planned", "--to", "completed"},
		{ref, "--to", "planned", "--dry-run"},
		{ref, "kaneo:missing", "--to", "planned"},
	} {
		if out, errOut, err := run(t, append([]string{"tracker", "move"}, args...)...); err == nil {
			t.Fatalf("%q passed:\n%s%s", args, out, errOut)
		}
		if moveStored(fake, a) != "in-progress" || moveStatusWrites(fake) != 0 {
			t.Fatalf("%q wrote", args)
		}
	}
}

// S6: file and GitHub cards take category words only.
func TestTrackerMoveBoardNameRefused(t *testing.T) {
	noTerminal(t)
	t.Setenv(qrtx.EnvRepo, t.TempDir())
	ref := addIssue(t, "card")
	refused := func(ref string) {
		t.Helper()
		before, _ := mustRun(t, "tracker", "get", ref)
		_, _, err := run(t, "tracker", "move", ref, "--to", "Planned")
		if err == nil || !strings.Contains(err.Error(), "backlog, unstarted, started, completed, canceled") {
			t.Fatalf("%s: %v", ref, err)
		}
		if after, _ := mustRun(t, "tracker", "get", ref); after != before {
			t.Fatalf("%s changed:\n%s\n%s", ref, before, after)
		}
	}
	refused(ref)

	pluginPath(t, "qrtx-tracker-github")
	gh := ghfake.New("o/r")
	t.Cleanup(gh.Close)
	u, _ := url.Parse(gh.URL)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	_ = os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: T_GH, scopes: [o/r]}\n", u.Host)), 0o600)
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("T_GH", "tok")
	_ = os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte(fmt.Sprintf("tracker:\n  backend: github\n  config: {repo: o/r, api_url: %q}\n", gh.URL)), 0o644)
	card := addIssue(t, "card")
	mustRun(t, "tracker", "move", card, "--to", "started")
	refused(card)
	// GitHub has no backlog: the move says so and passes.
	if _, errOut := mustRun(t, "tracker", "move", card, "--to", "backlog"); !strings.Contains(errOut, "reads backlog as unstarted") {
		t.Fatalf("backlog: %q", errOut)
	}
}

// S7: a queued status change refuses the whole move.
func TestTrackerMoveQueued(t *testing.T) {
	fake := kaneoRepo(t, 30)
	a := fake.AddTask("to-do", "queued", "").ID
	b := fake.AddTask("to-do", "free", "").ID
	moveFault(fake, a, 500)
	mustRun(t, "tracker", "start", "kaneo:"+a, "queued-work")
	out, _ := mustRun(t, "tracker", "outbox")
	if !strings.Contains(out, "transition_issue") {
		t.Fatalf("nothing queued:\n%s", out)
	}
	_, _, err := run(t, "tracker", "move", "kaneo:"+b, "kaneo:"+a, "--to", "planned")
	if err == nil || !strings.Contains(err.Error(), "(entry 2)") || !strings.Contains(err.Error(), "tracker outbox --drop 2") {
		t.Fatalf("move: %v", err)
	}
	if moveStored(fake, a) != "to-do" || moveStored(fake, b) != "to-do" {
		t.Fatalf("stored %q and %q", moveStored(fake, a), moveStored(fake, b))
	}
}

// S7: another spelling of a queued GitHub card is the same card, and the entry
// of another repository holds back none.
func TestTrackerMoveQueuedPlace(t *testing.T) {
	noTerminal(t)
	pluginPath(t, "qrtx-tracker-github")
	gh := ghfake.New("o/r")
	t.Cleanup(gh.Close)
	other := ghfake.New("o/r2")
	t.Cleanup(other.Close)
	down := false
	target, _ := url.Parse(gh.URL)
	forward := httputil.NewSingleHostReverseProxy(target)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if down && r.Method != "GET" {
			w.WriteHeader(500)
			return
		}
		forward.ServeHTTP(w, r)
	}))
	t.Cleanup(proxy.Close)
	root := t.TempDir()
	t.Setenv(qrtx.EnvRepo, root)
	u, _ := url.Parse(proxy.URL)
	o, _ := url.Parse(other.URL)
	creds := filepath.Join(t.TempDir(), "credentials.yaml")
	_ = os.WriteFile(creds, []byte(fmt.Sprintf("hosts:\n  %s: {token_env: T_GH, scopes: [o/r]}\n  %s: {token_env: T_GH, scopes: [o/r2]}\n", u.Host, o.Host)), 0o600)
	t.Setenv("QRTX_CREDENTIALS", creds)
	t.Setenv("T_GH", "tok")
	config := func(repo, api string) {
		_ = os.WriteFile(filepath.Join(root, ".sdd.yaml"), []byte(fmt.Sprintf("tracker:\n  backend: github\n  config: {repo: %s, api_url: %q}\n", repo, api)), 0o644)
	}
	config("o/r", proxy.URL)
	card := addIssue(t, "card")
	down = true
	mustRun(t, "tracker", "start", card, "queued-work")
	down = false
	alias := strings.Replace(card, ":", ":0", 1)
	if alias == card {
		alias = "0" + card
	}
	// The drain of this command would resend the entry, so keep writes down.
	down = true
	if _, _, err := run(t, "tracker", "move", alias, "--to", "completed"); err == nil || !strings.Contains(err.Error(), "outbox") {
		t.Fatalf("%s: %v", alias, err)
	}
	config("o/r2", other.URL)
	next := addIssue(t, "card")
	if _, errOut, err := run(t, "tracker", "move", next, "--to", "completed"); err != nil {
		t.Fatalf("%v\n%s", err, errOut)
	}
}

// S9: a write that fails but changed the card counts as moved and says so.
func TestTrackerMoveWarns(t *testing.T) {
	fake := kaneoRepo(t, 30)
	a := fake.AddTask("to-do", "card", "").ID
	fake.Mu.Lock()
	fake.Fault = func(w http.ResponseWriter, r *http.Request) bool {
		if r.Method != "PUT" {
			return false
		}
		fake.Tasks[0].Status = "done"
		w.WriteHeader(400)
		return true
	}
	fake.Mu.Unlock()
	out, errOut := mustRun(t, "tracker", "move", "kaneo:"+a, "--to", "completed")
	if !strings.Contains(out, "To Do -> Done") || !strings.Contains(errOut, "the write reported an error") {
		t.Fatalf("%s%s", out, errOut)
	}
}

// S8: a status the board lacks lists the ones it has.
func TestTrackerMoveUnknownStatus(t *testing.T) {
	fake := kaneoRepo(t, 30)
	a := fake.AddTask("to-do", "card", "").ID
	_, errOut, err := run(t, "tracker", "move", "kaneo:"+a, "--to", "Nowhere")
	if err == nil || !strings.Contains(errOut, "allowed: planned, to-do, in-progress, in-review, done, archived") {
		t.Fatalf("%v\n%s", err, errOut)
	}
	if moveStored(fake, a) != "to-do" {
		t.Fatalf("stored %q", moveStored(fake, a))
	}
}

// S9, S11: a write that fails or is not stored fails that card only.
func TestTrackerMoveFailedWrite(t *testing.T) {
	for name, code := range map[string]int{"refused": 400, "ignored": 200} {
		t.Run(name, func(t *testing.T) {
			fake := kaneoRepo(t, 30)
			a := fake.AddTask("to-do", "first", "").ID
			b := fake.AddTask("to-do", "second", "").ID
			moveFault(fake, b, code)
			out, errOut, err := run(t, "tracker", "move", "kaneo:"+a, "kaneo:"+b, "--to", "In Progress")
			if err == nil || !strings.Contains(out, "kaneo:"+a+" To Do -> In Progress") || strings.Contains(out, b) {
				t.Fatalf("%v\n%s%s", err, out, errOut)
			}
			if !strings.Contains(errOut, "kaneo:"+b+": ") || !strings.Contains(errOut, "it reads back as To Do") {
				t.Fatalf("stderr:\n%s", errOut)
			}
			if moveStored(fake, a) != "in-progress" || moveStored(fake, b) != "to-do" {
				t.Fatalf("stored %q and %q", moveStored(fake, a), moveStored(fake, b))
			}
		})
	}
}

// S9: a card that cannot be read after the write has an unknown outcome.
func TestTrackerMoveUnknownOutcome(t *testing.T) {
	fake := kaneoRepo(t, 30)
	a := fake.AddTask("to-do", "card", "").ID
	down := false
	fake.Mu.Lock()
	fake.Fault = func(w http.ResponseWriter, r *http.Request) bool {
		down = down || r.Method == "PUT"
		if down {
			w.WriteHeader(400)
		}
		return down
	}
	fake.Mu.Unlock()
	out, errOut, err := run(t, "tracker", "move", "kaneo:"+a, "--to", "In Progress")
	if err == nil || out != "" || !strings.Contains(errOut, "kaneo:"+a+": outcome unknown") {
		t.Fatalf("%v\n%s%s", err, out, errOut)
	}
}

// S10: a move back keeps the assignee and says next will skip the card.
func TestTrackerMoveAssigned(t *testing.T) {
	fake := kaneoRepo(t, 30)
	a := fake.AddTask("in-progress", "card", "").ID
	fake.Mu.Lock()
	user, name := "u1", "Ada"
	for _, task := range fake.Tasks {
		task.UserID, task.AssigneeID, task.AssigneeName = &user, &user, &name
	}
	fake.Mu.Unlock()
	for _, to := range []string{"planned", "unstarted"} {
		_, errOut := mustRun(t, "tracker", "move", "kaneo:"+a, "--to", to)
		if !strings.Contains(errOut, "tracker unassign kaneo:"+a) {
			t.Fatalf("%s: %q", to, errOut)
		}
	}
	fake.Mu.Lock()
	defer fake.Mu.Unlock()
	if got := fake.Tasks[0].UserID; got == nil || *got != "u1" {
		t.Fatalf("assignee: %v", got)
	}
}
