package kaneo

import (
	"net/url"

	"github.com/millerscout/qrtx/src/core/tracker"
	kit "github.com/millerscout/qrtx/src/qrtx-kit"
)

// ListPlaces lists the projects the credential can read, one place per
// project, labelled "<workspace> / <project>". Archived projects are left out.
// It answers before a project is chosen, so it never touches cfg.Project.
func (p *Provider) ListPlaces() ([]tracker.Place, error) {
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
	var places []tracker.Place
	for _, w := range workspaces {
		if !validID(w.ID) {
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
			places = append(places, tracker.Place{ID: pr.ID, Label: w.Name + " / " + pr.Name, Detail: detail})
		}
	}
	return places, nil
}
