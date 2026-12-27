// Command rotationbench replays Claude Code transcripts through the session
// rotation rule of qrtx before and after the change rotation-phase-boundary,
// and prints how often each rule asked a session to stop or to prepare a
// handoff, and for how many automatic compactions a handoff had been asked
// for beforehand. It reads transcripts and never changes them.
//
//	go run ./scripts/rotationbench [--dir <transcript folder>] [--match <text>]
//	    [--since <time>] [--learn]
//
// Both rules go through qrtx.RotationDecide, the function the hooks call, at
// each user prompt (the earlier rule) and at each user prompt, each Edit or
// Write of a session that works on a change, except under
// sdd/changes/archive/, and each `qrtx change tick` command (the new rule). A
// session counts as working on a change from its first edit of a file under
// sdd/changes/ or its first `qrtx change` command. A transcript does not name
// the picked change or the project root, so the bench cannot tell another
// change's folder, or a file outside the project, from the session's own.
// Phase lines are not replayed: a transcript does not say which phase a tick
// finished. A request stored in more than one file (a resumed or forked
// session copies the earlier entries) counts once.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	qrtx "github.com/millerscout/qrtx/src/core"
)

const usage = `Usage: rotationbench [--dir <folder>] [--match <text>] [--since <time>] [--learn]
  --dir    transcript folder (default $CLAUDE_CONFIG_DIR/projects, else ~/.claude/projects)
  --match  read project folders whose name contains this text (default all)
  --since  read sessions whose first entry is at or after this time (RFC 3339 or a UTC date)
  --learn  give the new rule the compaction point learned from the session's own automatic compactions
           (default: 367000 for the whole session)
The new rule also replays each Edit or Write of a session that works on a change, except under
sdd/changes/archive/. A transcript does not name the picked change or the project root, so the
bench cannot tell another change's folder, or a file outside the project, from the session's own.
`

const (
	earlierCeiling = 100000
	// phaseNote is printed under the table.
	phaseNote = "Phase lines are not replayed: a transcript does not say which phase a tick finished."
)

var tickRE = regexp.MustCompile(`\bchange\s+tick\b`)
var changeCmdRE = regexp.MustCompile(`\bqrtx\s+change\b`)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func defaultDir() string {
	if c := os.Getenv("CLAUDE_CONFIG_DIR"); c != "" {
		return filepath.Join(c, "projects")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", "projects")
}

func parseTime(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), nil
	}
	return time.Parse("2006-01-02", s)
}

// tally is what one rule did over all sessions.
type tally struct {
	stops, prepares int
	silent          int // sessions that never got a line
	with, without   int // automatic compactions with and without a line asked for beforehand
}

type totals struct {
	sessions    int
	compactions int
	earlier     tally
	next        tally
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("rotationbench", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	dir := fs.String("dir", defaultDir(), "")
	match := fs.String("match", "", "")
	sinceS := fs.String("since", "", "")
	learn := fs.Bool("learn", false, "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var since time.Time
	if *sinceS != "" {
		var err error
		if since, err = parseTime(*sinceS); err != nil {
			fmt.Fprintf(stderr, "rotationbench: --since %q is not a time\n", *sinceS)
			return 2
		}
	}
	paths, _ := filepath.Glob(filepath.Join(*dir, "*", "*.jsonl"))
	var files []string
	for _, p := range paths {
		rel, _ := filepath.Rel(*dir, p)
		if strings.Contains(strings.SplitN(filepath.ToSlash(rel), "/", 2)[0], *match) {
			files = append(files, p)
		}
	}
	seen := map[string]bool{}
	var tot totals
	for _, p := range files {
		res, err := replayFile(p, since, *learn, seen)
		if err != nil {
			fmt.Fprintf(stderr, "rotationbench: skipped %v\n", err)
			continue
		}
		if !res.counted {
			continue
		}
		tot.sessions++
		tot.compactions += res.compactions
		tot.earlier.add(res.earlier)
		tot.next.add(res.next)
	}
	if tot.sessions == 0 {
		fmt.Fprintln(stdout, "no transcripts")
		return 0
	}
	point := "367000"
	if *learn {
		point = "learned per session"
	}
	fmt.Fprintf(stdout, "transcripts: %s (%d sessions, %d automatic compactions)\n", *dir, tot.sessions, tot.compactions)
	fmt.Fprintf(stdout, "earlier rule: stop at 100000, then every 50000\n")
	fmt.Fprintf(stdout, "new rule:     compaction point %s, prepare at 55%%, stop at 85%%\n", point)
	fmt.Fprintf(stdout, "%-8s %12s %14s %24s %34s\n", "rule", "stop lines", "prepare lines", "sessions without a line", "compactions with a handoff asked")
	for _, r := range []struct {
		name string
		t    tally
	}{{"earlier", tot.earlier}, {"new", tot.next}} {
		fmt.Fprintf(stdout, "%-8s %12d %14d %24d %34s\n", r.name, r.t.stops, r.t.prepares, r.t.silent,
			fmt.Sprintf("%d of %d", r.t.with, r.t.with+r.t.without))
	}
	fmt.Fprintln(stdout, phaseNote)
	return 0
}

func (t *tally) add(o tally) {
	t.stops += o.stops
	t.prepares += o.prepares
	t.silent += o.silent
	t.with += o.with
	t.without += o.without
}

type fileResult struct {
	counted     bool
	compactions int
	earlier     tally
	next        tally
}

// ruleRun is one rule's state over one session.
type ruleRun struct {
	state qrtx.RotationState
	asked bool // a line was given since the last compaction
	any   bool // a line was given in the session
	tally tally
	ceil  func(point int) int
	phase func(point int) int
}

func (r *ruleRun) eval(tokens, point int, hasChange bool) {
	slug := ""
	if hasChange {
		slug = "change"
	}
	in := qrtx.RotationInput{Tokens: tokens, Point: point, Ceiling: r.ceil(point), PhaseLimit: r.phase(point), Slug: slug, State: r.state}
	line, next := qrtx.RotationDecide(in)
	if line != "" {
		switch {
		case next.Step > r.state.Step:
			r.tally.stops++
		case next.Phase > r.state.Phase:
			r.tally.stops++
		default:
			r.tally.prepares++
		}
		r.asked, r.any = true, true
	}
	r.state = next
}

type tokenUsage struct {
	Input       int `json:"input_tokens"`
	CacheCreate int `json:"cache_creation_input_tokens"`
	CacheRead   int `json:"cache_read_input_tokens"`
	// Iterations are the passes of one request. A tool the API runs itself,
	// such as the advisor, makes the fields above add up the message passes.
	Iterations []struct {
		Type        string `json:"type"`
		Input       int    `json:"input_tokens"`
		CacheCreate int    `json:"cache_creation_input_tokens"`
		CacheRead   int    `json:"cache_read_input_tokens"`
	} `json:"iterations"`
}

// context is the size of the conversation at the request: that of its last
// message pass, as the rotation hook reads it.
func (u tokenUsage) context() int {
	for i := len(u.Iterations) - 1; i >= 0; i-- {
		if it := u.Iterations[i]; it.Type == "message" {
			return it.Input + it.CacheCreate + it.CacheRead
		}
	}
	return u.Input + u.CacheCreate + u.CacheRead
}

type entry struct {
	Type            string `json:"type"`
	Subtype         string `json:"subtype"`
	UUID            string `json:"uuid"`
	Timestamp       string `json:"timestamp"`
	IsSidechain     bool   `json:"isSidechain"`
	IsMeta          bool   `json:"isMeta"`
	CompactMetadata struct {
		Trigger   string `json:"trigger"`
		PreTokens int    `json:"preTokens"`
	} `json:"compactMetadata"`
	Message struct {
		Content json.RawMessage `json:"content"`
		Usage   *tokenUsage     `json:"usage"`
	} `json:"message"`
}

type block struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Input struct {
		FilePath string `json:"file_path"`
		Command  string `json:"command"`
	} `json:"input"`
}

// blocks returns the content blocks of an entry and whether it holds user
// text (a string, or a text block).
func (e entry) blocks() (bs []block, text bool) {
	c := bytes.TrimSpace(e.Message.Content)
	if len(c) == 0 {
		return nil, false
	}
	if c[0] == '"' {
		var s string
		return nil, json.Unmarshal(c, &s) == nil && strings.TrimSpace(s) != ""
	}
	if json.Unmarshal(c, &bs) != nil {
		return nil, false
	}
	for _, b := range bs {
		if b.Type == "text" {
			text = true
		}
	}
	return bs, text
}

// archived reports whether path names a file below sdd/changes/archive/.
func archived(path string) bool {
	return strings.Contains("/"+filepath.ToSlash(path), "/sdd/changes/archive/")
}

// replayFile replays one transcript. seen holds the request keys already
// counted in other files.
func replayFile(path string, since time.Time, learn bool, seen map[string]bool) (fileResult, error) {
	var res fileResult
	f, err := os.Open(path)
	if err != nil {
		return res, err
	}
	defer f.Close()
	earlier := &ruleRun{ceil: func(int) int { return earlierCeiling }, phase: func(int) int { return 0 }}
	var defaults qrtx.RepoConfig // no session_rotate_at keys: the shares of the point
	next := &ruleRun{ceil: defaults.RotateCeiling, phase: defaults.RotatePhaseLimit}
	var (
		point     = qrtx.DefaultCompactPoint
		sizes     []int
		tokens    int
		hasChange bool
		started   bool
		dated     bool
		last      time.Time // of the latest request
	)
	r := bufio.NewReader(f)
	for {
		raw, rerr := r.ReadBytes('\n')
		if len(bytes.TrimSpace(raw)) > 0 {
			var e entry
			if json.Unmarshal(raw, &e) == nil && !e.IsSidechain {
				started = true
				// The first entries of a transcript may carry no time
				// (a queue operation or a derived-from entry has none or an
				// unrelated one): --since judges the first entry that has
				// one.
				if !dated {
					if at, err := time.Parse(time.RFC3339Nano, e.Timestamp); err == nil {
						dated = true
						if !since.IsZero() && at.Before(since) {
							return res, nil
						}
					}
				}
				step(&e, seen, learn, &point, &sizes, &tokens, &last, &hasChange, earlier, next, &res)
			}
		}
		if errors.Is(rerr, io.EOF) {
			break
		}
		if rerr != nil {
			return res, fmt.Errorf("%s: %w", path, rerr)
		}
	}
	if !started {
		return res, nil
	}
	res.counted = true
	for _, r := range []*ruleRun{earlier, next} {
		if !r.any {
			r.tally.silent = 1
		}
	}
	res.earlier, res.next = earlier.tally, next.tally
	return res, nil
}

func step(e *entry, seen map[string]bool, learn bool, point *int, sizes *[]int, tokens *int, last *time.Time, hasChange *bool, earlier, next *ruleRun, res *fileResult) {
	if u := e.Message.Usage; u != nil {
		*tokens = u.context()
		*last, _ = time.Parse(time.RFC3339Nano, e.Timestamp)
	}
	if e.Type == "system" && e.Subtype == "compact_boundary" {
		*tokens = 0 // the context starts over; the next usage entry sets it
		if e.CompactMetadata.Trigger == "auto" && !(e.UUID != "" && seen["c:"+e.UUID]) {
			seen["c:"+e.UUID] = true
			res.compactions++
			for _, r := range []*ruleRun{earlier, next} {
				if r.asked {
					r.tally.with++
				} else {
					r.tally.without++
				}
			}
			// An idle compaction says nothing about the size limit.
			at, err := time.Parse(time.RFC3339Nano, e.Timestamp)
			idle := err == nil && !last.IsZero() && at.Sub(*last) >= qrtx.CompactIdleGap
			if learn && !idle && e.CompactMetadata.PreTokens > 0 {
				*sizes = append(*sizes, e.CompactMetadata.PreTokens)
				if len(*sizes) > 5 {
					*sizes = (*sizes)[len(*sizes)-5:]
				}
				*point = qrtx.CompactPointOf(*sizes)
			}
		}
		for _, r := range []*ruleRun{earlier, next} {
			r.state, r.asked = qrtx.RotationState{}, false
		}
		return
	}
	bs, text := e.blocks()
	switch e.Type {
	case "user":
		if text && !e.IsMeta && !(e.UUID != "" && seen["p:"+e.UUID]) {
			seen["p:"+e.UUID] = true
			earlier.eval(*tokens, *point, *hasChange)
			next.eval(*tokens, *point, *hasChange)
		}
	case "assistant":
		for _, b := range bs {
			if b.Type != "tool_use" {
				continue
			}
			tick, changeWork := false, false
			switch b.Name {
			case "Edit", "Write":
				changeWork = qrtx.UnderChanges(b.Input.FilePath)
				// any file the session edits once it works on a change,
				// but the archive
				tick = (changeWork || *hasChange) && !archived(b.Input.FilePath)
			case "Bash":
				tick = tickRE.MatchString(b.Input.Command)
				changeWork = changeCmdRE.MatchString(b.Input.Command)
			}
			if changeWork {
				*hasChange = true
			}
			if tick && !(b.ID != "" && seen["t:"+b.ID]) {
				seen["t:"+b.ID] = true
				next.eval(*tokens, *point, *hasChange)
			}
		}
	}
}
