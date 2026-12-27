// Command buildbench reads the Claude Code transcripts of the sessions that
// built one change and prints how much context each used. It reads transcripts
// and never changes them.
//
//	go run ./scripts/buildbench [--dir <transcript folder>] --change <slug>
//
// A session built the change when one of its own Bash calls ran
// `qrtx change tick` with that slug, so the session that only planned it is
// left out. A row is one session, numbered in start order; no session id is
// printed. The context of a request is its input, cache-creation and
// cache-read tokens, of its last message pass where it has several. The token
// columns are what the transcript reports for the request, which leaves out the
// advisor's own tokens. The requests of the agents a session started are read
// from <session id>/subagents/agent-*.jsonl: those of the qrtx-builder agent
// in the builder columns, those of any other agent in the other columns. A
// request stored more than once counts once, with its last output token count.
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
	"sort"
	"strings"
	"text/tabwriter"
	"time"
)

const usage = `Usage: buildbench [--dir <folder>] --change <slug>
  --dir     transcript folder (default $CLAUDE_CONFIG_DIR/projects, else ~/.claude/projects)
  --change  the change whose build sessions are read
`

// builderAgent is the agent type whose requests get their own columns.
const builderAgent = "qrtx-builder"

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

type tokenUsage struct {
	Input       int `json:"input_tokens"`
	CacheCreate int `json:"cache_creation_input_tokens"`
	CacheRead   int `json:"cache_read_input_tokens"`
	Output      int `json:"output_tokens"`
	// Iterations are the passes of one request. A tool the API runs itself,
	// such as the advisor, makes the fields above add up two passes.
	Iterations []struct {
		Type        string `json:"type"`
		Input       int    `json:"input_tokens"`
		CacheCreate int    `json:"cache_creation_input_tokens"`
		CacheRead   int    `json:"cache_read_input_tokens"`
	} `json:"iterations"`
}

// context is the size of the conversation at the request: that of its last
// message pass, where the transcript lists the passes.
func (u tokenUsage) context() int {
	for i := len(u.Iterations) - 1; i >= 0; i-- {
		if it := u.Iterations[i]; it.Type == "message" {
			return it.Input + it.CacheCreate + it.CacheRead
		}
	}
	return u.Input + u.CacheCreate + u.CacheRead
}

type entry struct {
	UUID        string `json:"uuid"`
	RequestID   string `json:"requestId"`
	Timestamp   string `json:"timestamp"`
	IsSidechain bool   `json:"isSidechain"`
	Message     struct {
		ID      string          `json:"id"`
		Content json.RawMessage `json:"content"`
		Usage   *tokenUsage     `json:"usage"`
	} `json:"message"`
}

type block struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Input struct {
		Command string `json:"command"`
	} `json:"input"`
}

// request is one request to the model, as far as a transcript tells.
type request struct {
	key   string
	usage tokenUsage
	edits bool // the reply holds an Edit or Write call
}

// transcript is one file: its requests in order, and whether it ticked a task
// of the change.
type transcript struct {
	requests []*request
	ticked   bool
	start    time.Time
}

// tickPattern matches a command that runs `qrtx change tick` for slug. qrtx
// has to start a command, so a search for the words, or an echo, does not count.
func tickPattern(slug string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)(?:^|[;&|(])\s*(?:\w+=\S*\s+)*qrtx\s+change\s+tick\b[^;&|\n]*--change[ =]["']?` +
		regexp.QuoteMeta(slug) + `(?:$|[\s;&|)"'])`)
}

// read reads one transcript. A session's own file holds sidechain entries of
// no request of its own, so they are skipped there; an agent's file holds
// nothing else. skipped counts the lines that are not JSON.
func read(path string, agent bool, tick *regexp.Regexp, skipped *int) (transcript, error) {
	var t transcript
	f, err := os.Open(path)
	if err != nil {
		return t, err
	}
	defer f.Close()
	byKey := map[string]*request{}
	r := bufio.NewReader(f)
	for {
		raw, rerr := r.ReadBytes('\n')
		if raw = bytes.TrimSpace(raw); len(raw) > 0 {
			if !json.Valid(raw) {
				*skipped++
			} else {
				var e entry
				// A field of an unexpected type leaves that field empty and
				// the rest of the entry readable.
				_ = json.Unmarshal(raw, &e)
				if agent || !e.IsSidechain {
					t.add(&e, byKey, tick)
				}
			}
		}
		if errors.Is(rerr, io.EOF) {
			return t, nil
		}
		if rerr != nil {
			return t, fmt.Errorf("%s: %w", path, rerr)
		}
	}
}

func (t *transcript) add(e *entry, byKey map[string]*request, tick *regexp.Regexp) {
	if t.start.IsZero() {
		if at, err := time.Parse(time.RFC3339Nano, e.Timestamp); err == nil {
			t.start = at
		}
	}
	var blocks []block
	_ = json.Unmarshal(e.Message.Content, &blocks) // a string content holds no call
	edits := false
	for _, b := range blocks {
		if b.Type != "tool_use" {
			continue
		}
		switch b.Name {
		case "Edit", "Write":
			edits = true
		case "Bash":
			if tick.MatchString(b.Input.Command) {
				t.ticked = true
			}
		}
	}
	u := e.Message.Usage
	// An entry with no tokens is a line the client wrote itself, not a request.
	if u == nil || u.context()+u.Output == 0 {
		return
	}
	key := e.RequestID
	if key == "" {
		key = e.Message.ID
	}
	if key == "" {
		key = e.UUID
	}
	q := byKey[key]
	if q == nil || key == "" {
		q = &request{key: key}
		byKey[key] = q
		t.requests = append(t.requests, q)
	}
	q.usage = *u
	q.edits = q.edits || edits
}

// sum is the tokens of a set of requests.
type sum struct {
	requests, input, output, cacheRead, cacheCreate int
}

func (s *sum) add(u tokenUsage) {
	s.requests++
	s.input += u.Input
	s.output += u.Output
	s.cacheRead += u.CacheRead
	s.cacheCreate += u.CacheCreate
}

func (s *sum) merge(o sum) {
	s.requests += o.requests
	s.input += o.input
	s.output += o.output
	s.cacheRead += o.cacheRead
	s.cacheCreate += o.cacheCreate
}

func (s sum) tokens() int { return s.input + s.output + s.cacheRead + s.cacheCreate }

type row struct {
	first, peak, atEdit  int
	own, builder, others sum
}

// count adds to s the requests not yet seen in another file.
func count(s *sum, requests []*request, seen map[string]bool) []*request {
	var fresh []*request
	for _, q := range requests {
		if q.key != "" && seen[q.key] {
			continue
		}
		seen[q.key] = true
		s.add(q.usage)
		fresh = append(fresh, q)
	}
	return fresh
}

// agentType reads the type of the agent that wrote the transcript at path from
// the metadata file beside it.
func agentType(path string) string {
	raw, err := os.ReadFile(strings.TrimSuffix(path, ".jsonl") + ".meta.json")
	if err != nil {
		return ""
	}
	var meta struct {
		AgentType string `json:"agentType"`
	}
	_ = json.Unmarshal(raw, &meta)
	return meta.AgentType
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("buildbench", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	dir := fs.String("dir", defaultDir(), "")
	slug := fs.String("change", "", "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *slug == "" {
		fs.Usage()
		return 2
	}
	tick := tickPattern(*slug)
	skipped := 0
	type session struct {
		path string
		t    transcript
	}
	var sessions []session
	paths, _ := filepath.Glob(filepath.Join(*dir, "*", "*.jsonl"))
	for _, p := range paths {
		t, err := read(p, false, tick, &skipped)
		if err != nil {
			fmt.Fprintf(stderr, "buildbench: skipped %v\n", err)
			continue
		}
		if t.ticked {
			sessions = append(sessions, session{p, t})
		}
	}
	// Start order, so that a request copied into a later session (a resume or
	// a fork) counts for the session that made it.
	sort.SliceStable(sessions, func(i, j int) bool { return sessions[i].t.start.Before(sessions[j].t.start) })
	seen := map[string]bool{}
	var rows []row
	for _, s := range sessions {
		var r row
		for _, q := range count(&r.own, s.t.requests, seen) {
			c := q.usage.context()
			if r.first == 0 {
				r.first = c
			}
			r.peak = max(r.peak, c)
			if r.atEdit == 0 && q.edits {
				r.atEdit = c
			}
		}
		agents, _ := filepath.Glob(filepath.Join(strings.TrimSuffix(s.path, ".jsonl"), "subagents", "agent-*.jsonl"))
		for _, p := range agents {
			t, err := read(p, true, tick, &skipped)
			if err != nil {
				fmt.Fprintf(stderr, "buildbench: skipped %v\n", err)
				continue
			}
			into := &r.others
			if agentType(p) == builderAgent {
				into = &r.builder
			}
			count(into, t.requests, seen)
		}
		rows = append(rows, r)
	}
	if skipped > 0 {
		fmt.Fprintf(stdout, "skipped lines that are not JSON: %d\n", skipped)
	}
	if len(rows) == 0 {
		fmt.Fprintf(stderr, "buildbench: no session under %s ticked a task of change %s\n", *dir, *slug)
		return 1
	}
	print(stdout, rows)
	return 0
}

func print(w io.Writer, rows []row) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(tw, "session\tfirst\tpeak\tat edit\trequests\toutput\tcache read\tcache create\tbuilder req\tbuilder out\tbuilder read\tbuilder create\tother req\tother tokens\tall tokens\t")
	line := func(name string, context []string, r row) {
		all := r.own.tokens() + r.builder.tokens() + r.others.tokens()
		fmt.Fprintf(tw, "%s\t%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t\n", name, strings.Join(context, "\t"),
			r.own.requests, r.own.output, r.own.cacheRead, r.own.cacheCreate,
			r.builder.requests, r.builder.output, r.builder.cacheRead, r.builder.cacheCreate,
			r.others.requests, r.others.tokens(), all)
	}
	var total row
	for i, r := range rows {
		atEdit := "-" // no edit in the session
		if r.atEdit > 0 {
			atEdit = fmt.Sprint(r.atEdit)
		}
		line(fmt.Sprint(i+1), []string{fmt.Sprint(r.first), fmt.Sprint(r.peak), atEdit}, r)
		total.own.merge(r.own)
		total.builder.merge(r.builder)
		total.others.merge(r.others)
	}
	// The three context figures belong to one session each, so they have no total.
	line("total", []string{"-", "-", "-"}, total)
	tw.Flush()
}
