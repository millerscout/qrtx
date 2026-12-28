package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// orca-close-chat: sessions started as Orca supervised workers. A worker
// reports with `worker_done` and `worker-release` closes its chat with the
// transcript kept; qrtx releases it only after its own check of the work.

// The launch states of a worker in a record.
const (
	workerLaunching = "launching"
	workerStarted   = "started"
	workerReported  = "reported"
	workerReleased  = "released"
)

const workerFailed = "failed"

// ChainWorker is one worker a record holds.
type ChainWorker struct {
	Task     string `json:"task_id,omitempty"`
	Dispatch string `json:"dispatch_id,omitempty"`
	Session  string `json:"session_id,omitempty"`
	State    string `json:"state"`
	// Outcome is the one its worker_done reported.
	Outcome string `json:"outcome,omitempty"`
	// Branch is the branch of a phase worker's worktree, and Idle since when
	// its agent has been seen idle without a report.
	Branch string    `json:"branch,omitempty"`
	Idle   time.Time `json:"idle_since,omitzero"`
	// Lost is set once the worker was seen stalled or gone.
	Lost bool `json:"lost,omitempty"`
}

func orcaRunCreateArgs(objective string) []string {
	return []string{"orchestration", "run-create", "--objective", objective}
}

func orcaRunUseArgs(run string) []string {
	return []string{"orchestration", "run-use", "--id", run}
}

// orcaWorkerStartArgs starts one Claude worker that stays open until it is
// released: Orca would otherwise close it about two minutes after its report,
// before anything was checked.
func orcaWorkerStartArgs(run, worktree, title, prompt, model, effort string) []string {
	args := []string{"orchestration", "worker-start", "--keep-open", "--agent", "claude",
		"--worktree", worktree, "--run", run, "--task-title", title}
	if model != "" {
		args = append(args, "--model", model)
		if effort != "" {
			args = append(args, "--effort", effort)
		}
	}
	return append(args, "--spec", prompt)
}

func orcaInboxArgs(run string) []string {
	return []string{"orchestration", "inbox", "--run", run, "--limit", "500", "--full"}
}

func orcaWorkerListArgs(run string) []string {
	return []string{"orchestration", "worker-list", "--run", run, "--full"}
}

func orcaWorkerReleaseArgs(dispatch string) []string {
	return []string{"orchestration", "worker-release", "--dispatch", dispatch}
}

// createOrcaRun makes the Run of a change, bound to the calling chat.
func createOrcaRun(cli, slug string) (string, error) {
	raw, err := chainOrca(cli, orcaCallTimeout, orcaRunCreateArgs(slug)...)
	if err != nil {
		return "", err
	}
	var got struct {
		Run string `json:"runId"`
	}
	if err := json.Unmarshal(raw, &got); err != nil || got.Run == "" {
		return "", fmt.Errorf("orca orchestration run-create: the answer names no run: %s", raw)
	}
	return got.Run, nil
}

// startOrcaWorker makes one worker-start call. It is never repeated here.
func startOrcaWorker(cli string, args []string) (task, dispatch, workspace string, err error) {
	raw, err := chainOrca(cli, orcaLaunchTimeout, args...)
	if err != nil {
		return "", "", "", err
	}
	var got struct {
		Task      string `json:"taskId"`
		Dispatch  string `json:"dispatchId"`
		Workspace string `json:"workspace"`
	}
	if err := json.Unmarshal(raw, &got); err != nil || got.Dispatch == "" {
		return "", "", "", fmt.Errorf("orca orchestration worker-start: the answer names no dispatch: %s", raw)
	}
	return got.Task, got.Dispatch, got.Workspace, nil
}

// orcaWorkerSession is the chat session id of a dispatch, "" when Orca does
// not say: the start receipt holds only a worker handle.
func orcaWorkerSession(cli, run, dispatch string) string {
	raw, err := chainOrca(cli, orcaCallTimeout, orcaWorkerListArgs(run)...)
	if err != nil {
		return ""
	}
	var got struct {
		Workers []struct {
			Dispatch string `json:"dispatchId"`
			Resource struct {
				Endpoint string `json:"endpointIncarnation"`
			} `json:"resource"`
		} `json:"workers"`
	}
	if json.Unmarshal(raw, &got) != nil {
		return ""
	}
	for _, w := range got.Workers {
		if id, ok := strings.CutPrefix(w.Resource.Endpoint, "structured:"); ok && w.Dispatch == dispatch {
			return id
		}
	}
	return ""
}

// orcaReports reads the whole inbox of a Run and returns the outcome each
// dispatch reported with worker_done.
func orcaReports(cli, run string) (map[string]string, error) {
	raw, err := chainOrca(cli, orcaCallTimeout, orcaInboxArgs(run)...)
	if err != nil {
		return nil, err
	}
	var got struct {
		Messages []struct {
			Type    string `json:"type"`
			Payload string `json:"payload"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		return nil, errors.New("orca orchestration inbox: unreadable answer")
	}
	out := map[string]string{}
	for _, m := range got.Messages {
		var p struct {
			Dispatch string `json:"dispatchId"`
			Outcome  string `json:"outcome"`
		}
		if m.Type != "worker_done" || json.Unmarshal([]byte(m.Payload), &p) != nil || p.Dispatch == "" {
			continue
		}
		// A failure is never overwritten by a later report.
		if out[p.Dispatch] != workerFailed {
			out[p.Dispatch] = orElse(p.Outcome, "succeeded")
		}
	}
	return out, nil
}

// releaseWorker closes the chat of a worker whose work the caller verified.
// It never fails: when the chat stays open, one line says why. own is the
// caller's session, which is never released.
func releaseWorker(cli string, w *ChainWorker, own, label string, keep bool, out io.Writer) {
	stays := func(why string) { fmt.Fprintf(out, "%s: the chat stays open: %s\n", label, why) }
	switch {
	case w == nil || w.Dispatch == "":
		stays("it was not started as a worker")
		return
	case w.State == workerReleased:
		return
	case keep:
		stays("--keep was given")
		return
	case own != "" && w.Session == own:
		stays("it is this session")
		return
	case w.Outcome == workerFailed:
		stays("the worker reported failed")
		return
	}
	raw, err := chainOrca(cli, orcaCallTimeout, orcaWorkerReleaseArgs(w.Dispatch)...)
	if err != nil {
		stays(fmt.Sprintf("Orca refused the release: %v", err))
		return
	}
	var got struct {
		State string `json:"state"`
	}
	if json.Unmarshal(raw, &got) != nil || (got.State != "released" && got.State != "already_released") {
		stays(fmt.Sprintf("Orca answered %q to the release", orElse(got.State, string(raw))))
		return
	}
	w.State = workerReleased
	fmt.Fprintf(out, "%s: released the worker; `orca agent read --id %s` still reads it\n", label, orElse(w.Session, "<id>"))
}
