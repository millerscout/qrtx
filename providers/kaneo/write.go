package kaneo

import (
	"errors"
	"strings"
	"unicode/utf16"

	"github.com/millerscout/qrtx/providers/kit"
	"github.com/millerscout/qrtx/tracker"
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

// addLabels adds the wanted labels the task lacks (names ignore case).
func (p *Provider) addLabels(l *loaded, want []string) error {
	for _, name := range want {
		has := false
		for _, h := range l.t.Labels {
			has = has || strings.EqualFold(h.Name, name)
		}
		if has {
			continue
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

// replay finishes an earlier create that left the task in l.
func (p *Provider) replay(l *loaded, labels []string) (tracker.Issue, error) {
	if err := p.addLabels(l, labels); err != nil {
		return tracker.Issue{}, uncertain(l.t.ID, err)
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
			return p.replay(l, in.Labels)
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
				return p.replay(l, in.Labels)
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
	return p.issue(l), nil
}

func (p *Provider) put(id, what, value string) error {
	return p.do(kit.Request{Method: "PUT", Path: "/api/task/" + what + "/" + id, Body: map[string]string{what: value}}, nil)
}

// UpdateIssue writes the qrtx field first, then each changed task field, then
// labels. Every step can be sent again.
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
	is := tracker.Issue{Refs: d.Refs, Links: d.Links}
	changed := is.AddRefs(in.AddRefs)
	if is.AddLinks(in.AddLinks) {
		changed = true
	}
	if is.RemoveLinks(in.RemoveLinks) {
		changed = true
	}
	if changed {
		if !l.f.valid() {
			return tracker.Issue{}, invalid("task " + id + ": its qrtx custom field holds a value qrtx did not write; clear the field to let qrtx rewrite it")
		}
		d.Refs, d.Links = is.Refs, is.Links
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
