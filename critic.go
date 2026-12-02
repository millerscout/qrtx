package qrtx

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The critic packet is the apply-time counterpart of the review packet. The
// review packet hands a cold reader the plan's own claims to test against the
// cited code. The critic packet hands a reader who did not write the change
// only the promised behaviour (Acceptance, Requirements, Scenarios) and the
// diff. It leaves out Decisions, Assumptions, Risks, task ticks and the
// implementer's notes, so the critic cannot be talked into the author's
// reading.
//
// Paper: Rethinking Verification in Agent Harnesses (arXiv 2610.34577). What
// it supports, checked against its text: a separate critic that gets the task
// and the changes, not the agent's trajectory, as the default context, and
// that has a shell and RUNS the deliverable instead of only reading the diff.
// What it does not show: that withholding the author's claims beats giving
// them (the margin is 1-1.5 points with no variance reported), or anything
// about gating on diff size. Its critic is a different, cheaper model than the
// actor; its cost figure (1.13-1.25x on Terminal-Bench, 1.00-1.04x on
// SWE-bench) includes the critic and the revision and does not transfer to a
// critic that is as costly as the author.

const (
	criticDiffBytes     = 60000 // total diff text in a packet
	criticUntrackedHead = 120   // lines kept of each new untracked file
)

// CriticPacket is what an independent critic sees.
type CriticPacket struct {
	Slug string `json:"slug"`
	// Spec is the promised behaviour only.
	Spec []ReviewClaim `json:"spec"`
	// Validate holds the commands the plan named to check itself, as a place
	// for the critic to start. They are not reasoning.
	Validate []string `json:"validate,omitempty"`
	Files    []string `json:"files"`
	Diff     string   `json:"diff"`
	// Truncated is true when the diff was cut at the size cap.
	Truncated bool `json:"truncated,omitempty"`
}

// criticSections are the manifest sections a critic may read.
var criticSections = map[string]bool{"Acceptance": true, "Requirements": true, "Scenarios": true}

// BuildCriticPacket collects the spec claims and the diff of a change.
func BuildCriticPacket(repoRoot, slug string) (CriticPacket, error) {
	raw, err := os.ReadFile(changeFilePath(repoRoot, slug))
	if err != nil {
		return CriticPacket{}, err
	}
	p := CriticPacket{Slug: slug}
	for _, c := range reviewClaims(string(raw)) {
		if criticSections[c.Section] {
			p.Spec = append(p.Spec, c)
		}
	}
	for _, b := range sectionBullets(sectionMarkdown(string(raw), "Validate")) {
		b = strings.TrimSpace(b)
		b = strings.TrimPrefix(strings.TrimPrefix(b, "[x] "), "[ ] ")
		if b != "" {
			p.Validate = append(p.Validate, b)
		}
	}
	touched, skip := touchedFiles(repoRoot)
	if skip != "" {
		return p, fmt.Errorf("critic packet: %s", skip)
	}
	def := defaultBranchRef(repoRoot)
	baseOut, err := gitOut(repoRoot, "merge-base", "HEAD", def)
	if err != nil {
		return p, fmt.Errorf("critic packet: no merge-base with %s", def)
	}
	base := strings.TrimSpace(baseOut)
	var diff strings.Builder
	for _, f := range touched {
		if diffExcluded(f) {
			continue
		}
		p.Files = append(p.Files, f)
		chunk, err := gitOut(repoRoot, "diff", "--no-renames", "--relative", base, "--", f)
		if err != nil {
			return p, fmt.Errorf("critic packet: git diff %s: %w", f, err)
		}
		if strings.TrimSpace(chunk) == "" { // untracked: show the head of the new file
			chunk = newFileHead(repoRoot, f)
		}
		if diff.Len()+len(chunk) > criticDiffBytes {
			p.Truncated = true
			break
		}
		diff.WriteString(chunk)
		if !strings.HasSuffix(chunk, "\n") {
			diff.WriteString("\n")
		}
	}
	p.Diff = diff.String()
	return p, nil
}

func newFileHead(repoRoot, rel string) string {
	b, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
	if err != nil {
		return ""
	}
	lines := strings.Split(string(b), "\n")
	more := ""
	if len(lines) > criticUntrackedHead {
		more = fmt.Sprintf("... (%d more lines)\n", len(lines)-criticUntrackedHead)
		lines = lines[:criticUntrackedHead]
	}
	return "new file (untracked): " + rel + "\n" + strings.Join(lines, "\n") + "\n" + more
}

// FormatCriticPacket renders the packet as text for a critic agent.
func FormatCriticPacket(p CriticPacket) string {
	var b strings.Builder
	b.WriteString("# Critic packet: " + p.Slug + "\n\n")
	b.WriteString("You did not write this change and you have not seen the author's reasoning. Check the diff against the promised behaviour below. ")
	b.WriteString("Report (1) a promise the diff does not deliver, (2) behaviour the diff adds that no promise calls for, and (3) a promise the diff breaks for a case it does not handle. ")
	b.WriteString("You have a shell in the working tree, and reading the diff is not enough: the decisive gap is usually one the author's own checks did not run. Build or run the real thing and try cases the author may not have, such as the edge each scenario names, an empty or oversized input, and a caller the diff did not touch. ")
	b.WriteString("Do not edit, create or delete tracked files, do not run git commands that change state, and do not run `qrtx` commands that write (finish-apply, archive, tick tasks, sync claim). Run narrow checks (one package or one test), follow the project's docs for any command with side effects, and do not open anything under `sdd/`: the plan's reasoning is withheld on purpose. A style preference is not a finding.\n\n")
	b.WriteString("Output one line per finding, then stop:\n")
	b.WriteString("`- F<n> <spec id or path:line> <the gap> → <fix>`\n")
	b.WriteString("If there is none, output `- None: <what you checked>`.\n\n")
	b.WriteString("## Promised behaviour\n\n")
	for _, c := range p.Spec {
		b.WriteString("- " + c.ID + " (" + c.Section + ") " + c.Text + "\n")
	}
	if len(p.Validate) > 0 {
		b.WriteString("\n## Checks the plan named (a starting point; the author already ran these)\n\n")
		for _, v := range p.Validate {
			b.WriteString("- " + v + "\n")
		}
	}
	b.WriteString("\n## Changed files\n\n")
	for _, f := range p.Files {
		b.WriteString("- " + f + "\n")
	}
	b.WriteString("\n## Diff\n\n```diff\n" + p.Diff + "```\n")
	if p.Truncated {
		b.WriteString("\nThe diff was cut at the size cap; read the remaining files yourself.\n")
	}
	return b.String()
}
