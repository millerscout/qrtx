package qrtx

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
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
	id := os.Getenv(orcaSessionEnv)
	if id == "" {
		return fmt.Errorf("%s is not set", orcaSessionEnv)
	}
	socket, token, err := orcaLocalRuntime(os.Getenv(orcaUserDataEnv))
	if err != nil {
		return err
	}
	cli, _ := findOrcaCLI()
	if cli == "" {
		return errors.New("no Orca CLI found")
	}
	if err := orcaIsChat(cli, id); err != nil {
		return err
	}
	fmt.Fprintf(out, "close-self: closing this chat in %s\n", closeSelfDelay)
	closeSelfSleep(closeSelfDelay)
	if err := orcaSocketCall(socket, token, orcaCloseMethod, map[string]string{"sessionId": id}); err != nil {
		return err
	}
	fmt.Fprintln(out, "close-self: closed; `orca agent read` still reads it")
	return nil
}

// orcaIsChat refuses an id that `orca agent list` does not show as a chat.
func orcaIsChat(cli, id string) error {
	raw, err := chainOrca(cli, orcaCallTimeout, "agent", "list")
	if err != nil {
		return err
	}
	var list struct {
		Agents []struct {
			ID   string `json:"orcaSessionId"`
			Kind string `json:"kind"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return errors.New("orca agent list: unreadable answer")
	}
	for _, a := range list.Agents {
		if a.ID == id && a.Kind == "chat" {
			return nil
		}
	}
	return fmt.Errorf("%s is not a chat listed by `orca agent list`", id)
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
