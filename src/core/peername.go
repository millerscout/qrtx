package qrtx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// PeerName is the name Claude Code gives a session, the one ListAgents shows
// and SendMessage accepts. Shared counts the running sessions that carry it.
type PeerName struct {
	Name   string
	Shared int
}

// IsShared says more than one running session carries the name, so it does
// not address one session.
func (p PeerName) IsShared() bool { return p.Shared > 1 }

// claudeSessionFile is the part of ~/.claude/sessions/<pid>.json that qrtx
// reads. The file is Claude Code's own and undocumented: every other key is
// ignored and every failure to read it means "no name".
type claudeSessionFile struct {
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	UpdatedAt int64  `json:"updatedAt"`
}

// claudeSessionsDir is where Claude Code keeps one file per session:
// QRTX_CLAUDE_SESSIONS_DIR (tests), else $CLAUDE_CONFIG_DIR/sessions, else
// ~/.claude/sessions. It is empty when no home folder is known.
func claudeSessionsDir() string {
	if d := os.Getenv("QRTX_CLAUDE_SESSIONS_DIR"); d != "" {
		return d
	}
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, "sessions")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", "sessions")
}

// PeerNames maps each session id to the name Claude Code uses for it. An id
// that no file names is left out. It reads the files on every call, writes
// nothing and returns an empty map when the folder or a file cannot be read.
// Of several files for one id it prefers a running process, then the newest
// updatedAt.
func PeerNames(ids []string) map[string]PeerName {
	out := map[string]PeerName{}
	dir := claudeSessionsDir()
	if dir == "" || len(ids) == 0 {
		return out
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return out
	}
	type pick struct {
		f       claudeSessionFile
		running bool
	}
	best := map[string]pick{}
	// byName holds the ids of the running sessions that carry each name.
	byName := map[string]map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var f claudeSessionFile
		if json.Unmarshal(raw, &f) != nil || f.SessionID == "" {
			continue
		}
		running := f.PID > 0 && pidRunning(f.PID)
		if running && f.Name != "" {
			if byName[f.Name] == nil {
				byName[f.Name] = map[string]bool{}
			}
			byName[f.Name][f.SessionID] = true
		}
		cur, ok := best[f.SessionID]
		if !ok || (running && !cur.running) || (running == cur.running && f.UpdatedAt > cur.f.UpdatedAt) {
			best[f.SessionID] = pick{f: f, running: running}
		}
	}
	for _, id := range ids {
		p, ok := best[id]
		if !ok || p.f.Name == "" {
			continue
		}
		// Only running sessions count, so a stale file never makes a
		// plain name look shared.
		out[id] = PeerName{Name: p.f.Name, Shared: len(byName[p.f.Name])}
	}
	return out
}
