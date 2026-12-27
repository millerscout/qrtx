package qrtx

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The test binary doubles as two helpers, chosen by the name it runs under:
//
//	qrtx-tracker-fake  a tracker plugin whose behaviour comes from files
//	sdd-child         a qrtx process the outbox tests can kill
func runTestHelper() bool {
	switch filepath.Base(os.Args[0]) {
	case "qrtx-tracker-fake":
		os.Exit(fakeTrackerMain())
	case "sdd-child":
		os.Exit(childMain())
	case "fake-helper":
		os.Exit(fakeHelperMain())
	}
	return false
}

type fakeState struct {
	Issues   []Issue        `json:"issues"`
	Comments map[string]int `json:"comments"`
}

func fakeDir() string { return os.Getenv("QRTX_FAKE_DIR") }

func fakeMode() string {
	b, _ := os.ReadFile(filepath.Join(fakeDir(), "mode"))
	return strings.TrimSpace(string(b))
}

// fakePlace is the scope the running fake plugin's config names ("" for a
// config without one, which behaves as a plugin that has no places).
var fakePlace string

func stateFile(place string) string {
	if place == "" {
		return "state.json"
	}
	return "state-" + strings.NewReplacer("/", "_", ":", "_").Replace(place) + ".json"
}

func loadFake() fakeState {
	var s fakeState
	b, _ := os.ReadFile(filepath.Join(fakeDir(), stateFile(fakePlace)))
	_ = json.Unmarshal(b, &s)
	if s.Comments == nil {
		s.Comments = map[string]int{}
	}
	return s
}

func saveFake(s fakeState) {
	b, _ := json.Marshal(s)
	_ = os.WriteFile(filepath.Join(fakeDir(), stateFile(fakePlace)), b, 0o644)
}

func fakeReply(result any, errCode string) int {
	if errCode != "" {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"error": map[string]string{"code": errCode, "message": "fake " + errCode}})
		return 1
	}
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"result": result})
	return 0
}

func fakeTrackerMain() int {
	raw, _ := io.ReadAll(os.Stdin)
	var req struct {
		Op         string          `json:"op"`
		Args       json.RawMessage `json:"args"`
		Credential json.RawMessage `json:"credential"`
		Config     struct {
			Scope     string `json:"scope"`
			Parent    bool   `json:"parent"`
			Broken    bool   `json:"broken"`
			Project   string `json:"project"`
			Workspace string `json:"workspace"`
		} `json:"config"`
	}
	_ = json.Unmarshal(raw, &req)
	fakePlace = req.Config.Scope
	if fakePlace == "" {
		fakePlace = req.Config.Project
	}
	if p, err := os.OpenFile(filepath.Join(fakeDir(), "places"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintln(p, req.Op+" "+fakePlace)
		p.Close()
	}
	// The credential core sent, if any, is recorded per op (and reported on the
	// whole by the "cred-code" file in "credmode" tests).
	if len(req.Credential) > 0 {
		_ = os.WriteFile(filepath.Join(fakeDir(), "cred-"+req.Op), req.Credential, 0o644)
	}
	if b, err := os.ReadFile(filepath.Join(fakeDir(), "cred-fail")); err == nil && len(req.Credential) > 0 {
		// A "cred-fail" file makes the fake report an expired credential: its
		// content is how many calls fail before the plugin accepts one.
		n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		if n > 0 {
			_ = os.WriteFile(filepath.Join(fakeDir(), "cred-fail"), []byte(strconv.Itoa(n-1)), 0o644)
			_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"error": map[string]any{"code": ErrCodeAuth, "message": "credential expired", "retry_credential": true}})
			return 1
		}
	}
	// A "cred-auth" file makes the fake refuse any credential with a plain auth
	// error (no retry_credential), as a plugin that does not send it would.
	if _, err := os.Stat(filepath.Join(fakeDir(), "cred-auth")); err == nil && len(req.Credential) > 0 {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"error": map[string]any{"code": ErrCodeAuth, "message": "credential refused"}})
		return 1
	}
	// An "echo-cred" file makes the fake put the credential it received in its
	// error message, as a careless plugin would.
	if _, err := os.Stat(filepath.Join(fakeDir(), "echo-cred")); err == nil && len(req.Credential) > 0 {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"error": map[string]any{"code": ErrCodeInvalid, "message": "bad request, credential was " + string(req.Credential)}})
		return 1
	}
	f, _ := os.OpenFile(filepath.Join(fakeDir(), "log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	fmt.Fprintln(f, req.Op)
	f.Close()
	mode := fakeMode()
	_ = os.WriteFile(filepath.Join(fakeDir(), "deadline"), []byte(os.Getenv("QRTX_TRACKER_DEADLINE")), 0o644)
	if req.Config.Broken {
		return fakeReply(nil, ErrCodeInvalid)
	}
	// A "bound" file lists the places the credentials cover; like the released
	// plugins, the fake then refuses every op elsewhere, capabilities included.
	if b, err := os.ReadFile(filepath.Join(fakeDir(), "bound")); err == nil && !containsString(strings.Fields(string(b)), fakePlace) {
		return fakeReply(nil, ErrCodeAuth)
	}
	// "gone" is a project that was deleted: every op on it says so.
	if mode == "gone" && req.Op != OpCapabilities {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"error": map[string]any{"code": ErrCodeNotFound, "message": "project " + fakePlace + " was not found"}})
		return 1
	}
	switch mode {
	case "down":
		return fakeReply(nil, ErrCodeUnavailable)
	case "auth":
		return fakeReply(nil, ErrCodeAuth)
	case "nonjson":
		fmt.Println("hello, not json")
		return 0
	case "sleep":
		time.Sleep(10 * time.Second)
	case "stall":
		// A plugin whose request hangs until its own deadline, then reports.
		if d, err := time.Parse(time.RFC3339Nano, os.Getenv("QRTX_TRACKER_DEADLINE")); err == nil {
			time.Sleep(time.Until(d))
		}
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"error": map[string]any{"code": ErrCodeUnavailable, "message": "GET /issues: context deadline exceeded"}})
		return 0
	}
	if req.Op == OpCapabilities {
		caps := TrackerCaps{Protocols: []string{AdapterProtocol}, Ops: []string{OpCapabilities, OpListIssues, OpGetIssue, OpCreateIssue, OpUpdateIssue, OpTransitionIssue, OpComment}}
		caps.Scope, caps.Parent = fakePlace, req.Config.Parent
		// "host", "cred-scope" and "schemes" files make the fake report the
		// credential fields new plugins do.
		for name, dst := range map[string]*string{"host": &caps.Host, "cred-scope": &caps.CredScope} {
			if b, err := os.ReadFile(filepath.Join(fakeDir(), name)); err == nil {
				*dst = strings.TrimSpace(string(b))
			}
		}
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "schemes")); err == nil {
			caps.AuthSchemes = strings.Fields(string(b))
		}
		// An "assign" file makes the fake declare assign support; an
		// "assign-error" file holds the code a set_assignee update fails with.
		_, noAssign := os.Stat(filepath.Join(fakeDir(), "assign"))
		caps.Assign = noAssign == nil
		// With a workspace the credential is scoped to it, and the fake can
		// ensure places unless "noensure" mode plays an older plugin.
		if w := req.Config.Workspace; w != "" {
			if caps.CredScope == "" {
				caps.CredScope = w
			}
			if mode != "noensure" {
				caps.Ops = append(caps.Ops, OpEnsurePlace)
			}
		}
		if mode == "v2" {
			caps.Protocols = []string{"sdd.adapter/v2"}
		}
		if mode == "nocomment" {
			caps.Ops = []string{OpCapabilities, OpListIssues, OpGetIssue, OpCreateIssue, OpUpdateIssue, OpTransitionIssue}
		}
		if mode == "nolist" {
			caps.Ops = []string{OpCapabilities, OpGetIssue, OpCreateIssue, OpUpdateIssue, OpTransitionIssue, OpComment}
		}
		return fakeReply(caps, "")
	}
	s := loadFake()
	find := func(id string) int {
		for i, is := range s.Issues {
			if is.ID == id {
				return i
			}
		}
		return -1
	}
	var a map[string]json.RawMessage
	_ = json.Unmarshal(req.Args, &a)
	str := func(k string) string { var v string; _ = json.Unmarshal(a[k], &v); return v }
	switch req.Op {
	case OpEnsurePlace:
		var in EnsurePlaceArgs
		_ = json.Unmarshal(req.Args, &in)
		made := map[string]string{}
		file := filepath.Join(fakeDir(), "projects.json")
		b, _ := os.ReadFile(file)
		_ = json.Unmarshal(b, &made)
		key := in.Parent + "/" + in.Name
		if made[key] == "" {
			made[key] = fmt.Sprintf("p%d", len(made)+1)
			b, _ = json.Marshal(made)
			_ = os.WriteFile(file, b, 0o644)
		}
		return fakeReply(Place{ID: made[key], Label: in.Name}, "")
	case OpListIssues:
		if mode == "endless" {
			// A listing that never ends: every page has a next cursor.
			return fakeReply(map[string]any{"issues": []Issue{}, "cursor": "more"}, "")
		}
		// A "by-category" file makes the listing honor the category filter.
		if _, err := os.Stat(filepath.Join(fakeDir(), "by-category")); err == nil {
			var f IssueFilter
			_ = json.Unmarshal(a["filter"], &f)
			kept := []Issue{}
			for _, is := range s.Issues {
				if len(f.Categories) == 0 || containsString(f.Categories, is.Status.Category) {
					kept = append(kept, is)
				}
			}
			return fakeReply(map[string]any{"issues": kept}, "")
		}
		// A "paged" file makes the listing return one issue per page.
		if _, err := os.Stat(filepath.Join(fakeDir(), "paged")); err == nil && len(s.Issues) > 0 {
			var f IssueFilter
			_ = json.Unmarshal(a["filter"], &f)
			n, _ := strconv.Atoi(f.Cursor)
			next := ""
			if n+1 < len(s.Issues) {
				next = strconv.Itoa(n + 1)
			}
			return fakeReply(map[string]any{"issues": s.Issues[n : n+1], "cursor": next}, "")
		}
		return fakeReply(map[string]any{"issues": s.Issues}, "")
	case OpGetIssue:
		i := find(str("id"))
		if i < 0 {
			return fakeReply(nil, ErrCodeNotFound)
		}
		// A "get-status" file is the status the card has moved to since it was
		// listed.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "get-status")); err == nil {
			s.Issues[i].Status.Name = strings.TrimSpace(string(b))
		}
		return fakeReply(s.Issues[i], "")
	case OpCreateIssue:
		var in CreateIssueInput
		_ = json.Unmarshal(req.Args, &in)
		// With a "honorfresh" file the fake skips its lookup for a fresh
		// client_ref, as the real providers do.
		_, honor := os.Stat(filepath.Join(fakeDir(), "honorfresh"))
		for _, is := range s.Issues {
			if mode != "nodedupe" && in.ClientRef != "" && is.ClientRef == in.ClientRef && !(honor == nil && in.Fresh) {
				return fakeReply(is, "")
			}
		}
		cat := in.Category
		if cat == "" {
			cat = CategoryBacklog
		}
		is := Issue{ID: fmt.Sprintf("F-%d", len(s.Issues)+1), Title: in.Title, Description: in.Description, Status: IssueStatus{Category: cat}, Refs: in.Refs, ClientRef: in.ClientRef, Priority: in.Priority, Labels: in.Labels, Parent: in.Parent}
		s.Issues = append(s.Issues, is)
		saveFake(s)
		// A "lose" file holding N makes the N-th stored issue's answer get
		// lost: the issue is stored, the caller sees unavailable.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "lose")); err == nil && strings.TrimSpace(string(b)) == fmt.Sprint(len(s.Issues)) {
			return fakeReply(nil, ErrCodeUnavailable)
		}
		if mode == "block" {
			_ = os.WriteFile(filepath.Join(fakeDir(), "signal"), []byte("created"), 0o644)
			time.Sleep(time.Minute)
		}
		return fakeReply(is, "")
	case OpUpdateIssue:
		i := find(str("id"))
		if i < 0 {
			return fakeReply(nil, ErrCodeNotFound)
		}
		var refs []SDDRef
		_ = json.Unmarshal(a["add_sdd"], &refs)
		s.Issues[i].AddRefs(refs)
		if mode != "droplinks" {
			var add, rm []IssueLink
			_ = json.Unmarshal(a["add_links"], &add)
			_ = json.Unmarshal(a["remove_links"], &rm)
			s.Issues[i].AddLinks(add)
			s.Issues[i].RemoveLinks(rm)
			var pr *int
			if json.Unmarshal(a["priority"], &pr) == nil {
				s.Issues[i].SetPriority(pr)
			}
		}
		if raw, ok := a["set_parent"]; ok {
			_ = json.Unmarshal(raw, &s.Issues[i].Parent)
		}
		if raw, ok := a["set_assignee"]; ok {
			if code, err := os.ReadFile(filepath.Join(fakeDir(), "assign-error")); err == nil {
				return fakeReply(nil, strings.TrimSpace(string(code)))
			}
			var id string
			_ = json.Unmarshal(raw, &id)
			// An "assign-ignore" file makes the fake answer without storing it.
			if _, err := os.Stat(filepath.Join(fakeDir(), "assign-ignore")); err == nil {
				return fakeReply(s.Issues[i], "")
			}
			s.Issues[i].Assignee, s.Issues[i].AssigneeIDs = "", nil
			if id != "" {
				s.Issues[i].Assignee, s.Issues[i].AssigneeIDs = "user "+id, []string{id}
			}
		}
		if t := str("title"); t != "" {
			s.Issues[i].Title = t
		}
		if raw, ok := a["labels"]; ok {
			_ = json.Unmarshal(raw, &s.Issues[i].Labels)
		}
		saveFake(s)
		return fakeReply(s.Issues[i], "")
	case OpTransitionIssue:
		i := find(str("id"))
		if i < 0 {
			return fakeReply(nil, ErrCodeNotFound)
		}
		// "badstatus" is a board that has no column for the requested status.
		if mode == "badstatus" && str("native") != "" {
			return fakeReply(nil, ErrCodeInvalidTransition)
		}
		// A "transition-down" file fails the write while reads still work.
		if _, err := os.Stat(filepath.Join(fakeDir(), "transition-down")); err == nil {
			return fakeReply(nil, ErrCodeUnavailable)
		}
		s.Issues[i].Status = IssueStatus{Name: str("native"), Category: str("category")}
		saveFake(s)
		return fakeReply(s.Issues[i], "")
	case OpComment:
		s.Comments[str("id")]++
		saveFake(s)
		return fakeReply(map[string]any{}, "")
	}
	return fakeReply(nil, ErrCodeUnsupported)
}

// childMain runs `from-deferred` for the outbox crash test.
func childMain() int {
	root := os.Getenv(EnvRepo)
	t, err := OpenTracker(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if _, err := QueueDeferredIssues(root, t, os.Getenv("QRTX_CHILD_SLUG")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	DrainOutbox(root, t)
	return 0
}

// installHelper links the test binary into a temp bin dir under name and
// puts that dir first on PATH.
func installHelper(t *testing.T, names ...string) string {
	t.Helper()
	bin := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	skipOnWindows(t, "test-binary plugins via symlinks")
	for _, n := range names {
		if err := os.Symlink(exe, filepath.Join(bin, n)); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return bin
}

// fakeRepo is a repo whose .sdd.yaml selects the fake plugin.
func fakeRepo(t *testing.T, extraYAML string) (root, dir string) {
	t.Helper()
	root = t.TempDir()
	dir = t.TempDir()
	t.Setenv("QRTX_FAKE_DIR", dir)
	installHelper(t, "qrtx-tracker-fake", "sdd-child")
	if err := os.WriteFile(filepath.Join(root, RepoConfigFile), []byte("tracker:\n  backend: fake\n  timeout: 2\n"+extraYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, dir
}

// resetTokenCache forgets every reused credential, now and when the test ends.
func resetTokenCache(t *testing.T) {
	t.Helper()
	clear := func() {
		tokenMu.Lock()
		tokenCache = map[string]cachedToken{}
		tokenMu.Unlock()
	}
	clear()
	t.Cleanup(clear)
}

func setFakeMode(t *testing.T, dir, mode string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "mode"), []byte(mode), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fakeLog(dir string) []string {
	b, _ := os.ReadFile(filepath.Join(dir, "log"))
	return strings.Fields(string(b))
}

func seedFake(t *testing.T, dir string, issues ...Issue) {
	t.Helper()
	saveFake(fakeState{Issues: issues})
}

// skipOnWindows skips a test that needs a Unix-only feature.
func skipOnWindows(t testing.TB, feature string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skipf("windows: needs %s", feature)
	}
}
