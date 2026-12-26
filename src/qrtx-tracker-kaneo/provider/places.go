package kaneo

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/millerscout/qrtx/src/core/tracker"
	kit "github.com/millerscout/qrtx/src/qrtx-kit"
)

// ListParents lists the workspaces the credential can read, empty ones too.
func (p *Provider) ListParents() ([]tracker.Place, error) {
	if p.client == nil {
		// Setup binds the host for every project ("*") while it lists.
		if err := p.openClient("*"); err != nil {
			return nil, err
		}
	}
	var workspaces []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := p.get("/api/workspace", &workspaces); err != nil {
		return nil, err
	}
	var out []tracker.Place
	for _, w := range workspaces {
		if validID(w.ID) {
			out = append(out, tracker.Place{ID: w.ID, Label: w.Name, Detail: w.ID, Name: w.Name})
		}
	}
	return out, nil
}

// ListPlaces lists the projects the credential can read, one place per
// project, labelled "<workspace> / <project>", of the configured workspace
// only when one is set. Archived projects are left out. It answers before a
// project is chosen, so it never touches cfg.Project.
func (p *Provider) ListPlaces() ([]tracker.Place, error) {
	workspaces, err := p.ListParents()
	if err != nil {
		return nil, err
	}
	var places []tracker.Place
	for _, w := range workspaces {
		if p.cfg.Workspace != "" && w.ID != p.cfg.Workspace {
			continue
		}
		var projects []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			Slug     string `json:"slug"`
			Archived bool   `json:"isArchived"`
		}
		if err := p.do(kit.Request{Method: "GET", Path: "/api/project", Query: url.Values{"workspaceId": {w.ID}}}, &projects); err != nil {
			return nil, err
		}
		for _, pr := range projects {
			if pr.Archived || !validID(pr.ID) {
				continue
			}
			detail := pr.ID
			if pr.Slug != "" {
				detail = pr.Slug + " " + pr.ID
			}
			places = append(places, tracker.Place{ID: pr.ID, Label: w.Label + " / " + pr.Name, Detail: detail, Name: pr.Name})
		}
	}
	return places, nil
}

// EnsurePlace returns the live project called name in workspace parent,
// creating it when the workspace has none. An archived one of that name stops
// it, so a second project of the name is never made beside it.
func (p *Provider) EnsurePlace(name, parent string) (tracker.Place, error) {
	var none tracker.Place
	if !validID(parent) {
		return none, invalid(fmt.Sprintf("workspace %q must be a Kaneo workspace id", parent))
	}
	if p.cfg.Workspace != "" && p.cfg.Workspace != parent {
		return none, invalid("ensure_place parent differs from tracker.config.workspace")
	}
	if p.client == nil {
		if err := p.openClient(parent); err != nil {
			return none, err
		}
	}
	var projects []struct {
		ID         string  `json:"id"`
		Name       string  `json:"name"`
		ArchivedAt *string `json:"archivedAt"`
	}
	q := url.Values{"workspaceId": {parent}, "includeArchived": {"true"}}
	if err := p.do(kit.Request{Method: "GET", Path: "/api/project", Query: q}, &projects); err != nil {
		return none, err
	}
	archived := ""
	for _, pr := range projects {
		if !validID(pr.ID) || !strings.EqualFold(pr.Name, name) {
			continue
		}
		if pr.ArchivedAt == nil {
			return tracker.Place{ID: pr.ID, Label: pr.Name}, nil
		}
		archived = pr.ID
	}
	if archived != "" {
		return none, invalid(fmt.Sprintf("project %q (%s) is archived; restore it in Kaneo, or delete it to have a new one made", name, archived))
	}
	// The slug (the key of task numbers) must be free in the workspace.
	base := projectKey(name)
	for n := 1; ; n++ {
		slug := base
		if n > 1 {
			slug += strconv.Itoa(n)
		}
		var made struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		err := p.do(kit.Request{Method: "POST", Path: "/api/project", Body: map[string]string{
			"name": name, "workspaceId": parent, "slug": slug, "icon": "Layout"}}, &made)
		var ae *tracker.AdapterError
		if n < 20 && errors.As(err, &ae) && strings.HasPrefix(ae.Message, "HTTP 409") {
			continue
		}
		if err != nil {
			return none, err
		}
		if !validID(made.ID) {
			return none, &tracker.AdapterError{Code: tracker.ErrCodeUnavailable, Message: "Kaneo answered the project create without an id"}
		}
		return tracker.Place{ID: made.ID, Label: made.Name}, nil
	}
}

// projectKey is up to five letters and digits of name's last segment.
func projectKey(name string) string {
	name = name[strings.LastIndex(name, "/")+1:]
	var b strings.Builder
	for _, r := range strings.ToUpper(name) {
		if b.Len() < 5 && (r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "PRJ"
	}
	return b.String()
}
