package skills

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/millerscout/qrtx/src/core/settingsfile"
)

// hookSpec is one qrtx hook: the Claude Code event, its matcher (or ""), the
// qrtx arguments, and whether it runs async.
type hookSpec struct {
	event   string
	matcher string
	args    string
	async   bool
}

var syncHooks = []hookSpec{
	{event: "SessionStart", args: "sync begin --hook"},
	{event: "UserPromptSubmit", args: "sync heartbeat --hook --quiet"},
	{event: "UserPromptSubmit", args: "sync inbox --hook --brief"},
	{event: "PostToolUse", matcher: "*", args: "sync heartbeat --hook --quiet", async: true},
	{event: "SessionEnd", args: "sync end --hook"},
	{event: "PostToolUse", matcher: "Bash", args: "sync edit-guard --hook"},
	{event: "PostToolUse", matcher: "Edit|Write", args: "sync rotate --hook"},
	{event: "PreCompact", args: "sync compact --hook"},
}

// InstallHooks merges the qrtx sync hooks into the Claude Code settings file
// at path, keeping every other key and hook. qrtxCmd is how the hooks call
// qrtx ("qrtx", or a quoted absolute path). It returns changed=false, leaving
// the file untouched, when every hook is already there.
func InstallHooks(path, qrtxCmd string) (bool, error) {
	return InstallHooksWith(path, qrtxCmd, settingsfile.Options{})
}

// InstallHooksWith is InstallHooks with the write options of the settings
// file: `qrtx install` asks for a backup, the older `skills install` path does
// not.
func InstallHooksWith(path, qrtxCmd string, opt settingsfile.Options) (bool, error) {
	return settingsfile.Update(path, opt, func(settings map[string]any) (bool, error) {
		return MergeSyncHooks(settings, qrtxCmd), nil
	})
}

// MergeSyncHooks adds each qrtx sync hook that settings lacks and reports
// whether it added any. It is InstallHooks on a parsed settings object, for a
// caller that edits more than the hooks in one write.
func MergeSyncHooks(settings map[string]any, qrtxCmd string) bool {
	hooks, _ := settings["hooks"].(map[string]any)
	if hooks == nil {
		hooks = map[string]any{}
	}
	changed := false
	for _, h := range syncHooks {
		command := qrtxCmd + " " + h.args
		groups, _ := hooks[h.event].([]any)
		if hasCommand(groups, command) {
			continue
		}
		// A qrtx hook with the same arguments is already there in another
		// form (plain, absolute path, launcher): rewrite it in place so the
		// event does not run it twice.
		if old := findSyncEntry(groups, h.args); old != nil {
			prev, _ := old["command"].(string)
			if keepSyncCommand(prev, qrtxCmd) {
				continue
			}
			old["command"] = command
			changed = true
			continue
		}
		entry := map[string]any{"type": "command", "command": command}
		if h.async {
			entry["async"] = true
		}
		group := map[string]any{"hooks": []any{entry}}
		if h.matcher != "" {
			group["matcher"] = h.matcher
		}
		hooks[h.event] = append(groups, group)
		changed = true
	}
	if changed {
		settings["hooks"] = hooks
	}
	return changed
}

// RemoveSyncHooks is RemoveHooks on a parsed settings object.
func RemoveSyncHooks(settings map[string]any) bool {
	changed, _ := removeSyncHooks(settings)
	return changed
}

// RemoveHooks deletes the qrtx sync hooks from the Claude Code settings file
// at path and keeps every other key and hook, legacy sdd hooks included. A
// matcher group left with no hook is dropped, and so is an event left with no
// group, and a hooks object left empty. It returns changed=false, leaving the
// file untouched, when no qrtx sync hook is there. A missing file has none.
func RemoveHooks(path string) (bool, error) {
	return RemoveHooksWith(path, settingsfile.Options{})
}

// RemoveHooksWith is RemoveHooks with the write options of the settings file.
func RemoveHooksWith(path string, opt settingsfile.Options) (bool, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return false, nil
	}
	return settingsfile.Update(path, opt, removeSyncHooks)
}

func removeSyncHooks(settings map[string]any) (bool, error) {
	hooks, _ := settings["hooks"].(map[string]any)
	changed := false
	for event, v := range hooks {
		groups, _ := v.([]any)
		var keptGroups []any
		touched := false
		for _, g := range groups {
			gm, _ := g.(map[string]any)
			entries, _ := gm["hooks"].([]any)
			var kept []any
			for _, h := range entries {
				hm, _ := h.(map[string]any)
				if cmd, _ := hm["command"].(string); isSyncCommand(cmd) {
					changed, touched = true, true
					continue
				}
				kept = append(kept, h)
			}
			if len(kept) == len(entries) {
				keptGroups = append(keptGroups, g)
				continue
			}
			if len(kept) > 0 {
				gm["hooks"] = kept
				keptGroups = append(keptGroups, gm)
			}
		}
		if !touched {
			continue
		}
		if len(keptGroups) == 0 {
			delete(hooks, event)
			continue
		}
		hooks[event] = keptGroups
	}
	if changed && len(hooks) == 0 {
		delete(settings, "hooks")
	}
	return changed, nil
}

func hasCommand(groups []any, command string) bool {
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		list, _ := gm["hooks"].([]any)
		for _, h := range list {
			hm, _ := h.(map[string]any)
			if hm["command"] == command {
				return true
			}
		}
	}
	return false
}

// HasSyncHooks reports whether the settings file at path holds a hook that
// runs a qrtx sync hook command through qrtx (bare or by path, quoted or
// not). A missing file holds none.
func HasSyncHooks(path string) (bool, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return false, nil
	}
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		return false, fmt.Errorf("%s: %v", path, err)
	}
	hooks, _ := settings["hooks"].(map[string]any)
	for _, groups := range hooks {
		list, _ := groups.([]any)
		for _, g := range list {
			gm, _ := g.(map[string]any)
			entries, _ := gm["hooks"].([]any)
			for _, h := range entries {
				hm, _ := h.(map[string]any)
				if cmd, _ := hm["command"].(string); isSyncCommand(cmd) {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

// CountSyncHooks returns how many of the qrtx sync hooks the settings file at
// path holds, and how many there are in all. A missing file holds none.
func CountSyncHooks(path string) (have, want int, err error) {
	want = len(syncHooks)
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) || (err == nil && len(bytes.TrimSpace(raw)) == 0) {
		return 0, want, nil
	}
	if err != nil {
		return 0, want, err
	}
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		return 0, want, fmt.Errorf("%s: %v", path, err)
	}
	hooks, _ := settings["hooks"].(map[string]any)
	for _, h := range syncHooks {
		groups, _ := hooks[h.event].([]any)
		found := false
		for _, g := range groups {
			gm, _ := g.(map[string]any)
			entries, _ := gm["hooks"].([]any)
			for _, e := range entries {
				em, _ := e.(map[string]any)
				if cmd, _ := em["command"].(string); isSyncCommand(cmd) && strings.HasSuffix(cmd, " "+h.args) {
					found = true
				}
			}
		}
		if found {
			have++
		}
	}
	return have, want, nil
}

// SyncHookPrograms returns the program each qrtx sync hook in the settings file
// runs ("qrtx", or a path, unquoted), one per hook found. A heal pass uses it to
// see that a hook points at a binary that is gone.
func SyncHookPrograms(path string) ([]string, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) || (err == nil && len(bytes.TrimSpace(raw)) == 0) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		return nil, fmt.Errorf("%s: %v", path, err)
	}
	var out []string
	hooks, _ := settings["hooks"].(map[string]any)
	for _, groups := range hooks {
		list, _ := groups.([]any)
		for _, g := range list {
			gm, _ := g.(map[string]any)
			entries, _ := gm["hooks"].([]any)
			for _, h := range entries {
				hm, _ := h.(map[string]any)
				cmd, _ := hm["command"].(string)
				if !isSyncCommand(cmd) {
					continue
				}
				for _, s := range syncHooks {
					if prog, ok := strings.CutSuffix(cmd, " "+s.args); ok {
						out = append(out, strings.Trim(prog, `"`))
						break
					}
				}
			}
		}
	}
	return out, nil
}

// HookShimName is the file name of the Windows launcher the hooks call so no
// console window opens.
const HookShimName = "qrtx-hook.exe"

func isSyncCommand(cmd string) bool {
	for _, h := range syncHooks {
		prog, ok := strings.CutSuffix(cmd, " "+h.args)
		if !ok {
			continue
		}
		switch programBase(prog) {
		case "qrtx", "qrtx.exe", HookShimName:
			return true
		}
	}
	return false
}

// programBase is the file name of the program in a hook command, unquoted.
// It splits on both separators: a Windows path in a settings file must be read
// the same on every platform, and filepath.Base only knows its own.
func programBase(prog string) string {
	prog = strings.Trim(prog, `"`)
	if i := strings.LastIndexAny(prog, `/\`); i >= 0 {
		prog = prog[i+1:]
	}
	return prog
}

// findSyncEntry returns the hook entry whose command is a qrtx sync command
// ending in args, or nil.
func findSyncEntry(groups []any, args string) map[string]any {
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		list, _ := gm["hooks"].([]any)
		for _, h := range list {
			hm, _ := h.(map[string]any)
			if cmd, _ := hm["command"].(string); isSyncCommand(cmd) && strings.HasSuffix(cmd, " "+args) {
				return hm
			}
		}
	}
	return nil
}

// keepSyncCommand reports whether an existing hook command stays as it is
// although it differs from the wanted program: a launcher hook whose file is
// still there is kept when the wanted program is not a launcher, which is what
// an installer that could not build the launcher asks for.
func keepSyncCommand(existing, wantedProg string) bool {
	if programBase(wantedProg) == HookShimName {
		return false
	}
	for _, h := range syncHooks {
		prog, ok := strings.CutSuffix(existing, " "+h.args)
		if !ok {
			continue
		}
		if programBase(prog) != HookShimName {
			return false
		}
		_, err := os.Stat(strings.Trim(prog, `"`))
		return err == nil
	}
	return false
}
