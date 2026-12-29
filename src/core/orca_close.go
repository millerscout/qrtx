package qrtx

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// orca-close-chat: the chat the user talks to was not started as a worker, so
// `worker-release` cannot close it. The only call that can is Orca's internal
// `agentSession.close`, sent over the local socket the way the Orca CLI sends
// its own requests. It is internal: everything that goes wrong leaves the chat
// open and is said in one line.

const (
	orcaUserDataEnv = "ORCA_USER_DATA_PATH"
	orcaRuntimeFile = "orca-runtime.json"
	orcaCloseMethod = "agentSession.close"
)

// closeSelfDelay is the time the caller has to send its last message: run in
// the background, the command outlives the call that started it.
var closeSelfDelay = 15 * time.Second

var closeSelfSleep = time.Sleep

// CloseSelfHandedOff closes the chat of a session whose change goes on in
// another one; it looks at no change.
func CloseSelfHandedOff(out io.Writer) {
	if err := closeSelf(out); err != nil {
		CloseSelfStays(out, err)
	}
}

// CloseSelfChange closes the chat that finished change slug of the project at
// root, and only once ChangeMerged proves the merge (finish-before-close). The
// check comes first, so that a missing Orca never hides the pending step.
func CloseSelfChange(root, slug string, out io.Writer) {
	if err := ChangeMerged(root, slug); err != nil {
		CloseSelfStays(out, err)
		return
	}
	CloseSelfHandedOff(out)
}

// CloseSelfStays is the one line of a chat that is not closed.
func CloseSelfStays(out io.Writer, why error) {
	fmt.Fprintf(out, "close-self: %v; this chat stays open\n", why)
}

// closeSelf closes the chat named by ORCA_AGENT_SESSION_ID and no other.
func closeSelf(out io.Writer) error {
	chat, err := closableChat()
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "close-self: closing this chat in %s\n", closeSelfDelay)
	closeSelfSleep(closeSelfDelay)
	if err := orcaSocketCall(chat.socket, chat.token, orcaCloseMethod, map[string]string{"sessionId": chat.id}); err != nil {
		return err
	}
	fmt.Fprintln(out, "close-self: closed; `orca agent read` still reads it")
	return nil
}

type orcaChat struct{ id, cli, socket, token string }

// closableChat is the chat this runs in, or why Orca cannot close it.
func closableChat() (orcaChat, error) {
	c := orcaChat{id: os.Getenv(orcaSessionEnv)}
	if c.id == "" {
		return c, fmt.Errorf("%s is not set", orcaSessionEnv)
	}
	var err error
	if c.socket, c.token, err = orcaLocalRuntime(os.Getenv(orcaUserDataEnv)); err != nil {
		return c, err
	}
	if c.cli, _ = findOrcaCLI(); c.cli == "" {
		return c, errors.New("no Orca CLI found")
	}
	return c, orcaIsChat(c.cli, c.id)
}

// orcaIsChat refuses an id that `orca agent list` does not show as a chat.
func orcaIsChat(cli, id string) error {
	listed, err := orcaListsChat(cli, id)
	if err == nil && !listed {
		err = fmt.Errorf("%s is not a chat listed by `orca agent list`", id)
	}
	return err
}

// orcaListsChat asks `orca agent list` for the chat id; an error means the
// question was not answered.
func orcaListsChat(cli, id string) (bool, error) {
	raw, err := chainOrca(cli, orcaCallTimeout, "agent", "list")
	if err != nil {
		return false, err
	}
	var list struct {
		Agents []struct {
			ID   string `json:"orcaSessionId"`
			Kind string `json:"kind"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return false, errors.New("orca agent list: unreadable answer")
	}
	for _, a := range list.Agents {
		if a.ID == id && a.Kind == "chat" {
			return true, nil
		}
	}
	return false, nil
}

// orcaChatState is the state `orca agent show` gives the chat id: done when it
// is idle in every place that shows it.
func orcaChatState(cli, id string) (string, error) {
	raw, err := chainOrca(cli, orcaCallTimeout, "agent", "show", handoffOrcaRootID(id))
	if err != nil {
		return "", err
	}
	var shown struct {
		Places []struct {
			ID    string `json:"orcaSessionId"`
			State string `json:"state"`
		} `json:"places"`
	}
	if err := json.Unmarshal(raw, &shown); err != nil {
		return "", errors.New("orca agent show: unreadable answer")
	}
	state := ""
	for _, p := range shown.Places {
		if p.ID != id {
			continue
		}
		if p.State != "done" {
			return orElse(p.State, "in no state"), nil
		}
		state = p.State
	}
	return orElse(state, "in no state"), nil
}

// The wait of `close-self --wait`: a process detached from the chat, which
// outlives its turns and closes it once the archive is merged. Its files are
// in qrtx's state folder, which removing a worktree leaves alone: one record
// for each chat, naming the token of the wait that is current, a lock that
// each wait holds as long as it lives, and one log.

const (
	closeWaitLimit = 14 * 24 * time.Hour
	closeWaitLog   = "close-wait.log"
	closeWaitGuard = "close-wait.guard"
	// closeWaitBeat keeps the lock of a sleeping wait fresh on Windows.
	closeWaitBeat = 30 * time.Second
)

var (
	closeWaitPoll  = 3 * time.Minute
	closeWaitSleep = time.Sleep
	closeWaitNow   = time.Now
	// closeWaitAck is how long the starter waits for the new process.
	closeWaitAck = 15 * time.Second
	// closeWaitCall is the close of a wait, and closeWaitSettle the time it
	// then listens for a signal that the close sent.
	closeWaitCall   = orcaSocketCall
	closeWaitSettle = 2 * time.Second
)

type closeWait struct {
	Token   string     `json:"token"`
	Session string     `json:"session"`
	PID     int        `json:"pid"`
	Started time.Time  `json:"started"`
	Pin     archivePin `json:"archive"`
}

func closeWaitRecord(dir, session string) string {
	sum := sha256.Sum256([]byte(session))
	return filepath.Join(dir, "close-wait-"+hex.EncodeToString(sum[:])[:16]+".json")
}

func closeWaitLock(record, token string) string {
	return strings.TrimSuffix(record, ".json") + "-" + token + ".lock"
}

func readCloseWait(record string) (w closeWait, ok bool) {
	b, err := os.ReadFile(record)
	return w, err == nil && json.Unmarshal(b, &w) == nil
}

func writeCloseWait(record string, w closeWait) error {
	b, err := json.Marshal(w)
	if err != nil {
		return err
	}
	return writeFileAtomic(record, b)
}

// startCloseWait starts `orca close-wait` detached, in the main checkout and
// writing to the log. Tests replace it.
var startCloseWait = func(main, record, token string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	log := filepath.Join(filepath.Dir(record), closeWaitLog)
	if info, err := os.Stat(log); err == nil && info.Size() > 1<<20 {
		_ = os.Rename(log, log+".1")
	}
	// Never the caller's own output: the shell that ran it would not return.
	f, err := os.OpenFile(log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	cmd := exec.Command(exe, "orca", "close-wait", record, token)
	cmd.Dir = main
	cmd.Stdout, cmd.Stderr = f, f
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

// CloseSelfWait is CloseSelfChange for a chat that nobody returns to: when the
// archive is pushed and only the merge is missing, it leaves a wait behind.
func CloseSelfWait(root, slug string, out io.Writer) {
	pin, err := checkMerged(root, slug, true)
	switch {
	case err == nil:
		CloseSelfHandedOff(out)
		return
	case pin == nil:
		CloseSelfStays(out, err)
		return
	}
	chat, err := closableChat()
	if err != nil {
		CloseSelfStays(out, err)
		return
	}
	said, err := ensureCloseWait(root, chat.id, *pin)
	if err != nil {
		CloseSelfStays(out, fmt.Errorf("the wait did not start: %w", err))
		return
	}
	fmt.Fprintf(out, "close-self: %s\n", said)
}

// ensureCloseWait leaves one live wait for the chat session on pin, and says
// which it is.
func ensureCloseWait(root, session string, pin archivePin) (string, error) {
	dir, err := ensureTrackerStateDir(root)
	if err != nil {
		return "", err
	}
	release, err := lockFile(filepath.Join(dir, closeWaitGuard))
	if err != nil {
		return "", err
	}
	defer release()
	record := closeWaitRecord(dir, session)
	log := filepath.Join(dir, closeWaitLog)
	if old, ok := readCloseWait(record); ok {
		lock := closeWaitLock(record, old.Token)
		unlock, free, err := tryLockFile(lock)
		if err != nil {
			return "", err
		}
		if free {
			unlock()
			_ = os.Remove(lock)
		} else if old.Pin == pin {
			return fmt.Sprintf("a wait for %s already runs; this chat closes once it is merged (log: %s)", pin.Slug, log), nil
		}
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	w := closeWait{Token: hex.EncodeToString(b), Session: session, Started: closeWaitNow(), Pin: pin}
	// A live wait that this replaces sees the new token and ends itself.
	if err := writeCloseWait(record, w); err != nil {
		return "", err
	}
	if err := startCloseWait(pin.Main, record, w.Token); err != nil {
		_ = os.Remove(record)
		return "", err
	}
	for until := time.Now().Add(closeWaitAck); ; time.Sleep(20 * time.Millisecond) {
		if got, ok := readCloseWait(record); ok && got.Token == w.Token && got.PID != 0 {
			return fmt.Sprintf("%s is pushed and not seen merged: waiting in the background to close this chat once it is merged; open the PR if there is none (log: %s)", pin.Slug, log), nil
		}
		if time.Now().After(until) {
			_ = os.Remove(record)
			return "", fmt.Errorf("the process did not answer, see %s", log)
		}
	}
}

// RunCloseWait is the detached process, `orca close-wait`. It ends when the
// chat is closed or gone, when another wait took its place, or after
// closeWaitLimit; a fetch or an Orca call that fails is tried again.
func RunCloseWait(record, token string, out io.Writer) {
	logf := func(format string, a ...any) {
		fmt.Fprintf(out, "%s pid %d: %s\n", time.Now().UTC().Format(time.RFC3339), os.Getpid(), fmt.Sprintf(format, a...))
	}
	lock := closeWaitLock(record, token)
	// Nobody else takes this lock: its name holds this wait's token. Only
	// tryLockFile gives one that refreshLock keeps fresh on Windows.
	unlock, ok, err := tryLockFile(lock)
	if err != nil || !ok {
		logf("no lock on %s: %v", lock, err)
		return
	}
	hold := &closeWaitHold{record: record, lock: lock, unlock: unlock}
	defer func() {
		if release, err := closeWaitGuarded(record); err == nil {
			defer release()
		}
		hold.drop(token)
		hold.unlock()
	}()
	w, ok := readCloseWait(record)
	if !ok || w.Token != token {
		return
	}
	w.PID = os.Getpid()
	if err := writeCloseWait(record, w); err != nil {
		logf("write the record: %v", err)
		return
	}
	cli, _ := findOrcaCLI()
	logf("waiting to close chat %s once %s is merged", w.Session, w.Pin.Slug)
	for {
		if got, ok := readCloseWait(record); !ok || got.Token != token {
			logf("chat %s: another wait took this one's place", w.Session)
			return
		}
		if closeWaitNow().Sub(w.Started) >= closeWaitLimit {
			logf("chat %s: %s is not merged after %d days; giving up", w.Session, w.Pin.Slug, int(closeWaitLimit.Hours()/24))
			return
		}
		if closeWaitTry(cli, w, hold, logf) {
			return
		}
		for left := closeWaitPoll; left > 0; left -= closeWaitBeat {
			closeWaitSleep(min(left, closeWaitBeat))
			refreshLock(lock)
		}
	}
}

func closeWaitGuarded(record string) (func(), error) {
	return lockFile(filepath.Join(filepath.Dir(record), closeWaitGuard))
}

// closeWaitHold is what a wait has on disk: its record and its lock.
type closeWaitHold struct {
	record, lock string
	unlock       func()
	// told is set once the log says the merged manifest is another one.
	told bool
}

// drop removes the lock, and the record while it is still this wait's. The
// caller holds the guard.
func (h *closeWaitHold) drop(token string) {
	if w, ok := readCloseWait(h.record); ok && w.Token == token {
		_ = os.Remove(h.record)
	}
	_ = os.Remove(h.lock)
}

// restore puts back what drop removed. The caller holds the guard.
func (h *closeWaitHold) restore(w closeWait) error {
	unlock, ok, err := tryLockFile(h.lock)
	if err != nil || !ok {
		return fmt.Errorf("no lock on %s: %v", h.lock, err)
	}
	h.unlock()
	h.unlock = unlock
	return writeCloseWait(h.record, w)
}

// closeChatAndCleanUp is the last thing a wait does. Closing a chat can end
// the processes it started, this one included, with no chance to run anything
// afterwards: so the log line is written and the files are removed first, and
// put back when Orca did not close the chat. The caller holds the guard.
func closeChatAndCleanUp(socket, token string, w closeWait, hold *closeWaitHold, logf func(string, ...any)) bool {
	logf("%s is merged: closing chat %s", w.Pin.Slug, w.Session)
	hold.drop(w.Token)
	// A signal that can be caught does not end the wait here, and the log
	// says which one came.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGTERM)
	defer signal.Stop(signals)
	err := closeWaitCall(socket, token, orcaCloseMethod, map[string]string{"sessionId": w.Session})
	if err != nil {
		// After a signal the chat is ending its processes: a harder kill may
		// follow, so nothing is put back.
		select {
		case s := <-signals:
			logf("%v after signal %q; not waiting on", err, s)
			return true
		default:
		}
		logf("%v; trying again", err)
		if err := hold.restore(w); err != nil {
			logf("%v; giving up", err)
			return true
		}
		return false
	}
	logf("closed chat %s", w.Session)
	select {
	case s := <-signals:
		logf("got signal %q after the close", s)
	case <-time.After(closeWaitSettle):
	}
	return true
}

// closeWaitTry is one poll; true ends the wait.
func closeWaitTry(cli string, w closeWait, hold *closeWaitHold, logf func(string, ...any)) bool {
	listed, err := orcaListsChat(cli, w.Session)
	if err != nil {
		logf("%v; trying again", err)
		return false
	}
	if !listed {
		logf("chat %s is gone from `orca agent list`", w.Session)
		return true
	}
	// The last fetch may already hold the merge, so a failure does not stop.
	if err := w.Pin.fetch(); err != nil {
		logf("%v; trying again", err)
	}
	if held := w.Pin.held(); held != w.Pin.Blob {
		// An archive edited after the wait began never matches: say so, once.
		if held != "" && !hold.told {
			hold.told = true
			logf("%s is merged with another manifest than this wait holds; chat %s stays open until `%s orca close-self --change %s --wait` runs again", w.Pin.Slug, w.Session, CLIName, w.Pin.Slug)
		}
		return false
	}
	// Orca restarts move the socket and change the token.
	socket, token, err := orcaLocalRuntime(os.Getenv(orcaUserDataEnv))
	if err != nil {
		logf("%v; trying again", err)
		return false
	}
	// Held over the close, so that no `--wait` sees the files gone meanwhile.
	release, err := closeWaitGuarded(hold.record)
	if err != nil {
		logf("%v; trying again", err)
		return false
	}
	defer release()
	// A wait that took this one's place since the poll began does the closing.
	if got, ok := readCloseWait(hold.record); !ok || got.Token != w.Token {
		return false
	}
	// The state is read right before the close: a turn can start in between.
	state, err := orcaChatState(cli, w.Session)
	if err != nil {
		logf("%v; trying again", err)
		return false
	}
	if state != "done" {
		logf("%s is merged and chat %s is %s; not closing it now", w.Pin.Slug, w.Session, state)
		return false
	}
	return closeChatAndCleanUp(socket, token, w, hold, logf)
}

// orcaLocalRuntime reads the unix socket and the token of the running Orca
// from its runtime file in dir. The token is never printed.
func orcaLocalRuntime(dir string) (socket, token string, err error) {
	if dir == "" {
		return "", "", fmt.Errorf("%s is not set", orcaUserDataEnv)
	}
	b, err := os.ReadFile(filepath.Join(dir, orcaRuntimeFile))
	if err != nil {
		return "", "", fmt.Errorf("no readable %s", orcaRuntimeFile)
	}
	var meta struct {
		Transports []struct {
			Kind     string `json:"kind"`
			Endpoint string `json:"endpoint"`
		} `json:"transports"`
		Token string `json:"authToken"`
	}
	if err := json.Unmarshal(b, &meta); err != nil || meta.Token == "" {
		return "", "", fmt.Errorf("%s holds no token", orcaRuntimeFile)
	}
	for _, t := range meta.Transports {
		if t.Kind == "unix" && t.Endpoint != "" {
			return t.Endpoint, meta.Token, nil
		}
	}
	return "", "", fmt.Errorf("%s names no unix socket", orcaRuntimeFile)
}

// orcaSocketCall sends one request line and reads until the line that answers
// it; keep-alive lines before it are skipped.
func orcaSocketCall(socket, token, method string, params any) error {
	conn, err := net.DialTimeout("unix", socket, orcaCallTimeout)
	if err != nil {
		return fmt.Errorf("the Orca socket does not answer: %w", err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(orcaCallTimeout)); err != nil {
		return err
	}
	const requestID = "qrtx-close-self"
	line, err := json.Marshal(map[string]any{"id": requestID, "authToken": token, "method": method, "params": params})
	if err != nil {
		return err
	}
	if _, err := conn.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("sending %s: %w", method, err)
	}
	r := bufio.NewReader(conn)
	for {
		answer, err := r.ReadBytes('\n')
		if err != nil {
			return fmt.Errorf("no answer to %s: %w", method, err)
		}
		var got struct {
			ID    string `json:"id"`
			OK    *bool  `json:"ok"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(answer, &got) != nil || got.ID != requestID || got.OK == nil {
			continue
		}
		if !*got.OK {
			return fmt.Errorf("Orca refused %s: %s", method, got.Error.Message)
		}
		return nil
	}
}
