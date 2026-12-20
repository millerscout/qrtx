package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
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
	// TranscriptPath is the session's transcript, which the inbox hook reads
	// to judge the size of the context (see rotationAdvice).
	TranscriptPath string `json:"transcript_path"`
	ToolName       string `json:"tool_name"`
	ToolInput      struct {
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
	// The write sites of python code, each with the path expression it
	// writes: open(X, <a mode that writes>), Path(X).write_text( and
	// name.write_text(.
	pyOpenWriteRE = regexp.MustCompile(`open\(\s*([^,()]+?)\s*,\s*(?:mode\s*=\s*)?['"][rbt]*[wax+][a-z+]*['"]`)
	pyPathWriteRE = regexp.MustCompile(`Path\(\s*([^()]+?)\s*\)\s*\.write_(?:text|bytes)\(`)
	pyNameWriteRE = regexp.MustCompile(`\b([A-Za-z_]\w*)\.write_(?:text|bytes)\(`)
	pyArgvRE      = regexp.MustCompile(`^sys\.argv\[(\d+)\]$`)
	pyNameRE      = regexp.MustCompile(`^[A-Za-z_]\w*$`)
	// A python invocation and its arguments, up to a redirection, pipe,
	// separator or the end of the line.
	pyCmdRE = regexp.MustCompile(`\bpython[0-9.]*\b([^<>|;&\n]*)`)
	// A shell assignment, NAME=value or NAME+=value, at the start of the
	// command or after a separator or a space (not inside a subshell).
	shAssignRE = regexp.MustCompile(`(?:^|[;&|\s])([A-Za-z_][A-Za-z0-9_]*)(\+?)=("[^"]*"|'[^']*'|[^\s;&|]*)`)
	shVarRE    = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}|\$([A-Za-z_][A-Za-z0-9_]*)`)
)

// cmdHeader is the command up to the end of the line that opens the first
// heredoc: the part the shell runs, without the heredoc body.
func cmdHeader(cmd string) string {
	loc := heredocRE.FindStringIndex(cmd)
	if loc == nil {
		return cmd
	}
	if nl := strings.IndexByte(cmd[loc[1]:], '\n'); nl >= 0 {
		return cmd[:loc[1]+nl]
	}
	return cmd
}

// shellVars returns the variables the command header assigns before byte pos,
// with the quotes taken off. Only a plain assignment that ends its own
// command counts: an environment prefix (S=x cmd) does not set $S for the
// expansion of cmd, and S+=… or S=$(mktemp <path>) make $S unknown.
func shellVars(header string, pos int) map[string]string {
	vars := map[string]string{}
	for _, m := range shAssignRE.FindAllStringSubmatchIndex(header, -1) {
		if m[1] > pos {
			break
		}
		name, v := header[m[2]:m[3]], header[m[6]:m[7]]
		rest := strings.TrimLeft(header[m[1]:], " \t")
		alone := rest == "" || strings.ContainsRune(";&|\n", rune(rest[0]))
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		mktemp := strings.HasPrefix(v, "$(mktemp") && v != "$(mktemp)" && v != "$(mktemp -d)"
		if m[4] != m[5] || !alone || mktemp {
			delete(vars, name)
			continue
		}
		vars[name] = v
	}
	return vars
}

// expandVars replaces $NAME and ${NAME} with the values vars holds and leaves
// any other variable as written.
func expandVars(s string, vars map[string]string) string {
	return shVarRE.ReplaceAllStringFunc(s, func(ref string) string {
		m := shVarRE.FindStringSubmatch(ref)
		name := m[1] + m[2]
		if v, ok := vars[name]; ok {
			return v
		}
		return ref
	})
}

// shellWords splits s at spaces outside single or double quotes and takes
// the quotes off.
func shellWords(s string) []string {
	var words []string
	var cur strings.Builder
	inWord := false
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
		case c == '"' || c == '\'':
			quote, inWord = c, true
		case c == ' ' || c == '\t':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteByte(c)
			inWord = true
		}
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words
}

// pythonArgv returns sys.argv of the python invocation that reads the
// command's only heredoc: the script name (or -) and its arguments, and the
// byte where the invocation starts. ok is false when the command has more
// than one heredoc, no python invocation reads it, or it runs -c or -m.
func pythonArgv(cmd, header string) (argv []string, pos int, ok bool) {
	if len(heredocRE.FindAllStringIndex(cmd, -1)) != 1 {
		return nil, 0, false
	}
	for _, m := range pyCmdRE.FindAllStringSubmatchIndex(header, -1) {
		if !strings.HasPrefix(header[m[1]:], "<<") {
			continue
		}
		words := shellWords(header[m[2]:m[3]])
		i := 0
		for ; i < len(words) && strings.HasPrefix(words[i], "-") && words[i] != "-"; i++ {
			if !strings.HasPrefix(words[i], "--") && strings.ContainsAny(words[i], "cm") {
				return nil, 0, false
			}
		}
		return words[i:], m[0], true
	}
	return nil, 0, false
}

// pyArgvIndex reports the sys.argv index a write-site path expression stands
// for: sys.argv[N] itself, or a name assigned exactly once, on its own line,
// to sys.argv[N] or Path(sys.argv[N]). literal is set for a quoted path.
func pyArgvIndex(expr, code string) (n int, literal, ok bool) {
	if len(expr) >= 2 && (expr[0] == '"' || expr[0] == '\'') && expr[len(expr)-1] == expr[0] {
		return 0, true, true
	}
	if m := pyArgvRE.FindStringSubmatch(expr); m != nil {
		n, err := strconv.Atoi(m[1])
		return n, false, err == nil
	}
	if !pyNameRE.MatchString(expr) {
		return 0, false, false
	}
	name := regexp.QuoteMeta(expr)
	if len(regexp.MustCompile(`(?m)^[ \t]*`+name+`[ \t]*=[^=]`).FindAllStringIndex(code, -1)) != 1 {
		return 0, false, false
	}
	m := regexp.MustCompile(`(?m)^[ \t]*` + name + `[ \t]*=[ \t]*(?:Path\([ \t]*)?sys\.argv\[(\d+)\](?:[ \t]*\))?[ \t]*$`).FindStringSubmatch(code)
	if m == nil {
		return 0, false, false
	}
	n, err := strconv.Atoi(m[1])
	return n, false, err == nil
}

// pyArgvWrites returns the sys.argv indices the python code writes to. all
// is false when some write site has a path that is neither a quoted literal
// nor a sys.argv index; the caller then ignores the indices, so a write qrtx
// cannot place is judged as before.
func pyArgvWrites(code string) (idx []int, all bool) {
	all = true
	var exprs []string
	for _, re := range []*regexp.Regexp{pyOpenWriteRE, pyPathWriteRE, pyNameWriteRE} {
		for _, m := range re.FindAllStringSubmatch(code, -1) {
			exprs = append(exprs, strings.TrimSpace(m[1]))
		}
	}
	for _, e := range exprs {
		n, literal, ok := pyArgvIndex(e, code)
		switch {
		case !ok:
			all = false
		case !literal:
			idx = append(idx, n)
		}
	}
	return idx, all
}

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
	header := cmdHeader(cmd)
	switch {
	case sedInPlaceRE.MatchString(cmd), perlInPlaceRE.MatchString(cmd):
		hit = true
	case pythonRE.MatchString(cmd) && heredocRE.MatchString(cmd) && pyWriteRE.MatchString(cmd):
		var paths []string
		for _, m := range pyPathRE.FindAllStringSubmatch(cmd, -1) {
			paths = append(paths, m[1])
		}
		unknown := false
		// Arguments count only when every write site is placed: a literal
		// or a sys.argv index. Otherwise the old rule below decides.
		if idx, all := pyArgvWrites(cmd); len(idx) > 0 && all {
			argv, pos, ok := pythonArgv(cmd, header)
			vars := shellVars(header, pos)
			for _, n := range idx {
				if !ok || n < 1 || n >= len(argv) {
					unknown = true
					continue
				}
				paths = append(paths, expandVars(argv[n], vars))
			}
		}
		// A write qrtx cannot see a path for counts as an edit.
		hit = unknown || len(paths) == 0
		for _, p := range paths {
			if !tempPath(p) {
				hit = true
			}
		}
	case heredocRE.MatchString(cmd):
		for _, m := range catTeeRE.FindAllStringSubmatchIndex(cmd, -1) {
			target := expandVars(cmd[m[2]:m[3]], shellVars(header, m[0]))
			if !tempPath(target) {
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
		endRotation(root, who)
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
		// The rotation line goes last, in text hook mode only, so every
		// other line of the output stays as it was.
		advise := func() {
			if line := rotationAdvice(root, hook, who, now); line != "" {
				fmt.Fprintln(stdout, line)
			}
		}
		if err != nil {
			if hasFlag(args, "--hook") {
				if offer {
					qrtx.OfferProposals(root, now, stdout)
					advise()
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
			advise()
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
