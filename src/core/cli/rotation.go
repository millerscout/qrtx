package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

// rotationAdvice returns the line that tells the agent to prepare a handoff
// or to hand the session off, or "" when there is nothing to say: rotation is
// off, the transcript or the config cannot be read, or no line is due (see
// qrtx.RotationDecide). It never fails.
func rotationAdvice(root string, hook hookInput, who qrtx.SessionInfo, now time.Time) string {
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
	marker := rotationMarker(root, who.ID)
	var state qrtx.RotationState
	if raw, err := os.ReadFile(marker); err == nil {
		state = qrtx.ParseRotationState(string(raw))
	}
	in := qrtx.RotationInput{Tokens: u.Tokens, Point: point, Ceiling: ceiling, PhaseLimit: cfg.RotatePhaseLimit(point), State: state, InApp: cfg.HandoffInAppOn()}
	if slug, err := qrtx.PickChange(root, ""); err == nil {
		in.Slug = slug
		if in.PhaseLimit > 0 && u.Tokens < ceiling {
			in.Boundary = qrtx.RotationBoundary(root, slug)
		}
	}
	line, next := qrtx.RotationDecide(in)
	if next != state {
		// A marker that cannot be written only means the line may repeat.
		if dir, err := qrtx.EnsureStateDir(root); err == nil && dir == filepath.Dir(marker) {
			pruneRotationMarkers(dir, now)
			_ = os.WriteFile(marker, []byte(next.String()), 0o644)
		}
	}
	return line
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
