package fakeapi_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/millerscout/qrtx/src/qrtx-tracker-kaneo/provider/fakeapi"
)

func TestFakeAuthAndUnknownRoutes(t *testing.T) {
	s := fakeapi.New("k")
	defer s.Close()
	task := s.AddTask("planned", "a", "")
	for _, tc := range []struct {
		method, path, key string
		want              int
	}{
		{"GET", "/api/column/" + s.ProjectID, "k", 200},
		{"GET", "/api/column/" + s.ProjectID, "bad", 401},
		{"PATCH", "/api/task/" + task.ID, "k", 404},
	} {
		r, _ := http.NewRequest(tc.method, s.URL+tc.path, nil)
		r.Header.Set("Authorization", "Bearer "+tc.key)
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("%s %s: %d want %d", tc.method, tc.path, resp.StatusCode, tc.want)
		}
	}
}

func TestFakeRelations(t *testing.T) {
	s := fakeapi.New("k")
	defer s.Close()
	a, b := s.AddTask("to-do", "a", "").ID, s.AddTask("to-do", "b", "").ID
	s.AddRelation(a, s.AddForeignTask("c").ID, "blocks")
	call := func(method, path, body string) (int, string) {
		r, _ := http.NewRequest(method, s.URL+path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer k")
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		got, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(got)
	}
	post := func(src, dst string) int {
		code, _ := call("POST", "/api/task-relation", fmt.Sprintf(`{"sourceTaskId":%q,"targetTaskId":%q,"relationType":"blocks"}`, src, dst))
		return code
	}
	if first, again, reverse := post(a, b), post(a, b), post(b, a); first != 200 || again != 409 || reverse != 409 {
		t.Fatalf("create %d %d %d", first, again, reverse)
	}
	if _, got := call("GET", "/api/task-relation/project/"+s.ProjectID, ""); strings.Count(got, "sourceTaskId") != 1 {
		t.Fatalf("project relations %s", got)
	}
}
