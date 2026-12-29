package kaneo

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// Statuses Kaneo has without a column.
const (
	statusPlanned  = "planned"
	statusArchived = "archived"
)

// deferredReads is how many deferred descriptions a list reads at once.
const deferredReads = 4

// priorities maps qrtx priority 0 (none) to 4 (low) to Kaneo's names.
var priorities = []string{"no-priority", "urgent", "high", "medium", "low"}

func priorityName(p *int) (string, error) {
	if p == nil {
		return priorities[0], nil
	}
	if *p < 0 || *p >= len(priorities) {
		return "", invalid(fmt.Sprintf("priority %d is not between 0 (none) and 4 (low)", *p))
	}
	return priorities[*p], nil
}

func priorityValue(name string) *int {
	for i := 1; i < len(priorities); i++ {
		if priorities[i] == name {
			return &i
		}
	}
	return nil
}

type kColumn struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	IsFinal bool   `json:"isFinal"`
}

type kLabel struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	TaskID string `json:"taskId"`
}

type kTask struct {
	ID                  string   `json:"id"`
	ProjectID           string   `json:"projectId"`
	WorkspaceID         string   `json:"workspaceId"`
	Number              int      `json:"number"`
	Title               string   `json:"title"`
	Description         *string  `json:"description"`
	DescriptionDeferred bool     `json:"descriptionDeferred"`
	Status              string   `json:"status"`
	Priority            string   `json:"priority"`
	CreatedAt           string   `json:"createdAt"`
	Labels              []kLabel `json:"labels"`
	// The detail view names the assignee; a listing may carry only userId.
	UserID       *string `json:"userId"`
	AssigneeID   *string `json:"assigneeId"`
	AssigneeName *string `json:"assigneeName"`
}

// assignee is the id of the user the task is assigned to, and the name shown
// for them (the id when Kaneo gave no name); both are empty when it has none.
func (t kTask) assignee() (id, name string) {
	switch {
	case t.AssigneeID != nil && *t.AssigneeID != "":
		id = *t.AssigneeID
	case t.UserID != nil:
		id = *t.UserID
	}
	if id == "" {
		return "", ""
	}
	name = id
	if t.AssigneeName != nil && *t.AssigneeName != "" {
		name = *t.AssigneeName
	}
	return id, name
}

// editorFiller is the empty paragraph Kaneo's editor leaves in a saved
// description.
const editorFiller = "&nbsp;"

func (t kTask) body() string {
	if t.Description == nil {
		return ""
	}
	lines := strings.Split(*t.Description, "\n")
	for len(lines) > 0 {
		if last := strings.TrimSpace(lines[len(lines)-1]); last != "" && last != editorFiller {
			break
		}
		lines = lines[:len(lines)-1]
	}
	// The editor ends lines with spaces to mark breaks; they carry no meaning.
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t\r")
	}
	return strings.Join(lines, "\n")
}

// board is what turns tasks into issues.
type board struct {
	columns   []kColumn
	workspace string
}

func (b board) column(slug string) (kColumn, bool) {
	for _, c := range b.columns {
		if c.Slug == slug {
			return c, true
		}
	}
	return kColumn{}, false
}

func (p *Provider) category(status string, b board) string {
	switch status {
	case statusPlanned:
		return tracker.CategoryBacklog
	case statusArchived:
		return tracker.CategoryCanceled
	}
	if c, ok := b.column(status); ok && c.IsFinal {
		return tracker.CategoryCompleted
	}
	for _, s := range p.cfg.Columns.Started {
		if s == status {
			return tracker.CategoryStarted
		}
	}
	return tracker.CategoryUnstarted
}

func statusName(status string, b board) string {
	switch status {
	case statusPlanned:
		return "Planned"
	case statusArchived:
		return "Archived"
	}
	if c, ok := b.column(status); ok {
		return c.Name
	}
	return status
}

// target picks the status for a category, or the one native names.
func (p *Provider) target(b board, category, native string) (string, error) {
	missing := func(what string) error {
		allowed := []string{statusPlanned}
		for _, c := range b.columns {
			allowed = append(allowed, c.Slug)
		}
		allowed = append(allowed, statusArchived)
		return &tracker.AdapterError{Code: tracker.ErrCodeInvalidTransition, Message: fmt.Sprintf("project %s has no %s", p.cfg.Project, what), Allowed: allowed}
	}
	if native != "" {
		for _, s := range []string{statusPlanned, statusArchived} {
			if strings.EqualFold(native, s) {
				return s, nil
			}
		}
		for _, c := range b.columns {
			if strings.EqualFold(native, c.Slug) || strings.EqualFold(native, c.Name) {
				return c.Slug, nil
			}
		}
		return "", missing(fmt.Sprintf("status %q", native))
	}
	// fits reports whether slug is a column whose tasks read back as category.
	fits := func(slug string) bool {
		_, ok := b.column(slug)
		return ok && p.category(slug, b) == category
	}
	switch category {
	case tracker.CategoryBacklog:
		return statusPlanned, nil
	case tracker.CategoryCanceled:
		return statusArchived, nil
	case tracker.CategoryUnstarted:
		if fits(p.cfg.Columns.Unstarted) {
			return p.cfg.Columns.Unstarted, nil
		}
		return "", missing(fmt.Sprintf("unstarted column %q", p.cfg.Columns.Unstarted))
	case tracker.CategoryStarted:
		for _, s := range p.cfg.Columns.Started {
			if fits(s) {
				return s, nil
			}
		}
		return "", missing(fmt.Sprintf("started column among %q", p.cfg.Columns.Started))
	case tracker.CategoryCompleted:
		if want := p.cfg.Columns.Completed; want != "" {
			if fits(want) {
				return want, nil
			}
			return "", missing(fmt.Sprintf("final column %q", want))
		}
		var final []string
		for _, c := range b.columns {
			if c.IsFinal {
				final = append(final, c.Slug)
			}
		}
		switch len(final) {
		case 1:
			return final[0], nil
		case 0:
			return "", missing("final column (mark one, such as Done)")
		}
		return "", missing("single final column (set tracker.config.columns.completed)")
	}
	return "", invalid("category " + category)
}

// updatedAt is a change token shaped like a date-time: the task's creation
// second with a fraction hashed from its content. Kaneo 2.50.0 returns no
// modification time when reading tasks, and qrtx only compares this value.
func updatedAt(t kTask, labels []string, f fields, links []tracker.IssueLink, parent string) string {
	created, err := time.Parse(time.RFC3339Nano, t.CreatedAt)
	if err != nil {
		created = time.Unix(0, 0)
	}
	parts := []any{t.Title, t.body(), t.Status, t.Priority, labels, f.raw()}
	// Only an issue with links adds them, so others keep their value.
	if len(links) > 0 {
		sorted := append([]tracker.IssueLink(nil), links...)
		sortLinks(sorted)
		parts = append(parts, sorted)
	}
	if parent != "" {
		parts = append(parts, map[string]string{"parent": parent})
	}
	b, _ := json.Marshal(parts)
	sum := sha256.Sum256(b)
	nanos := binary.BigEndian.Uint64(sum[:8]) % 1e9
	return created.UTC().Truncate(time.Second).Add(time.Duration(nanos)).Format("2006-01-02T15:04:05.000000000Z")
}

func (p *Provider) toIssue(t kTask, b board, f fields, rels []relation) tracker.Issue {
	var labels []string
	for _, l := range t.Labels {
		labels = append(labels, l.Name)
	}
	sort.Strings(labels)
	d := f.data()
	links := allLinks(rels, t.ID, d.Links)
	parent := parentOf(rels, t.ID)
	assigneeID, assigneeName := t.assignee()
	is := tracker.Issue{
		ID:    t.ID,
		URL:   fmt.Sprintf("%s/dashboard/workspace/%s/project/%s/task/%s", strings.TrimRight(p.cfg.URL, "/"), url.PathEscape(b.workspace), p.cfg.Project, t.ID),
		Title: t.Title, Description: t.body(),
		Status: tracker.IssueStatus{Name: statusName(t.Status, b), Category: p.category(t.Status, b)},
		Labels: labels, Priority: priorityValue(t.Priority), UpdatedAt: updatedAt(t, labels, f, links, parent), Parent: parent,
		Refs: d.Refs, ClientRef: d.ClientRef, Links: links,
	}
	if assigneeID != "" {
		is.Assignee, is.AssigneeIDs = assigneeName, []string{assigneeID}
	}
	return is
}

// board reads the project's columns and workspace.
func (p *Provider) board() (board, error) {
	var b board
	if err := p.get("/api/column/"+p.cfg.Project, &b.columns); err != nil {
		return b, err
	}
	project, err := p.readProject()
	if err != nil {
		return b, err
	}
	b.workspace = project.WorkspaceID
	return b, nil
}

// task reads one task and checks that it belongs to the configured project.
func (p *Provider) task(id string) (kTask, error) {
	var t kTask
	if !validID(id) {
		return t, notFound("issue " + id + " is not a Kaneo task id")
	}
	if err := p.get("/api/task/"+id, &t); err != nil {
		return t, err
	}
	if t.ProjectID != p.cfg.Project {
		return kTask{}, notFound("task " + id + " is not in project " + p.cfg.Project)
	}
	return t, nil
}

// loaded is a task with everything needed to build or change its issue.
type loaded struct {
	t    kTask
	b    board
	f    fields
	rels []relation
}

func (p *Provider) load(id string) (loaded, error) {
	var l loaded
	var err error
	if l.t, err = p.task(id); err != nil {
		return l, err
	}
	// Decoding the labels must not touch l.t while another read runs.
	labels := l.t.Labels
	if err := together(
		func() error { return p.get("/api/label/task/"+id, &labels) },
		func() error { return p.get("/api/custom-field/task/"+id, &l.f) },
		func() error { return p.get("/api/column/"+p.cfg.Project, &l.b.columns) },
		func() (err error) {
			l.rels, err = p.relations()
			return err
		},
	); err != nil {
		return l, err
	}
	l.t.Labels = labels
	l.f = l.f.ours()
	l.b.workspace = l.t.WorkspaceID
	return l, nil
}

func (p *Provider) issue(l loaded) tracker.Issue { return p.toIssue(l.t, l.b, l.f, l.rels) }

// GetIssue reads one task.
func (p *Provider) GetIssue(id string) (tracker.Issue, error) {
	l, err := p.load(id)
	if err != nil {
		return tracker.Issue{}, err
	}
	return p.issue(l), nil
}

const cursorPrefix = "page:"

// ListIssuesPage lists one page of the project's tasks, newest number first,
// planned and archived included.
func (p *Provider) ListIssuesPage(f tracker.IssueFilter) ([]tracker.Issue, string, error) {
	page := 1
	if f.Cursor != "" {
		n := 0
		if _, err := fmt.Sscanf(f.Cursor, cursorPrefix+"%d", &n); err != nil || n < 2 {
			return nil, "", invalid("cursor " + f.Cursor)
		}
		page = n
	}
	size := p.PageSize
	if size <= 0 || size > pageSize {
		size = pageSize
	}
	var values fields
	var rels []relation
	var b board
	tasks := map[string]*kTask{}
	pages := 1
	if err := together(
		func() error { return p.get("/api/custom-field/project/"+p.cfg.Project+"/values", &values) },
		func() (err error) {
			rels, err = p.relations()
			return err
		},
		func() (err error) {
			pages, err = p.listTasks(page, size, &b, tasks)
			return err
		},
	); err != nil {
		return nil, "", err
	}
	byTask := map[string]fields{}
	for _, v := range values.ours() {
		byTask[v.TaskID] = append(byTask[v.TaskID], v)
	}
	ordered := make([]*kTask, 0, len(tasks))
	for _, t := range tasks {
		ordered = append(ordered, t)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Number > ordered[j].Number })
	// A deferred description costs a request of its own, so it is read only for
	// a task that passes every filter but the text one, which reads it.
	cheap := f
	cheap.Text = ""
	var kept []*kTask
	var reads []func() error
	slots := make(chan struct{}, deferredReads)
	for _, t := range ordered {
		t.ProjectID = p.cfg.Project
		if t.DescriptionDeferred {
			t.Description = nil
		}
		if !matches(p.toIssue(*t, b, byTask[t.ID], rels), cheap) {
			continue
		}
		kept = append(kept, t)
		if t.DescriptionDeferred {
			reads = append(reads, func() error {
				slots <- struct{}{}
				defer func() { <-slots }()
				full, err := p.task(t.ID)
				if err != nil {
					return err
				}
				t.Description = full.Description
				return nil
			})
		}
	}
	if err := together(reads...); err != nil {
		return nil, "", err
	}
	var out []tracker.Issue
	for _, t := range kept {
		// Built again: UpdatedAt hashes the description too.
		if is := p.toIssue(*t, b, byTask[t.ID], rels); matches(is, f) {
			out = append(out, is)
		}
	}
	next := ""
	if page < pages {
		next = fmt.Sprintf("%s%d", cursorPrefix, page+1)
	}
	return out, next, nil
}

// listTasks reads one page of tasks with all of its related pages into b and
// tasks, and returns how many pages the list has.
func (p *Provider) listTasks(page, size int, b *board, tasks map[string]*kTask) (int, error) {
	seenLabel := map[string]bool{}
	pages := 1
	for related, relatedPages := 1, 1; related <= relatedPages; related++ {
		var resp struct {
			Data struct {
				WorkspaceID string `json:"workspaceId"`
				Columns     []struct {
					kColumn
					Tasks []kTask `json:"tasks"`
				} `json:"columns"`
				Planned  []kTask `json:"plannedTasks"`
				Archived []kTask `json:"archivedTasks"`
			} `json:"data"`
			Pagination struct {
				TotalPages        int `json:"totalPages"`
				RelatedTotalPages int `json:"relatedTotalPages"`
			} `json:"pagination"`
		}
		q := url.Values{"limit": {fmt.Sprint(size)}, "page": {fmt.Sprint(page)}, "relatedPage": {fmt.Sprint(related)}, "sortBy": {"number"}, "sortOrder": {"desc"}}
		if err := p.do(kit.Request{Method: "GET", Path: "/api/task/tasks/" + p.cfg.Project, Query: q}, &resp); err != nil {
			return 0, err
		}
		b.workspace = resp.Data.WorkspaceID
		all := append(append([]kTask{}, resp.Data.Planned...), resp.Data.Archived...)
		for _, c := range resp.Data.Columns {
			if _, ok := b.column(c.Slug); !ok {
				b.columns = append(b.columns, c.kColumn)
			}
			all = append(all, c.Tasks...)
		}
		for _, t := range all {
			have := tasks[t.ID]
			if have == nil {
				c := t
				c.Labels = nil
				have = &c
				tasks[t.ID] = have
			}
			for _, l := range t.Labels {
				if !seenLabel[l.ID] {
					seenLabel[l.ID] = true
					have.Labels = append(have.Labels, l)
				}
			}
		}
		pages, relatedPages = resp.Pagination.TotalPages, resp.Pagination.RelatedTotalPages
	}
	return pages, nil
}

// matches applies the filter in-process. An assignee filter matches the name
// the issue shows.
func matches(is tracker.Issue, f tracker.IssueFilter) bool {
	if len(f.Categories) > 0 {
		ok := false
		for _, c := range f.Categories {
			ok = ok || c == is.Status.Category
		}
		if !ok {
			return false
		}
	}
	for _, want := range f.Labels {
		ok := false
		for _, l := range is.Labels {
			ok = ok || strings.EqualFold(l, want)
		}
		if !ok {
			return false
		}
	}
	if f.Change != "" {
		ok := false
		for _, r := range is.Refs {
			ok = ok || r.Change == f.Change
		}
		if !ok {
			return false
		}
	}
	if f.Text != "" && !strings.Contains(strings.ToLower(is.Title+"\n"+is.Description), strings.ToLower(f.Text)) {
		return false
	}
	return f.Assignee == "" || f.Assignee == is.Assignee
}
