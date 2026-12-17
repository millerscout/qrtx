package planka

import (
	"strings"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// ListPlaces lists the boards the key can see, one place per board, labelled
// "<project> / <board>", with the key's role on it in the detail. It answers
// before a board is chosen, so it never touches cfg.Board. Planka returns
// every visible project with its boards and the user's board memberships in
// one answer, so this is one request.
func (p *Provider) ListPlaces() ([]tracker.Place, error) {
	if p.client == nil {
		// Setup binds the host for every board ("*") while it lists.
		if err := p.openClient("*"); err != nil {
			return nil, err
		}
	}
	var resp struct {
		Items []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"items"`
		Included struct {
			Boards []struct {
				ID        string `json:"id"`
				ProjectID string `json:"projectId"`
				Name      string `json:"name"`
			} `json:"boards"`
			Memberships []struct {
				BoardID string `json:"boardId"`
				Role    string `json:"role"`
			} `json:"boardMemberships"`
		} `json:"included"`
	}
	if err := p.do(kit.Request{Method: "GET", Path: "/api/projects"}, &resp); err != nil {
		return nil, err
	}
	projects := map[string]string{}
	for _, pr := range resp.Items {
		projects[pr.ID] = pr.Name
	}
	roles := map[string]string{}
	for _, m := range resp.Included.Memberships {
		roles[m.BoardID] = m.Role
	}
	var places []tracker.Place
	for _, b := range resp.Included.Boards {
		// setup refuses an id that is not all digits, so it is not offered.
		if b.ID == "" || strings.Trim(b.ID, "0123456789") != "" {
			continue
		}
		role := roles[b.ID]
		if role == "" {
			role = "no membership"
		}
		label := b.Name
		if name := projects[b.ProjectID]; name != "" {
			label = name + " / " + b.Name
		}
		places = append(places, tracker.Place{ID: b.ID, Label: label, Detail: b.ID + " " + role})
	}
	return places, nil
}
