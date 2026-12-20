package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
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

// contextTokens returns the context size of the conversation's latest
// request: the input, cache-read and cache-creation tokens of the last
// main-conversation entry with a usage in the tail of the transcript at
// path. Sidechain (subagent) entries are skipped. ok is false when the file
// cannot be read, the tail holds no such entry, or the last line that could
// be one is not valid JSON.
func contextTokens(path string) (tokens int, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		return 0, false
	}
	off := st.Size() - rotationTail
	if off < 0 {
		off = 0
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return 0, false
	}
	raw, err := io.ReadAll(io.LimitReader(f, rotationTail))
	if err != nil {
		return 0, false
	}
	lines := bytes.Split(raw, []byte("\n"))
	if off > 0 && len(lines) > 0 {
		lines = lines[1:] // the first line of a tail is cut short
	}
	for i := len(lines) - 1; i >= 0; i-- {
		line := bytes.TrimSpace(lines[i])
		if len(line) == 0 || !bytes.Contains(line, []byte(`"usage"`)) {
			continue
		}
		var entry struct {
			IsSidechain bool `json:"isSidechain"`
			Message     struct {
				Usage *struct {
					Input       int `json:"input_tokens"`
					CacheCreate int `json:"cache_creation_input_tokens"`
					CacheRead   int `json:"cache_read_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
		}
		if err := json.Unmarshal(line, &entry); err != nil {
			return 0, false
		}
		if entry.IsSidechain || entry.Message.Usage == nil {
			continue
		}
		u := entry.Message.Usage
		return u.Input + u.CacheCreate + u.CacheRead, true
	}
	return 0, false
}

// rotationMarker is the file that remembers at which step a session was last
// advised. It sits in qrtx's state folder, never in the work tree, and is
// named by a hash because a session id can hold path separators.
func rotationMarker(root, session string) string {
	sum := sha256.Sum256([]byte(session))
	return filepath.Join(qrtx.StateDir(root), rotationMarkerPrefix+hex.EncodeToString(sum[:])[:16])
}

// rotationAdvice returns the line that tells the agent to hand the session
// off, or "" when there is nothing to say: the setting is off, the transcript
// or the config cannot be read, the context is below the limit, or the
// session was already advised at this step. Steps are the limit, then every
// further half of it. It never fails.
func rotationAdvice(root string, hook hookInput, who qrtx.SessionInfo, now time.Time) string {
	if strings.TrimSpace(hook.TranscriptPath) == "" {
		return ""
	}
	cfg, err := qrtx.LoadRepoConfig(root)
	if err != nil {
		return ""
	}
	limit := cfg.RotateLimit()
	if limit <= 0 {
		return ""
	}
	tokens, ok := contextTokens(hook.TranscriptPath)
	if !ok {
		return ""
	}
	marker := rotationMarker(root, who.ID)
	if tokens < limit {
		_ = os.Remove(marker) // compacted: the next crossing advises again
		return ""
	}
	step := limit / 2
	if step < 1 {
		step = 1
	}
	level := limit + (tokens-limit)/step*step
	if raw, err := os.ReadFile(marker); err == nil {
		if last, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && last >= level {
			return ""
		}
	}
	// A marker that cannot be written only means the line may repeat.
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err == nil {
		pruneRotationMarkers(filepath.Dir(marker), now)
		_ = os.WriteFile(marker, []byte(strconv.Itoa(level)+"\n"), 0o644)
	}
	size := fmt.Sprintf("qrtx: this session's context is about %s tokens (limit %s).", kTokens(tokens), kTokens(limit))
	slug, err := qrtx.PickChange(root, "")
	if err != nil {
		return size + " Commit your work and ask the user to continue in a fresh session."
	}
	return size + fmt.Sprintf(" Finish the task in hand, run `%s change handoff --change %s`, fill the Notes of the handoff.md it writes, give the user the prompt it prints for a fresh session, and stop.", qrtx.CLIName, slug)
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

func kTokens(n int) string {
	return strconv.Itoa((n+500)/1000) + "k"
}
