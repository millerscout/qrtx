package kaneo_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

// Reads sent together fail with the error reading them in turn would have met,
// and one read's 403 keeps its permission while a sibling succeeds after it.
func TestReadsTogether(t *testing.T) {
	fake := fakeapi.New("key-1")
	t.Cleanup(fake.Close)
	made := must(t)(bind(t, fake, "").CreateIssue(tracker.CreateIssueInput{Title: "a", ClientRef: "c1", Fresh: true}))

	// The proxy answers the refused paths itself and holds back the relations
	// read, so that it ends after the refused ones.
	target, err := url.Parse(fake.URL)
	if err != nil {
		t.Fatal(err)
	}
	forward := httputil.NewSingleHostReverseProxy(target)
	refused := map[string]string{}
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for part, permission := range refused {
			if strings.HasPrefix(r.URL.Path, part) {
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]any{"message": "Insufficient permissions", "missingPermissions": []string{permission}})
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/api/task-relation/") {
			time.Sleep(100 * time.Millisecond)
		}
		forward.ServeHTTP(w, r)
	}))
	t.Cleanup(proxy.Close)
	p := bind(t, &fakeapi.Server{Server: proxy, ProjectID: fake.ProjectID}, "")

	refusedWith := func(err error, permission string) {
		t.Helper()
		want := fmt.Sprintf("(missing permission %s)", permission)
		if code(err) != tracker.ErrCodeAuth || !strings.Contains(err.Error(), want) {
			t.Fatalf("got %v, want %s", err, want)
		}
	}

	refused["/api/label/task/"] = "label:read"
	refused["/api/column/"] = "column:read"
	_, err = p.GetIssue(made.ID)
	refusedWith(err, "label:read")

	delete(refused, "/api/label/task/")
	_, err = p.GetIssue(made.ID)
	refusedWith(err, "column:read")

	delete(refused, "/api/column/")
	refused["/api/custom-field/project/"] = "field:read"
	refused["/api/task/tasks/"] = "task:read"
	_, _, err = p.ListIssuesPage(tracker.IssueFilter{})
	refusedWith(err, "field:read")

	clear(refused)
	if is := must(t)(p.GetIssue(made.ID)); is.Title != "a" {
		t.Fatalf("after the refusals: %+v", is)
	}
	if _, err := p.GetIssue("nosuchtask"); code(err) != tracker.ErrCodeNotFound {
		t.Fatalf("missing task: %v", err)
	}
}
