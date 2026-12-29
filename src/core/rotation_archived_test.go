package qrtx

import (
	"strings"
	"testing"
)

func archivedInput(tokens int) RotationInput {
	return RotationInput{Tokens: tokens, Point: 367000, Ceiling: 300000, PhaseLimit: 200000, AfterPrompt: true, State: RotationState{Archived: "x"}}
}

func TestRotationArchivedOnce(t *testing.T) {
	in := archivedInput(50000)
	line, next := RotationDecide(in)
	if !strings.HasPrefix(line, RotationPrefix+" 50k tokens (") || !strings.Contains(line, "This session archived x: finish its push, PR and CI here; before you start any other work, ask") {
		t.Fatalf("line = %q", line)
	}
	if next.Archived != "" || next.Prepare {
		t.Fatalf("state = %+v", next)
	}
	in.State = next
	if line, _ := RotationDecide(in); line != "" {
		t.Fatalf("second line = %q", line)
	}

	in = archivedInput(50000)
	in.AfterPrompt = false
	if line, next := RotationDecide(in); line != "" || next.Archived != "x" {
		t.Fatalf("edit hook: line = %q, state = %+v", line, next)
	}
}

func TestRotationArchivedPhaseOff(t *testing.T) {
	in := archivedInput(50000)
	in.PhaseLimit = 0
	if line, next := RotationDecide(in); line != "" || next.Archived != "" {
		t.Fatalf("line = %q, state = %+v", line, next)
	}
	in = archivedInput(50000)
	in.Ceiling = 0
	if line, next := RotationDecide(in); line != "" || next.Archived != "x" {
		t.Fatalf("ceiling off: line = %q, state = %+v", line, next)
	}
}

func TestRotationArchivedCeilingWins(t *testing.T) {
	in := archivedInput(310000)
	line, next := RotationDecide(in)
	if strings.Contains(line, "archived") || !strings.Contains(line, "fresh session") || next.Archived != "" {
		t.Fatalf("line = %q, state = %+v", line, next)
	}
	// A ceiling step already advised leaves the prompt to the archived line.
	in.State = RotationState{Step: next.Step, Archived: "x"}
	line, next = RotationDecide(in)
	if !strings.Contains(line, "This session archived x") || next.Step != in.State.Step || next.Archived != "" {
		t.Fatalf("line = %q, state = %+v", line, next)
	}
}

func TestRotationArchivedMarkerCompat(t *testing.T) {
	old := ParseRotationState("300000\nphase 2\nprepare 1\n")
	if old != (RotationState{Step: 300000, Phase: 2, Prepare: true}) {
		t.Fatalf("old marker = %+v", old)
	}
	marked := old
	marked.Archived = "x"
	if got := ParseRotationState(marked.String()); got != marked {
		t.Fatalf("round trip = %+v", got)
	}
	// An older qrtx meets a line it does not know, as this one meets "later".
	if got := ParseRotationState(marked.String() + "later y\n"); got != marked {
		t.Fatalf("unknown line = %+v", got)
	}
}
