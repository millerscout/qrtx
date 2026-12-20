// Command editguardcount measures whether the edit-guard hook cut scripted
// edits (sed -i, perl -pi, python or shell heredocs) in Claude Code sessions.
// It reads transcripts, never changes them, and prints the share of edits
// made by script before and after the hook went live.
//
//	go run ./scripts/editguardcount [--match leadhype] [--since 2026-12-05]
//	    [--split <time>] [--subagents] [--dir <transcript folder>]
//
// The counting copies the one-off measurement of 2026-12-19 that found 59%
// scripted edits in leadhype: the same pattern, project grouping (folder name
// contains --match), skipped paths and tool set. Unlike it, a tool call stored
// in more than one file counts once, so compare the before and after lines
// printed here with each other, not with the old 59%.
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
	"time"
)

// reminderPrefix starts the text editGuardReminder in src/core/cli/sync.go
// prints; a test fails when the hook stops printing it.
const reminderPrefix = "qrtx: that command edited a file by script"

// scriptRE is the 2026-12-19 baseline's pattern for a scripted edit.
var scriptRE = regexp.MustCompile(`sed -i|perl -pi|python3? -\s*<<|python3? -c .*open\(|cat\s*>+\s*\S+\s*<<|tee\s+\S+\s*<<`)

// skipped holds path parts the baseline left out; they are matched against
// the path below --dir, so a --dir under a scratchpad still counts.
var skipped = []string{"planning-bench", "scratchpad"}

const usage = `Usage: editguardcount [--match <text>] [--since <time>] [--split <time>] [--subagents] [--dir <folder>]
  --match      count project folders whose name contains this text (default leadhype)
  --since      start of the window (default 2026-12-05)
  --split      when the hook went live (default: the first edit-guard reminder in any transcript)
  --subagents  also read <project>/<session>/subagents/*.jsonl
  --dir        transcript folder (default $CLAUDE_CONFIG_DIR/projects, else ~/.claude/projects)
  Times are RFC 3339 (2026-12-19T17:40:33Z, offsets allowed) or a UTC date (2026-12-19).
`

type edit struct {
	at     time.Time
	script bool
}

type counts struct{ tool, script int }

func (c counts) String() string {
	share := 0
	if n := c.tool + c.script; n > 0 {
		share = (100*c.script + n/2) / n
	}
	return fmt.Sprintf("tool %d  scripted %d  (%d%% scripted)", c.tool, c.script, share)
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func parseTime(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), nil
	}
	return time.Parse("2006-01-02", s)
}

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

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("editguardcount", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usage) }
	match := fs.String("match", "leadhype", "")
	sinceS := fs.String("since", "2026-12-05", "")
	splitS := fs.String("split", "", "")
	subagents := fs.Bool("subagents", false, "")
	dir := fs.String("dir", defaultDir(), "")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	since, err := parseTime(*sinceS)
	if err != nil {
		fmt.Fprintf(stderr, "editguardcount: --since %q is not a time\n", *sinceS)
		return 2
	}
	var split time.Time
	if *splitS != "" {
		if split, err = parseTime(*splitS); err != nil {
			fmt.Fprintf(stderr, "editguardcount: --split %q is not a time\n", *splitS)
			return 2
		}
	}
	if info, err := os.Stat(*dir); err != nil || !info.IsDir() {
		fmt.Fprintf(stderr, "editguardcount: no transcript folder at %s\n", *dir)
		return 2
	}

	files, err := transcripts(*dir)
	if err != nil {
		fmt.Fprintf(stderr, "editguardcount: %v\n", err)
		return 2
	}
	var (
		edits     []edit
		reminders []time.Time
		first     time.Time
		seenTool  = map[string]bool{}
		seenNote  = map[string]bool{}
	)
	for _, f := range files {
		counted := strings.Contains(f.project, *match) && !skippedPath(f.rel) && (*subagents || !f.subagent)
		err := scan(f.path, func(l line) {
			if l.reminder {
				if first.IsZero() || l.at.Before(first) {
					first = l.at
				}
				if counted && (l.uuid == "" || !seenNote[l.uuid]) {
					seenNote[l.uuid] = l.uuid != ""
					reminders = append(reminders, l.at)
				}
				return
			}
			if !counted || l.at.Before(since) {
				return
			}
			for _, u := range l.uses {
				if u.id != "" {
					if seenTool[u.id] {
						continue
					}
					seenTool[u.id] = true
				}
				edits = append(edits, edit{l.at, u.script})
			}
		})
		if err != nil {
			// A live session may remove or lock a file mid-run; the
			// rest still counts.
			fmt.Fprintf(stderr, "editguardcount: skipped %v\n", err)
		}
	}

	source := "--split"
	if split.IsZero() {
		if first.IsZero() {
			fmt.Fprintln(stderr, "editguardcount: no edit-guard reminder found in any transcript; pass --split <time>")
			return 2
		}
		split, source = first, "first edit-guard reminder"
	}

	var before, after counts
	day := map[string]*counts{}
	for _, e := range edits {
		side := &before
		if !e.at.Before(split) {
			side = &after
		}
		d := e.at.UTC().Format("2006-01-02")
		if day[d] == nil {
			day[d] = &counts{}
		}
		for _, c := range []*counts{side, day[d]} {
			if e.script {
				c.script++
			} else {
				c.tool++
			}
		}
	}
	shown := 0
	for _, r := range reminders {
		if !r.Before(split) {
			shown++
		}
	}

	scope := "main transcripts only"
	if *subagents {
		scope = "subagent transcripts included"
	}
	fmt.Fprintf(stdout, "transcripts: %s (folders containing %q, %s)\n", *dir, *match, scope)
	fmt.Fprintf(stdout, "since: %s\n", since.UTC().Format(time.RFC3339))
	fmt.Fprintf(stdout, "split: %s (%s)\n", split.UTC().Truncate(time.Second).Format(time.RFC3339), source)
	fmt.Fprintf(stdout, "before: %s\n", before)
	fmt.Fprintf(stdout, "after:  %s\n", after)
	fmt.Fprintf(stdout, "reminders after the split in matching folders: %d\n", shown)
	fmt.Fprintln(stdout, "per UTC day:")
	days := make([]string, 0, len(day))
	for d := range day {
		days = append(days, d)
	}
	sort.Strings(days)
	for _, d := range days {
		fmt.Fprintf(stdout, "  %s  %s\n", d, day[d])
	}
	return 0
}

type transcript struct {
	path, rel, project string
	subagent           bool
}

// transcripts lists <dir>/<project>/*.jsonl and
// <dir>/<project>/<session>/subagents/*.jsonl.
func transcripts(dir string) ([]transcript, error) {
	var out []transcript
	for _, pat := range []struct {
		glob     string
		subagent bool
	}{{"*/*.jsonl", false}, {"*/*/subagents/*.jsonl", true}} {
		paths, err := filepath.Glob(filepath.Join(dir, filepath.FromSlash(pat.glob)))
		if err != nil {
			return nil, err
		}
		for _, p := range paths {
			rel, _ := filepath.Rel(dir, p)
			rel = filepath.ToSlash(rel)
			project := strings.SplitN(rel, "/", 2)[0]
			out = append(out, transcript{p, rel, project, pat.subagent})
		}
	}
	return out, nil
}

func skippedPath(p string) bool {
	for _, s := range skipped {
		if strings.Contains(p, s) {
			return true
		}
	}
	return false
}

type use struct {
	id     string
	script bool
}

type line struct {
	at       time.Time
	uuid     string
	reminder bool
	uses     []use
}

// scan calls fn for each readable transcript line with a timestamp. A line
// that is not JSON or has no time is skipped.
func scan(path string, fn func(line)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	for {
		raw, err := r.ReadBytes('\n')
		if len(bytes.TrimSpace(raw)) > 0 {
			if l, ok := parse(raw); ok {
				fn(l)
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
}

func parse(raw []byte) (line, bool) {
	var o struct {
		Type      string `json:"type"`
		UUID      string `json:"uuid"`
		Timestamp string `json:"timestamp"`
		Message   struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(raw, &o) != nil || o.Timestamp == "" {
		return line{}, false
	}
	at, err := time.Parse(time.RFC3339Nano, o.Timestamp)
	if err != nil {
		return line{}, false
	}
	l := line{at: at.UTC(), uuid: o.UUID}
	if o.Type == "attachment" {
		// Claude Code stores each hook answer twice (hook_success and
		// hook_additional_context), both naming the tool call; a file
		// attachment that only quotes the text has no hookEvent.
		var outer struct {
			Attachment json.RawMessage `json:"attachment"`
		}
		var a struct {
			HookEvent string `json:"hookEvent"`
			ToolUseID string `json:"toolUseID"`
		}
		if json.Unmarshal(raw, &outer) == nil && json.Unmarshal(outer.Attachment, &a) == nil &&
			a.HookEvent == "PostToolUse" && bytes.Contains(outer.Attachment, []byte(reminderPrefix)) {
			l.reminder = true
			if a.ToolUseID != "" {
				l.uuid = a.ToolUseID
			}
		}
		return l, true
	}
	var blocks []struct {
		Type  string `json:"type"`
		ID    string `json:"id"`
		Name  string `json:"name"`
		Input struct {
			Command string `json:"command"`
		} `json:"input"`
	}
	if json.Unmarshal(o.Message.Content, &blocks) != nil {
		return l, true
	}
	for _, b := range blocks {
		if b.Type != "tool_use" {
			continue
		}
		switch {
		case b.Name == "Edit" || b.Name == "Write":
			l.uses = append(l.uses, use{b.ID, false})
		case b.Name == "Bash" && scriptRE.MatchString(b.Input.Command):
			l.uses = append(l.uses, use{b.ID, true})
		}
	}
	return l, true
}
