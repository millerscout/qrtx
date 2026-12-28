package skills

import (
	"bytes"
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// The agents qrtx ships. They are written by `qrtx install` only, apart from
// the skills.
const (
	// AgentName is the builder /sdd-apply can hand a phase to.
	AgentName = "qrtx-builder"
	// OrchestratorName is the coordinator `qrtx orchestrate start` runs.
	OrchestratorName = "qrtx-orchestrator"
)

// AgentNames lists the bundled agents, the builder first.
var AgentNames = []string{AgentName, OrchestratorName}

var (
	//go:embed agents/qrtx-builder.md
	builder []byte
	//go:embed agents/qrtx-orchestrator.md
	orchestrator []byte
)

// ReadAgent returns the bundled builder file.
func ReadAgent() []byte { return builder }

// ReadAgentOf returns the bundled file of the agent name, one of AgentNames.
func ReadAgentOf(name string) []byte {
	if name == OrchestratorName {
		return orchestrator
	}
	return builder
}

// The states of an installed agent file.
const (
	AgentMissing = "missing"
	AgentOK      = "ok"
	AgentStale   = "stale"  // an untouched copy of an older bundle
	AgentEdited  = "edited" // the user's own text: kept
	AgentLinked  = "linked" // a symlink: never written through
)

// AgentsDir and AgentPath are where the agent files of the tool's config folder
// are. Their hashes are recorded in the stamp beside the skills.
func AgentsDir(configDir string) string { return filepath.Join(configDir, "agents") }

// AgentPath is where the builder file is.
func AgentPath(configDir string) string { return AgentPathOf(configDir, AgentName) }

// AgentPathOf is where the file of the agent name is.
func AgentPathOf(configDir, name string) string {
	return filepath.Join(AgentsDir(configDir), name+".md")
}

func stampDir(configDir string) string { return filepath.Join(configDir, "skills") }

// AgentState is AgentStateOf the builder.
func AgentState(configDir string) (string, error) { return AgentStateOf(configDir, AgentName) }

// AgentStateOf reads the state of an installed agent file and writes nothing.
func AgentStateOf(configDir, name string) (string, error) {
	path := AgentPathOf(configDir, name)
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
	case bytes.Equal(have, ReadAgentOf(name)):
		return AgentOK, nil
	case readStamp(stampDir(configDir)).Agents[name] == hashOf(have):
		return AgentStale, nil
	}
	return AgentEdited, nil
}

// WriteAgent is WriteAgentOf the builder.
func WriteAgent(configDir, version string, create bool) (string, error) {
	return WriteAgentOf(configDir, AgentName, version, create)
}

// WriteAgentOf writes the bundled agent file when it is missing (and create is
// set) or stale, keeps any other copy, and records the hash of what it wrote.
// It returns "created", "updated", "unchanged", "kept", or "" when a missing
// file is left missing.
func WriteAgentOf(configDir, name, version string, create bool) (string, error) {
	state, err := AgentStateOf(configDir, name)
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
	body := ReadAgentOf(name)
	if action != "unchanged" {
		if err := os.MkdirAll(AgentsDir(configDir), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(AgentPathOf(configDir, name), body, 0o644); err != nil {
			return "", err
		}
	}
	dir := stampDir(configDir)
	st := readStamp(dir)
	if st.Agents == nil {
		st.Agents = map[string]string{}
	}
	st.Agents[name] = hashOf(body)
	return action, writeStamp(dir, version, st)
}

// RemoveAgent is RemoveAgentOf the builder.
func RemoveAgent(configDir string, dryRun bool) (string, error) {
	return RemoveAgentOf(configDir, AgentName, dryRun)
}

// RemoveAgentOf deletes an agent file when it is still as qrtx wrote it, and
// then the agents folder when that is left empty. It returns the state the
// file was in; only "ok" and "stale" are deleted. Call it before the stamp is
// removed, which is what tells an older copy from an edited one.
func RemoveAgentOf(configDir, name string, dryRun bool) (string, error) {
	state, err := AgentStateOf(configDir, name)
	if err != nil || dryRun || (state != AgentOK && state != AgentStale) {
		return state, err
	}
	if err := os.Remove(AgentPathOf(configDir, name)); err != nil {
		return state, err
	}
	// Only a real folder: removing a link would remove the link itself,
	// whatever its target holds.
	if info, err := os.Lstat(AgentsDir(configDir)); err == nil && info.IsDir() {
		_ = os.Remove(AgentsDir(configDir)) // fails, and is ignored, unless empty
	}
	return state, nil
}
