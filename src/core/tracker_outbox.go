package qrtx

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	kit "github.com/millerscout/qrtx/src/qrtx-kit"
)

// OutboxEntry is one tracker write waiting to be sent. Entries live in the
// shared state directory and leave it only after the backend confirms them.
type OutboxEntry struct {
	Seq      int    `json:"seq"`
	Key      string `json:"key"`
	RepoRoot string `json:"repo_root"`
	Op       string `json:"op"`
	Backend  string `json:"backend"`
	// Scope is the backend's place the write was queued for; entries queued
	// before places were recorded have none and go to the current one.
	Scope     string          `json:"scope,omitempty"`
	IssueID   string          `json:"issue_id,omitempty"`
	Args      json.RawMessage `json:"args"`
	ClientRef string          `json:"client_ref,omitempty"`
	Attempts  int             `json:"attempts"`
	LastError string          `json:"last_error,omitempty"`
	Failed    bool            `json:"failed,omitempty"` // a non-retryable error; drop it after reading LastError
	QueuedAt  string          `json:"queued_at"`
}

// DrainReport says what one drain did.
type DrainReport struct {
	Sent     int
	Pending  int
	Warnings []string
}

func canonicalRoot(root string) string {
	abs, err := filepath.Abs(root)
	if err != nil {
		return root
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r
	}
	return abs
}

func outboxPath(repoRoot string) string {
	dir, _ := trackerStateDir(repoRoot)
	return filepath.Join(dir, "outbox.jsonl")
}

func readOutbox(path string) ([]OutboxEntry, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []OutboxEntry
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	n := 0
	for sc.Scan() {
		n++
		text := bytes.TrimSpace(sc.Bytes())
		if len(text) == 0 {
			continue
		}
		var e OutboxEntry
		if err := json.Unmarshal(text, &e); err != nil {
			return nil, fmt.Errorf("%s:%d: %v", path, n, err)
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

func writeOutbox(path string, entries []OutboxEntry) error {
	var buf bytes.Buffer
	for _, e := range entries {
		b, err := json.Marshal(e)
		if err != nil {
			return err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	return kit.WriteSecretFile(path, buf.Bytes())
}

// queueEntry builds an entry for this root, for backend's place scope; args is
// marshalled now. It refuses while the tracker block was edited by hand.
func queueEntry(repoRoot, key, op, backend, scope, issueID string, args any) (OutboxEntry, error) {
	if err := detectHandEdit(repoRoot); err != nil {
		return OutboxEntry{}, err
	}
	if scope == "" && backend != fileBackendName {
		if err := unresolvedPlaceError(repoRoot, backend); err != nil {
			return OutboxEntry{}, err
		}
	}
	b, err := json.Marshal(args)
	if err != nil {
		return OutboxEntry{}, err
	}
	return OutboxEntry{Key: key, RepoRoot: canonicalRoot(repoRoot), Op: op, Backend: backend, Scope: scope, IssueID: issueID, Args: b,
		QueuedAt: time.Now().UTC().Format(time.RFC3339)}, nil
}

// appendOutbox adds entries whose key is not already queued for this root
// and returns the sequence numbers it added.
func appendOutbox(repoRoot string, entries []OutboxEntry) ([]int, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	var added []int
	err := withStateLock(repoRoot, "outbox", func() error {
		path := outboxPath(repoRoot)
		have, err := readOutbox(path)
		if err != nil {
			return err
		}
		maxSeq := 0
		queued := map[string]bool{}
		for _, e := range have {
			if e.Seq > maxSeq {
				maxSeq = e.Seq
			}
			queued[e.RepoRoot+"\x00"+e.Key] = true
		}
		for _, e := range entries {
			if queued[e.RepoRoot+"\x00"+e.Key] {
				continue
			}
			maxSeq++
			e.Seq = maxSeq
			queued[e.RepoRoot+"\x00"+e.Key] = true
			have = append(have, e)
			added = append(added, e.Seq)
		}
		if len(added) == 0 {
			return nil
		}
		return writeOutbox(path, have)
	})
	return added, err
}

// removeOutbox deletes the given sequence numbers.
func removeOutbox(repoRoot string, seqs []int) error {
	if len(seqs) == 0 {
		return nil
	}
	drop := map[int]bool{}
	for _, s := range seqs {
		drop[s] = true
	}
	return withStateLock(repoRoot, "outbox", func() error {
		path := outboxPath(repoRoot)
		have, err := readOutbox(path)
		if err != nil {
			return err
		}
		var keep []OutboxEntry
		for _, e := range have {
			if !drop[e.Seq] {
				keep = append(keep, e)
			}
		}
		return writeOutbox(path, keep)
	})
}

// ListOutbox returns this root's pending entries without creating anything.
func ListOutbox(repoRoot string) ([]OutboxEntry, error) {
	have, err := readOutbox(outboxPath(repoRoot))
	if err != nil {
		return nil, err
	}
	me := canonicalRoot(repoRoot)
	out := []OutboxEntry{}
	for _, e := range have {
		if e.RepoRoot == me {
			out = append(out, e)
		}
	}
	return out, nil
}

// DropOutboxEntry removes one of this root's entries by sequence number.
func DropOutboxEntry(repoRoot string, seq int) error {
	list, err := ListOutbox(repoRoot)
	if err != nil {
		return err
	}
	for _, e := range list {
		if e.Seq == seq {
			return removeOutbox(repoRoot, []int{seq})
		}
	}
	return fmt.Errorf("outbox has no entry %d for this repository", seq)
}

// DrainOutbox sends this root's pending writes in order. An entry leaves
// the outbox only when the backend confirms it. A retryable failure keeps
// it for the next drain; later writes to the same issue wait behind it.
// Only one process drains at a time (a non-blocking drain lock; a busy
// drainer makes this call report the pending count and return). The outbox
// lock is taken per entry, never across a backend call. With no outbox file
// it does nothing and creates nothing.
func DrainOutbox(repoRoot string, t *Tracker) DrainReport {
	var rep DrainReport
	path := outboxPath(repoRoot)
	if _, err := os.Stat(path); err != nil {
		return rep
	}
	dir, err := ensureTrackerStateDir(repoRoot)
	if err != nil {
		rep.Warnings = append(rep.Warnings, "outbox: "+err.Error())
		return rep
	}
	me := canonicalRoot(repoRoot)
	// A hand-edited tracker block stops every write; the entries stay queued.
	if list, lerr := ListOutbox(repoRoot); lerr == nil && len(list) > 0 {
		if err := t.checkHandEdit(); err != nil {
			rep.Pending = len(list)
			rep.Warnings = append(rep.Warnings, "outbox: not sent: "+err.Error())
			return rep
		}
	}
	drainLock := filepath.Join(dir, "outbox-drain-"+rootKey(repoRoot)+".lock")
	unlockDrain, ok, err := tryLockFile(drainLock)
	if err != nil || !ok {
		if list, lerr := ListOutbox(repoRoot); lerr == nil {
			rep.Pending = len(list)
		}
		return rep
	}
	defer unlockDrain()
	done := map[int]bool{}
	blocked := map[string]bool{}
	for {
		// Pick the next entry under the outbox lock.
		var next *OutboxEntry
		err := withStateLock(repoRoot, "outbox", func() error {
			have, err := readOutbox(path)
			if err != nil {
				return err
			}
			for i := range have {
				e := have[i]
				if e.RepoRoot != me || done[e.Seq] {
					continue
				}
				issueKey := t.Ref(e.Backend, e.Scope, e.IssueID)
				if e.Failed || (e.IssueID != "" && blocked[issueKey]) {
					done[e.Seq] = true
					continue
				}
				next = &e
				return nil
			}
			return nil
		})
		if err != nil {
			rep.Warnings = append(rep.Warnings, "outbox: "+err.Error())
			break
		}
		if next == nil {
			break
		}
		e := *next
		done[e.Seq] = true
		issueKey := t.Ref(e.Backend, e.Scope, e.IssueID)
		sendErr := sendEntry(t, e)
		refreshLock(drainLock)
		// Record the outcome under the outbox lock.
		err = withStateLock(repoRoot, "outbox", func() error {
			have, err := readOutbox(path)
			if err != nil {
				return err
			}
			var keep []OutboxEntry
			for _, h := range have {
				if h.Seq != e.Seq || h.RepoRoot != e.RepoRoot {
					keep = append(keep, h)
					continue
				}
				if sendErr == nil || errors.Is(sendErr, errDropEntry) {
					continue
				}
				h.Attempts++
				h.LastError = sendErr.Error()
				code := adapterCode(sendErr)
				if code != "" && !(&AdapterError{Code: code}).Retryable() {
					h.Failed = true
				}
				keep = append(keep, h)
			}
			return writeOutbox(path, keep)
		})
		if err != nil {
			rep.Warnings = append(rep.Warnings, "outbox: "+err.Error())
			break
		}
		switch {
		case sendErr == nil:
			rep.Sent++
		case errors.Is(sendErr, errDropEntry):
			var dw *dropWarning
			if errors.As(sendErr, &dw) {
				rep.Warnings = append(rep.Warnings, "outbox: "+dw.msg)
			}
		default:
			code := adapterCode(sendErr)
			if code != "" && !(&AdapterError{Code: code}).Retryable() {
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("outbox %d (%s %s) failed and will not be retried: %v; drop it with `%s tracker outbox --drop %d`", e.Seq, e.Op, issueKey, sendErr, CLIName, e.Seq))
			}
			if e.IssueID != "" {
				blocked[issueKey] = true
			}
		}
	}
	if list, err := ListOutbox(repoRoot); err == nil {
		rep.Pending = len(list)
	}
	return rep
}

var errDropEntry = errors.New("entry dropped")

type outboxUpdateArgs struct {
	Input UpdateIssueInput `json:"input"`
	// Take says a queued assignment replaces any holder; without it the send
	// reads the issue first and leaves someone else's assignment alone.
	Take bool `json:"take,omitempty"`
}

type outboxTransitionArgs struct {
	Category string `json:"category"`
	Native   string `json:"native,omitempty"`
	// NoRegress makes the send read the issue first and skip the move when the
	// card is already past the target, so a delayed write never pulls a
	// finished card back.
	NoRegress bool `json:"no_regress,omitempty"`
	// Hold is a native status name the send must not leave, such as the review
	// status when a restart would otherwise move the card to In Progress.
	Hold string `json:"hold,omitempty"`
	// DropMissing turns a refused target (a column the board lacks) into a
	// warning and drops the entry, so it does not wait in the outbox.
	DropMissing bool `json:"drop_missing,omitempty"`
}

// categoryRank orders categories along a card's life. Canceled ranks with
// completed: neither is left by an automatic move.
func categoryRank(c string) int {
	switch c {
	case CategoryBacklog:
		return 0
	case CategoryUnstarted:
		return 1
	case CategoryStarted:
		return 2
	}
	return 3
}

// sameStatus compares two native status names the way a board does: ignoring
// case, spaces, hyphens and underscores, so "In Review" and the column slug
// "in-review" are one status. A board reports the display name while config
// may hold either.
func sameStatus(a, b string) bool {
	norm := func(s string) string {
		var sb strings.Builder
		for _, r := range strings.ToLower(s) {
			if r != ' ' && r != '-' && r != '_' {
				sb.WriteRune(r)
			}
		}
		return sb.String()
	}
	return a != "" && b != "" && norm(a) == norm(b)
}

// sendTransition sends a queued status change. With NoRegress it first reads
// the issue and leaves it where it is when it is already at or past the
// target; with Hold it also leaves a card that sits in that status.
func sendTransition(impl IssueTracker, e OutboxEntry, a outboxTransitionArgs) error {
	if a.NoRegress || a.Hold != "" {
		is, err := impl.GetIssue(e.IssueID)
		if err != nil {
			return err
		}
		cur := is.Status
		if a.Hold != "" && sameStatus(cur.Name, a.Hold) {
			return nil
		}
		if a.NoRegress {
			rank := categoryRank(cur.Category)
			switch {
			case rank > categoryRank(a.Category):
				return nil
			case rank == 3:
				// Done or canceled: no automatic move leaves or re-enters them.
				return nil
			case rank == categoryRank(a.Category) && a.Native != "" && sameStatus(cur.Name, a.Native):
				return nil
			}
		}
	}
	_, err := impl.TransitionIssue(e.IssueID, a.Category, a.Native)
	if err != nil && a.DropMissing && adapterCode(err) == ErrCodeInvalidTransition {
		return &dropWarning{msg: fmt.Sprintf("%s %s: the board refused status %q (%v); set tracker.review_status to a status the board has, or unset it", e.Backend, e.IssueID, a.Native, err)}
	}
	return err
}

type outboxCommentArgs struct {
	Markdown string `json:"markdown"`
}

func sendEntry(t *Tracker, e OutboxEntry) error {
	impl, err := t.For(e.Backend, e.Scope)
	if err != nil {
		return err
	}
	switch e.Op {
	case OpCreateIssue:
		var in CreateIssueInput
		if err := json.Unmarshal(e.Args, &in); err != nil {
			return &AdapterError{Code: ErrCodeInvalid, Message: err.Error()}
		}
		in.Fresh = false // a replay may follow a create that went through
		_, err := impl.CreateIssue(in)
		return err
	case OpUpdateIssue:
		var a outboxUpdateArgs
		if err := json.Unmarshal(e.Args, &a); err != nil {
			return &AdapterError{Code: ErrCodeInvalid, Message: err.Error()}
		}
		if a.Input.SetAssignee != nil && *a.Input.SetAssignee != "" {
			return sendAssignment(impl, e, a)
		}
		_, err := impl.UpdateIssue(e.IssueID, a.Input)
		return err
	case OpTransitionIssue:
		var a outboxTransitionArgs
		if err := json.Unmarshal(e.Args, &a); err != nil {
			return &AdapterError{Code: ErrCodeInvalid, Message: err.Error()}
		}
		return sendTransition(impl, e, a)
	case OpComment:
		caps, err := impl.Capabilities()
		if err != nil {
			return err
		}
		if !caps.Has(OpComment) {
			return errDropEntry
		}
		var a outboxCommentArgs
		if err := json.Unmarshal(e.Args, &a); err != nil {
			return &AdapterError{Code: ErrCodeInvalid, Message: err.Error()}
		}
		return impl.Comment(e.IssueID, a.Markdown, e.ClientRef)
	default:
		return &AdapterError{Code: ErrCodeInvalid, Message: "unknown outbox op " + e.Op}
	}
}
