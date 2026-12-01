package fakeapi_test

import (
	"net/http"
	"testing"

	"github.com/millerscout/qrtx/providers/kaneo/fakeapi"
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
