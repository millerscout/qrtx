package qrtx

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeOrcaSocket answers one request per connection with a keep-alive line
// and then answer, and records the requests.
func fakeOrcaSocket(t *testing.T, answer string) (path string, requests chan map[string]any) {
	t.Helper()
	// A unix socket path is limited to about 100 bytes, and t.TempDir is long.
	dir, err := os.MkdirTemp("", "os")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path = filepath.Join(dir, "s")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("no unix sockets here: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() })
	requests = make(chan map[string]any, 4)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadBytes('\n')
			var req map[string]any
			_ = json.Unmarshal(line, &req)
			requests <- req
			_, _ = c.Write([]byte("{\"_keepalive\":true}\n" + strings.ReplaceAll(answer, "ID", req["id"].(string)) + "\n"))
			_ = c.Close()
		}
	}()
	return path, requests
}

func closeSelfFixture(t *testing.T, socket, listed string) *time.Duration {
	t.Helper()
	data := t.TempDir()
	if socket != "" {
		b, _ := json.Marshal(map[string]any{"authToken": "secret-token", "transports": []map[string]string{{"kind": "unix", "endpoint": socket}}})
		writeAt(t, filepath.Join(data, orcaRuntimeFile), string(b))
	}
	t.Setenv(orcaUserDataEnv, data)
	t.Setenv(orcaSessionEnv, "root-chat")
	newFakeOrca(t, t.TempDir())
	s := &scriptOrca{lists: [][]map[string]string{{{"orcaSessionId": listed, "kind": "chat"}}}}
	var slept time.Duration
	pOrca, pSleep := chainOrca, closeSelfSleep
	chainOrca = s.run
	closeSelfSleep = func(d time.Duration) { slept += d }
	t.Cleanup(func() { chainOrca, closeSelfSleep = pOrca, pSleep })
	return &slept
}

// S17, S5.
func TestCloseSelf(t *testing.T) {
	const okAnswer = `{"id":"ID","ok":true,"result":{"ok":true}}`
	t.Run("S17 waits and then closes its own chat", func(t *testing.T) {
		socket, requests := fakeOrcaSocket(t, okAnswer)
		slept := closeSelfFixture(t, socket, "root-chat")
		var out strings.Builder
		CloseSelfHandedOff(&out)
		req := <-requests
		params, _ := req["params"].(map[string]any)
		if req["method"] != "agentSession.close" || req["authToken"] != "secret-token" || params["sessionId"] != "root-chat" {
			t.Fatalf("request %v", req)
		}
		if *slept != closeSelfDelay || !strings.Contains(out.String(), "closed;") || strings.Contains(out.String(), "secret-token") {
			t.Fatalf("slept %s, output %q", *slept, out.String())
		}
	})
	t.Run("S5 refuses an id that is not a listed chat", func(t *testing.T) {
		socket, requests := fakeOrcaSocket(t, okAnswer)
		closeSelfFixture(t, socket, "another-chat")
		var out strings.Builder
		CloseSelfHandedOff(&out)
		if len(requests) != 0 || !strings.Contains(out.String(), "stays open") {
			t.Fatalf("%d requests, output %q", len(requests), out.String())
		}
	})
}

// finish-before-close S1, S2.
func TestCloseSelfChange(t *testing.T) {
	const okAnswer = `{"id":"ID","ok":true,"result":{"ok":true}}`
	work := mergedRepo(t)
	writeAt(t, changeFilePath(work, "demo"), "demo\n")
	socket, requests := fakeOrcaSocket(t, okAnswer)
	closeSelfFixture(t, socket, "root-chat")
	var out strings.Builder
	CloseSelfChange(work, "demo", &out)
	if len(requests) != 0 || out.String() != "close-self: demo is not archived: run /sdd-archive demo; this chat stays open\n" {
		t.Fatalf("%d requests, output %q", len(requests), out.String())
	}

	if err := os.RemoveAll(changeDir(work, "demo")); err != nil {
		t.Fatal(err)
	}
	writeAt(t, filepath.Join(work, mergedFolder, changeFileName), "demo\n")
	mergedCommit(t, work, "archive")
	gitT(t, work, "push", "origin", "HEAD:main")
	writeAt(t, filepath.Join(work, "README.md"), "uncommitted\n")
	out.Reset()
	CloseSelfChange(work, "demo", &out)
	if len(requests) != 1 || !strings.Contains(out.String(), "closed;") {
		t.Fatalf("%d requests, output %q", len(requests), out.String())
	}
}

// The method is internal to Orca: where the app is installed, it must still
// name it.
func TestCloseSelfMethodInApp(t *testing.T) {
	b, err := os.ReadFile("/Applications/Orca.app/Contents/Resources/app.asar")
	if err != nil {
		t.Skip("no Orca app bundle here")
	}
	if !bytes.Contains(b, []byte(orcaCloseMethod)) {
		t.Errorf("the installed Orca no longer names %s", orcaCloseMethod)
	}
}

// S18: each missing piece or error is one line and the chat stays open.
func TestCloseSelfStaysOpen(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone.sock")
	refused, _ := fakeOrcaSocket(t, `{"id":"ID","ok":false,"error":{"message":"unknown method"}}`)
	for name, socket := range map[string]string{"no runtime file": "", "no socket": gone, "method refused": refused} {
		t.Run(name, func(t *testing.T) {
			closeSelfFixture(t, socket, "root-chat")
			var out strings.Builder
			CloseSelfHandedOff(&out)
			last := strings.Split(strings.TrimSpace(out.String()), "\n")
			if got := last[len(last)-1]; !strings.HasSuffix(got, "this chat stays open") {
				t.Fatalf("output %q", out.String())
			}
		})
	}
}
