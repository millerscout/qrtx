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

const syncUsage = "Usage: %s sync heartbeat|begin|end [--session id] [--hook] [--quiet] [--no-daemon] | claim <key> [--release] | inbox [--json] [--brief] [--hook] | edit-guard --hook | rotate --hook | compact --hook | watch [--json] | status [--json] | stop | serve\n"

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
	// AgentID is set only on the hooks of a call made by an agent inside the
	// session.
	AgentID string `json:"agent_id"`
	// Trigger is auto or manual on PreCompact; Source is startup, resume,
	// clear, compact or fork on SessionStart.
	Trigger   string `json:"trigger"`
	Source    string `json:"source"`
	ToolInput struct {
		Command  string `json:"command"`
		FilePath string `json:"file_path"`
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

// The kinds of span the heredoc scanner tracks.
const (
	spanSub     = iota // $( … ), <( … ), >( … ) or ` … `: an unquoted command
	spanGroup          // ( … ) subshell
	spanBrace          // { … } group
	spanKeyword        // if, case, while, until, for, select … fi, esac, done
	spanDQ             // " … "
)

type shSpan struct {
	kind   int
	close  byte // ')' or '`' for spanSub
	dollar bool // spanSub opened by $(
}

// heredocOp is a heredoc operator the scanner found, with what the data test
// needs to know about where it sits.
type heredocOp struct {
	start, end int // the operator, from << to the end of its delimiter
	delim      string
	quoted     bool
	lineStart  int  // start of the top-level line that holds it
	topLevel   bool // outside every span
	inDQSub    bool // directly inside a "$( … )" at top level
	unsafe     bool // something before it can run or redirect cat
}

// gitMessageCmd is a git or gh command that takes a message: git with at most
// a -C <plain word> before commit, tag or notes (never -c, which can run the
// message), or gh pr, issue or release.
const gitMessageCmd = "(?:git(?:[ \t]+-C[ \t]+[^- \t\n$`()|;&<>'\"\\\\][^ \t\n$`()|;&<>'\"\\\\]*)?[ \t]+(?:commit|tag|notes)|gh[ \t]+(?:pr|issue|release))\\b"

var (
	shAssignWordRE  = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\+?=`)
	shArrayAssignRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\[[^]]*\]\+?=`)
	shRedirRE       = regexp.MustCompile(`^[0-9]*>>?(.*)$`)
	gitMessageRE    = regexp.MustCompile("^[ \t]*(?:[A-Za-z_][A-Za-z0-9_]*=[^ \t$`()|;&<>]*[ \t]+)*" + gitMessageCmd + "[^\n$`()|;&<>]*[ \t](?:-[A-Za-z]*m|--message|--body|-b|--title|-t)(?:[ \t]+|=)\"\\$\\(cat[ \t]+$")
	gitMessageEnd   = regexp.MustCompile(`^\)"[ \t]*(?:2>&1[ \t]*)?(?:$|\n|&&|;)`)
	// gitFileRE is a git or gh command that reads its message from stdin
	// (-F -, --file=-, --body-file -), with no NAME=value prefix (D6).
	gitFileRE = regexp.MustCompile("^[ \t]*" + gitMessageCmd + "[^\n$`()|;&<>{}\\\\]*[ \t](?:-F[ \t]+-|--file(?:=|[ \t]+)-|--body-file(?:=|[ \t]+)-)(?:[ \t][^\n$`()|;&<>{}\\\\]*)?$")
	// stderrToStdoutRE is a whole-word 2>&1, the one & a data segment may hold (D5).
	stderrToStdoutRE = regexp.MustCompile(`(^|[ \t])2>&1([ \t]|$)`)
	cdTempRE         = regexp.MustCompile(`^[ \t]*cd[ \t]+(\S+)[ \t]*$`)
)

// editorFlag reports whether s holds a flag that opens an editor on the
// message (-e, --edit, --editor, -c, or a short cluster with e or c), which
// may run it through GIT_EDITOR.
func editorFlag(s string) bool {
	for _, f := range strings.Fields(s) {
		switch {
		case f == "-e", f == "-c", strings.HasPrefix(f, "--editor"), strings.HasPrefix(f, "--reedit"),
			// git takes any unambiguous abbreviation: --e, --ed, --edi.
			len(f) >= 3 && strings.HasPrefix("--edit", f):
			return true
		case len(f) > 2 && f[0] == '-' && f[1] != '-' && strings.ContainsAny(f, "ec") && strings.Trim(f[1:], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") == "":
			return true
		}
	}
	return false
}

// relativeTarget reports whether t is a plain relative path that stays in
// the current directory's tree: no leading /, ~, $ or -, and no .. part.
func relativeTarget(t string) bool {
	t = strings.Trim(t, `'"`)
	if t == "" || strings.ContainsAny(t[:1], "/~$-") || strings.ContainsAny(t, "$`\\'\"") {
		return false
	}
	for _, part := range strings.Split(t, "/") {
		if part == ".." {
			return false
		}
	}
	return true
}

// cdTempDir reports whether the shell is surely in a literal temporary
// directory at pos (D4): the last cd on pos's line before it is a whole
// segment `cd <temp dir>` that starts the line or follows &&, and only && joins
// it to the command at pos. Any other cd, pushd or popd, a ; or || after it, or
// a subshell, brace, backtick or backslash on the line makes it unknown.
func cdTempDir(cmd string, pos int) bool {
	prefix := cmd[strings.LastIndexByte(cmd[:pos], '\n')+1 : pos]
	if strings.ContainsAny(prefix, "(){}`\\") {
		return false
	}
	type segment struct{ text, sep string }
	var segs []segment
	sep, start := "", 0
	for i := 0; i < len(prefix); {
		c := prefix[i]
		switch {
		case c == '\'' || c == '"':
			end := strings.IndexByte(prefix[i+1:], c)
			if end < 0 {
				return false
			}
			i += end + 2
		case c == '>' && i+1 < len(prefix) && prefix[i+1] == '&':
			i += 2
		case strings.HasPrefix(prefix[i:], "&&"), strings.HasPrefix(prefix[i:], "||"):
			segs = append(segs, segment{prefix[start:i], sep})
			sep = prefix[i : i+2]
			i += 2
			start = i
		case c == ';' || c == '|' || c == '&':
			segs = append(segs, segment{prefix[start:i], sep})
			sep = string(c)
			i++
			start = i
		default:
			i++
		}
	}
	// The last piece is the start of the command at pos: only its separator counts.
	segs = append(segs, segment{prefix[start:], sep})
	known := false
	for k, s := range segs {
		if s.sep != "" && s.sep != "&&" {
			known = false
		}
		if k == len(segs)-1 {
			break
		}
		if m := cdTempRE.FindStringSubmatch(s.text); m != nil {
			known = (s.sep == "" || s.sep == "&&") && cdTempArg(m[1])
			continue
		}
		for _, w := range strings.Fields(s.text) {
			// A quote inside a word can spell cd (c""d), so it counts as one.
			if strings.ContainsAny(strings.Trim(w, `'"`), `'"`) {
				known = false
			}
			switch strings.Trim(w, `'"`) {
			case "cd", "pushd", "popd", "chdir":
				known = false
			}
		}
	}
	return known
}

// cdTempArg reports whether a is a literal temporary directory.
func cdTempArg(a string) bool {
	if len(a) >= 2 && (a[0] == '\'' || a[0] == '"') && a[len(a)-1] == a[0] {
		a = a[1 : len(a)-1]
	}
	if !strings.HasPrefix(a, "/") || strings.HasPrefix(a, "/dev") || strings.ContainsAny(a, "$`\\'\"") {
		return false
	}
	for _, part := range strings.Split(a, "/") {
		if part == ".." {
			return false
		}
	}
	return tempPath(strings.TrimSuffix(a, "/") + "/")
}

// dataBodiesRemoved returns cmd without the bodies of heredocs that are data:
// a cat or tee at the start of a top-level line, with a quoted delimiter,
// writing only to plain files, or the "$(cat <<'EOF'" message of a git or gh
// command. The shell never runs or expands such a body, so the edit guard
// leaves it out. Every other body stays, and so does a body whose end line is
// missing; when the scanner cannot follow the command it stops removing.
func dataBodiesRemoved(cmd string) string {
	var drop [][2]int
	var stack []shSpan
	var pending []heredocOp
	var seps [][2]int // top-level && and ; (D1)
	lineStart, cmdPos, unsafe := 0, true, false
	n := len(cmd)
	top := func() int {
		if len(stack) == 0 {
			return -1
		}
		return stack[len(stack)-1].kind
	}
	// skipBalanced returns the index after the byte that balances the open
	// byte at i, or -1.
	skipBalanced := func(i int, open, close byte) int {
		depth := 0
		for ; i < n; i++ {
			switch cmd[i] {
			case open:
				depth++
			case close:
				depth--
				if depth == 0 {
					return i + 1
				}
			}
		}
		return -1
	}
	wordStart := func(i int) bool {
		return i == 0 || strings.IndexByte(" \t\n;&|(", cmd[i-1]) >= 0
	}
	i := 0
scan:
	for i < n {
		c := cmd[i]
		if top() == spanDQ {
			switch {
			case c == '\\':
				i += 2
			case c == '"':
				stack = stack[:len(stack)-1]
				i++
			case strings.HasPrefix(cmd[i:], "$(("):
				if i = skipBalanced(i+1, '(', ')'); i < 0 {
					break scan
				}
			case strings.HasPrefix(cmd[i:], "$("):
				stack = append(stack, shSpan{kind: spanSub, close: ')', dollar: true})
				cmdPos = true
				i += 2
			case strings.HasPrefix(cmd[i:], "${"):
				if i = skipBalanced(i+1, '{', '}'); i < 0 {
					break scan
				}
			case c == '`':
				stack = append(stack, shSpan{kind: spanSub, close: '`'})
				cmdPos = true
				i++
			default:
				i++
			}
			continue
		}
		switch {
		case c == '\\':
			i += 2
		case c == '\'':
			end := strings.IndexByte(cmd[i+1:], '\'')
			if end < 0 {
				break scan
			}
			i += end + 2
			cmdPos = false
		case c == '"':
			stack = append(stack, shSpan{kind: spanDQ})
			cmdPos = false
			i++
		case c == '`':
			if len(stack) > 0 && stack[len(stack)-1].close == '`' {
				stack = stack[:len(stack)-1]
			} else {
				stack = append(stack, shSpan{kind: spanSub, close: '`'})
				cmdPos = true
			}
			i++
		case c == '#' && wordStart(i):
			if nl := strings.IndexByte(cmd[i:], '\n'); nl >= 0 {
				i += nl
			} else {
				i = n
			}
		case strings.HasPrefix(cmd[i:], "$(("), strings.HasPrefix(cmd[i:], "(("):
			// Arithmetic: << in it is a shift, not an operator.
			if c == '$' {
				i++
			}
			if i = skipBalanced(i, '(', ')'); i < 0 {
				break scan
			}
		case strings.HasPrefix(cmd[i:], "$("), strings.HasPrefix(cmd[i:], "<("), strings.HasPrefix(cmd[i:], ">("):
			if c == '>' {
				unsafe = true
			}
			stack = append(stack, shSpan{kind: spanSub, close: ')', dollar: c == '$'})
			cmdPos = true
			i += 2
		case strings.HasPrefix(cmd[i:], "${"):
			if i = skipBalanced(i+1, '{', '}'); i < 0 {
				break scan
			}
		case c == '(':
			// name() defines a function, which may shadow cat or tee.
			if strings.HasPrefix(strings.TrimLeft(cmd[i+1:], " \t"), ")") {
				unsafe = true
			}
			stack = append(stack, shSpan{kind: spanGroup})
			cmdPos = true
			i++
		case c == ')':
			if t := top(); t == spanGroup || (t == spanSub && stack[len(stack)-1].close == ')') {
				stack = stack[:len(stack)-1]
			}
			cmdPos = true
			i++
		case strings.HasPrefix(cmd[i:], "<<<"):
			i += 3
		case strings.HasPrefix(cmd[i:], "<<"):
			op := heredocOp{start: i, lineStart: lineStart, unsafe: unsafe}
			j := i + 2
			if j < n && cmd[j] == '-' {
				j++
			}
			for j < n && (cmd[j] == ' ' || cmd[j] == '\t') {
				j++
			}
			var delim strings.Builder
			for j < n && strings.IndexByte(" \t\n;&|<>()", cmd[j]) < 0 {
				switch cmd[j] {
				case '\'', '"':
					end := strings.IndexByte(cmd[j+1:], cmd[j])
					if end < 0 {
						break scan
					}
					delim.WriteString(cmd[j+1 : j+1+end])
					op.quoted = true
					j += end + 2
				case '\\':
					op.quoted = true
					if j+1 < n {
						delim.WriteByte(cmd[j+1])
					}
					j += 2
				default:
					delim.WriteByte(cmd[j])
					j++
				}
			}
			op.end, op.delim = j, delim.String()
			op.topLevel = len(stack) == 0
			op.inDQSub = len(stack) == 2 && stack[0].kind == spanDQ && stack[1].kind == spanSub && stack[1].dollar
			if op.delim != "" {
				pending = append(pending, op)
			}
			cmdPos = false
			i = j
		case c == '\n':
			if len(pending) > 0 {
				pos := i + 1
				for _, op := range pending {
					body, found := pos, false
					for pos < n {
						eol := strings.IndexByte(cmd[pos:], '\n')
						line := cmd[pos:]
						if eol >= 0 {
							line = cmd[pos : pos+eol]
						}
						if strings.Trim(line, " \t") == op.delim {
							found = true
							break
						}
						if eol < 0 {
							pos = n
						} else {
							pos += eol + 1
						}
					}
					if !found {
						break scan
					}
					if heredocData(cmd, op, pending, seps, i, pos) {
						drop = append(drop, [2]int{body, pos})
					}
					if eol := strings.IndexByte(cmd[pos:], '\n'); eol >= 0 {
						pos += eol + 1
					} else {
						pos = n
					}
				}
				pending = nil
				if len(stack) == 0 {
					lineStart = pos
				}
				cmdPos = true
				i = pos
				continue
			}
			if len(stack) == 0 {
				lineStart = i + 1
			}
			cmdPos = true
			i++
		case c == ';' || c == '&' || c == '|':
			cmdPos = true
			switch {
			case strings.HasPrefix(cmd[i:], "&&"):
				if len(stack) == 0 {
					seps = append(seps, [2]int{i, i + 2})
				}
				i += 2
			case strings.HasPrefix(cmd[i:], "||"), strings.HasPrefix(cmd[i:], ";;"):
				i += 2
			case c == ';' && len(stack) == 0:
				seps = append(seps, [2]int{i, i + 1})
				i++
			default:
				i++
			}
		case c == ' ' || c == '\t' || c == '<' || c == '>':
			i++
		default:
			j := i
			for j < n && strings.IndexByte(" \t\n;&|()<>'\"`$\\", cmd[j]) < 0 {
				j++
			}
			if j == i {
				i++
				continue
			}
			word := cmd[i:j]
			if cmdPos {
				switch word {
				case "{":
					stack = append(stack, shSpan{kind: spanBrace})
				case "}":
					if top() == spanBrace {
						stack = stack[:len(stack)-1]
					}
				case "if", "while", "until":
					stack = append(stack, shSpan{kind: spanKeyword})
				case "case", "for", "select":
					stack = append(stack, shSpan{kind: spanKeyword})
					cmdPos = false
				case "fi", "esac", "done":
					if top() == spanKeyword {
						stack = stack[:len(stack)-1]
					}
				case "then", "do", "else", "elif", "!", "time":
				case "exec", "alias", "function", "enable", "hash",
					// These can define cat for the segments after them (D3).
					"eval", "source", ".", "command", "builtin", "trap", "mapfile", "readarray":
					unsafe = true
					cmdPos = false
				case "git":
					// git config can set an editor or alias that runs a message.
					rest := cmd[j:]
					if end := strings.IndexAny(rest, "\n;&|"); end >= 0 {
						rest = rest[:end]
					}
					for _, f := range strings.Fields(rest) {
						if f == "config" {
							unsafe = true
						}
					}
					cmdPos = false
				default:
					if !shAssignWordRE.MatchString(word) {
						cmdPos = false
					}
				}
			}
			// A PATH change anywhere (export PATH=…, declare PATH=…, zsh
			// path=(…)) may make cat or tee another program; a command-table
			// entry (BASH_CMDS[cat]=, functions[cat]=) may redefine it; an
			// editor or GIT_* setting may run a git message (D3, D6).
			if m := shAssignWordRE.FindStringSubmatch(word); m != nil {
				switch {
				case m[1] == "PATH", m[1] == "path", m[1] == "fpath", m[1] == "EDITOR", m[1] == "VISUAL", strings.HasPrefix(m[1], "GIT_"):
					unsafe = true
				}
			}
			if shArrayAssignRE.MatchString(word) {
				unsafe = true
			}
			i = j
		}
	}
	if len(drop) == 0 {
		return cmd
	}
	var b strings.Builder
	last := 0
	for _, d := range drop {
		b.WriteString(cmd[last:d[0]])
		last = d[1]
	}
	b.WriteString(cmd[last:])
	return b.String()
}

// heredocData reports whether the body of op is data. ops are the operators
// of op's line, seps the top-level && and ; of the command, nl is the newline
// that ends op's line, and bodyEnd is where op's end line starts. Only the
// segment that owns op, between the separators around it, is judged (D1).
func heredocData(cmd string, op heredocOp, ops []heredocOp, seps [][2]int, nl, bodyEnd int) bool {
	if !op.quoted || op.unsafe {
		return false
	}
	segStart, segEnd := op.lineStart, nl
	for _, s := range seps {
		if s[0] >= op.lineStart && s[1] <= op.start {
			segStart = s[1]
		}
		if s[0] >= op.end && s[0] < segEnd {
			segEnd = s[0]
		}
	}
	if op.inDQSub {
		head := cmd[segStart:op.start]
		if len(ops) != 1 || strings.Trim(cmd[op.end:nl], " \t") != "" || !gitMessageRE.MatchString(head) || editorFlag(head) {
			return false
		}
		rest := cmd[bodyEnd:]
		if eol := strings.IndexByte(rest, '\n'); eol >= 0 {
			rest = rest[eol+1:]
		} else {
			rest = ""
		}
		return gitMessageEnd.MatchString(rest)
	}
	if !op.topLevel {
		return false
	}
	// The segment with every operator in it blanked out.
	var line strings.Builder
	last := segStart
	for _, o := range ops {
		if o.end <= segStart || o.start >= segEnd {
			continue
		}
		if !o.topLevel || o.start < last {
			return false
		}
		line.WriteString(cmd[last:o.start])
		line.WriteByte(' ')
		last = o.end
	}
	line.WriteString(cmd[last:segEnd])
	rest := stderrToStdoutRE.ReplaceAllString(line.String(), "$1 $2")
	if strings.ContainsAny(rest, "\n\\|;&`$()<{}") {
		return false
	}
	// git commit -F - and the like read the body as their message (D6).
	if gitFileRE.MatchString(rest) {
		return !editorFlag(rest)
	}
	// A relative target counts as temporary after a trusted cd (D4).
	temp := func(t string) bool {
		return tempPath(t) || (relativeTarget(t) && cdTempDir(cmd, op.start))
	}
	fields := strings.Fields(rest)
	k := 0
	for k < len(fields) && shAssignWordRE.MatchString(fields[k]) {
		k++
	}
	if k == len(fields) || (fields[k] != "cat" && fields[k] != "tee") {
		return false
	}
	// Every file the line writes must be temporary: a body written to a repo
	// file is an edit, and the header checks do not see every operand order.
	tee := fields[k] == "tee"
	for k++; k < len(fields); k++ {
		f := fields[k]
		if !strings.Contains(f, ">") {
			if tee && !strings.HasPrefix(f, "-") && !temp(f) {
				return false
			}
			continue
		}
		m := shRedirRE.FindStringSubmatch(f)
		if m == nil {
			return false
		}
		target := m[1]
		if target == "" {
			if k+1 == len(fields) {
				return false
			}
			k++
			target = fields[k]
		}
		target = strings.Trim(target, `'"`)
		if strings.Contains(target, ">") || strings.HasPrefix(target, "/dev/") || !temp(target) {
			return false
		}
	}
	return true
}

var (
	msgAssignRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	msgShortRE  = regexp.MustCompile(`^-[A-Za-z]*m$`)
	msgLongRE   = regexp.MustCompile(`^(?:--message|--body|--title)=`)
)

// msgFlag reports whether w is a flag whose next word is a message.
func msgFlag(w string) bool {
	switch w {
	case "--message", "--body", "-b", "--title", "-t":
		return true
	}
	return msgShortRE.MatchString(w)
}

// wholeQuoted reports whether w is one quoted string, from its first byte to
// its last.
func wholeQuoted(w string) bool {
	if len(w) < 2 || (w[0] != '\'' && w[0] != '"') {
		return false
	}
	for k := 1; k < len(w); k++ {
		switch {
		case w[k] == '\\' && w[0] == '"':
			k++
		case w[k] == w[0]:
			return k == len(w)-1
		}
	}
	return false
}

// messageCommand judges the words of a command that starts with git or gh:
// decided is false while more words are needed, ok says it takes a message
// (git [-C <plain word>] commit|tag|notes, gh pr|issue|release).
func messageCommand(words []string) (decided, ok bool) {
	plain := func(w string) bool { return w != "" && !strings.ContainsAny(w, `'"$`+"`\\") }
	switch words[0] {
	case "gh":
		if len(words) < 2 {
			return false, false
		}
		return true, words[1] == "pr" || words[1] == "issue" || words[1] == "release"
	case "git":
		if len(words) < 2 {
			return false, false
		}
		sub := words[1]
		if sub == "-C" {
			if len(words) < 4 {
				return false, false
			}
			if !plain(words[2]) || strings.HasPrefix(words[2], "-") {
				return true, false
			}
			sub = words[3]
		}
		return true, sub == "commit" || sub == "tag" || sub == "notes"
	}
	return true, false
}

// quotedMessagesRemoved returns cmd without the text of quoted message
// arguments (-m "…", --body '…') of git commit|tag|notes and gh pr|issue|
// release at command position: the shell hands that text to git as data, so
// a `sed -i` inside it is no edit. A double-quoted text is cut only when it
// holds no unescaped backtick or $( (D3). The scan stops, and leaves the rest
// of cmd as it is, at anything it cannot follow: a heredoc, $' or $", an
// unquoted $( or backtick, a comment, an unterminated quote (D4).
func quotedMessagesRemoved(cmd string) string {
	var out strings.Builder
	n, last, i := len(cmd), 0, 0
	cmdPos, decided, isMsg, flag := true, false, false, false
	var words []string
	bail := func() string {
		out.WriteString(cmd[last:])
		return out.String()
	}
	for i < n {
		c := cmd[i]
		switch c {
		case ' ', '\t':
			i++
			continue
		case '\n', ';', '&', '|', '(', ')':
			cmdPos, decided, isMsg, flag, words = true, false, false, false, nil
			i++
			continue
		case '<', '>':
			if strings.HasPrefix(cmd[i:], "<<") {
				return bail()
			}
			i++
			continue
		}
		// Read one word.
		j := i
	word:
		for j < n {
			switch d := cmd[j]; d {
			case ' ', '\t', '\n', ';', '&', '|', '(', ')', '<', '>':
				break word
			case '\\':
				j += 2
			case '`':
				return bail()
			case '#':
				if j == i {
					return bail()
				}
				j++
			case '$':
				if j+1 < n && strings.IndexByte("('\"", cmd[j+1]) >= 0 {
					return bail()
				}
				j++
			case '\'':
				end := strings.IndexByte(cmd[j+1:], '\'')
				if end < 0 {
					return bail()
				}
				j += end + 2
			case '"':
				k := j + 1
				for k < n && cmd[k] != '"' {
					switch {
					case cmd[k] == '\\':
						k++
					case cmd[k] == '`', cmd[k] == '$' && k+2 < n && (cmd[k+1] == '(' || cmd[k+1] == '{' && cmd[k+2] == '('):
						// $(, a backtick, or the zsh ${(e)…} flags that evaluate text.
						return bail()
					}
					k++
				}
				if k >= n {
					return bail()
				}
				j = k + 1
			default:
				j++
			}
		}
		if j > n {
			return bail()
		}
		w := cmd[i:j]
		switch {
		case cmdPos && msgAssignRE.MatchString(w):
		case cmdPos:
			cmdPos, words = false, []string{w}
			decided, isMsg = messageCommand(words)
		case !decided:
			words = append(words, w)
			decided, isMsg = messageCommand(words)
		case isMsg:
			switch loc := msgLongRE.FindString(w); {
			case flag && wholeQuoted(w):
				out.WriteString(cmd[last : i+1])
				last = j - 1
				flag = false
			case loc != "" && wholeQuoted(w[len(loc):]):
				out.WriteString(cmd[last : i+len(loc)+1])
				last = j - 1
			default:
				flag = msgFlag(w)
			}
		}
		i = j
	}
	return bail()
}

// scriptedEdit reports whether a shell command edits a file by script instead
// of with the Edit tool (sed -i, perl -pi, a python heredoc that writes, a cat
// or tee heredoc), and whether it ticks a checkbox.
func scriptedEdit(cmd string) (hit, tick bool) {
	if cmd == "" {
		return false, false
	}
	// A quoted git or gh message is data too (edit-guard-quoted-message).
	cmd = quotedMessagesRemoved(cmd)
	// A cat or tee body is data: what it says is not run (D1).
	cmd = dataBodiesRemoved(cmd)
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
			if !tempPath(target) && !(relativeTarget(target) && cdTempDir(cmd, m[0])) {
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
	// A tick of a task may be what carries the context past a limit, also
	// when the same command carries a scripted edit.
	if slug, ok := tickSlug(hook.ToolInput.Command); ok {
		if out := midTurnLine(hook, "", slug); out != "" {
			fmt.Fprintln(stdout, out)
		}
	}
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
	case "heartbeat", "begin", "end", "inbox", "edit-guard", "compact":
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
	if args[0] == "rotate" {
		if !hasFlag(args, "--hook") {
			return fmt.Errorf("sync rotate: run it as a hook (--hook)")
		}
		return runRotate(hook, stdout)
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
		err := soft(qrtx.BeginSession(root, who, now, os.Getenv("CLAUDE_ENV_FILE"), true))
		if hasFlag(args, "--hook") {
			if line := compactedLine(root, hook, who, now); line != "" {
				fmt.Fprintln(stdout, line)
			}
		}
		return err
	case "compact":
		if !hasFlag(args, "--hook") {
			return fmt.Errorf("sync compact: run it as a hook (--hook)")
		}
		runCompact(root, hook, who, now, stdout)
		return nil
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
			// Before the rotation line, which counts against the point.
			recordCompaction(root, hook, who)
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
			program := ""
			if st.Daemon.Exe != "" {
				program = ", " + st.Daemon.Exe
			}
			fmt.Fprintf(stdout, "daemon: running (pid %d since %s, version %s%s)\n", st.Daemon.PID, st.Daemon.Started.Local().Format(time.RFC3339), st.Daemon.Version, program)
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
			if label := qrtx.PeerLabel(s.Name, s.NameCount); label != "" {
				id += " (" + label + ")"
			}
			fmt.Fprintf(stdout, "session %s  %s  %s %s\n", id, state, s.Worktree, s.Branch)
		}
		for _, c := range st.Claims {
			by := c.Session
			if label := qrtx.PeerLabel(c.Peer, c.PeerCount); label != "" {
				by += " (" + label + ")"
			}
			fmt.Fprintf(stdout, "claim %s  by %s\n", c.Key, by)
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
