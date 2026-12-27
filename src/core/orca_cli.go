package qrtx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// OrcaBundleCLI is where the Orca app keeps its CLI on macOS; it is looked up
// there when no orca is on PATH. Tests point it elsewhere.
var OrcaBundleCLI = "/Applications/Orca.app/Contents/Resources/bin/orca"

// findOrcaCLI returns the Orca CLI, "" when there is none, and the places it
// looked. On Linux it is orca-ide, because orca there is the screen reader.
func findOrcaCLI() (path string, looked []string) {
	name := "orca"
	if runtime.GOOS == "linux" {
		name = "orca-ide"
	}
	looked = []string{name + " on PATH"}
	if p, err := exec.LookPath(name); err == nil {
		return p, looked
	}
	if runtime.GOOS == "darwin" {
		looked = append(looked, OrcaBundleCLI)
		if st, err := os.Stat(OrcaBundleCLI); err == nil && !st.IsDir() {
			return OrcaBundleCLI, looked
		}
	}
	return "", looked
}

// runOrca runs the Orca CLI with args and --json and returns the answer's
// result. Anything but exit 0 with "ok": true is a failure that carries what
// Orca said, its error object unchanged, so that a retry id in it is kept.
func runOrca(cli string, timeout time.Duration, args ...string) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, cli, append(args, "--json")...)
	// A child Orca leaves behind may keep the pipes open.
	cmd.WaitDelay = time.Second
	hideWindow(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	name := "orca " + strings.Join(orcaVerb(args), " ")
	if ctx.Err() != nil {
		return nil, fmt.Errorf("%s: no answer after %s", name, timeout)
	}
	var reply struct {
		OK     bool            `json:"ok"`
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	decodeErr := json.Unmarshal(stdout.Bytes(), &reply)
	if decodeErr == nil && len(reply.Error) > 0 && string(reply.Error) != "null" {
		return nil, fmt.Errorf("%s: %s", name, reply.Error)
	}
	// ErrWaitDelay after exit 0 leaves the answer complete.
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		said := strings.TrimSpace(stderr.String() + "\n" + stdout.String())
		return nil, fmt.Errorf("%s: %w: %s", name, err, said)
	}
	if decodeErr != nil || !reply.OK {
		return nil, fmt.Errorf("%s: unreadable answer: %s", name, strings.TrimSpace(stdout.String()))
	}
	return reply.Result, nil
}

// orcaVerb is the command words of args, without its flags.
func orcaVerb(args []string) []string {
	for i, a := range args {
		if strings.HasPrefix(a, "-") {
			return args[:i]
		}
	}
	return args
}
