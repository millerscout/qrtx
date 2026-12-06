package fakeapi

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A response shows the card as the request left it, even when another request
// renames the card before the response is sent.
func TestResponseSnapshot(t *testing.T) {
	s := New("key")
	defer s.Close()
	list := s.AddList("active", "Todo")
	s.Mu.Lock()
	s.StallCreate = time.Second
	s.Mu.Unlock()

	send := func(method, path, body string) (string, error) {
		req, err := http.NewRequest(method, s.URL+path, strings.NewReader(body))
		if err != nil {
			return "", err
		}
		req.Header.Set("X-Api-Key", "key")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return "", err
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err == nil && res.StatusCode != http.StatusOK {
			t.Errorf("%s %s: %d %s", method, path, res.StatusCode, b)
		}
		return string(b), err
	}

	created := make(chan string, 1)
	go func() {
		out, err := send("POST", "/api/lists/"+list.ID+"/cards", `{"type":"project","position":1,"name":"before"}`)
		if err != nil {
			t.Error(err)
		}
		created <- out
	}()
	for start := time.Now(); s.CountCards() == 0; time.Sleep(time.Millisecond) {
		if time.Since(start) > 5*time.Second {
			t.Fatal("create never stored the card")
		}
	}
	s.Mu.Lock()
	id := s.Cards[0].ID
	s.Mu.Unlock()
	if _, err := send("PATCH", "/api/cards/"+id, `{"name":"after"}`); err != nil {
		t.Fatal(err)
	}
	if len(created) != 0 {
		t.Fatal("the create answered before the rename; the stall is too short")
	}
	if out := <-created; !strings.Contains(out, `"name":"before"`) {
		t.Fatalf("create response: %s", out)
	}
}
