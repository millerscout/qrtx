package telemetry

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// freePort returns a loopback port nothing listens on.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// serveStore enables a store on a free port and runs the receiver on it. The
// returned channel yields Serve's result once the receiver has exited.
func serveStore(t *testing.T) (dir string, port int, done chan error) {
	t.Helper()
	dir = t.TempDir()
	port = freePort(t)
	if err := saveState(dir, State{Port: port, Token: "tok", Installs: map[string]Install{"s": {}}}); err != nil {
		t.Fatal(err)
	}
	done = make(chan error, 1)
	go func() { done <- Serve(dir) }()
	for deadline := time.Now().Add(3 * time.Second); probe(dir, port) != Running; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("receiver did not start")
		}
	}
	return dir, port, done
}

// S1: the reply to an authorized shutdown is delivered before the receiver
// closes its connection.
func TestStopRepeated(t *testing.T) {
	for i := 0; i < 200; i++ {
		dir, port, done := serveStore(t)
		stopped, err := Stop(dir)
		if err != nil || !stopped {
			t.Fatalf("run %d: stopped %v err %v", i, stopped, err)
		}
		if got := probe(dir, port); got != Stopped {
			t.Fatalf("run %d: receiver %s after stop", i, got)
		}
		if err := <-done; err != nil {
			t.Fatalf("run %d: serve: %v", i, err)
		}
	}
}

// fakeReceiver answers /healthz as the store's receiver and hands /shutdown to
// shutdown. The listener closes with the test.
func fakeReceiver(t *testing.T, shutdown http.HandlerFunc) (dir string, port int, stop func()) {
	t.Helper()
	dir = t.TempDir()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port = l.Addr().(*net.TCPAddr).Port
	if err := saveState(dir, State{Port: port, Token: "tok", Installs: map[string]Install{"s": {}}}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(health{serviceName, dir})
	})
	mux.HandleFunc("POST /shutdown", shutdown)
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(l) }()
	stop = func() { _ = srv.Close() }
	t.Cleanup(stop)
	return dir, port, stop
}

// S2: a connection that ends without a reply, after the request was sent, is
// not an error while the receiver goes away.
func TestStopDroppedReply(t *testing.T) {
	var stop func()
	dir, _, stopFn := fakeReceiver(t, func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		_ = conn.Close()
		go stop()
	})
	stop = stopFn
	stopped, err := Stop(dir)
	if err != nil || !stopped {
		t.Fatalf("stopped %v err %v", stopped, err)
	}
}

// S3: a request without the stored token is refused and the receiver stays.
func TestStopWrongToken(t *testing.T) {
	dir, port, done := serveStore(t)
	req, err := http.NewRequest(http.MethodPost, "http://"+address(port)+"/shutdown", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(tokenHeader, "wrong")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d", res.StatusCode)
	}
	if got := probe(dir, port); got != Running {
		t.Fatalf("receiver %s after a refused request", got)
	}
	if stopped, err := Stop(dir); err != nil || !stopped {
		t.Fatalf("stopped %v err %v", stopped, err)
	}
	<-done
}

// S4: an accepted request that does not stop the receiver is reported.
func TestStopStillRunning(t *testing.T) {
	old := startWait
	startWait = 300 * time.Millisecond
	t.Cleanup(func() { startWait = old })
	dir, _, _ := fakeReceiver(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	stopped, err := Stop(dir)
	if stopped || err == nil || !strings.Contains(err.Error(), "still running") {
		t.Fatalf("stopped %v err %v", stopped, err)
	}
}

// S5: a receiver that is closing can still accept a connection and reset it,
// which probe reports as a foreign listener; Stop waits for the port to free
// up instead of reporting the stop on that answer.
func TestStopWaitsOutClosingListener(t *testing.T) {
	dir := t.TempDir()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	if err := saveState(dir, State{Port: port, Token: "tok", Installs: map[string]Install{"s": {}}}); err != nil {
		t.Fatal(err)
	}
	// The listener stays bound the whole time, so there is no moment when the
	// port is free before the closing window: after the shutdown request it
	// accepts each connection and drops it for 400ms, then closes.
	gl := &closingListener{Listener: l}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(health{serviceName, dir})
	})
	mux.HandleFunc("POST /shutdown", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		gl.closing.Store(true)
		go func() {
			time.Sleep(400 * time.Millisecond)
			_ = l.Close()
		}()
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(gl) }()
	t.Cleanup(func() { _ = srv.Close() })
	stopped, err := Stop(dir)
	if err != nil || !stopped {
		t.Fatalf("stopped %v err %v", stopped, err)
	}
	if got := probe(dir, port); got != Stopped {
		t.Fatalf("receiver %s after Stop returned", got)
	}
}

// S6: Serve does not return while Shutdown is still waiting for a request that
// is in flight, so the process cannot exit under it.
func TestServeWaitsForShutdown(t *testing.T) {
	old := shutdownGrace
	shutdownGrace = 600 * time.Millisecond
	t.Cleanup(func() { shutdownGrace = old })
	dir, port, done := serveStore(t)
	conn, err := net.Dial("tcp", address(port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// A request whose header never ends stays in flight until the grace is over.
	if _, err := conn.Write([]byte("GET /healthz HTTP/1.1\r\nHost: 127.0.0.1\r\n")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if stopped, err := Stop(dir); err != nil || !stopped {
		t.Fatalf("stopped %v err %v", stopped, err)
	}
	select {
	case err := <-done:
		t.Fatalf("Serve returned (%v) while a request was still in flight", err)
	case <-time.After(200 * time.Millisecond):
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not return after the grace")
	}
}

// closingListener drops every connection it accepts once closing is set.
type closingListener struct {
	net.Listener
	closing atomic.Bool
}

func (c *closingListener) Accept() (net.Conn, error) {
	for {
		conn, err := c.Listener.Accept()
		if err != nil || !c.closing.Load() {
			return conn, err
		}
		_ = conn.Close()
	}
}
