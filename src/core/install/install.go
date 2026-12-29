// Package install wires qrtx into an AI tool: the sdd skills, the sync hooks
// and the instruction that tells the agent to plan with qrtx. Install is
// idempotent, Remove takes out only what qrtx owns, and Check changes nothing.
// Claude Code is the one adapter today.
package install

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core/settingsfile"
	"github.com/millerscout/qrtx/src/core/skills"
)

// Tool names an AI tool qrtx can be installed into.
const ToolClaude = "claude"

// Tools lists the supported tools.
var Tools = []string{ToolClaude}

// ManifestFile is written in the config dir and records what was installed and
// what the user removed.
const ManifestFile = "qrtx-install.json"

// Block markers delimit the instruction qrtx owns in CLAUDE.md.
const (
	BlockBegin = "<!-- qrtx:begin -->"
	BlockEnd   = "<!-- qrtx:end -->"
)

// Block is the instruction written between the markers.
const Block = BlockBegin + `
## qrtx

When the working directory is a qrtx project (its root holds ` + "`sdd/changes`, `sdd/constitution.md` or `.sdd.yaml`" + `), plan every non-trivial change with ` + "`/sdd-propose`" + ` before editing code, implement it with ` + "`/sdd-apply`" + `, and archive it with ` + "`/sdd-archive`" + `. Asked for the next change without a name, run ` + "`qrtx change list --claims`" + ` first, start none that is held, and name those in one line. In any other repository ignore this block.
` + BlockEnd + "\n"

// ReadOnlyAllow are the permission rules install adds so these qrtx commands
// run without a prompt, in plan mode too. Each prefix is a command that writes
// nothing with any flag it takes. Left out on purpose: `sync inbox` (it
// consumes events), `change propose-context` (a prefix cannot exclude
// `--refresh-graph`), `verify-ast` and every command that writes.
var ReadOnlyAllow = []string{
	"Bash(qrtx change list:*)",
	"Bash(qrtx change status:*)",
	"Bash(qrtx change review-packet:*)",
	"Bash(qrtx constitution show:*)",
	"Bash(qrtx sync status:*)",
	"Bash(qrtx skills list:*)",
	"Bash(qrtx install --check:*)",
}

// PlanWritesAllow is added only with Env.PlanWrites: `change new` writes under
// sdd/changes/, the plan artifact itself.
var PlanWritesAllow = []string{"Bash(qrtx change new:*)"}

// Env is where and how to install.
type Env struct {
	ConfigDir  string // the Claude Code config dir (claudeConfigDir)
	QrtxCmd    string // how hooks call qrtx: "qrtx" or a quoted absolute path
	Version    string // qrtx version recorded in the skills stamp
	DryRun     bool   // report what would change, write nothing
	PlanWrites bool   // also allow `qrtx change new` without a prompt

	// ReplaceHooks swaps the qrtx hook commands for the current ones instead of
	// adding beside them; heal sets it when a hook points at a binary that is gone.
	ReplaceHooks bool
	// NoNewAgent keeps an absent agent file absent: only `qrtx install` creates
	// it, so update and heal set it. A stale copy is still replaced.
	NoNewAgent bool
	// KeepNewerSkills makes installSkills write no skill, no stamp and no agent
	// file: heal sets it when a newer qrtx wrote the skills, so its older bundle
	// does not replace them. An explicit install leaves it false.
	KeepNewerSkills bool
	// Now is the clock; nil means time.Now. Tests set it.
	Now func() time.Time
	// StateDir is qrtx's own state dir, where heal keeps its rate-limit stamp.
	// Empty means a notice cannot be rate limited, so heal gives none.
	StateDir string
}

// wantAllow is the permission rules this install should hold.
func (e Env) wantAllow() []string {
	want := slices.Clone(ReadOnlyAllow)
	if e.PlanWrites {
		want = append(want, PlanWritesAllow...)
	}
	return want
}

// Item is what was done, or found, for one part of the install.
type Item struct {
	Name   string // skills, hooks, block, manifest
	Path   string
	Action string // created, updated, unchanged, removed, kept, missing, stale, ok, would ...
	Note   string
}

func (e Env) opt(backup bool) settingsfile.Options {
	return settingsfile.Options{Backup: backup, DryRun: e.DryRun}
}

func (e Env) skillsDir() string    { return filepath.Join(e.ConfigDir, "skills") }
func (e Env) settingsPath() string { return filepath.Join(e.ConfigDir, "settings.json") }
func (e Env) claudeMD() string     { return filepath.Join(e.ConfigDir, "CLAUDE.md") }
func (e Env) manifest() string     { return filepath.Join(e.ConfigDir, ManifestFile) }

func (e Env) verb(done string) string {
	if e.DryRun {
		return "would " + done
	}
	return done + "d"
}

// Manifest records the install per tool.
type Manifest struct {
	Version string               `json:"version"`
	Tools   map[string]ToolState `json:"tools"`
}

// ToolState is one tool's record. OptedOut is set by Remove so a repair never
// reinstalls what the user took out.
type ToolState struct {
	Installed  bool     `json:"installed"`
	OptedOut   bool     `json:"opted_out,omitempty"`
	QrtxCmd    string   `json:"qrtx_cmd,omitempty"`
	PlanWrites bool     `json:"plan_writes,omitempty"`
	AllowAdded []string `json:"allow_added,omitempty"` // permission rules qrtx added; remove deletes only these
	// Parts names what this install holds (skills, hooks, block, permissions).
	// Heal reports a missing part only when it is listed; empty means all.
	Parts []string `json:"parts,omitempty"`
}

// allParts is what `qrtx install` puts in.
var allParts = []string{"block", "hooks", "permissions", "skills"}

func (s ToolState) has(part string) bool { return len(s.Parts) == 0 || slices.Contains(s.Parts, part) }

// HoldsAll reports a complete install: recorded as installed, not opted out,
// and holding all four parts (an empty list means all). The parts compare as a
// set, because an install an older qrtx adopted lists them in another order.
func (s ToolState) HoldsAll() bool {
	if !s.Installed || s.OptedOut {
		return false
	}
	for _, p := range allParts {
		if !s.has(p) {
			return false
		}
	}
	return true
}

// ReadManifest reads the manifest in dir; a missing one is empty.
func ReadManifest(dir string) (Manifest, error) {
	m := Manifest{Tools: map[string]ToolState{}}
	raw, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if errors.Is(err, fs.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("%s: %v", filepath.Join(dir, ManifestFile), err)
	}
	if m.Tools == nil {
		m.Tools = map[string]ToolState{}
	}
	return m, nil
}

func (e Env) writeManifest(state ToolState, version string) (Item, error) {
	it := Item{Name: "manifest", Path: e.manifest()}
	changed, err := settingsfile.UpdateText(e.manifest(), e.opt(false), func(raw []byte) ([]byte, bool, error) {
		m := Manifest{Tools: map[string]ToolState{}}
		if len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, &m); err != nil {
				return nil, false, fmt.Errorf("%s: %v", e.manifest(), err)
			}
			if m.Tools == nil {
				m.Tools = map[string]ToolState{}
			}
		}
		if reflect.DeepEqual(m.Tools[ToolClaude], state) && m.Version == version {
			return nil, false, nil
		}
		m.Tools[ToolClaude] = state
		m.Version = version
		out, err := json.MarshalIndent(m, "", "  ")
		return append(out, '\n'), true, err
	})
	it.Action = "unchanged"
	if changed {
		it.Action = e.verb("update")
	}
	return it, err
}

// InstallClaude installs the skills, the sync hooks and the CLAUDE.md block
// into env.ConfigDir, then records the install. A file it changes is backed up
// first. A second run on a healthy install changes nothing.
func InstallClaude(env Env) ([]Item, error) {
	var items []Item
	// Check every file before writing any, so a bad one leaves the rest alone.
	if err := preflight(env); err != nil {
		return items, err
	}
	skillItems, err := installSkills(env)
	items = append(items, skillItems...)
	if err != nil {
		return items, err
	}
	prev, err := ReadManifest(env.ConfigDir)
	if err != nil {
		return items, err
	}
	state := ToolState{Installed: true, QrtxCmd: env.QrtxCmd, PlanWrites: env.PlanWrites, Parts: allParts}
	hooksChanged, allowChanged := false, false
	_, err = settingsfile.Update(env.settingsPath(), env.opt(true), func(settings map[string]any) (bool, error) {
		if env.ReplaceHooks {
			hooksChanged = skills.RemoveSyncHooks(settings)
		}
		if skills.MergeSyncHooks(settings, env.QrtxCmd) {
			hooksChanged = true
		}
		state.AllowAdded, allowChanged = syncAllow(settings, env.wantAllow(), prev.Tools[ToolClaude].AllowAdded)
		return hooksChanged || allowChanged, nil
	})
	if err != nil {
		return items, err
	}
	hooks := Item{Name: "hooks", Path: env.settingsPath(), Action: "unchanged"}
	if hooksChanged {
		hooks.Action = env.verb("update")
	}
	perms := Item{Name: "permissions", Path: env.settingsPath(), Action: "unchanged"}
	if allowChanged {
		perms.Action = env.verb("update")
	}
	items = append(items, hooks, perms)

	changed, err := settingsfile.UpdateText(env.claudeMD(), env.opt(true), func(raw []byte) ([]byte, bool, error) {
		if err := checkBlock(env.claudeMD(), raw); err != nil {
			return nil, false, err
		}
		out := ensureBlock(raw)
		return out, !bytes.Equal(out, raw), nil
	})
	if err != nil {
		return items, err
	}
	block := Item{Name: "block", Path: env.claudeMD(), Action: "unchanged"}
	if changed {
		block.Action = env.verb("update")
	}
	items = append(items, block)

	m, err := env.writeManifest(state, env.Version)
	items = append(items, m)
	return items, err
}

// syncAllow makes settings' permissions.allow hold every rule in want, adds
// nothing else, and deletes a rule qrtx added earlier (added) that is no longer
// wanted. It returns the rules qrtx now owns (those it added, now or before,
// that are still wanted) and whether it changed settings. A rule the user
// wrote themselves is never claimed or deleted.
func syncAllow(settings map[string]any, want, added []string) ([]string, bool) {
	perms, _ := settings["permissions"].(map[string]any)
	allow, _ := perms["allow"].([]any)
	have := map[string]bool{}
	for _, a := range allow {
		if s, ok := a.(string); ok {
			have[s] = true
		}
	}
	changed := false
	owned := []string{}
	var kept []any
	for _, a := range allow {
		if s, ok := a.(string); ok && slices.Contains(added, s) && !slices.Contains(want, s) {
			changed = true // added earlier, not wanted now
			continue
		}
		kept = append(kept, a)
	}
	for _, s := range added {
		if have[s] && slices.Contains(want, s) {
			owned = append(owned, s)
		}
	}
	for _, s := range want {
		if have[s] {
			continue
		}
		kept = append(kept, s)
		owned = append(owned, s)
		changed = true
	}
	if changed {
		if perms == nil {
			perms = map[string]any{}
			settings["permissions"] = perms
		}
		perms["allow"] = kept
	}
	slices.Sort(owned)
	if len(owned) == 0 {
		owned = nil
	}
	return owned, changed
}

// dropAllow deletes the rules qrtx added, and the empty allow list and
// permissions object that leaves behind. It reports whether it changed settings.
func dropAllow(settings map[string]any, added []string) bool {
	perms, _ := settings["permissions"].(map[string]any)
	allow, _ := perms["allow"].([]any)
	var kept []any
	changed := false
	for _, a := range allow {
		if s, ok := a.(string); ok && slices.Contains(added, s) {
			changed = true
			continue
		}
		kept = append(kept, a)
	}
	if !changed {
		return false
	}
	if len(kept) > 0 {
		perms["allow"] = kept
		return true
	}
	delete(perms, "allow")
	if len(perms) == 0 {
		delete(settings, "permissions")
	}
	return true
}

// agentItem is the line for the agent file, which belongs to the skills part.
func (e Env) agentItem(action string) Item {
	return Item{Name: "agent", Path: skills.AgentPath(e.ConfigDir), Action: action, Note: skills.AgentName}
}

// installAgent writes the builder agent file: see skills.WriteAgent. It returns
// no item when an absent file stays absent.
func installAgent(env Env) ([]Item, error) {
	if env.DryRun {
		state, err := skills.AgentState(env.ConfigDir)
		if err != nil {
			return nil, err
		}
		action := "unchanged"
		switch state {
		case skills.AgentMissing:
			if env.NoNewAgent {
				return nil, nil
			}
			action = "would create"
		case skills.AgentStale:
			action = "would update"
		case skills.AgentEdited, skills.AgentLinked:
			action = "kept"
		}
		return []Item{env.agentItem(action)}, nil
	}
	action, err := skills.WriteAgent(env.ConfigDir, env.Version, !env.NoNewAgent)
	if err != nil || action == "" {
		return nil, err
	}
	return []Item{env.agentItem(action)}, nil
}

// installSkills creates the missing skills and refreshes the untouched stale
// ones, and the agent file with them. A file the user edited is kept.
func installSkills(env Env) ([]Item, error) {
	dir := env.skillsDir()
	var items []Item
	if env.KeepNewerSkills {
		for _, name := range skills.Names {
			items = append(items, Item{Name: "skills", Path: filepath.Join(dir, name, "SKILL.md"), Action: "kept", Note: name + " (newer qrtx)"})
		}
		return items, nil
	}
	if env.DryRun {
		for _, s := range skillStates(env) {
			it := Item{Name: "skills", Path: s.path, Action: "unchanged", Note: s.name}
			switch s.state {
			case "missing":
				it.Action = "would create"
			case "stale":
				it.Action = "would update"
			case "edited", "linked":
				it.Action, it.Note = "kept", s.name+" ("+s.state+")"
			}
			items = append(items, it)
		}
		agent, err := installAgent(env)
		return append(items, agent...), err
	}
	kept, err := skills.InstallKeep(dir)
	if err != nil {
		return items, err
	}
	refreshed, err := skills.RefreshWith(dir, skills.RefreshOptions{Version: env.Version})
	if err != nil {
		return items, err
	}
	final := map[string]skills.Result{}
	for _, r := range kept {
		final[r.Name] = r
	}
	for name, r := range skills.Summary(refreshed) {
		if r.Action == "updated" || (r.Action == "skipped" && final[name].Action != "skipped") {
			final[name] = r
		}
	}
	for _, name := range skills.Names {
		r := final[name]
		action := r.Action
		if action == "skipped" {
			action = "kept"
		}
		items = append(items, Item{Name: "skills", Path: r.Path, Action: action, Note: name})
	}
	if err := skills.RecordStamp(dir, env.Version); err != nil {
		return items, err
	}
	agent, err := installAgent(env)
	return append(items, agent...), err
}

type skillState struct {
	name, path, state string // state: ok, missing, stale, edited, linked
	// See skills.State.
	coreEdited bool
	untouched  []string
}

// skillStates reads each bundled skill's state without writing anything (see
// skills.States), so install, heal and remove agree with `qrtx skills refresh`
// about what an edit is.
func skillStates(env Env) []skillState {
	var out []skillState
	for _, s := range skills.States(env.skillsDir(), env.Version) {
		out = append(out, skillState{s.Name, s.Path, s.State, s.CoreEdited, s.Untouched})
	}
	return out
}

// RemoveClaude takes out what qrtx owns: the sync hooks, the marker block and
// the bundled skills that are still as qrtx wrote them. Everything else in the
// settings and CLAUDE.md stays. It then records an opt-out so a repair never
// reinstalls it.
func RemoveClaude(env Env) ([]Item, error) {
	var items []Item
	if err := preflight(env); err != nil {
		return items, err
	}
	prev, err := ReadManifest(env.ConfigDir)
	if err != nil {
		return items, err
	}
	added := prev.Tools[ToolClaude].AllowAdded
	if _, statErr := os.Stat(env.manifest()); statErr != nil {
		// No manifest to say which rules qrtx added: take out the exact rules it
		// writes. A rule of yours that is word for word one of them goes too.
		added = append(slices.Clone(ReadOnlyAllow), PlanWritesAllow...)
	}
	hooksChanged, allowChanged := false, false
	if _, statErr := os.Stat(env.settingsPath()); statErr == nil {
		_, err = settingsfile.Update(env.settingsPath(), env.opt(true), func(settings map[string]any) (bool, error) {
			hooksChanged = skills.RemoveSyncHooks(settings)
			allowChanged = dropAllow(settings, added)
			return hooksChanged || allowChanged, nil
		})
		if err != nil {
			return items, err
		}
	}
	hooks := Item{Name: "hooks", Path: env.settingsPath(), Action: "unchanged"}
	if hooksChanged {
		hooks.Action = env.verb("remove")
	}
	perms := Item{Name: "permissions", Path: env.settingsPath(), Action: "unchanged"}
	if allowChanged {
		perms.Action = env.verb("remove")
	}
	items = append(items, hooks, perms)

	changed := false
	if _, statErr := os.Stat(env.claudeMD()); statErr == nil {
		changed, err = settingsfile.UpdateText(env.claudeMD(), env.opt(true), func(raw []byte) ([]byte, bool, error) {
			if err := checkBlock(env.claudeMD(), raw); err != nil {
				return nil, false, err
			}
			out := dropBlock(raw)
			return out, !bytes.Equal(out, raw), nil
		})
		if err != nil {
			return items, err
		}
	}
	block := Item{Name: "block", Path: env.claudeMD(), Action: "unchanged"}
	if changed {
		block.Action = env.verb("remove")
	}
	items = append(items, block)

	skillItems, err := removeSkills(env)
	items = append(items, skillItems...)
	if err != nil {
		return items, err
	}
	m, err := env.writeManifest(ToolState{OptedOut: true}, env.Version)
	items = append(items, m)
	return items, err
}

func removeSkills(env Env) ([]Item, error) {
	dir := env.skillsDir()
	var items []Item
	// The agent file first: the stamp, removed below, tells an older copy from
	// an edited one. It has its own branch, because the loop below deletes the
	// folder of each item and this one's folder is the user's agents/.
	state, err := skills.RemoveAgent(env.ConfigDir, env.DryRun)
	if err != nil {
		return items, err
	}
	switch state {
	case skills.AgentOK, skills.AgentStale:
		items = append(items, env.agentItem(env.verb("remove")))
	case skills.AgentEdited, skills.AgentLinked:
		it := env.agentItem("kept")
		it.Note += " (" + state + ")"
		items = append(items, it)
	}
	for _, s := range skillStates(env) {
		it := Item{Name: "skills", Path: filepath.Dir(s.path), Note: s.name}
		switch s.state {
		case "missing":
			it.Action = "unchanged"
			// Without its SKILL.md a skill can still hold references qrtx wrote.
			if len(s.untouched) > 0 {
				it.Action = env.verb("remove")
				if !env.DryRun {
					for _, p := range s.untouched {
						if err := os.Remove(p); err != nil {
							return items, err
						}
					}
					// Both fail, and are ignored, unless empty.
					_ = os.Remove(filepath.Join(filepath.Dir(s.path), "references"))
					_ = os.Remove(filepath.Dir(s.path))
				}
			}
		case "edited", "linked":
			it.Action = "kept"
			it.Note = s.name + " (" + s.state + ")"
			// Only a reference is the user's: what qrtx wrote still goes.
			if s.state == "edited" && !s.coreEdited && !env.DryRun {
				for _, p := range s.untouched {
					if err := os.Remove(p); err != nil {
						return items, err
					}
				}
			}
		default: // ok, stale: still the text qrtx wrote
			it.Action = env.verb("remove")
			if !env.DryRun {
				if err := os.RemoveAll(filepath.Dir(s.path)); err != nil {
					return items, err
				}
			}
		}
		items = append(items, it)
	}
	if env.DryRun {
		return items, nil
	}
	// With no bundled skill left, the stamp and an empty skills dir go too.
	if !skills.Installed(dir) {
		_ = os.Remove(filepath.Join(dir, skills.StampFile))
		_ = os.Remove(dir) // fails, and is ignored, unless the dir is empty
	}
	return items, nil
}

// Check reports the state of each part without writing. ok is false when
// anything is missing, stale or edited.
func CheckClaude(env Env) (items []Item, ok bool, err error) {
	ok = true
	mark := func(it Item, good bool) {
		if !good {
			ok = false
		}
		items = append(items, it)
	}
	for _, s := range skillStates(env) {
		// An edit is yours to keep, so it does not fail the check.
		mark(Item{Name: "skills", Path: s.path, Action: s.state, Note: s.name}, s.state == "ok" || s.state == "edited" || s.state == "linked")
	}
	agent, err := skills.AgentState(env.ConfigDir)
	if err != nil {
		return items, false, err
	}
	mark(env.agentItem(agent), agent == skills.AgentOK || agent == skills.AgentEdited || agent == skills.AgentLinked)
	have, want, err := skills.CountSyncHooks(env.settingsPath())
	if err != nil {
		return items, false, err
	}
	hookState := "ok"
	if have < want {
		hookState = "missing"
	}
	mark(Item{Name: "hooks", Path: env.settingsPath(), Action: hookState, Note: fmt.Sprintf("%d of %d", have, want)}, have == want)

	missingAllow, err := missingAllowRules(env.settingsPath(), env.wantAllow())
	if err != nil {
		return items, false, err
	}
	allowState := "ok"
	if len(missingAllow) > 0 {
		allowState = "missing"
	}
	mark(Item{Name: "permissions", Path: env.settingsPath(), Action: allowState, Note: strings.Join(missingAllow, ", ")}, allowState == "ok")

	raw, err := os.ReadFile(env.claudeMD())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return items, false, err
	}
	blockState := "ok"
	if checkBlock(env.claudeMD(), raw) != nil {
		blockState = "broken"
	} else if !bytes.Contains(raw, []byte(Block)) {
		blockState = "missing"
	}
	mark(Item{Name: "block", Path: env.claudeMD(), Action: blockState}, blockState == "ok")
	return items, ok, nil
}

// Survey is what a config dir holds, read with the same per-item check
// `qrtx install --check` runs and without writing anything.
type Survey struct {
	// State is the manifest's record for the claude tool (zero when none).
	State ToolState
	// HasRecord reports that the manifest holds an entry for the claude tool.
	HasRecord bool
	// PlanWrites is the manifest's value when there is a record, else it is
	// inferred from settings.json allowing `qrtx change new`.
	PlanWrites bool
	// Present lists the parts found on disk, in allParts order.
	Present []string
	// MissingParts names each part with nothing on disk (D9 wording).
	MissingParts []string
	// MissingItems names each missing item of a part that is held (D9 wording).
	MissingItems []string
	// Missing lists every missing item (parts and items) in allParts order, as
	// update prints them after it restores them.
	Missing []string
	// Gaps is what the partial line lists (D9): a missing part by name, a held
	// part's missing items by item, in allParts order.
	Gaps []string
	// Whole reports every part present with no missing item.
	Whole bool
	// Agent is the state of the builder agent file. It does not count toward
	// Missing, Gaps or Whole: update creates no agent file.
	Agent string
}

// OptedOut reports that qrtx was taken out with `qrtx remove`.
func (i Survey) OptedOut() bool { return i.State.OptedOut }

// Empty reports that no part is on disk.
func (i Survey) Empty() bool { return len(i.Present) == 0 }

// Holds reports whether part is on disk.
func (i Survey) Holds(part string) bool { return slices.Contains(i.Present, part) }

// Inventory surveys env.ConfigDir. env.PlanWrites is ignored: the manifest, or
// the settings file when there is no manifest entry, decides it.
func Inventory(env Env) (Survey, error) {
	var inv Survey
	m, err := ReadManifest(env.ConfigDir)
	if err != nil {
		return inv, err
	}
	inv.State, inv.HasRecord = m.Tools[ToolClaude]
	if inv.State.OptedOut {
		// `qrtx remove` took it out: nothing on disk is read, so a settings
		// file that no longer parses cannot fail a dir update leaves alone.
		return inv, nil
	}
	if inv.HasRecord {
		inv.PlanWrites = inv.State.PlanWrites
	} else {
		rules, err := missingAllowRules(env.settingsPath(), PlanWritesAllow)
		if err != nil && !skills.Installed(env.skillsDir()) {
			return inv, nil // another tool's settings file; see the check below
		}
		if err != nil {
			return inv, err
		}
		inv.PlanWrites = len(rules) == 0
	}
	env.PlanWrites = inv.PlanWrites
	items, _, err := CheckClaude(env)
	if err != nil {
		// A settings file that does not parse, in a dir with no record and no
		// skill, is another tool's file: no qrtx part is there.
		if !inv.HasRecord && !skills.Installed(env.skillsDir()) {
			return inv, nil
		}
		return inv, err
	}
	var skillsMissing, skillsTotal int
	var skillNames []string
	byPart := map[string][]string{}
	present := map[string]bool{}
	for _, it := range items {
		switch it.Name {
		case "agent":
			inv.Agent = it.Action
		case "skills":
			skillsTotal++
			if it.Action == "missing" {
				skillsMissing++
				skillNames = append(skillNames, "skill "+it.Note)
			}
		case "hooks":
			var have, want int
			_, _ = fmt.Sscanf(it.Note, "%d of %d", &have, &want)
			if have > 0 {
				present["hooks"] = true
			}
			if have < want {
				byPart["hooks"] = []string{fmt.Sprintf("%d of %d sync hooks", want-have, want)}
			}
		case "permissions":
			var miss []string
			if it.Note != "" {
				miss = strings.Split(it.Note, ", ")
			}
			if len(miss) < len(env.wantAllow()) {
				present["permissions"] = true
			}
			if len(miss) > 0 {
				byPart["permissions"] = []string{fmt.Sprintf("%d permission rules", len(miss))}
			}
		case "block":
			switch it.Action {
			case "ok":
				present["block"] = true
			case "missing":
				byPart["block"] = []string{"CLAUDE.md block"}
			case "broken":
				present["block"] = true
				byPart["block"] = []string{"CLAUDE.md block (markers do not pair up)"}
			}
		}
	}
	if skillsMissing < skillsTotal {
		present["skills"] = true
	}
	if skillsMissing > 0 {
		byPart["skills"] = skillNames
	}
	whole := true
	for _, part := range allParts {
		if present[part] {
			inv.Present = append(inv.Present, part)
			inv.MissingItems = append(inv.MissingItems, byPart[part]...)
			inv.Gaps = append(inv.Gaps, byPart[part]...)
			if len(byPart[part]) > 0 {
				whole = false
			}
			continue
		}
		whole = false
		name := map[string]string{"block": "CLAUDE.md block", "hooks": "sync hooks", "permissions": "permission rules", "skills": "skills"}[part]
		inv.MissingParts = append(inv.MissingParts, name)
		inv.Gaps = append(inv.Gaps, name)
	}
	// The restored line follows the order install writes the parts in.
	for _, part := range []string{"skills", "hooks", "permissions", "block"} {
		inv.Missing = append(inv.Missing, byPart[part]...)
	}
	inv.Whole = whole
	return inv, nil
}

// RefreshHeld refreshes the bundled skills and agent file that are on disk and
// still an untouched copy of an older bundle. It creates none, keeps an edited or
// linked one, and writes no settings, CLAUDE.md or manifest. The stamp is
// written only when a skill was refreshed. With env.DryRun it writes nothing
// and returns what it would refresh.
func RefreshHeld(env Env) ([]Item, error) {
	dir := env.skillsDir()
	dry, err := skills.RefreshWith(dir, skills.RefreshOptions{Version: env.Version, DryRun: true})
	if err != nil {
		return nil, err
	}
	var items []Item
	listed := map[string]bool{}
	for _, r := range dry {
		if strings.HasPrefix(r.Action, "would update") && !listed[r.Name] {
			listed[r.Name] = true
			items = append(items, Item{Name: "skills", Path: r.Path, Action: env.verb("update"), Note: r.Name})
		}
	}
	agent, err := skills.AgentState(env.ConfigDir)
	if err != nil {
		return nil, err
	}
	skillsStale := len(items) > 0
	if agent == skills.AgentStale {
		items = append(items, env.agentItem(env.verb("update")))
	}
	if len(items) == 0 || env.DryRun {
		return items, nil
	}
	if skillsStale {
		if _, err := skills.RefreshWith(dir, skills.RefreshOptions{Version: env.Version}); err != nil {
			return nil, err
		}
	}
	if agent == skills.AgentStale {
		if _, err := skills.WriteAgent(env.ConfigDir, env.Version, false); err != nil {
			return nil, err
		}
	}
	return items, nil
}

// preflight reads the files install and remove edit and refuses, before anything
// is written, a settings.json that is not valid JSON or whose hooks, permissions
// or allow list has an unexpected type (it would be replaced and lose its
// content), and a CLAUDE.md whose qrtx markers do not pair up.
func preflight(env Env) error {
	if err := checkSettingsShape(env.settingsPath()); err != nil {
		return err
	}
	raw, err := os.ReadFile(env.claudeMD())
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	return checkBlock(env.claudeMD(), raw)
}

func checkSettingsShape(path string) error {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(bytes.TrimSpace(raw)) == 0) {
		return nil
	}
	if err != nil {
		return err
	}
	var s map[string]any
	if err := json.Unmarshal(raw, &s); err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	bad := func(key, want string) error {
		return fmt.Errorf("%s: %s must be %s; qrtx will not overwrite it, fix it by hand", path, key, want)
	}
	if v, ok := s["hooks"]; ok && v != nil {
		hooks, isObj := v.(map[string]any)
		if !isObj {
			return bad("hooks", "an object")
		}
		for event, groups := range hooks {
			if _, isList := groups.([]any); !isList && groups != nil {
				return bad("hooks."+event, "a list")
			}
		}
	}
	if v, ok := s["permissions"]; ok && v != nil {
		perms, isObj := v.(map[string]any)
		if !isObj {
			return bad("permissions", "an object")
		}
		if a, ok := perms["allow"]; ok && a != nil {
			if _, isList := a.([]any); !isList {
				return bad("permissions.allow", "a list")
			}
		}
	}
	return nil
}

// checkBlock refuses a CLAUDE.md whose qrtx markers do not pair up, so install
// never adds a second block and remove never deletes text between a lone marker
// and the end of the file.
func checkBlock(path string, raw []byte) error {
	s := string(raw)
	begins, ends := strings.Count(s, BlockBegin), strings.Count(s, BlockEnd)
	if begins != ends || (begins > 0 && strings.Index(s, BlockBegin) > strings.Index(s, BlockEnd)) {
		return fmt.Errorf("%s: the %s and %s markers do not pair up; fix it by hand", path, BlockBegin, BlockEnd)
	}
	return nil
}

// missingAllowRules lists the wanted rules the settings file lacks.
func missingAllowRules(path string, want []string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return want, nil
	}
	if err != nil {
		return nil, err
	}
	var settings map[string]any
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &settings); err != nil {
			return nil, fmt.Errorf("%s: %v", path, err)
		}
	}
	perms, _ := settings["permissions"].(map[string]any)
	allow, _ := perms["allow"].([]any)
	have := map[string]bool{}
	for _, a := range allow {
		if s, ok := a.(string); ok {
			have[s] = true
		}
	}
	var missing []string
	for _, s := range want {
		if !have[s] {
			missing = append(missing, s)
		}
	}
	return missing, nil
}

// ensureBlock returns raw with the qrtx block present once and current.
func ensureBlock(raw []byte) []byte {
	s := string(raw)
	if i, j := blockSpan(s); i >= 0 {
		return []byte(s[:i] + Block + s[j:])
	}
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	if s != "" {
		s += "\n"
	}
	return []byte(s + Block)
}

// dropBlock returns raw without the qrtx block and the blank line before it.
func dropBlock(raw []byte) []byte {
	s := string(raw)
	i, j := blockSpan(s)
	if i < 0 {
		return raw
	}
	head := strings.TrimRight(s[:i], "\n")
	if head != "" {
		head += "\n"
	}
	tail := strings.TrimLeft(s[j:], "\n")
	if head != "" && tail != "" {
		head += "\n"
	}
	return []byte(head + tail)
}

// blockSpan finds the begin marker through the end of the end-marker line, or
// -1 when either marker is absent.
func blockSpan(s string) (int, int) {
	i := strings.Index(s, BlockBegin)
	if i < 0 {
		return -1, -1
	}
	k := strings.Index(s[i:], BlockEnd)
	if k < 0 {
		return -1, -1
	}
	j := i + k + len(BlockEnd)
	if j < len(s) && s[j] == '\n' {
		j++
	}
	return i, j
}
