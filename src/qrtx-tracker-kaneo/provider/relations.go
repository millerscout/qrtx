package kaneo

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// Link types Kaneo has a task relation for. A blocks relation's source is the
// blocking task; a related relation has no direction. duplicates has none and
// stays in the qrtx field.
const (
	linkBlocks  = "blocks"
	linkRelates = "relates"

	relBlocks  = "blocks"
	relRelated = "related"
	// A subtask relation's source is the parent.
	relSubtask = "subtask"
)

func native(linkType string) bool { return linkType == linkBlocks || linkType == linkRelates }

type relation struct {
	ID     string `json:"id"`
	Source string `json:"sourceTaskId"`
	Target string `json:"targetTaskId"`
	Type   string `json:"relationType"`
	// CreatedAt orders a task's parents; Kaneo lists relations unordered.
	CreatedAt string `json:"createdAt"`
}

// relations reads every relation joining two tasks of the project.
func (p *Provider) relations() ([]relation, error) {
	var out []relation
	err := p.get("/api/task-relation/project/"+p.cfg.Project, &out)
	return out, err
}

// parentRelations returns the subtask relations that make task id a child,
// oldest first.
func parentRelations(rels []relation, id string) []relation {
	var out []relation
	for _, r := range rels {
		if r.Type == relSubtask && r.Target == id {
			out = append(out, r)
		}
	}
	created := func(r relation) time.Time {
		at, _ := time.Parse(time.RFC3339Nano, r.CreatedAt)
		return at
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := created(out[i]), created(out[j])
		if !a.Equal(b) {
			return a.Before(b)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// parentOf is the parent Kaneo shows first for task id, or "".
func parentOf(rels []relation, id string) string {
	if p := parentRelations(rels, id); len(p) > 0 {
		return p[0].Source
	}
	return ""
}

// checkParent refuses a parent that is the task itself or no task of the
// project.
func (p *Provider) checkParent(id, parent string) error {
	if parent == id {
		return invalid("task " + id + " cannot be its own parent")
	}
	if _, err := p.task(parent); err != nil {
		var ae *tracker.AdapterError
		if errors.As(err, &ae) && ae.Code == tracker.ErrCodeNotFound {
			return invalid(fmt.Sprintf("cannot set parent %s: it is not a task of project %s", parent, p.cfg.Project))
		}
		return err
	}
	return nil
}

// setParent makes parent the task's only parent, or leaves it without one when
// parent is empty. The wanted relation is added before the others are removed,
// and a parent already stored costs no request.
func (p *Provider) setParent(l *loaded, parent string) error {
	id := l.t.ID
	have := false
	for _, r := range parentRelations(l.rels, id) {
		have = have || r.Source == parent
	}
	if parent != "" && !have {
		if err := p.checkParent(id, parent); err != nil {
			return err
		}
		var made relation
		body := map[string]string{"sourceTaskId": parent, "targetTaskId": id, "relationType": relSubtask}
		if err := p.do(kit.Request{Method: "POST", Path: "/api/task-relation", Body: body}, &made); err != nil {
			// Kaneo refuses a relation that exists in either direction. It
			// counts only when the wanted one is there.
			var ae *tracker.AdapterError
			if !errors.As(err, &ae) || ae.Code != tracker.ErrCodeInvalid {
				return err
			}
			rels, rerr := p.relations()
			if rerr != nil {
				return rerr
			}
			l.rels = rels
			if !hasParent(rels, id, parent) {
				return err
			}
		} else {
			l.rels = append(l.rels, made)
		}
	}
	// One relation to the wanted parent stays.
	kept := false
	for _, r := range parentRelations(l.rels, id) {
		if r.Source == parent && !kept {
			kept = true
			continue
		}
		if err := p.deleteRelation(l, r); err != nil {
			return err
		}
	}
	return nil
}

func hasParent(rels []relation, id, parent string) bool {
	for _, r := range parentRelations(rels, id) {
		if r.Source == parent {
			return true
		}
	}
	return false
}

// matching returns the relations that store link l on task id.
func matching(rels []relation, id string, l tracker.IssueLink) []relation {
	var out []relation
	for _, r := range rels {
		switch {
		case l.Type == linkBlocks && r.Type == relBlocks && r.Source == id && r.Target == l.ID,
			l.Type == linkRelates && r.Type == relRelated && (r.Source == id && r.Target == l.ID || r.Target == id && r.Source == l.ID):
			out = append(out, r)
		}
	}
	return out
}

// nativeLinks are the links task id holds as relations: blocks where it is
// the source, related from either end.
func nativeLinks(rels []relation, id string) []tracker.IssueLink {
	var is tracker.Issue
	for _, r := range rels {
		switch {
		case r.Type == relBlocks && r.Source == id:
			is.AddLinks([]tracker.IssueLink{{Type: linkBlocks, ID: r.Target}})
		case r.Type == relRelated && r.Source == id:
			is.AddLinks([]tracker.IssueLink{{Type: linkRelates, ID: r.Target}})
		case r.Type == relRelated && r.Target == id:
			is.AddLinks([]tracker.IssueLink{{Type: linkRelates, ID: r.Source}})
		}
	}
	sortLinks(is.Links)
	return is.Links
}

func sortLinks(links []tracker.IssueLink) {
	sort.Slice(links, func(i, j int) bool {
		if links[i].Type != links[j].Type {
			return links[i].Type < links[j].Type
		}
		return links[i].ID < links[j].ID
	})
}

// allLinks is the union of a task's relations and the links still in its field.
func allLinks(rels []relation, id string, field []tracker.IssueLink) []tracker.IssueLink {
	is := tracker.Issue{Links: nativeLinks(rels, id)}
	is.AddLinks(field)
	return is.Links
}

// addRelation stores link l (blocks or relates) from l's task as a relation.
// A link already stored costs no request.
func (p *Provider) addRelation(l *loaded, link tracker.IssueLink) error {
	id := l.t.ID
	if link.ID == id {
		return invalid("task " + id + " cannot be linked to itself")
	}
	if len(matching(l.rels, id, link)) > 0 {
		return nil
	}
	refused := func(why string) error {
		return invalid(fmt.Sprintf("cannot add %s %s %s: %s", id, link.Type, link.ID, why))
	}
	if _, err := p.task(link.ID); err != nil {
		var ae *tracker.AdapterError
		if errors.As(err, &ae) && ae.Code == tracker.ErrCodeNotFound {
			return refused(link.ID + " is not a task of project " + p.cfg.Project)
		}
		return err
	}
	typ := relRelated
	if link.Type == linkBlocks {
		typ = relBlocks
		if len(matching(l.rels, link.ID, tracker.IssueLink{Type: linkBlocks, ID: id})) > 0 {
			return refused(fmt.Sprintf("%s already blocks %s", link.ID, id))
		}
	}
	var made relation
	body := map[string]string{"sourceTaskId": id, "targetTaskId": link.ID, "relationType": typ}
	err := p.do(kit.Request{Method: "POST", Path: "/api/task-relation", Body: body}, &made)
	if err != nil {
		// Kaneo refuses a relation that exists in either direction. It counts
		// only when the wanted one is there.
		var ae *tracker.AdapterError
		if !errors.As(err, &ae) || ae.Code != tracker.ErrCodeInvalid {
			return err
		}
		rels, rerr := p.relations()
		if rerr != nil {
			return rerr
		}
		l.rels = rels
		if len(matching(rels, id, link)) == 0 {
			return err
		}
		return nil
	}
	l.rels = append(l.rels, made)
	return nil
}

// removeRelations deletes every relation that stores link on the task.
func (p *Provider) removeRelations(l *loaded, link tracker.IssueLink) error {
	for _, r := range matching(l.rels, l.t.ID, link) {
		if err := p.deleteRelation(l, r); err != nil {
			return err
		}
	}
	return nil
}

// deleteRelation deletes r; one already gone counts as deleted.
func (p *Provider) deleteRelation(l *loaded, r relation) error {
	if !validID(r.ID) {
		return invalid("relation id " + r.ID)
	}
	err := p.do(kit.Request{Method: "DELETE", Path: "/api/task-relation/" + r.ID}, nil)
	var ae *tracker.AdapterError
	if err != nil && (!errors.As(err, &ae) || ae.Code != tracker.ErrCodeNotFound) {
		return err
	}
	var keep []relation
	for _, have := range l.rels {
		if have.ID != r.ID {
			keep = append(keep, have)
		}
	}
	l.rels = keep
	return nil
}

// dropOtherRelates removes "other relates id" from other's qrtx field, so a
// related pair is held only by its relation. A field qrtx cannot read is left
// alone.
func (p *Provider) dropOtherRelates(other, id string) error {
	if !validID(other) {
		return nil
	}
	var values fields
	if err := p.get("/api/custom-field/task/"+other, &values); err != nil {
		var ae *tracker.AdapterError
		if errors.As(err, &ae) && ae.Code == tracker.ErrCodeNotFound {
			return nil
		}
		return err
	}
	values = values.ours()
	if !values.valid() {
		return nil
	}
	d := values.data()
	is := tracker.Issue{Links: d.Links}
	if !is.RemoveLinks([]tracker.IssueLink{{Type: linkRelates, ID: id}}) {
		return nil
	}
	// Only a task of this project is written.
	if _, err := p.task(other); err != nil {
		return err
	}
	d.Links = is.Links
	_, err := p.store(other, values, d)
	return err
}

// editLinks applies in's link changes: blocks and relates as relations,
// duplicates in the field. Relations are written before the field, so a link
// is never in neither place. It returns the field's links afterwards.
func (p *Provider) editLinks(l *loaded, field []tracker.IssueLink, in tracker.UpdateIssueInput) ([]tracker.IssueLink, error) {
	is := tracker.Issue{Links: append([]tracker.IssueLink(nil), field...)}
	inField := func(link tracker.IssueLink) bool { return (tracker.Issue{Links: field}).HasLink(link) }
	for _, link := range in.AddLinks {
		link.ID = strings.TrimSpace(link.ID)
		if !native(link.Type) {
			is.AddLinks([]tracker.IssueLink{link})
			continue
		}
		had := len(matching(l.rels, l.t.ID, link)) > 0
		if err := p.addRelation(l, link); err != nil {
			return nil, err
		}
		moved := inField(link)
		is.RemoveLinks([]tracker.IssueLink{link})
		if link.Type == linkRelates && (!had || moved) {
			if err := p.dropOtherRelates(link.ID, l.t.ID); err != nil {
				return nil, err
			}
		}
	}
	for _, link := range in.RemoveLinks {
		if native(link.Type) {
			if err := p.removeRelations(l, link); err != nil {
				return nil, err
			}
		}
		is.RemoveLinks([]tracker.IssueLink{link})
		if link.Type == linkRelates {
			// The pair may also be held by the other task's field.
			if err := p.dropOtherRelates(link.ID, l.t.ID); err != nil {
				return nil, err
			}
		}
	}
	return is.Links, nil
}
