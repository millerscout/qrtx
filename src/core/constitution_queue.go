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
	Title   string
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
		if err := checkTitleFree(q, docs, title, "", "propose"); err != nil {
			return false, err
		}
		pending := 0
		for _, p := range q.Proposals {
			if p.Status == "pending" {
				pending++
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

// checkTitleFree refuses a title that another proposal (not selfID) or an
// existing rule already uses.
func checkTitleFree(q *constitutionQueue, docs []ConstitutionDoc, title, selfID, verb string) error {
	key := normTitle(title)
	for _, p := range q.Proposals {
		if p.ID == selfID || normTitle(p.Title) != key {
			continue
		}
		hint := ""
		if p.Status != "accepted" {
			hint = fmt.Sprintf("; reword it with `%s constitution edit %s`", CLIName, p.ID)
		}
		return fmt.Errorf("%s: %q matches %s (%s)%s", verb, title, p.ID, p.Status, hint)
	}
	for _, d := range docs {
		for _, r := range d.Rules {
			bare := r
			if d.Scope == "workspace" {
				// A workspace rule is stored as "<name>/<title>"; a name never holds "/".
				if _, title, ok := strings.Cut(r, "/"); ok {
					bare = title
				}
			}
			if normTitle(ruleTitlePrefixRE.ReplaceAllString(bare, "")) == key || normTitle(bare) == key {
				return fmt.Errorf("%s: %q matches the existing rule %q in %s", verb, title, r, d.Path)
			}
		}
	}
	return nil
}

// ProposalSummary is the first non-empty line of the body, cut at 120
// characters. It is empty when the body only repeats the title.
func ProposalSummary(p ConstitutionProposal) string {
	if normTitle(p.Body) == normTitle(p.Title) {
		return ""
	}
	for _, l := range strings.Split(p.Body, "\n") {
		l = strings.Join(strings.Fields(l), " ")
		if l == "" {
			continue
		}
		if r := []rune(l); len(r) > 120 {
			l = string(r[:117]) + "..."
		}
		return l
	}
	return ""
}

// ProposalLabel names a proposal for the user: ID, title and summary.
func ProposalLabel(p ConstitutionProposal) string {
	if s := ProposalSummary(p); s != "" {
		return fmt.Sprintf("%s %s — %s", p.ID, p.Title, s)
	}
	return fmt.Sprintf("%s %s", p.ID, p.Title)
}

// EditProposal rewords a pending or rejected proposal. A rejected one is
// reopened. Nil fields stay as they are.
func EditProposal(repoRoot, id string, title, body, evidence *string) (ConstitutionProposal, error) {
	var out ConstitutionProposal
	if title == nil && body == nil && evidence == nil {
		return out, errors.New("edit: pass --title, --body or --evidence")
	}
	docs, err := LoadConstitution(repoRoot)
	if err != nil {
		return out, err
	}
	err = withQueue(repoRoot, proposalLockWait, func(q *constitutionQueue) (bool, error) {
		p, err := findProposal(q, id)
		if err != nil {
			return false, err
		}
		if p.Status == "accepted" {
			return false, fmt.Errorf("edit: %s is already accepted as a rule", p.ID)
		}
		n := *p
		if title != nil {
			n.Title = strings.Join(strings.Fields(*title), " ")
		}
		if body != nil {
			n.Body = strings.TrimSpace(*body)
		}
		if evidence != nil {
			n.Evidence = strings.TrimSpace(*evidence)
		}
		if n.Title == "" || n.Evidence == "" {
			return false, errors.New("edit: the title and evidence cannot be empty")
		}
		if n.Body == "" {
			n.Body = n.Title
		}
		if err := checkTitleFree(q, docs, n.Title, p.ID, "edit"); err != nil {
			return false, err
		}
		if n.Status == "rejected" {
			pending := 0
			for _, o := range q.Proposals {
				if o.Status == "pending" {
					pending++
				}
			}
			if pending >= maxPendingProposals {
				return false, fmt.Errorf("edit: the queue is full (%d pending); decide them first", pending)
			}
			n.Status, n.Why, n.OfferedAt = "pending", "", time.Time{}
		}
		*p = n
		out = n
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
		res.ID, res.Title = p.ID, p.Title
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
			lines = append(lines, fmt.Sprintf("- %s (evidence: %s)", ProposalLabel(*p), oneLine(p.Evidence)))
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
	_, _ = fmt.Fprintln(w, "Never cite a proposal by ID alone: put its title and rule text in the accept, reject or edit question.")
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 100 {
		s = s[:97] + "..."
	}
	return s
}
