package install

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core/skills"
)

// HealStampFile is the rate-limit stamp's name: in Env.StateDir, or in the
// config dir when a repair runs without a state dir.
const HealStampFile = ".qrtx-heal.json"

const (
	repairEvery = 10 * time.Minute
	noticeEvery = 24 * time.Hour
)

// HealMode says how much Heal may do.
type HealMode int

const (
	// HealNotice only reports: any ordinary qrtx command, even one run in plan
	// mode, so nothing under the config dir is written.
	HealNotice HealMode = iota
	// HealSkills also refreshes skills left from an older qrtx: the surviving
	// `sync begin --hook` at a session start.
	HealSkills
	// HealAll repairs every clear breakage: `qrtx install --heal`.
	HealAll
)

// Assessment is what a heal pass found, read-only.
type Assessment struct {
	Stale []string // names of skills left from an older qrtx; also in Clear
	// Newer names the skills that differ from this binary's bundle because a
	// newer qrtx wrote them (see skills.NewerThan). They are neither Stale nor
	// Clear: the repair leaves them as they are and Heal says so once a day.
	Newer   []string
	Adopt   bool     // qrtx hooks exist but the manifest does not know them
	Clear   []string // clear breakage heal repairs: every hook gone, stale skills, a dead binary path
	Partial []string // a part the user may have removed by hand: heal only reports it
	// ReplaceHooks says a hook points at a binary that is gone, so the repair
	// swaps the hook commands instead of adding beside them.
	ReplaceHooks bool
	PlanWrites   bool     // how the manifest says it was installed
	Parts        []string // the parts this install holds; for an adopted one, those found
}

// Healthy reports that there is nothing to repair or report.
func (a Assessment) Healthy() bool { return len(a.Clear) == 0 && len(a.Partial) == 0 }

// Assess reads the install and says what is broken. It writes nothing. An
// install the user removed (opt-out), or a machine qrtx was never installed on
// (no manifest and no qrtx hook), is healthy. A part the install never had, such
// as the skills of a machine that only ran `skills install --hooks --global`, is
// not reported as lost.
func Assess(env Env) (Assessment, error) {
	var a Assessment
	m, err := ReadManifest(env.ConfigDir)
	if err != nil {
		return a, err
	}
	st := m.Tools[ToolClaude]
	if st.OptedOut {
		return a, nil
	}
	a.PlanWrites = st.PlanWrites
	have, want, err := skills.CountSyncHooks(env.settingsPath())
	if err != nil {
		return a, err
	}
	if !st.Installed && have == 0 {
		return a, nil // qrtx was never installed here
	}
	env.PlanWrites = st.PlanWrites
	states := skillStates(env)
	blockThere := false
	if raw, err := os.ReadFile(env.claudeMD()); err == nil {
		blockThere = strings.Contains(string(raw), Block)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return a, err
	}
	missingAllow, err := missingAllowRules(env.settingsPath(), env.wantAllow())
	if err != nil {
		return a, err
	}

	if !st.Installed {
		// An install made before the manifest: it holds what is there now.
		a.Adopt = true
		st.Parts = []string{"hooks"}
		for _, s := range states {
			if s.state != "missing" {
				st.Parts = append(st.Parts, "skills")
				break
			}
		}
		if blockThere {
			st.Parts = append(st.Parts, "block")
		}
		if len(missingAllow) < len(env.wantAllow()) {
			st.Parts = append(st.Parts, "permissions")
		}
	}
	a.Parts = st.Parts

	if have == 0 {
		a.Clear = append(a.Clear, "every sync hook is gone")
	} else if have < want {
		a.Partial = append(a.Partial, fmt.Sprintf("%d of %d sync hooks", have, want))
	}
	progs, err := skills.SyncHookPrograms(env.settingsPath())
	if err != nil {
		return a, err
	}
	for _, p := range progs {
		if filepath.IsAbs(p) {
			if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
				a.ReplaceHooks = true
				a.Clear = append(a.Clear, "a hook runs "+p+", which is gone")
				break
			}
		}
	}
	if st.has("skills") {
		newer := skills.NewerThan(skills.StampVersion(env.skillsDir()), env.Version)
		for _, s := range states {
			switch s.state {
			case "stale":
				if newer {
					a.Newer = append(a.Newer, s.name)
					continue
				}
				a.Stale = append(a.Stale, s.name)
				a.Clear = append(a.Clear, "skill "+s.name+" is from an older qrtx")
			case "missing":
				a.Partial = append(a.Partial, "skill "+s.name)
			}
		}
	}
	if st.has("block") && !blockThere {
		a.Partial = append(a.Partial, "the CLAUDE.md block")
	}
	if st.has("permissions") && len(missingAllow) > 0 {
		a.Partial = append(a.Partial, fmt.Sprintf("%d permission rules", len(missingAllow)))
	}
	return a, nil
}

type healStamp struct {
	Repair time.Time `json:"repair,omitempty"`
	Notice time.Time `json:"notice,omitempty"`
}

// stampPath is where the stamp lives: qrtx's own state dir when there is one, so
// a notice-only run writes nothing under the AI tool's config dir.
func (e Env) stampPath() string {
	if e.StateDir != "" {
		return filepath.Join(e.StateDir, "heal.json")
	}
	return filepath.Join(e.ConfigDir, HealStampFile)
}

func (e Env) readHealStamp() healStamp {
	var s healStamp
	if raw, err := os.ReadFile(e.stampPath()); err == nil {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

func (e Env) writeHealStamp(s healStamp) {
	out, err := json.Marshal(s)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(e.stampPath()), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(e.stampPath(), append(out, '\n'), 0o644)
}

// Heal checks the install. With repair it fixes clear breakage and adopts an
// install that has no manifest; without it (any other qrtx command, possibly
// run in plan mode) it writes nothing under the config dir and only says what is
// wrong. It never recreates a part the user may have removed by hand, and never
// touches an install the user removed. It returns one line for the user, or ""
// when everything is fine or there is nothing new to say. A repair is tried at
// most once in ten minutes and a notice once a day, and a healthy install
// writes nothing at all. A settings file that is not valid JSON, or that another
// program saved during the repair, is reported and left alone.
func Heal(env Env, mode HealMode) (string, error) {
	env.NoNewAgent = true // a repair recreates no agent file
	a, err := Assess(env)
	if err != nil {
		return "", err
	}
	repair := mode != HealNotice
	if a.Adopt && repair && !env.DryRun {
		state := ToolState{Installed: true, QrtxCmd: env.QrtxCmd, Parts: a.Parts}
		if _, err := env.writeManifest(state, env.Version); err != nil {
			return "", err
		}
	}
	now := env.now()
	if a.Healthy() {
		return newerNotice(env, a, now), nil
	}
	if len(a.Newer) > 0 {
		env.KeepNewerSkills = true // the repair below must not write the older skills, stamp or agent
	}
	if mode == HealSkills && len(a.Stale) > 0 {
		// At a session start only the skills are refreshed on their own; a reset
		// settings file or a dead binary path is reported below.
		stamp := env.readHealStamp()
		if now.Sub(stamp.Repair) >= repairEvery {
			stamp.Repair = now
			env.writeHealStamp(stamp)
			if err := preflight(env); err != nil {
				return "", fmt.Errorf("could not refresh the skills: %w", err)
			}
			if _, err := installSkills(env); err != nil {
				return "", fmt.Errorf("could not refresh the skills: %w", err)
			}
			return "qrtx: refreshed the skills (" + strings.Join(a.Stale, ", ") + "); they take effect in the next session", nil
		}
		return "", nil
	}
	if mode == HealAll && len(a.Clear) > 0 {
		stamp := env.readHealStamp()
		if now.Sub(stamp.Repair) < repairEvery {
			return "", nil
		}
		stamp.Repair = now
		env.writeHealStamp(stamp)
		env.PlanWrites = a.PlanWrites
		env.ReplaceHooks = a.ReplaceHooks
		if _, err := InstallClaude(env); err != nil {
			return "", fmt.Errorf("could not repair: %w", err)
		}
		// Say only what the repair really fixed.
		after, err := Assess(env)
		if err != nil {
			return "", err
		}
		if len(after.Clear) == 0 {
			return "qrtx: repaired (" + strings.Join(a.Clear, "; ") + "); it takes effect in the next session", nil
		}
		return "qrtx: tried to repair (" + strings.Join(a.Clear, "; ") + ") but " + strings.Join(after.Clear, "; ") + " remains; run `qrtx install`", nil
	}
	if env.StateDir == "" {
		return "", nil // a notice with no way to rate limit it would repeat every command
	}
	stamp := env.readHealStamp()
	if now.Sub(stamp.Notice) < noticeEvery {
		return "", nil
	}
	stamp.Notice = now
	env.writeHealStamp(stamp)
	all := append(append([]string{}, a.Clear...), a.Partial...)
	return "qrtx: " + strings.Join(all, "; ") + "; run `qrtx install` to restore", nil
}

// newerNotice is the one line for an install that is otherwise healthy but whose
// skills a newer qrtx wrote: they differ from this binary's bundle and are left
// as they are. It comes at most once a day, and never without a state dir to
// remember that in.
func newerNotice(env Env, a Assessment, now time.Time) string {
	if len(a.Newer) == 0 || env.StateDir == "" {
		return ""
	}
	stamp := env.readHealStamp()
	if now.Sub(stamp.Notice) < noticeEvery {
		return ""
	}
	stamp.Notice = now
	env.writeHealStamp(stamp)
	return "qrtx: skills were installed by " + skills.StampVersion(env.skillsDir()) + " (this is " + env.Version +
		"); left as they are; run `qrtx install` to replace them"
}

func (e Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}
