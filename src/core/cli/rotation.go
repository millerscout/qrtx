package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core"
)

const (
	// rotationTail is how much of the end of a transcript is read. The hook
	// runs on every prompt and transcripts reach tens of megabytes.
	rotationTail = 512 << 10
	// rotationMarkerMaxAge is when a marker of a session that never ended is
	// removed.
	rotationMarkerMaxAge = 7 * 24 * time.Hour
	rotationMarkerPrefix = "rotation-"
	// compactionSearch is how far back from the end of a transcript a
	// compaction is looked for, in blocks of compactionBlock.
	compactionSearch = 32 << 20
	compactionBlock  = 512 << 10
)

// ctxUsage is the latest main-conversation request of a transcript.
type ctxUsage struct {
	Tokens int
	// Time is the entry's timestamp; zero when it has none or it does not parse.
	Time time.Time
	// Model is message.model; empty when the entry names none.
	Model string
}

// passTokens are the context fields of a usage, or of one of its passes.
type passTokens struct {
	Input       int `json:"input_tokens"`
	CacheCreate int `json:"cache_creation_input_tokens"`
	CacheRead   int `json:"cache_read_input_tokens"`
}

// transcriptUsage is message.usage of a transcript entry.
type transcriptUsage struct {
	passTokens
	// Iterations are the passes of one request. A tool the API runs itself,
	// such as the advisor, makes the fields above add up the message passes.
	Iterations []struct {
		Type string `json:"type"`
		passTokens
	} `json:"iterations"`
}

// context is the size of the conversation at the request: that of its last
// message pass, or the top-level fields where the usage lists none.
func (u transcriptUsage) context() int {
	p := u.passTokens
	for i := len(u.Iterations) - 1; i >= 0; i-- {
		if it := u.Iterations[i]; it.Type == "message" {
			p = it.passTokens
			break
		}
	}
	return p.Input + p.CacheCreate + p.CacheRead
}

// contextTokens returns the context size of the conversation's latest
// request: the input, cache-read and cache-creation tokens of the last
// main-conversation entry with a usage in the tail of the transcript at
// path (of its last message pass, where it lists several), with that entry's
// timestamp and model. Sidechain (subagent) entries
// are skipped, and so is everything before the last compact_boundary. ok is
// false when the file cannot be read, the tail holds no
// such entry, or the last line that could be one is not valid JSON.
func contextTokens(path string) (u ctxUsage, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return u, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return u, false
	}
	off := st.Size() - rotationTail
	if off < 0 {
		off = 0
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return u, false
	}
	raw, err := io.ReadAll(io.LimitReader(f, rotationTail))
	if err != nil {
		return u, false
	}
	lines := bytes.Split(raw, []byte("\n"))
	if off > 0 && len(lines) > 0 {
		lines = lines[1:] // the first line of a tail is cut short
	}
	for i := len(lines) - 1; i >= 0; i-- {
		line := bytes.TrimSpace(lines[i])
		if bytes.Contains(line, []byte(`compact_boundary`)) {
			// A compaction after the last usage entry: the size before it no
			// longer describes the conversation.
			var b struct {
				Subtype string `json:"subtype"`
			}
			if json.Unmarshal(line, &b) == nil && b.Subtype == "compact_boundary" {
				return u, false
			}
		}
		if len(line) == 0 || !bytes.Contains(line, []byte(`"usage"`)) {
			continue
		}
		var entry struct {
			IsSidechain bool   `json:"isSidechain"`
			Timestamp   string `json:"timestamp"`
			Message     struct {
				Model string           `json:"model"`
				Usage *transcriptUsage `json:"usage"`
			} `json:"message"`
		}
		if err := json.Unmarshal(line, &entry); err != nil {
			return u, false
		}
		if entry.IsSidechain || entry.Message.Usage == nil {
			continue
		}
		u.Tokens = entry.Message.Usage.context()
		u.Model = entry.Message.Model
		if t, err := time.Parse(time.RFC3339Nano, entry.Timestamp); err == nil {
			u.Time = t
		}
		return u, true
	}
	return u, false
}

// rotationMarker is the file that remembers at which step a session was last
// advised. It sits in qrtx's state folder, never in the work tree, and is
// named by a hash because a session id can hold path separators.
func rotationMarker(root, session string) string {
	sum := sha256.Sum256([]byte(session))
	return filepath.Join(qrtx.StateDir(root), rotationMarkerPrefix+hex.EncodeToString(sum[:])[:16])
}

// compaction is the newest compaction of a transcript with the last
// main-conversation request before it.
type compaction struct {
	Trigger   string
	PreTokens int
	// At is the time of the boundary, Last that of the request; each is
	// zero when its entry has no time that parses.
	At, Last time.Time
	Model    string
}

// lastCompaction reads the transcript at path backwards, at most
// compactionSearch bytes, for the newest compact_boundary of the main
// conversation and the request before it. ok is false when either is not
// there.
func lastCompaction(path string) (c compaction, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return c, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return c, false
	}
	size := st.Size()
	off := size
	var (
		carry    []byte // the start of the earliest line read, cut short
		boundary bool
	)
	for off > 0 && size-off < compactionSearch {
		n := min(int64(compactionBlock), off, compactionSearch-(size-off))
		off -= n
		block := make([]byte, n, n+int64(len(carry)))
		if _, err := f.ReadAt(block, off); err != nil {
			return c, false
		}
		lines := bytes.Split(append(block, carry...), []byte("\n"))
		carry = nil
		if off > 0 {
			carry, lines = lines[0], lines[1:]
		}
		for i := len(lines) - 1; i >= 0; i-- {
			line := lines[i]
			want := `"usage"`
			if !boundary {
				want = `compact_boundary`
			}
			// An earlier boundary ends the search for the request too.
			if !bytes.Contains(line, []byte(want)) && !bytes.Contains(line, []byte(`compact_boundary`)) {
				continue
			}
			var e struct {
				Type        string `json:"type"`
				Subtype     string `json:"subtype"`
				IsSidechain bool   `json:"isSidechain"`
				Timestamp   string `json:"timestamp"`
				Compact     struct {
					Trigger   string `json:"trigger"`
					PreTokens int    `json:"preTokens"`
				} `json:"compactMetadata"`
				Message json.RawMessage `json:"message"`
			}
			if json.Unmarshal(line, &e) != nil || e.IsSidechain {
				continue
			}
			at, _ := time.Parse(time.RFC3339Nano, e.Timestamp)
			if e.Type == "system" && e.Subtype == "compact_boundary" {
				if boundary {
					return c, false
				}
				boundary = true
				c.Trigger, c.PreTokens, c.At = e.Compact.Trigger, e.Compact.PreTokens, at
				continue
			}
			if !boundary {
				continue
			}
			var m struct {
				Model string           `json:"model"`
				Usage *transcriptUsage `json:"usage"`
			}
			if json.Unmarshal(e.Message, &m) != nil || m.Usage == nil {
				continue
			}
			c.Last, c.Model = at, m.Model
			return c, true
		}
	}
	return c, false
}

// compactionMark is the file that says a session was compacted and the size
// is not recorded yet. It shares the markers' prefix, so it is pruned with
// them.
func compactionMark(root, session string) string {
	return rotationMarker(root, session) + "-compacted"
}

// markCompaction sets the session's pending mark.
func markCompaction(root string, who qrtx.SessionInfo) {
	mark := compactionMark(root, who.ID)
	if dir, err := qrtx.EnsureStateDir(root); err == nil && dir == filepath.Dir(mark) {
		_ = os.WriteFile(mark, nil, 0o644)
	}
}

// recordCompaction stores, for a session with a pending mark, the size Claude
// Code reports for its newest automatic compaction, unless that one came
// qrtx.CompactIdleGap or more after the last request. The mark then goes,
// except when the store was busy, so that the next hook tries again. It never
// fails.
func recordCompaction(root string, hook hookInput, who qrtx.SessionInfo) {
	mark := compactionMark(root, who.ID)
	if hook.TranscriptPath == "" {
		return
	}
	if _, err := os.Stat(mark); err != nil {
		return
	}
	c, ok := lastCompaction(hook.TranscriptPath)
	if ok && c.Trigger == "auto" && c.Model != "<synthetic>" && !c.At.IsZero() && !c.Last.IsZero() && c.At.Sub(c.Last) < qrtx.CompactIdleGap {
		model := c.Model
		if model == "" {
			model = "unknown"
		}
		if err := qrtx.RecordCompactPoint(root, model, c.At, c.PreTokens); errors.Is(err, qrtx.ErrCompactLimitsBusy) {
			return
		}
	}
	_ = os.Remove(mark)
}

// rotationAdvice returns the line that tells the agent to prepare a handoff
// or to hand the session off, or "" when there is nothing to say: rotation is
// off, the transcript or the config cannot be read, or no line is due (see
// qrtx.RotationDecide). It is the prompt hook's, so it also gives the line
// about an archived change. It never fails.
func rotationAdvice(root string, hook hookInput, who qrtx.SessionInfo, now time.Time) string {
	return rotationAdviceFor(root, hook, who, now, true, func() (string, string, bool) { return qrtx.SessionChange(root, who) })
}

// rotationAdviceFor is rotationAdvice for either hook (afterPrompt says which)
// with the pick of the session's change (see qrtx.SessionChange), for a caller
// that already made it.
func rotationAdviceFor(root string, hook hookInput, who qrtx.SessionInfo, now time.Time, afterPrompt bool, pick func() (string, string, bool)) string {
	if strings.TrimSpace(hook.TranscriptPath) == "" {
		return ""
	}
	cfg, err := qrtx.LoadRepoConfig(root)
	if err != nil {
		return ""
	}
	u, ok := contextTokens(hook.TranscriptPath)
	if !ok {
		return ""
	}
	model := u.Model
	if model == "" {
		model = "unknown"
	}
	point := qrtx.CompactPoint(root, model)
	ceiling := cfg.RotateCeiling(point)
	if ceiling <= 0 {
		return ""
	}
	state := readRotationState(root, who.ID)
	in := qrtx.RotationInput{Tokens: u.Tokens, Point: point, Ceiling: ceiling, PhaseLimit: cfg.RotatePhaseLimit(point), State: state, InApp: cfg.HandoffInAppOn(), AfterPrompt: afterPrompt}
	if changeRoot, slug, ok := pick(); ok {
		in.Slug = slug
		if changeRoot != root {
			in.Root = changeRoot
		}
		if in.PhaseLimit > 0 && u.Tokens < ceiling {
			in.Boundary = qrtx.RotationBoundary(changeRoot, slug)
		}
	}
	line, next := qrtx.RotationDecide(in)
	if next != state {
		writeRotationState(root, who.ID, next, now)
	}
	return line
}

// readRotationState is the state in the session's marker, zero without one.
func readRotationState(root, session string) qrtx.RotationState {
	raw, err := os.ReadFile(rotationMarker(root, session))
	if err != nil {
		return qrtx.RotationState{}
	}
	return qrtx.ParseRotationState(string(raw))
}

// writeRotationState stores the session's marker. A marker that cannot be
// written only means a line may repeat or be missed.
func writeRotationState(root, session string, state qrtx.RotationState, now time.Time) {
	marker := rotationMarker(root, session)
	if dir, err := qrtx.EnsureStateDir(root); err == nil && dir == filepath.Dir(marker) {
		pruneRotationMarkers(dir, now)
		_ = os.WriteFile(marker, []byte(state.String()), 0o644)
	}
}

// endRotation forgets a session's marker when the session ends.
func endRotation(root string, who qrtx.SessionInfo) {
	_ = os.Remove(rotationMarker(root, who.ID))
}

func pruneRotationMarkers(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), rotationMarkerPrefix) {
			continue
		}
		if info, err := e.Info(); err == nil && now.Sub(info.ModTime()) > rotationMarkerMaxAge {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}
