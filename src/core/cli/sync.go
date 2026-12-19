package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

const syncUsage = "Usage: %s sync heartbeat|begin|end [--session id] [--hook] [--quiet] [--no-daemon] | claim <key> [--release] | inbox [--json] [--brief] [--hook] | edit-guard --hook | watch [--json] | status [--json] | stop | serve\n"

// hookStdin is where --hook commands read the Claude Code hook JSON.
var hookStdin io.Reader = os.Stdin

type hookInput struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Event     string `json:"hook_event_name"`
	ToolName  string `json:"tool_name"`
	ToolInput struct {
		Command string `json:"command"`
	} `json:"tool_input"`
}

var (
	sedInPlaceRE  = regexp.MustCompile(`\bsed\b[^|;&\n]*\s(-[A-Za-z]*i[A-Za-z0-9.]*|--in-place\S*)(\s|$)`)
	perlInPlaceRE = regexp.MustCompile(`\bperl\b[^|;&\n]*\s-[A-Za-z]*i`)
	pythonRE      = regexp.MustCompile(`\bpython[0-9.]*\b`)
	pyWriteRE     = regexp.MustCompile(`write_text|write_bytes|\.write\(|open\([^)]*['"][wax]`)
	pyPathRE      = regexp.MustCompile(`(?:open\(\s*|Path\(\s*)['"]([^'"]+)['"]`)
	heredocRE     = regexp.MustCompile(`<<-?\s*['"]?\w+`)
	catTeeRE      = regexp.MustCompile(`\b(?:cat\s*>>?|tee(?:\s+-a)?)\s*(\S+)`)
	tickBoxRE     = regexp.MustCompile(`\\?\[ \\?\]|\\?\[xX\\?\]`)
)

// tempPath reports whether p lies under a temporary directory.
func tempPath(p string) bool {
	p = strings.Trim(p, `'"`)
	for _, pre := range []string{"/tmp/", "/var/tmp/", "/private/tmp/", "/var/folders/", "/dev/null", "$TMPDIR", "${TMPDIR}", "$(mktemp"} {
		if strings.HasPrefix(p, pre) {
			return true
		}
	}
	return false
}

// scriptedEdit reports whether a shell command edits a file by script instead
// of with the Edit tool (sed -i, perl -pi, a python heredoc that writes, a cat
// or tee heredoc), and whether it ticks a checkbox.
func scriptedEdit(cmd string) (hit, tick bool) {
	if cmd == "" {
		return false, false
	}
	switch {
	case sedInPlaceRE.MatchString(cmd), perlInPlaceRE.MatchString(cmd):
		hit = true
	case pythonRE.MatchString(cmd) && heredocRE.MatchString(cmd) && pyWriteRE.MatchString(cmd):
		hit = true
		if paths := pyPathRE.FindAllStringSubmatch(cmd, -1); len(paths) > 0 {
			hit = false
			for _, m := range paths {
				if !tempPath(m[1]) {
					hit = true
				}
			}
		}
	case heredocRE.MatchString(cmd):
		for _, m := range catTeeRE.FindAllStringSubmatch(cmd, -1) {
			if !tempPath(m[1]) {
				hit = true
			}
		}
	}
	return hit, hit && tickBoxRE.MatchString(cmd)
}

// editGuardReminder is the PostToolUse answer that adds the reminder to the
// model's context.
func editGuardReminder(tick bool) string {
	text := "qrtx: that command edited a file by script (sed -i, perl -pi, a python or shell heredoc). Use the Edit tool (or Write for a new file) instead, so the diff is visible, and run tests, commits and pushes as their own calls."
	if tick {
		text += " To tick a task checkbox use `qrtx change tick --change <slug> <id>`."
	}
	out := map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":     "PostToolUse",
		"additionalContext": text,
	}}
	b, _ := json.Marshal(out)
	return string(b)
}

// runEditGuard prints the reminder after a scripted edit. It is silent for
// every other tool and command, outside a qrtx project and when .sdd.yaml
// sets edit_guard: off, and never fails.
func runEditGuard(hook hookInput, stdout io.Writer) error {
	if hook.ToolName != "Bash" {
		return nil
	}
	hit, tick := scriptedEdit(hook.ToolInput.Command)
	if !hit {
		return nil
	}
	cwd := hook.Cwd
	if cwd == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil
		}
		cwd = wd
	}
	root, ok := qrtx.ProjectRoot(cwd)
	if !ok {
		return nil
	}
	if cfg, err := qrtx.LoadRepoConfig(root); err == nil && strings.EqualFold(strings.TrimSpace(cfg.EditGuard), "off") {
		return nil
	}
	_, _ = fmt.Fprintln(stdout, editGuardReminder(tick))
	return nil
}

func readHook(args []string) hookInput {
	var h hookInput
	if hasFlag(args, "--hook") {
		raw, _ := io.ReadAll(io.LimitReader(hookStdin, 1<<20))
		_ = json.Unmarshal(raw, &h)
	}
	return h
}

// hookSilent reports whether a hook-mode sync command should do nothing:
// user-wide hooks fire in every session, so heartbeat, begin, end and inbox
// act only when both the hook's cwd (the process cwd when the hook gives
// none, ignoring $QRTX_REPO) and root lie in a qrtx project.
func hookSilent(cmd, cwd, root string) bool {
	switch cmd {
	case "heartbeat", "begin", "end", "inbox", "edit-guard":
	default:
		return false
	}
	if cwd == "" {
		wd, err := os.Getwd()
		if err != nil {
			return true
		}
		cwd = wd
	}
	return !qrtx.InProject(cwd) || !qrtx.IsProject(root)
}

func runSync(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		fmt.Fprintf(stderr, syncUsage, qrtx.CLIName)
		return fmt.Errorf("missing sync subcommand")
	}
	if hasFlag(args, "--no-daemon") {
		qrtx.NoDaemon = true
	}
	hook := readHook(args)
	if args[0] == "edit-guard" {
		return runEditGuard(hook, stdout)
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	if hook.Cwd != "" && os.Getenv(qrtx.EnvRepo) == "" {
		if wd, err := os.Getwd(); err == nil && wd != hook.Cwd {
			if err := os.Chdir(hook.Cwd); err == nil {
				if r, err := qrtx.RepoRoot(); err == nil {
					root = r
				}
				_ = os.Chdir(wd)
			}
		}
	}
	if hasFlag(args, "--hook") && hookSilent(args[0], hook.Cwd, root) {
		return nil
	}
	who := qrtx.ResolveSession(root, flagValue(args, "--session"), hook.SessionID)
	if who.Unattributed && !hasFlag(args, "--hook") {
		switch args[0] {
		case "heartbeat", "begin", "end", "claim", "inbox":
			fmt.Fprintln(stderr, "warning: no session id; set QRTX_SESSION or run inside a qrtx-hooked session")
		}
	}
	now := time.Now()
	// Hook-facing commands never fail the caller: a failing UserPromptSubmit
	// hook would block the user's prompt.
	soft := func(err error) error {
		if err != nil {
			fmt.Fprintf(stderr, "qrtx sync %s: warning: %v\n", args[0], err)
		}
		return nil
	}
	switch args[0] {
	case "heartbeat":
		res, err := qrtx.Heartbeat(root, who, now, true)
		if err == nil && !hasFlag(args, "--quiet") {
			switch {
			case res.Debounced:
				fmt.Fprintf(stdout, "%s: lease recent, nothing to do\n", who.ID)
			default:
				fmt.Fprintf(stdout, "%s: lease until %s\n", who.ID, res.LeaseUntil.Format(time.RFC3339))
			}
			if res.DaemonStarted {
				fmt.Fprintln(stdout, "started sync daemon")
			}
		}
		return soft(err)
	case "begin":
		return soft(qrtx.BeginSession(root, who, now, os.Getenv("CLAUDE_ENV_FILE"), true))
	case "end":
		return soft(qrtx.EndSession(root, who, now))
	case "claim":
		pos := positionals(args[1:], "--session")
		if len(pos) != 1 {
			return fmt.Errorf("sync claim: pass one key (an issue ref such as github:12, or <slug>/<task id>)")
		}
		release := hasFlag(args, "--release")
		err := qrtx.Claim(root, who, pos[0], release, now, true)
		var held *qrtx.ClaimHeldError
		switch {
		case errors.Is(err, qrtx.ErrSyncNotEnabled):
			fmt.Fprintln(stdout, "sync not enabled; claim skipped")
			return nil
		case errors.As(err, &held):
			return err
		case err != nil:
			return err
		case release:
			fmt.Fprintf(stdout, "released %s\n", pos[0])
		default:
			fmt.Fprintf(stdout, "claimed %s for %s\n", pos[0], who.ID)
		}
		return nil
	case "inbox":
		wait := time.Duration(0)
		if hasFlag(args, "--hook") {
			wait = time.Second
		}
		// Only the brief text output is cut short; what it leaves out stays
		// unread for the next inbox.
		limit := 0
		if hasFlag(args, "--brief") && !hasFlag(args, "--json") {
			limit = 10
		}
		evs, more, err := qrtx.InboxLimit(root, who, now, wait, limit)
		offer := hasFlag(args, "--hook") && !hasFlag(args, "--json")
		if err != nil {
			if hasFlag(args, "--hook") {
				if offer {
					qrtx.OfferProposals(root, now, stdout)
				}
				return soft(err)
			}
			return err
		}
		if hasFlag(args, "--json") {
			if evs == nil {
				evs = []qrtx.SyncEvent{}
			}
			return writeJSON(stdout, evs)
		}
		if len(evs) > 0 && hasFlag(args, "--hook") {
			fmt.Fprintln(stdout, "Other qrtx sessions since your last prompt:")
		}
		for _, e := range evs {
			fmt.Fprintf(stdout, "- %s\n", e.Summary())
		}
		if more > 0 {
			fmt.Fprintf(stdout, "…and %d more (%s sync inbox)\n", more, qrtx.CLIName)
		}
		if offer {
			qrtx.OfferProposals(root, now, stdout)
		}
		return nil
	case "watch":
		var last int64 = -1
		for {
			evs, err := qrtx.EventsAfter(root, last)
			if err != nil {
				return err
			}
			if last < 0 {
				if len(evs) > 0 {
					last = evs[len(evs)-1].Seq
				} else {
					last = 0
				}
				evs = nil
			}
			for _, e := range evs {
				if hasFlag(args, "--json") {
					b, _ := json.Marshal(e)
					fmt.Fprintln(stdout, string(b))
				} else {
					fmt.Fprintf(stdout, "%s %s\n", e.At.Local().Format("15:04:05"), e.Summary())
				}
				last = e.Seq
			}
			if f, ok := stdout.(interface{ Sync() error }); ok {
				_ = f.Sync()
			}
			select {
			case <-watchStop:
				return nil
			case <-time.After(watchPoll):
			}
		}
	case "status":
		st, err := qrtx.ReadSyncStatus(root, now)
		if err != nil {
			return err
		}
		if hasFlag(args, "--json") {
			return writeJSON(stdout, st)
		}
		if !st.Enabled {
			fmt.Fprintf(stdout, "sync not enabled here (run %s sync heartbeat, or install hooks with %s skills install --hooks)\n", qrtx.CLIName, qrtx.CLIName)
			fmt.Fprintf(stdout, "outbox: %d pending\n", st.Outbox)
			return nil
		}
		if st.Daemon != nil {
			fmt.Fprintf(stdout, "daemon: running (pid %d since %s)\n", st.Daemon.PID, st.Daemon.Started.Local().Format(time.RFC3339))
		} else {
			fmt.Fprintln(stdout, "daemon: not running")
		}
		sort.Slice(st.Sessions, func(i, j int) bool { return st.Sessions[i].ID < st.Sessions[j].ID })
		for _, s := range st.Sessions {
			state := "expired"
			if s.Live {
				state = "live until " + s.LeaseUntil.Local().Format("15:04:05")
			}
			id := s.ID
			if s.Unattributed {
				id += " (unattributed)"
			}
			fmt.Fprintf(stdout, "session %s  %s  %s %s\n", id, state, s.Worktree, s.Branch)
		}
		for _, c := range st.Claims {
			fmt.Fprintf(stdout, "claim %s  by %s\n", c.Key, c.Session)
		}
		fmt.Fprintf(stdout, "outbox: %d pending\n", st.Outbox)
		return nil
	case "stop":
		was, err := qrtx.StopDaemon(root, 5*time.Second)
		if err != nil {
			return err
		}
		if was {
			fmt.Fprintln(stdout, "sync daemon stopped")
		} else {
			fmt.Fprintln(stdout, "sync daemon not running")
		}
		return nil
	case "serve":
		return qrtx.RunDaemon(root, stdout)
	default:
		fmt.Fprintf(stderr, syncUsage, qrtx.CLIName)
		return fmt.Errorf("unknown sync subcommand: %s", args[0])
	}
}

// watchStop ends `sync watch` (tests); watchPoll is its polling interval.
var (
	watchStop chan struct{}
	watchPoll = 500 * time.Millisecond
)
