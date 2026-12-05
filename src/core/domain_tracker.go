package qrtx

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/millerscout/qrtx/src/core/tracker"
)

// DomainAssignment is the result of putting one issue under a domain.
type DomainAssignment struct {
	Ref           string // the issue, as the tracker spells it
	Parent        string // the domain's parent issue
	ParentCreated bool   // this call made the parent
	Already       bool   // the issue was under the parent and nothing was written
}

// domainAssigner puts issues under domain parents on one backend and place.
// It looks each parent up once and creates it at most once.
type domainAssigner struct {
	t       *Tracker
	repo    string
	domains []Domain
	backend string
	scope   string
	impl    IssueTracker
	parents map[string]Issue
}

func newDomainAssigner(t *Tracker, scopeRef string) (*domainAssigner, error) {
	domains, err := LoadDomains(t.Root)
	if err != nil {
		return nil, err
	}
	r := IssueRef{Backend: t.Backend}
	if scopeRef != "" {
		if r, err = t.ResolveRef(scopeRef); err != nil {
			return nil, err
		}
	}
	// Capabilities only, so a backend without parents is refused before any write.
	impl, err := parentBackend(t, r.Backend, r.Scope, OpCreateIssue)
	if err != nil {
		return nil, err
	}
	return &domainAssigner{t: t, repo: RepoName(t.Root), domains: domains, backend: r.Backend, scope: r.Scope, impl: impl, parents: map[string]Issue{}}, nil
}

func (a *domainAssigner) domain(id string) (Domain, error) {
	for _, d := range a.domains {
		if d.ID == id {
			return d, nil
		}
	}
	if a.domains != nil {
		return Domain{}, fmt.Errorf("tracker domain: %q is not in %s", id, DomainsFile)
	}
	if !ValidChangeSlug(id) {
		return Domain{}, fmt.Errorf("tracker domain: bad domain id %q: use lowercase kebab-case", id)
	}
	return Domain{ID: id, Title: id}, nil
}

// find returns the domain's parent issue: the one with role domain, this
// repository and this domain id, whatever its client ref.
func (a *domainAssigner) find(id string) (Issue, bool, error) {
	if is, ok := a.parents[id]; ok {
		return is, true, nil
	}
	var list []Issue
	var err error
	complete := true
	switch impl := a.impl.(type) {
	case completeLister:
		list, complete, err = impl.listComplete(IssueFilter{})
	case *fileTracker:
		// It reads the whole file.
		list, err = impl.ListIssues(IssueFilter{})
	default:
		// A host tracker may cut its listing without saying so, and a cut
		// listing could hide the parent and get a second one created.
		return Issue{}, false, fmt.Errorf("tracker %s does not say whether its listing is complete; not creating a domain parent that may exist", a.backend)
	}
	if err != nil {
		return Issue{}, false, err
	}
	if !complete {
		return Issue{}, false, fmt.Errorf("tracker %s: the listing was incomplete (page cap reached); not creating a domain parent that may exist", a.backend)
	}
	var have []Issue
	for _, is := range list {
		for _, r := range is.Refs {
			if r.Role == tracker.RoleDomain && r.Repo == a.repo && r.Domain == id {
				have = append(have, is)
				break
			}
		}
	}
	if len(have) == 0 {
		return Issue{}, false, nil
	}
	sort.SliceStable(have, func(i, j int) bool {
		ci, cj := have[i].Status.Category == CategoryCanceled, have[j].Status.Category == CategoryCanceled
		if ci != cj {
			return !ci
		}
		return have[i].ID < have[j].ID
	})
	a.parents[id] = have[0]
	return have[0], true, nil
}

// parent returns the domain's parent issue, creating it once.
func (a *domainAssigner) parent(d Domain) (Issue, bool, error) {
	if is, ok, err := a.find(d.ID); err != nil || ok {
		return is, false, err
	}
	is, err := a.impl.CreateIssue(CreateIssueInput{
		Title:     d.Title,
		Category:  CategoryBacklog,
		Refs:      []SDDRef{{Repo: a.repo, Project: a.t.Project(), Role: tracker.RoleDomain, Domain: d.ID}},
		ClientRef: NewClientRef(a.repo, "", "domain\x00"+d.ID, ""),
		Fresh:     true,
	})
	if err != nil {
		return Issue{}, false, err
	}
	a.parents[d.ID] = is
	return is, true, nil
}

// assign makes the issue a subtask of the domain's parent. It refuses a domain
// parent, a phase subtask and an issue under another parent.
func (a *domainAssigner) assign(ref, id string) (DomainAssignment, error) {
	d, err := a.domain(id)
	if err != nil {
		return DomainAssignment{}, err
	}
	r, err := a.t.ResolveRef(ref)
	if err != nil {
		return DomainAssignment{}, err
	}
	if r.Backend != a.backend || r.Scope != a.scope {
		return DomainAssignment{}, fmt.Errorf("tracker domain: %s is not on the backend and place the domain parents live in", ref)
	}
	child, err := a.impl.GetIssue(r.ID)
	if err != nil {
		return DomainAssignment{}, err
	}
	res := DomainAssignment{Ref: a.t.Ref(a.backend, a.scope, child.ID)}
	switch {
	case child.IsDomain():
		return res, fmt.Errorf("tracker domain: %s is a domain parent, not an issue to assign", res.Ref)
	case child.IsPhase():
		return res, fmt.Errorf("tracker domain: %s is a phase subtask; assign its issue instead", res.Ref)
	}
	// A child that has a parent never creates one.
	if cur := parentID(child, a.backend); cur != "" {
		if par, ok, err := a.find(d.ID); err != nil {
			return res, err
		} else if ok && par.ID == cur {
			res.Parent, res.Already = a.t.Ref(a.backend, a.scope, par.ID), true
			return res, nil
		}
		return res, fmt.Errorf("tracker domain: %s already has parent %s; clear it with `%s tracker parent %s --none` first", res.Ref, a.t.Ref(a.backend, a.scope, cur), CLIName, res.Ref)
	}
	par, created, err := a.parent(d)
	if err != nil {
		return res, err
	}
	res.Parent, res.ParentCreated = a.t.Ref(a.backend, a.scope, par.ID), created
	if _, err := SetParent(a.t, res.Ref, res.Parent); err != nil {
		return res, err
	}
	return res, nil
}

// AssignDomain makes the issue ref a subtask of the parent issue of domain id,
// creating that parent once (found again by role, repository and domain id).
// It needs a backend that declares parent support and fails with unsupported,
// creating nothing, otherwise. Unstable until v1.
func AssignDomain(t *Tracker, ref, id string) (DomainAssignment, error) {
	a, err := newDomainAssigner(t, ref)
	if err != nil {
		return DomainAssignment{}, err
	}
	return a.assign(ref, id)
}

// DomainMatch is one open issue and the domains whose match words name it.
type DomainMatch struct {
	Issue   Issue
	Domains []string // domain ids; one is an assignment, none or several are not
}

// DomainPlan is what `domain apply` would do.
type DomainPlan struct {
	Assign    []DomainMatch
	Unmatched []DomainMatch
	Ambiguous []DomainMatch
}

func matchesWord(title, word string) bool {
	if word = strings.TrimSpace(word); word == "" {
		return false
	}
	return regexp.MustCompile(`(?i)(^|[^\p{L}\p{N}])` + regexp.QuoteMeta(word) + `([^\p{L}\p{N}]|$)`).MatchString(title)
}

// domainsFor returns the ids of the domains whose match words appear in the
// issue's title or equal one of its labels, ignoring case.
func domainsFor(domains []Domain, is Issue) []string {
	var ids []string
	for _, d := range domains {
		hit := false
		for _, w := range d.Match {
			if matchesWord(is.Title, w) {
				hit = true
			}
			for _, l := range is.Labels {
				if strings.EqualFold(strings.TrimSpace(l), strings.TrimSpace(w)) {
					hit = true
				}
			}
		}
		if hit {
			ids = append(ids, d.ID)
		}
	}
	return ids
}

// PlanDomainApply lists the open issues without a parent that are neither a
// domain parent nor a phase subtask, and the one domain each belongs to. It
// writes nothing. Unstable until v1.
func PlanDomainApply(t *Tracker) (DomainPlan, error) {
	domains, err := LoadDomains(t.Root)
	if err != nil {
		return DomainPlan{}, err
	}
	if len(domains) == 0 {
		return DomainPlan{}, fmt.Errorf("domain apply: %s lists no domain; run `%s domain propose --write` first", DomainsFile, CLIName)
	}
	list, err := listWithoutPhases(t.IssueTracker, IssueFilter{Categories: []string{CategoryBacklog, CategoryUnstarted, CategoryStarted}})
	if err != nil {
		return DomainPlan{}, err
	}
	var plan DomainPlan
	for _, is := range list {
		if is.Parent != "" {
			continue
		}
		m := DomainMatch{Issue: is, Domains: domainsFor(domains, is)}
		switch len(m.Domains) {
		case 0:
			plan.Unmatched = append(plan.Unmatched, m)
		case 1:
			plan.Assign = append(plan.Assign, m)
		default:
			plan.Ambiguous = append(plan.Ambiguous, m)
		}
	}
	return plan, nil
}

// ApplyDomainPlan assigns every issue of the plan. A failure is reported and
// the rest go on; running it again assigns what is left. A rate limit stops the
// pass: it returns how many were assigned and an error saying a re-run resumes,
// which wraps the adapter error. Unstable until v1.
func ApplyDomainPlan(t *Tracker, plan DomainPlan) (done int, failed []string, err error) {
	a, err := newDomainAssigner(t, "")
	if err != nil {
		return 0, nil, err
	}
	for _, m := range plan.Assign {
		ref := t.Ref("", "", m.Issue.ID)
		res, err := a.assign(ref, m.Domains[0])
		var ae *AdapterError
		if errors.As(err, &ae) && ae.Code == ErrCodeRateLimited {
			return done, failed, fmt.Errorf("rate limited after assigning %d issues (%d failed); run again to resume: %w", done, len(failed), err)
		}
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", ref, err))
			continue
		}
		if !res.Already {
			done++
		}
	}
	return done, failed, nil
}
