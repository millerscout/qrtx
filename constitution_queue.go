package qrtx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ConstitutionQueueFile is the proposal queue inside the shared state directory.
const ConstitutionQueueFile = "constitution-proposals.json"

const (
	maxPendingProposals = 5
	maxOfferedProposals = 3
	proposalOfferEvery  = time.Hour
	proposalLockWait    = time.Second
)

// ConstitutionProposal is one proposed rule waiting for the user's decision.
type ConstitutionProposal struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Evidence  string    `json:"evidence"`
	Status    string    `json:"status"` // pending, accepted, rejected
	Answer    string    `json:"answer,omitempty"`
	Why       string    `json:"why,omitempty"`
	Created   time.Time `json:"created"`
	OfferedAt time.Time `json:"offered_at,omitempty"`
}

type constitutionQueue struct {
	Proposals []ConstitutionProposal `json:"proposals"`
}

// AcceptResult says what accept did.
type AcceptResult struct {
	ID      string
	Rule    int
	Path    string
	Already bool
}

func queuePath(repoRoot string) string {
	dir, _ := trackerStateDir(repoRoot)
	return filepath.Join(dir, ConstitutionQueueFile)
}

func readQueue(path string) (constitutionQueue, error) {
	var q constitutionQueue
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return q, nil
	}
	if err != nil {
		return q, err
	}
	if err := json.Unmarshal(raw, &q); err != nil {
		return q, fmt.Errorf("%s is malformed: %w", path, err)
	}
	return q, nil
}

func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

func writeQueue(path string, q constitutionQueue) error {
	raw, err := json.MarshalIndent(q, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(raw, '\n'))
}

// withQueue runs fn on the queue under its own lock and saves it when fn
// returns save=true.
func withQueue(repoRoot string, wait time.Duration, fn func(q *constitutionQueue) (bool, error)) error {
	dir, err := ensureTrackerStateDir(repoRoot)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, ConstitutionQueueFile)
	unlock, err := lockWithin(filepath.Join(dir, "constitution-proposals.lock"), wait)
	if err != nil {
		if strings.Contains(err.Error(), "busy") {
			return errors.New("constitution queue is busy")
		}
		return err
	}
	defer unlock()
	q, err := readQueue(path)
	if err != nil {
		return err
	}
	save, err := fn(&q)
	if err != nil || !save {
		return err
	}
	return writeQueue(path, q)
}

func normTitle(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

var ruleTitlePrefixRE = regexp.MustCompile(`^(?i)rule\s+\d+\s*[:.\-]\s*`)

// ProposeRule queues a proposed rule.
func ProposeRule(repoRoot, title, body, evidence string, now time.Time) (ConstitutionProposal, error) {
	title, body, evidence = strings.Join(strings.Fields(title), " "), strings.TrimSpace(body), strings.TrimSpace(evidence)
	var out ConstitutionProposal
	if title == "" {
		return out, errors.New("propose: a title is required")
	}
	if evidence == "" {
		return out, errors.New("propose: --evidence is required (what was measured or repeated)")
	}
	if body == "" {
		body = title
	}
	docs, err := LoadConstitution(repoRoot)
	if err != nil {
		return out, err
	}
	err = withQueue(repoRoot, proposalLockWait, func(q *constitutionQueue) (bool, error) {
		key := normTitle(title)
		pending := 0
		for _, p := range q.Proposals {
			if p.Status == "pending" {
				pending++
			}
			if normTitle(p.Title) == key {
				return false, fmt.Errorf("propose: %q matches %s (%s)", title, p.ID, p.Status)
			}
		}
		for _, d := range docs {
			for _, r := range d.Rules {
				if normTitle(ruleTitlePrefixRE.ReplaceAllString(r, "")) == key || normTitle(r) == key {
					return false, fmt.Errorf("propose: %q matches the existing rule %q in %s", title, r, d.Path)
				}
			}
		}
		if pending >= maxPendingProposals {
			return false, fmt.Errorf("propose: the queue is full (%d pending); decide them first: %s constitution list --pending", pending, CLIName)
		}
		out = ConstitutionProposal{ID: "P" + strconv.Itoa(nextProposalNumber(q)), Title: title, Body: body, Evidence: evidence, Status: "pending", Created: now.UTC()}
		q.Proposals = append(q.Proposals, out)
		return true, nil
	})
	return out, err
}

func nextProposalNumber(q *constitutionQueue) int {
	n := 0
	for _, p := range q.Proposals {
		if v, err := strconv.Atoi(strings.TrimPrefix(p.ID, "P")); err == nil && v > n {
			n = v
		}
	}
	return n + 1
}

// ListProposals returns the queue, only the pending ones when pendingOnly.
func ListProposals(repoRoot string, pendingOnly bool) ([]ConstitutionProposal, error) {
	q, err := readQueue(queuePath(repoRoot))
	if err != nil {
		return nil, err
	}
	var out []ConstitutionProposal
	for _, p := range q.Proposals {
		if !pendingOnly || p.Status == "pending" {
			out = append(out, p)
		}
	}
	return out, nil
}

func findProposal(q *constitutionQueue, id string) (*ConstitutionProposal, error) {
	for i := range q.Proposals {
		if strings.EqualFold(q.Proposals[i].ID, id) {
			return &q.Proposals[i], nil
		}
	}
	return nil, fmt.Errorf("no proposal %q (see: %s constitution list)", id, CLIName)
}

var ruleHeadingNumRE = regexp.MustCompile(`(?m)^#{2,3}\s+Rule\s+(\d+)\b`)

// AcceptProposal writes the proposal as the next numbered rule. It needs the
// user's answer, and never commits.
func AcceptProposal(repoRoot, id, answer string, now time.Time) (AcceptResult, error) {
	var res AcceptResult
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return res, errors.New("accept: --answer \"<the user's reply>\" is required")
	}
	err := withQueue(repoRoot, 0, func(q *constitutionQueue) (bool, error) {
		p, err := findProposal(q, id)
		if err != nil {
			return false, err
		}
		res.ID = p.ID
		switch p.Status {
		case "accepted":
			res.Already = true
			return false, nil
		case "rejected":
			return false, fmt.Errorf("accept: %s was rejected (%s)", p.ID, p.Why)
		}
		files, err := ConstitutionFiles(repoRoot)
		if err != nil {
			return false, err
		}
		if len(files) == 0 {
			return false, fmt.Errorf("accept: no constitution file; run `%s constitution init` first", CLIName)
		}
		path := filepath.Join(repoRoot, files[0])
		raw, err := os.ReadFile(path)
		if err != nil {
			return false, err
		}
		n := 0
		for _, m := range ruleHeadingNumRE.FindAllStringSubmatch(string(raw), -1) {
			if v, _ := strconv.Atoi(m[1]); v > n {
				n = v
			}
		}
		n++
		text := strings.TrimRight(string(raw), "\n") + fmt.Sprintf("\n\n## Rule %d: %s\n\n%s\n", n, p.Title, p.Body)
		if err := writeFileAtomic(path, []byte(text)); err != nil {
			return false, err
		}
		p.Status, p.Answer = "accepted", answer
		res.Rule, res.Path = n, files[0]
		return true, nil
	})
	return res, err
}

// RejectProposal records why a proposal was turned down.
func RejectProposal(repoRoot, id, why string, now time.Time) (ConstitutionProposal, error) {
	var out ConstitutionProposal
	why = strings.TrimSpace(why)
	if why == "" {
		return out, errors.New("reject: --why \"<reason>\" is required")
	}
	err := withQueue(repoRoot, 0, func(q *constitutionQueue) (bool, error) {
		p, err := findProposal(q, id)
		if err != nil {
			return false, err
		}
		if p.Status == "accepted" {
			return false, fmt.Errorf("reject: %s is already accepted", p.ID)
		}
		p.Status, p.Why = "rejected", why
		out = *p
		return true, nil
	})
	return out, err
}

// OfferProposals prints the pending proposals not offered in the last hour,
// at most three, and marks them offered. It prints nothing on any error and
// when no queue exists, and creates nothing.
func OfferProposals(repoRoot string, now time.Time, w io.Writer) {
	if _, err := os.Stat(queuePath(repoRoot)); err != nil {
		return
	}
	var lines []string
	err := withQueue(repoRoot, proposalLockWait, func(q *constitutionQueue) (bool, error) {
		var due []*ConstitutionProposal
		for i := range q.Proposals {
			p := &q.Proposals[i]
			if p.Status != "pending" {
				continue
			}
			if !p.OfferedAt.IsZero() && now.Sub(p.OfferedAt) < proposalOfferEvery {
				continue
			}
			due = append(due, p)
		}
		// Longest-waiting first, so a fourth proposal is not starved by three undecided ones.
		sort.SliceStable(due, func(i, j int) bool { return due[i].OfferedAt.Before(due[j].OfferedAt) })
		if len(due) > maxOfferedProposals {
			due = due[:maxOfferedProposals]
		}
		for _, p := range due {
			p.OfferedAt = now.UTC()
			lines = append(lines, fmt.Sprintf("- %s %s (evidence: %s)", p.ID, p.Title, oneLine(p.Evidence)))
		}
		return len(lines) > 0, nil
	})
	if err != nil || len(lines) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "Constitution proposals waiting:")
	for _, l := range lines {
		_, _ = fmt.Fprintln(w, l)
	}
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 100 {
		s = s[:97] + "..."
	}
	return s
}
