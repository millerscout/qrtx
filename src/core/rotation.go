package qrtx

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// UnderChanges reports whether path names a file below sdd/changes/ but not
// below its archive/ folder, judged by the text of the path alone.
func UnderChanges(path string) bool {
	p := filepath.ToSlash(filepath.Clean(path))
	i := strings.Index(p, "/sdd/changes/")
	switch {
	case i >= 0:
		p = p[i+len("/sdd/changes/"):]
	case strings.HasPrefix(p, "sdd/changes/"):
		p = p[len("sdd/changes/"):]
	default:
		return false
	}
	return p != "" && !strings.HasPrefix(p, "archive/") && strings.Contains(p, "/")
}

// PhaseBoundary says where a change stands among its phases. It is read from
// the plan each time, so a session that starts on a change with finished
// phases sees them too.
type PhaseBoundary struct {
	// Phased is true when the change has two or more phases and each has a
	// phase file (or an inline block) that holds at least one checkbox.
	Phased bool
	// Finished is the number of fully ticked phases.
	Finished int
	// LastFinished is the heading of the last fully ticked phase, without
	// the leading hashes.
	LastFinished string
	// OpenFile is the phase file of the first open phase, relative to the
	// project root, set whether or not the change is phased; empty for an
	// inline phase, when none is open or when a phase file cannot be read.
	OpenFile string
	// AtBoundary is true when the change is phased, at least one phase is
	// fully ticked, a phase is open and its first open phase has no ticked
	// task.
	AtBoundary bool
}

// RotationBoundary reads the phases of change slug. Anything unreadable gives
// the zero value (not phased).
func RotationBoundary(root, slug string) PhaseBoundary {
	var out PhaseBoundary
	raw, err := os.ReadFile(changeFilePath(root, slug))
	if err != nil {
		return out
	}
	tasks := sectionMarkdown(string(raw), "Tasks")
	type phaseTicks struct {
		heading, file string
		ticked, total int
	}
	var phases []phaseTicks
	count := func(body string) (ticked, total int) {
		for _, box := range phaseCheckboxes(body) {
			total++
			if m := sddCheckboxRE.FindStringSubmatch(box); m != nil && m[1] != " " {
				ticked++
			}
		}
		return
	}
	if roadmapMarked(tasks) {
		for _, p := range parseRoadmap(tasks) {
			if p.File == "" {
				return out
			}
			body, err := os.ReadFile(filepath.Join(changeDir(root, slug), filepath.FromSlash(p.File)))
			if err != nil {
				return out
			}
			t, n := count(string(body))
			phases = append(phases, phaseTicks{strings.TrimSpace(strings.TrimLeft(p.Heading, "# ")), filepath.ToSlash(filepath.Join(changesDirName, slug, p.File)), t, n})
		}
	} else {
		for _, p := range splitPhases(tasks) {
			t, n := count(p.body)
			phases = append(phases, phaseTicks{strings.TrimSpace(strings.TrimLeft(p.heading, "# ")), "", t, n})
		}
	}
	// The first open phase file is read for the compacted line even when the
	// change has one phase only.
	for _, p := range phases {
		if p.total > 0 && p.ticked < p.total {
			out.OpenFile = p.file
			break
		}
	}
	if len(phases) < 2 {
		return out
	}
	for _, p := range phases {
		if p.total == 0 {
			return out
		}
	}
	out.Phased = true
	open := -1
	for i, p := range phases {
		if p.ticked == p.total {
			out.Finished++
			out.LastFinished = p.heading
		} else if open < 0 {
			open = i
		}
	}
	if open >= 0 {
		out.AtBoundary = out.Finished > 0 && phases[open].ticked == 0
	}
	return out
}

// RotationState is what the rotation marker of a session remembers.
type RotationState struct {
	// Step is the ceiling step last advised; 0 when none.
	Step int
	// Phase is the number of finished phases already advised or seen below
	// the phase limit.
	Phase int
	// Prepare is true once the prepare (or a phase) line was given.
	Prepare bool
	// Archived is the slug of a change this session archived, until the next
	// prompt hook has had its say about it.
	Archived string
}

// ParseRotationState reads a marker. A file holding only a number (written by
// the earlier version) is the ceiling step. Unreadable lines are ignored.
func ParseRotationState(text string) RotationState {
	var s RotationState
	for i, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) == 1 && i == 0:
			if n, err := strconv.Atoi(f[0]); err == nil && n > 0 {
				s.Step = n
			}
		case len(f) == 2 && f[0] == "phase":
			if n, err := strconv.Atoi(f[1]); err == nil && n > 0 {
				s.Phase = n
			}
		case len(f) == 2 && f[0] == "prepare":
			s.Prepare = f[1] == "1"
		case len(f) == 2 && f[0] == "archived":
			s.Archived = f[1]
		}
	}
	return s
}

// String is the marker text for s.
func (s RotationState) String() string {
	out := strconv.Itoa(s.Step) + "\n"
	if s.Phase > 0 {
		out += fmt.Sprintf("phase %d\n", s.Phase)
	}
	if s.Prepare {
		out += "prepare 1\n"
	}
	if s.Archived != "" {
		out += "archived " + s.Archived + "\n"
	}
	return out
}

// RotationInput is everything RotationDecide needs.
type RotationInput struct {
	// Tokens is the context size of the latest request.
	Tokens int
	// Point is the compaction point, Ceiling and PhaseLimit the two limits
	// (0 switches the lines of that limit off).
	Point, Ceiling, PhaseLimit int
	// Slug is the picked change, "" when none can be picked.
	Slug string
	// Root is the project root that holds the change when it is not the
	// one the hook ran in, so that the line names it; "" otherwise.
	Root     string
	Boundary PhaseBoundary
	State    RotationState
	// InApp is handoff_in_app: when true the phase and ceiling lines point at
	// the steps the handoff command lists for starting the session.
	InApp bool
	// AfterPrompt is true for the prompt hook, the only one that gives the
	// archived line and clears State.Archived.
	AfterPrompt bool
}

// rotationHandoffEnding is what the phase and ceiling lines ask once the
// Notes are written: follow the command's steps (handoff_in_app on), which
// tell a child to report instead of starting a session, or give the user the
// prompt and stop.
func rotationHandoffEnding(inApp bool) string {
	if inApp {
		return "follow the steps its output lists, otherwise give the user the prompt it prints, and stop"
	}
	return "give the user the prompt it prints for a fresh session, and stop"
}

// RotationPrefix starts every rotation line but the compacted one: the
// ceiling, archived, phase and prepare lines.
const RotationPrefix = "qrtx: this session's context is about"

// RotationDecide returns the line to print, "" when none is due, and the
// state to store. At most one line is given, in the order ceiling, archived,
// phase, prepare. It reads no file and never fails.
func RotationDecide(in RotationInput) (line string, next RotationState) {
	next = in.State
	if in.Ceiling <= 0 || in.Tokens <= 0 {
		return "", next
	}
	size := fmt.Sprintf("%s %s tokens (%s of the %s where Claude Code compacts the conversation).", RotationPrefix, KTokens(in.Tokens), sharePercent(in.Tokens, in.Point), KTokens(in.Point))
	handoff := CLIName + " change handoff --change " + in.Slug
	notes := "the handoff.md it writes"
	if in.Root != "" {
		handoff = "cd " + shellQuote(in.Root) + " && " + handoff
		notes = filepath.Join(changeDir(in.Root, in.Slug), HandoffFile)
	}
	// The prompt hook uses the archived mark up, whatever it then prints.
	archived := ""
	if in.AfterPrompt {
		next.Archived = ""
		if in.PhaseLimit > 0 && in.State.Archived != "" {
			archived = size + fmt.Sprintf(" This session archived %s: finish its push, PR and CI here; before you start any other work, ask the user with `AskUserQuestion` (options Start fresh, Continue here), or in prose where the host has no such tool, and go on in this session only on \"Continue here\".", in.State.Archived)
		}
	}
	if in.Tokens >= in.Ceiling {
		step := in.Ceiling / 2
		if step < 1 {
			step = 1
		}
		level := in.Ceiling + (in.Tokens-in.Ceiling)/step*step
		if level <= in.State.Step {
			return archived, next
		}
		next.Step = level
		if in.Slug == "" {
			return size + " Commit your work and ask the user to continue in a fresh session.", next
		}
		return size + fmt.Sprintf(" Finish the task in hand, run `%s`, fill the Notes of %s, %s. Do it now: the handoff comes before the conversation is compacted.", handoff, notes, rotationHandoffEnding(in.InApp)), next
	}
	next.Step = 0
	if archived != "" {
		return archived, next
	}
	if in.Slug == "" || in.PhaseLimit <= 0 || in.PhaseLimit >= in.Ceiling {
		return "", next
	}
	if in.Tokens < in.PhaseLimit {
		if in.Boundary.AtBoundary && in.Boundary.Finished > next.Phase {
			next.Phase = in.Boundary.Finished
		}
		return "", next
	}
	if in.Boundary.AtBoundary && in.Boundary.Finished > in.State.Phase {
		next.Phase = in.Boundary.Finished
		next.Prepare = true
		return size + fmt.Sprintf(" Phase %q is finished. Do not start the next phase: run `%s`, fill the Notes of %s, %s.", in.Boundary.LastFinished, handoff, notes, rotationHandoffEnding(in.InApp)), next
	}
	if !in.State.Prepare {
		next.Prepare = true
		return size + fmt.Sprintf(" Prepare the handoff now: run `%s`, fill the Notes of %s with what the plan does not hold, keep them current as you decide things, and carry on with the task.", handoff, notes), next
	}
	return "", next
}

func sharePercent(tokens, point int) string {
	if point <= 0 {
		return "?%"
	}
	return strconv.Itoa((tokens*100+point/2)/point) + "%"
}

// KTokens formats a token count in thousands, as "205k".
func KTokens(n int) string {
	return strconv.Itoa((n+500)/1000) + "k"
}
