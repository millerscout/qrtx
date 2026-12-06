package telemetry

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// ErrNotEnabled says telemetry is not enabled for the store.
var ErrNotEnabled = errors.New("telemetry is not enabled")

// Receiver states.
const (
	Running = "running"
	Stopped = "stopped"
	// Foreign means another program, or a receiver for another store, holds
	// the port.
	Foreign = "foreign listener"
)

// ServeCommand returns the program and arguments that run the receiver. Hosts
// that embed qrtx under another binary may replace it.
var ServeCommand = func() (string, []string, error) {
	exe, err := os.Executable()
	return exe, []string{"telemetry", "serve"}, err
}

var startWait = 3 * time.Second

func address(port int) string { return net.JoinHostPort("127.0.0.1", strconv.Itoa(port)) }

func startErrorPath(dir string) string { return filepath.Join(dir, startErrorFile) }

// client never uses a proxy: every request stays on loopback.
var client = &http.Client{Timeout: time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}

func probe(dir string, port int) string {
	conn, err := net.DialTimeout("tcp", address(port), 500*time.Millisecond)
	if err != nil {
		return Stopped
	}
	_ = conn.Close()
	res, err := client.Get("http://" + address(port) + "/healthz")
	if err != nil {
		return Foreign
	}
	defer res.Body.Close()
	var h health
	if json.NewDecoder(res.Body).Decode(&h) != nil || h.Service != serviceName || h.Dir != dir {
		return Foreign
	}
	return Running
}

// Start makes sure one receiver runs for the store in dir. It reports whether
// it started one. A failure is also written to the store for status.
func Start(dir string) (bool, error) {
	st, err := LoadState(dir)
	if err != nil {
		return false, err
	}
	if len(st.Installs) == 0 {
		return false, ErrNotEnabled
	}
	started, err := start(dir, st.Port)
	if err != nil {
		_ = writeFile(startErrorPath(dir), []byte(err.Error()+"\n"), 0o600)
	}
	return started, err
}

func start(dir string, port int) (bool, error) {
	switch probe(dir, port) {
	case Running:
		return false, nil
	case Foreign:
		return false, fmt.Errorf("port %d is held by another program", port)
	}
	prog, args, err := ServeCommand()
	if err != nil {
		return false, err
	}
	path := filepath.Join(dir, logFile)
	flags := os.O_CREATE | os.O_APPEND | os.O_WRONLY
	if info, err := os.Stat(path); err == nil && info.Size() > 1<<20 {
		flags = os.O_CREATE | os.O_TRUNC | os.O_WRONLY
	}
	logf, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return false, err
	}
	defer logf.Close()
	cmd := exec.Command(prog, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), EnvDir+"="+dir)
	cmd.Stdout, cmd.Stderr = logf, logf
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return false, err
	}
	_ = cmd.Process.Release()
	for deadline := time.Now().Add(startWait); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if probe(dir, port) == Running {
			return true, nil
		}
	}
	return false, fmt.Errorf("the receiver did not answer on port %d; see %s", port, path)
}

// droppedAfterSend reports whether err is a connection that ended without a reply.
func droppedAfterSend(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET)
}

// Stop asks the receiver to exit. It reports whether one was running.
func Stop(dir string) (bool, error) {
	st, err := LoadState(dir)
	if err != nil || st.Port == 0 || probe(dir, st.Port) != Running {
		return false, err
	}
	req, err := http.NewRequest(http.MethodPost, "http://"+address(st.Port)+"/shutdown", nil)
	if err != nil {
		return false, err
	}
	req.Header.Set(tokenHeader, st.Token)
	res, err := client.Do(req)
	switch {
	case err == nil:
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return false, fmt.Errorf("stop: receiver answered %s", res.Status)
		}
	case !droppedAfterSend(err):
		return false, err
	}
	// A dropped connection may mean the receiver is already exiting; only the
	// probe shows whether it went away.
	// While it shuts down, a connection can still be accepted and then reset;
	// probe reports that as Foreign. Only Stopped means the port is free, so a
	// Foreign answer is waited out too, and counts as stopped only if it lasts
	// to the deadline (another program really took the port).
	last := Running
	for deadline := time.Now().Add(startWait); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if last = probe(dir, st.Port); last == Stopped {
			return true, nil
		}
	}
	if last == Foreign {
		return true, nil
	}
	return false, errors.New("stop: the receiver is still running")
}
