package cli

// The arrow-key widget: a key decoder, a list or text field and its renderer.
// widget_term.go puts the terminal in raw mode for one question; everything
// here works on bytes, so tests drive it without a terminal.

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

// restoreSignals end the process; raw mode is undone first.
var restoreSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT}

type keyKind int

const (
	keyOther keyKind = iota
	keyUp
	keyDown
	keyLeft
	keyEnter
	keyBackspace
	keyEsc
	keyCancel // Ctrl-C, or Ctrl-D
	keyRune
)

type key struct {
	kind keyKind
	r    rune
}

// readKey reads one key. An Esc with nothing buffered behind it is the Esc
// key; a terminal sends a key's whole escape sequence at once.
func readKey(r *bufio.Reader) (key, error) {
	c, _, err := r.ReadRune()
	if err != nil {
		return key{}, err
	}
	switch c {
	case '\r', '\n':
		return key{kind: keyEnter}, nil
	case 3, 4:
		return key{kind: keyCancel}, nil
	case 8, 127:
		return key{kind: keyBackspace}, nil
	case 27:
		if r.Buffered() == 0 {
			return key{kind: keyEsc}, nil
		}
		next, err := r.ReadByte()
		if err != nil {
			return key{}, err
		}
		if next != '[' && next != 'O' {
			_ = r.UnreadByte()
			return key{kind: keyEsc}, nil
		}
		for {
			b, err := r.ReadByte()
			if err != nil {
				return key{}, err
			}
			if b < 0x40 || b > 0x7e {
				continue // a parameter, as in ESC [ 1 ; 5 A
			}
			switch b {
			case 'A':
				return key{kind: keyUp}, nil
			case 'B':
				return key{kind: keyDown}, nil
			case 'D':
				return key{kind: keyLeft}, nil
			}
			return key{kind: keyOther}, nil
		}
	}
	if c == utf8.RuneError || unicode.IsControl(c) {
		return key{kind: keyOther}, nil
	}
	return key{kind: keyRune, r: c}, nil
}

type outcome int

const (
	outMore outcome = iota
	outDone
	outBack
	outCancel
)

// row is one choice of a list.
type row struct {
	label, detail, value string
	always               bool    // shown even when the filter excludes it
	act                  outcome // what Enter does; outDone when zero
}

// field is one question: a list when it has rows, else a text field.
type field struct {
	title   string
	rows    []row
	filter  bool   // letters narrow the list
	noun    string // what the filtered rows are
	def     string // a text field's value when nothing is typed
	canBack bool
	check   func(string) error // refuses a typed value on the same step

	cursor, top int
	query, text []rune
	note        string
}

// visible returns the indexes of the rows the filter lets through.
func (f *field) visible() []int {
	words := strings.Fields(strings.ToLower(string(f.query)))
	var out []int
	for i, r := range f.rows {
		hay := strings.ToLower(r.label + " " + r.detail + " " + r.value)
		ok := true
		for _, w := range words {
			ok = ok && strings.Contains(hay, w)
		}
		if ok || r.always {
			out = append(out, i)
		}
	}
	return out
}

// handle applies one key and says whether the question is settled.
func (f *field) handle(k key) outcome {
	switch k.kind {
	case keyCancel, keyEsc:
		return outCancel
	case keyLeft:
		if f.canBack && (f.rows != nil || len(f.text) == 0) {
			return outBack
		}
		return outMore
	}
	if f.rows == nil {
		switch k.kind {
		case keyRune:
			f.text, f.note = append(f.text, k.r), ""
		case keyBackspace:
			if len(f.text) > 0 {
				f.text, f.note = f.text[:len(f.text)-1], ""
			}
		case keyEnter:
			if f.check != nil {
				if err := f.check(f.value()); err != nil {
					f.note = err.Error()
					return outMore
				}
			}
			return outDone
		}
		return outMore
	}
	shown := f.visible()
	switch k.kind {
	case keyUp:
		f.cursor = max(f.cursor-1, 0)
	case keyDown:
		f.cursor = max(min(f.cursor+1, len(shown)-1), 0)
	case keyRune:
		if f.filter {
			f.query = append(f.query, k.r)
			f.cursor, f.top = 0, 0
		}
	case keyBackspace:
		if len(f.query) > 0 {
			f.query = f.query[:len(f.query)-1]
			f.cursor, f.top = 0, 0
		}
	case keyEnter:
		if f.cursor < len(shown) {
			if act := f.rows[shown[f.cursor]].act; act != outMore {
				return act
			}
			return outDone
		}
	}
	return outMore
}

// value is what a settled field answers.
func (f *field) value() string {
	if f.rows != nil {
		if shown := f.visible(); f.cursor < len(shown) {
			return f.rows[shown[f.cursor]].value
		}
		return ""
	}
	if v := strings.TrimSpace(string(f.text)); v != "" {
		return v
	}
	return f.def
}

// answerLine is what stays on screen once the field is settled.
func (f *field) answerLine(width int) string {
	answer := f.value()
	if f.rows != nil {
		if shown := f.visible(); f.cursor < len(shown) {
			answer = f.rows[shown[f.cursor]].label
		}
	}
	return strings.Join(wrap(clean(strings.TrimSuffix(f.title, "?")+": "+answer), max(width-1, 10)), "\r\n")
}

// lines draws the field for a screen of that size. No line is wider than the
// screen, so none wraps and the redraw can count them.
func (f *field) lines(width, height int) []string {
	width = max(width-1, 10)
	title := f.title
	if f.rows == nil && f.def != "" {
		title += " [" + f.def + "]"
	}
	out := wrap(clean(title), width)
	if f.rows == nil {
		if f.note != "" {
			out = append(out, wrap(clean(f.note), width)...)
		}
		hint := "Enter accepts, Esc cancels"
		if f.canBack {
			hint = "Enter accepts, left goes back when empty, Esc cancels"
		}
		text := clean(string(f.text))
		for cellWidth(text) > width-2 {
			_, n := utf8.DecodeRuneInString(text)
			text = text[n:]
		}
		return append(out, cut(hint, width), "> "+text)
	}
	if f.filter {
		out = append(out, cut("filter: "+clean(string(f.query)), width))
	}
	shown := f.visible()
	room := max(height-len(out)-3, 1)
	f.cursor = max(min(f.cursor, len(shown)-1), 0)
	if f.cursor < f.top {
		f.top = f.cursor
	}
	if f.cursor >= f.top+room {
		f.top = f.cursor - room + 1
	}
	f.top = max(min(f.top, len(shown)-room), 0)
	matches := 0
	for _, i := range shown {
		if !f.rows[i].always {
			matches++
		}
	}
	if len(f.query) > 0 && matches == 0 {
		out = append(out, cut(clean(fmt.Sprintf("no %s matches %q", f.noun, string(f.query))), width))
	}
	end := min(f.top+room, len(shown))
	for i := f.top; i < end; i++ {
		r := f.rows[shown[i]]
		line := "  " + r.label
		if i == f.cursor {
			line = "> " + r.label
		}
		if r.detail != "" {
			line += "  (" + r.detail + ")"
		}
		out = append(out, cut(clean(line), width))
	}
	hint := "up/down move, Enter chooses, Esc cancels"
	if f.canBack {
		hint = "up/down move, Enter chooses, left goes back, Esc cancels"
	}
	if f.top > 0 || end < len(shown) {
		hint = fmt.Sprintf("%d above, %d below; %s", f.top, len(shown)-end, hint)
	}
	return append(out, cut(hint, width))
}

// screen redraws a field in place.
type screen struct {
	out   io.Writer
	drawn int
}

func (s *screen) clear() {
	if s.drawn > 1 {
		fmt.Fprintf(s.out, "\x1b[%dA", s.drawn-1)
	}
	if s.drawn > 0 {
		fmt.Fprint(s.out, "\r\x1b[J")
	}
	s.drawn = 0
}

func (s *screen) draw(lines []string) {
	s.clear()
	fmt.Fprint(s.out, strings.Join(lines, "\r\n"))
	s.drawn = len(lines)
}

// runField asks one question in raw mode and leaves the terminal as it found
// it. It reads through promptReader, so typed-ahead keys reach the next one.
func runField(out io.Writer, f *field) (outcome, error) {
	if promptReader == nil {
		promptReader = bufio.NewReader(promptIn)
	}
	restore, size, err := enterRaw(out)
	if err != nil {
		return outCancel, err
	}
	defer restore()
	s := &screen{out: out}
	for {
		width, height := size()
		s.draw(f.lines(width, height))
		k, err := readKey(promptReader)
		if err != nil {
			s.clear()
			return outCancel, nil // the end of input cancels
		}
		if o := f.handle(k); o != outMore {
			s.clear()
			if o == outDone {
				fmt.Fprintf(out, "%s\r\n", f.answerLine(width))
			}
			return o, nil
		}
	}
}

// clean drops control and format characters, so a name from a server cannot
// move the cursor or reorder the line.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n':
			return ' '
		case unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == '\u2028' || r == '\u2029':
			return -1
		}
		return r
	}, s)
}

// runeCells is how many columns r takes: 0 for a combining mark, 2 for what
// Unicode calls wide and for emoji, else 1. Where terminals differ it counts
// more, so a row is cut early rather than wrapped.
func runeCells(r rune) int {
	switch {
	case r == 0xfe0f: // turns the symbol before it into a wide emoji
		return 1
	case unicode.In(r, unicode.Mn, unicode.Me):
		return 0
	case r >= 0x1f000 && r <= 0x1faff:
		return 2
	}
	switch width.LookupRune(r).Kind() {
	case width.EastAsianWide, width.EastAsianFullwidth:
		return 2
	}
	return 1
}

func cellWidth(s string) int {
	n := 0
	for _, r := range s {
		n += runeCells(r)
	}
	return n
}

// cut shortens s to width columns.
func cut(s string, width int) string {
	n := 0
	for i, r := range s {
		if n += runeCells(r); n > width {
			return s[:i]
		}
	}
	return s
}

// wrap breaks s at spaces into lines of at most width columns.
func wrap(s string, width int) []string {
	var out []string
	for cellWidth(s) > width {
		head := cut(s, width)
		if i := strings.LastIndexByte(head, ' '); i > 0 {
			head = head[:i]
		}
		if head == "" {
			break
		}
		out = append(out, head)
		s = strings.TrimLeft(s[len(head):], " ")
	}
	return append(out, s)
}
