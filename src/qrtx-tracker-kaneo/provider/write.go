package kaneo

import (
	"errors"
	"strings"
	"unicode/utf16"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

const labelColor = "#6b7280"

// findByClientRef returns the lowest numbered task whose qrtx field carries
// clientRef, in any status, or nil. Kaneo reads from Postgres, so a new task
// is visible at once and one lookup is enough.
func (p *Provider) findByClientRef(clientRef string) (*loaded, error) {
	var values fields
	if err := p.get("/api/custom-field/project/"+p.cfg.Project+"/values", &values); err != nil {
		return nil, err
	}
	var best *kTask
	seen := map[string]bool{}
	for _, v := range values.ours() {
		if d, ok := decodeData(v.Value); !ok || d.ClientRef != clientRef || seen[v.TaskID] {
			continue
		}
		seen[v.TaskID] = true
		t, err := p.task(v.TaskID)
		var ae *tracker.AdapterError
		if errors.As(err, &ae) && ae.Code == tracker.ErrCodeNotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		if best == nil || t.Number < best.Number {
			best = &t
		}
	}
	if best == nil {
		return nil, nil
	}
	l, err := p.load(best.ID)
	if err != nil {
		return nil, err
	}
	return &l, nil
}

// uncertain reports a failure after a task may exist as unavailable, so the
// caller retries with the same client ref instead of giving up or starting a
// second create.
func uncertain(id string, err error) error {
	out := &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: "task " + id + " exists but the create did not finish: " + err.Error()}
	var ae *tracker.AdapterError
	if errors.As(err, &ae) {
		out.RetryAfter = ae.RetryAfter
	}
	return out
}

// workspaceLabel returns the spelling of the workspace label called name
// (ignoring case), creating it when missing so Kaneo lists it. An existing
// label is never changed.
func (p *Provider) workspaceLabel(workspace, name string, have *[]kLabel) (string, error) {
	if *have == nil {
		var all []kLabel
		if !validID(workspace) {
			return "", invalid("workspace id " + workspace)
		}
		if err := p.get("/api/label/workspace/"+workspace, &all); err != nil {
			return "", err
		}
		*have = []kLabel{}
		for _, l := range all {
			if l.TaskID == "" {
				*have = append(*have, l)
			}
		}
	}
	for _, l := range *have {
		if strings.EqualFold(l.Name, name) {
			return l.Name, nil
		}
	}
	var made kLabel
	body := map[string]string{"name": name, "color": labelColor, "workspaceId": workspace}
	if err := p.do(kit.Request{Method: "POST", Path: "/api/label", Body: body}, &made); err != nil {
		return "", err
	}
	*have = append(*have, kLabel{ID: made.ID, Name: name})
	return name, nil
}

// addLabels adds the wanted labels the task lacks (names ignore case).
func (p *Provider) addLabels(l *loaded, want []string) error {
	var listed []kLabel
	for _, name := range want {
		has := false
		for _, h := range l.t.Labels {
			has = has || strings.EqualFold(h.Name, name)
		}
		if has {
			continue
		}
		name, err := p.workspaceLabel(l.b.workspace, name, &listed)
		if err != nil {
			return err
		}
		var made kLabel
		body := map[string]string{"name": name, "color": labelColor, "workspaceId": l.b.workspace, "taskId": l.t.ID}
		if err := p.do(kit.Request{Method: "POST", Path: "/api/label", Body: body}, &made); err != nil {
			return err
		}
		l.t.Labels = append(l.t.Labels, made)
	}
	return nil
}

// setLabels makes the task carry exactly want. Only the task's own label rows
// are removed, never a workspace label.
func (p *Provider) setLabels(l *loaded, want []string) error {
	if err := p.addLabels(l, want); err != nil {
		return err
	}
	var keep []kLabel
	for _, h := range l.t.Labels {
		wanted := false
		for _, name := range want {
			wanted = wanted || strings.EqualFold(h.Name, name)
		}
		if wanted {
			keep = append(keep, h)
			continue
		}
		if !validID(h.ID) {
			return invalid("label id " + h.ID)
		}
		err := p.do(kit.Request{Method: "DELETE", Path: "/api/label/" + h.ID + "/task"}, nil)
		var ae *tracker.AdapterError
		if err != nil && (!errors.As(err, &ae) || ae.Code != tracker.ErrCodeNotFound) {
			return err
		}
	}
	l.t.Labels = keep
	return nil
}

// replay finishes an earlier create that left the task in l. A parent set
// since then is kept.
func (p *Provider) replay(l *loaded, labels []string, parent string) (tracker.Issue, error) {
	if err := p.addLabels(l, labels); err != nil {
		return tracker.Issue{}, uncertain(l.t.ID, err)
	}
	if parent != "" && parentOf(l.rels, l.t.ID) == "" {
		if err := p.setParent(l, parent); err != nil {
			return tracker.Issue{}, uncertain(l.t.ID, err)
		}
	}
	return p.issue(*l), nil
}

// CreateIssue creates a task directly in the status for in.Category (planned,
// the backlog, by default). It is idempotent per client_ref unless in.Fresh.
// Everything it reads comes before the POST.
func (p *Provider) CreateIssue(in tracker.CreateIssueInput) (tracker.Issue, error) {
	priority, err := priorityName(in.Priority)
	if err != nil {
		return tracker.Issue{}, err
	}
	if in.ClientRef != "" && !in.Fresh {
		l, err := p.findByClientRef(in.ClientRef)
		if err != nil {
			return tracker.Issue{}, err
		}
		if l != nil {
			return p.replay(l, in.Labels, in.Parent)
		}
	}
	if in.Parent != "" {
		if err := p.checkParent("", in.Parent); err != nil {
			return tracker.Issue{}, err
		}
	}
	b, err := p.board()
	if err != nil {
		return tracker.Issue{}, err
	}
	category := in.Category
	if category == "" {
		category = tracker.CategoryBacklog
	}
	status, err := p.target(b, category, "")
	if err != nil {
		return tracker.Issue{}, err
	}
	req := map[string]any{"title": in.Title, "description": in.Description, "priority": priority, "status": status}
	var values fields
	if d := (data{ClientRef: in.ClientRef, Refs: in.Refs}); !d.empty() {
		def, err := p.ensureField()
		if err != nil {
			return tracker.Issue{}, err
		}
		value := d.encode()
		req["customFields"] = []map[string]string{{"fieldId": def.ID, "value": value}}
		values = fields{{FieldID: def.ID, FieldName: fieldName, FieldType: "text", FieldPosition: def.Position, Value: value}}
	}
	var t kTask
	for {
		err := p.send(kit.Request{Method: "POST", Path: "/api/task/" + p.cfg.Project, Body: req}, &t)
		if err == nil {
			break
		}
		if !p.waitFor(err) {
			return tracker.Issue{}, err
		}
		// Another process may have made it while this one waited.
		if in.ClientRef != "" {
			l, ferr := p.findByClientRef(in.ClientRef)
			if ferr != nil {
				return tracker.Issue{}, ferr
			}
			if l != nil {
				return p.replay(l, in.Labels, in.Parent)
			}
		}
	}
	if !validID(t.ID) {
		return tracker.Issue{}, &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: "Kaneo returned no task id"}
	}
	l := loaded{t: t, b: b, f: values}
	l.t.Labels = nil
	if err := p.addLabels(&l, in.Labels); err != nil {
		return tracker.Issue{}, uncertain(t.ID, err)
	}
	if in.Parent != "" {
		if err := p.setParent(&l, in.Parent); err != nil {
			return tracker.Issue{}, uncertain(t.ID, err)
		}
	}
	return p.issue(l), nil
}

func (p *Provider) put(id, what, value string) error {
	return p.do(kit.Request{Method: "PUT", Path: "/api/task/" + what + "/" + id, Body: map[string]string{what: value}}, nil)
}

// setAssignee makes the user the task's only assignee, or with an empty id
// clears it, then reads the task again for the assignee's name. Sending it
// again is harmless.
func (p *Provider) setAssignee(l *loaded, id string) error {
	if cur, _ := l.t.assignee(); cur == id {
		return nil
	}
	var user any
	if id != "" {
		user = id
	}
	req := kit.Request{Method: "PUT", Path: "/api/task/assignee/" + l.t.ID, Body: map[string]any{"userId": user}}
	if err := p.do(req, nil); err != nil {
		return err
	}
	t, err := p.task(l.t.ID)
	if err != nil {
		return err
	}
	t.Labels = l.t.Labels
	l.t = t
	return nil
}

// sameLinks reports whether a and b hold the same links.
func sameLinks(a, b []tracker.IssueLink) bool {
	if len(a) != len(b) {
		return false
	}
	have := tracker.Issue{Links: b}
	for _, l := range a {
		if !have.HasLink(l) {
			return false
		}
	}
	return true
}

// UpdateIssue writes the parent and link relations, then the qrtx field, then each changed
// task field, then labels. Every step can be sent again.
func (p *Provider) UpdateIssue(id string, in tracker.UpdateIssueInput) (tracker.Issue, error) {
	l, err := p.load(id)
	if err != nil {
		return tracker.Issue{}, err
	}
	priority := l.t.Priority
	if in.Priority != nil {
		if priority, err = priorityName(in.Priority); err != nil {
			return tracker.Issue{}, err
		}
	}
	d := l.f.data()
	is := tracker.Issue{Refs: d.Refs}
	refsChanged := is.AddRefs(in.AddRefs)
	foreign := func() error {
		return invalid("task " + id + ": its qrtx custom field holds a value qrtx did not write; clear the field to let qrtx rewrite it")
	}
	// Refuse before any write when the change needs a field qrtx cannot read.
	needsField := refsChanged
	for _, link := range append(append([]tracker.IssueLink(nil), in.AddLinks...), in.RemoveLinks...) {
		needsField = needsField || !native(link.Type)
	}
	if needsField && !l.f.valid() {
		return tracker.Issue{}, foreign()
	}
	if in.SetParent != nil {
		if err := p.setParent(&l, strings.TrimSpace(*in.SetParent)); err != nil {
			return tracker.Issue{}, err
		}
	}
	links, err := p.editLinks(&l, d.Links, in)
	if err != nil {
		return tracker.Issue{}, err
	}
	if refsChanged || !sameLinks(links, d.Links) {
		if !l.f.valid() {
			return tracker.Issue{}, foreign()
		}
		d.Refs, d.Links = is.Refs, links
		if l.f, err = p.store(id, l.f, d); err != nil {
			return tracker.Issue{}, err
		}
	}
	if in.Title != nil && *in.Title != l.t.Title {
		if err := p.put(id, "title", *in.Title); err != nil {
			return tracker.Issue{}, err
		}
		l.t.Title = *in.Title
	}
	if in.Description != nil && *in.Description != l.t.body() {
		if err := p.put(id, "description", *in.Description); err != nil {
			return tracker.Issue{}, err
		}
		desc := *in.Description
		l.t.Description = &desc
	}
	if priority != l.t.Priority {
		if err := p.put(id, "priority", priority); err != nil {
			return tracker.Issue{}, err
		}
		l.t.Priority = priority
	}
	if in.SetAssignee != nil {
		if err := p.setAssignee(&l, *in.SetAssignee); err != nil {
			return tracker.Issue{}, err
		}
	}
	if in.Labels != nil {
		if err := p.setLabels(&l, in.Labels); err != nil {
			return tracker.Issue{}, err
		}
	}
	out := p.issue(l)
	// qrtx checks that a priority it set, 0 included, comes back.
	if in.Priority != nil {
		v := *in.Priority
		out.Priority = &v
	}
	return out, nil
}

// TransitionIssue sets the task's status to the one for category, or to the
// one native names.
func (p *Provider) TransitionIssue(id, category, native string) (tracker.Issue, error) {
	l, err := p.load(id)
	if err != nil {
		return tracker.Issue{}, err
	}
	status, err := p.target(l.b, category, native)
	if err != nil {
		return tracker.Issue{}, err
	}
	if status != l.t.Status {
		if err := p.put(id, "status", status); err != nil {
			return tracker.Issue{}, err
		}
		l.t.Status = status
	}
	return p.issue(l), nil
}

// maxComment is Kaneo's comment limit in UTF-16 units.
const maxComment = 10000

const truncated = "… (truncated by qrtx)"

func truncate(s string) string {
	if len(utf16.Encode([]rune(s))) <= maxComment {
		return s
	}
	room := maxComment - len(utf16.Encode([]rune(truncated)))
	n := 0
	for i, r := range s {
		w := 1
		if r > 0xFFFF {
			w = 2
		}
		if n+w > room {
			return s[:i] + truncated
		}
		n += w
	}
	return s
}

// Comment posts a task comment once. It never waits out a rate limit: a long
// send could outlive the process that queued it, and a repeated comment
// cannot be detected.
func (p *Provider) Comment(id, markdown, clientRef string) error {
	if _, err := p.task(id); err != nil {
		return err
	}
	return p.send(kit.Request{Method: "POST", Path: "/api/comment/" + id, Body: map[string]string{"content": truncate(markdown)}}, nil)
}
