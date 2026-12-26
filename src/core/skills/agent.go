package skills

import (
	"bytes"
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// AgentName is the one agent qrtx ships: the builder /sdd-apply can hand a
// phase to. It is written by `qrtx install` only, apart from the skills.
const AgentName = "qrtx-builder"

//go:embed agents/qrtx-builder.md
var builder []byte

// ReadAgent returns the bundled agent file.
func ReadAgent() []byte { return builder }

// The states of the installed agent file.
const (
	AgentMissing = "missing"
	AgentOK      = "ok"
	AgentStale   = "stale"  // an untouched copy of an older bundle
	AgentEdited  = "edited" // the user's own text: kept
	AgentLinked  = "linked" // a symlink: never written through
)

// AgentsDir and AgentPath are where the agent file of the tool's config folder
// is. Its hash is recorded in the stamp beside the skills.
func AgentsDir(configDir string) string { return filepath.Join(configDir, "agents") }

func AgentPath(configDir string) string {
	return filepath.Join(AgentsDir(configDir), AgentName+".md")
}

func stampDir(configDir string) string { return filepath.Join(configDir, "skills") }

// AgentState reads the state of the installed agent file and writes nothing.
func AgentState(configDir string) (string, error) {
	path := AgentPath(configDir)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return AgentMissing, nil
	}
	if err != nil {
		return "", err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return AgentLinked, nil
	}
	have, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	switch {
	case bytes.Equal(have, builder):
		return AgentOK, nil
	case readStamp(stampDir(configDir)).Agents[AgentName] == hashOf(have):
		return AgentStale, nil
	}
	return AgentEdited, nil
}

// WriteAgent writes the bundled agent file when it is missing (and create is
// set) or stale, keeps any other copy, and records the hash of what it wrote.
// It returns "created", "updated", "unchanged", "kept", or "" when a missing
// file is left missing.
func WriteAgent(configDir, version string, create bool) (string, error) {
	state, err := AgentState(configDir)
	if err != nil {
		return "", err
	}
	action := "unchanged"
	switch state {
	case AgentEdited, AgentLinked:
		return "kept", nil
	case AgentMissing:
		if !create {
			return "", nil
		}
		action = "created"
	case AgentStale:
		action = "updated"
	}
	if action != "unchanged" {
		if err := os.MkdirAll(AgentsDir(configDir), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(AgentPath(configDir), builder, 0o644); err != nil {
			return "", err
		}
	}
	dir := stampDir(configDir)
	st := readStamp(dir)
	if st.Agents == nil {
		st.Agents = map[string]string{}
	}
	st.Agents[AgentName] = hashOf(builder)
	return action, writeStamp(dir, version, st)
}

// RemoveAgent deletes the agent file when it is still as qrtx wrote it, and
// then the agents folder when that is left empty. It returns the state the
// file was in; only "ok" and "stale" are deleted. Call it before the stamp is
// removed, which is what tells an older copy from an edited one.
func RemoveAgent(configDir string, dryRun bool) (string, error) {
	state, err := AgentState(configDir)
	if err != nil || dryRun || (state != AgentOK && state != AgentStale) {
		return state, err
	}
	if err := os.Remove(AgentPath(configDir)); err != nil {
		return state, err
	}
	// Only a real folder: removing a link would remove the link itself,
	// whatever its target holds.
	if info, err := os.Lstat(AgentsDir(configDir)); err == nil && info.IsDir() {
		_ = os.Remove(AgentsDir(configDir)) // fails, and is ignored, unless empty
	}
	return state, nil
}
