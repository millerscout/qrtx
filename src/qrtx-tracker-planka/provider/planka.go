// Package planka is the qrtx tracker provider for Planka v2 boards (REST API,
// API-key auth). It is served as the qrtx-tracker-planka plugin. One board
// holds one repo's issues; a card's list is its status.
package planka

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// Lists names the active lists for backlog, unstarted and started, and the
// closed list for completed.
type Lists struct {
	Backlog   string `json:"backlog"`
	Unstarted string `json:"unstarted"`
	Started   string `json:"started"`
	Completed string `json:"completed"`
}

// Config is .sdd.yaml tracker.config for backend planka. Board is a Planka
// board id; a JSON string or an integer, kept exact (ids are 19 digits).
type Config struct {
	URL   string      `json:"url"`
	Board json.Number `json:"board"`
	Lists Lists       `json:"lists"`
}

// Provider implements kit.Provider for a Planka board.
type Provider struct {
	cfg    Config
	board  string
	client *kit.Client
	snap   *boardSnap
}

// APIKeyAuth sets X-Api-Key, Planka's API-key header.
func APIKeyAuth(r *http.Request, c kit.Creds) { r.Header.Set("X-Api-Key", c.Token) }

// Init reads config and resolves the API key bound to the url's host:port
// for the board.
func (p *Provider) Init(raw json.RawMessage) error {
	var c Config
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &c); err != nil {
			return invalid("tracker.config: " + err.Error())
		}
	}
	if c.URL == "" {
		return invalid("tracker.config.url is required (for example http://localhost:3000)")
	}
	// An empty board is allowed here so list_places can run before one is
	// chosen; Ready refuses it for every other op.
	board := c.Board.String()
	if board != "" && !validBoard(board) {
		return invalid(boardMsg(board))
	}
	if c.Lists.Backlog == "" {
		c.Lists.Backlog = "Backlog"
	}
	if c.Lists.Unstarted == "" {
		c.Lists.Unstarted = "To do"
	}
	if c.Lists.Started == "" {
		c.Lists.Started = "Doing"
	}
	p.cfg, p.board, p.client, p.snap = c, board, nil, nil
	if board == "" {
		// No board yet: no credential is resolved for one. Ready refuses
		// every op but list_places, which opens its own client.
		return nil
	}
	return p.openClient(board)
}

// openClient builds the HTTP client whose credential is checked against scope.
func (p *Provider) openClient(scope string) error {
	client, err := kit.NewClient(p.cfg.URL, scope, "qrtx-tracker-planka", APIKeyAuth)
	if err != nil {
		return err
	}
	p.client = client
	return nil
}

// validBoard reports whether board is a Planka board id (ids are 19 digits,
// kept exact, so a number written with a sign, point or exponent is refused).
func validBoard(board string) bool {
	return board != "" && !strings.ContainsAny(board, ".eE-+")
}

func boardMsg(board string) string {
	return fmt.Sprintf("tracker.config.board %q must be a Planka board id", board)
}

// Ready refuses every op that needs a board when the config has none.
func (p *Provider) Ready() error {
	if !validBoard(p.board) {
		return invalid(boardMsg(p.board))
	}
	return nil
}

// Capabilities declares every tracker op.
func (p *Provider) Capabilities() (tracker.TrackerCaps, error) {
	scope, host := "", ""
	if h := kit.PlaceHost(p.cfg.URL); h != "" {
		if p.board != "" {
			scope = h + "/" + p.board
		} else {
			// No client was opened, so the kit has no bound host to report;
			// core needs it to pick the credential binding.
			host = h
		}
	}
	return tracker.TrackerCaps{
		Host:       host,
		Scope:      scope,
		Protocols:  []string{tracker.AdapterProtocol},
		Interfaces: []string{"tracker@v1"},
		// A card's members are its assignees.
		Assign: true,
		Ops: []string{tracker.OpCapabilities, tracker.OpListIssues, tracker.OpGetIssue, tracker.OpCreateIssue,
			tracker.OpUpdateIssue, tracker.OpTransitionIssue, tracker.OpComment, tracker.OpListPlaces},
	}, nil
}

func invalid(msg string) error {
	return &tracker.AdapterError{Code: tracker.ErrCodeInvalid, Message: msg}
}

type pList struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Position *float64 `json:"position"`
	Name     *string  `json:"name"`
}

func (l pList) name() string {
	switch {
	case l.Name != nil && *l.Name != "":
		return *l.Name
	case l.Type == "archive":
		return "Archive"
	case l.Type == "trash":
		return "Trash"
	}
	return l.Type
}

type pCard struct {
	ID            string   `json:"id"`
	BoardID       string   `json:"boardId"`
	ListID        string   `json:"listId"`
	Position      *float64 `json:"position"`
	Name          string   `json:"name"`
	Description   *string  `json:"description"`
	ListChangedAt string   `json:"listChangedAt"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     *string  `json:"updatedAt"`
}

func (c pCard) body() string {
	if c.Description == nil {
		return ""
	}
	return *c.Description
}

type pLabel struct {
	ID       string  `json:"id"`
	Position float64 `json:"position"`
	Name     string  `json:"name"`
}

type pCardLabel struct {
	CardID  string `json:"cardId"`
	LabelID string `json:"labelId"`
}

type boardSnap struct {
	lists      []pList
	labels     []pLabel
	cards      []pCard
	cardLabels []pCardLabel
	// users and members are what Planka included: the board's users and the
	// users on each card.
	users   []pUser
	members []pMember
}

type pUser struct {
	ID       string  `json:"id"`
	Name     *string `json:"name"`
	Username *string `json:"username"`
}

type pMember struct {
	CardID string `json:"cardId"`
	UserID string `json:"userId"`
}

// absorb adds the users and memberships a response included.
func (b *boardSnap) absorb(users []pUser, members []pMember) {
	for _, u := range users {
		found := false
		for _, have := range b.users {
			found = found || have.ID == u.ID
		}
		if !found {
			b.users = append(b.users, u)
		}
	}
	for _, m := range members {
		found := false
		for _, have := range b.members {
			found = found || (have.CardID == m.CardID && have.UserID == m.UserID)
		}
		if !found {
			b.members = append(b.members, m)
		}
	}
}

// assignees returns the ids of the users on a card, and the name shown for
// the first of them (its username, else the id).
func (b *boardSnap) assignees(cardID string) (ids []string, name string) {
	for _, m := range b.members {
		if m.CardID == cardID {
			ids = append(ids, m.UserID)
		}
	}
	if len(ids) == 0 {
		return nil, ""
	}
	name = ids[0]
	for _, u := range b.users {
		if u.ID == ids[0] {
			switch {
			case u.Name != nil && *u.Name != "":
				name = *u.Name
			case u.Username != nil && *u.Username != "":
				name = *u.Username
			}
		}
	}
	return ids, name
}

// do sends req and words a 401 for Planka's API keys.
func (p *Provider) do(req kit.Request, out any) error {
	_, err := p.client.Do(req, out)
	var ae *tracker.AdapterError
	if errors.As(err, &ae) && ae.Code == tracker.ErrCodeAuth {
		return &tracker.AdapterError{Code: tracker.ErrCodeAuth, Message: "Planka rejected the API key (missing, invalid, or a server older than v2.0.3, which has no API keys): " + ae.Message}
	}
	return err
}

// load fetches the board: its lists, labels, and the cards of its active and
// closed lists (Planka leaves archive and trash cards out).
func (p *Provider) load() (*boardSnap, error) {
	var resp struct {
		Included struct {
			Lists           []pList      `json:"lists"`
			Labels          []pLabel     `json:"labels"`
			Cards           []pCard      `json:"cards"`
			CardLabels      []pCardLabel `json:"cardLabels"`
			Users           []pUser      `json:"users"`
			CardMemberships []pMember    `json:"cardMemberships"`
		} `json:"included"`
	}
	if err := p.do(kit.Request{Method: "GET", Path: "/api/boards/" + url.PathEscape(p.board)}, &resp); err != nil {
		return nil, err
	}
	in := resp.Included
	p.snap = &boardSnap{lists: in.Lists, labels: in.Labels, cards: in.Cards, cardLabels: in.CardLabels}
	p.snap.absorb(in.Users, in.CardMemberships)
	return p.snap, nil
}

func (p *Provider) cached() (*boardSnap, error) {
	if p.snap != nil {
		return p.snap, nil
	}
	return p.load()
}

func (b *boardSnap) list(id string) (pList, bool) {
	for _, l := range b.lists {
		if l.ID == id {
			return l, true
		}
	}
	return pList{}, false
}

func (b *boardSnap) listOfType(typ string) (pList, bool) {
	for _, l := range b.lists {
		if l.Type == typ {
			return l, true
		}
	}
	return pList{}, false
}

func (b *boardSnap) listNamed(name string) (pList, bool) {
	for _, l := range b.lists {
		if (l.Type == "active" || l.Type == "closed") && strings.EqualFold(l.name(), name) {
			return l, true
		}
	}
	if l, ok := b.listOfType(strings.ToLower(name)); ok && (l.Type == "archive" || l.Type == "trash") {
		return l, true
	}
	return pList{}, false
}

func (b *boardSnap) labelName(id string) string {
	for _, l := range b.labels {
		if l.ID == id {
			return l.Name
		}
	}
	return ""
}

func (p *Provider) category(l pList) string {
	switch l.Type {
	case "closed":
		return tracker.CategoryCompleted
	case "archive", "trash":
		return tracker.CategoryCanceled
	}
	switch name := l.name(); {
	case strings.EqualFold(name, p.cfg.Lists.Backlog):
		return tracker.CategoryBacklog
	case strings.EqualFold(name, p.cfg.Lists.Started):
		return tracker.CategoryStarted
	}
	return tracker.CategoryUnstarted
}

func (p *Provider) toIssue(c pCard, b *boardSnap, cardLabels []pCardLabel) tracker.Issue {
	desc, m, _ := tracker.DecodeMarker(c.body())
	desc, prec, _ := tracker.DecodePrec(desc)
	l, _ := b.list(c.ListID)
	var labels []string
	for _, cl := range cardLabels {
		if cl.CardID == c.ID {
			if n := b.labelName(cl.LabelID); n != "" {
				labels = append(labels, n)
			}
		}
	}
	updated := c.CreatedAt
	if c.UpdatedAt != nil {
		updated = *c.UpdatedAt
	}
	is := tracker.Issue{
		ID: c.ID, URL: strings.TrimRight(p.cfg.URL, "/") + "/cards/" + c.ID, Title: c.Name, Description: desc,
		Status: tracker.IssueStatus{Name: l.name(), Category: p.category(l)}, Labels: labels, UpdatedAt: updated,
		Refs: m.Refs, ClientRef: m.ClientRef, Links: prec.Links, Priority: prec.Priority,
	}
	is.AssigneeIDs, is.Assignee = b.assignees(c.ID)
	return is
}

func hasRefChange(is tracker.Issue, change string) bool {
	for _, r := range is.Refs {
		if r.Change == change {
			return true
		}
	}
	return false
}

// matches applies the filter in-process. An assignee filter matches the name
// shown for the card's first member.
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
	if f.Change != "" && !hasRefChange(is, f.Change) {
		return false
	}
	if f.Text != "" && !strings.Contains(strings.ToLower(is.Title+"\n"+is.Description), strings.ToLower(f.Text)) {
		return false
	}
	return f.Assignee == "" || f.Assignee == is.Assignee
}

const archiveCursor = "archive"

// archivePage reads one page (50 cards, newest first) of the archive list.
// before is "" or "<listChangedAt>|<id>" from the last card of the previous
// page. next is "" when the page was not full.
func (p *Provider) archivePage(b *boardSnap, before string) (cards []pCard, cardLabels []pCardLabel, next string, err error) {
	arch, ok := b.listOfType("archive")
	if !ok {
		return nil, nil, "", nil
	}
	q := url.Values{}
	if before != "" {
		at, id, _ := strings.Cut(before, "|")
		q.Set("before[listChangedAt]", at)
		q.Set("before[id]", id)
	}
	var resp struct {
		Items    []pCard `json:"items"`
		Included struct {
			CardLabels      []pCardLabel `json:"cardLabels"`
			Users           []pUser      `json:"users"`
			CardMemberships []pMember    `json:"cardMemberships"`
		} `json:"included"`
	}
	if err := p.do(kit.Request{Method: "GET", Path: "/api/lists/" + url.PathEscape(arch.ID) + "/cards", Query: q}, &resp); err != nil {
		return nil, nil, "", err
	}
	b.absorb(resp.Included.Users, resp.Included.CardMemberships)
	if len(resp.Items) >= 50 {
		last := resp.Items[len(resp.Items)-1]
		next = archiveCursor + ":" + last.ListChangedAt + "|" + last.ID
	}
	return resp.Items, resp.Included.CardLabels, next, nil
}

// ListIssuesPage returns the board's active and closed cards as the first
// page, then the archive list page by page. Trashed cards are not listed.
func (p *Provider) ListIssuesPage(f tracker.IssueFilter) ([]tracker.Issue, string, error) {
	wantArchive := len(f.Categories) == 0
	for _, c := range f.Categories {
		wantArchive = wantArchive || c == tracker.CategoryCanceled
	}
	var out []tracker.Issue
	add := func(b *boardSnap, cards []pCard, cls []pCardLabel) {
		for _, c := range cards {
			if is := p.toIssue(c, b, cls); matches(is, f) {
				out = append(out, is)
			}
		}
	}
	if f.Cursor == "" {
		b, err := p.load()
		if err != nil {
			return nil, "", err
		}
		add(b, b.cards, b.cardLabels)
		if !wantArchive {
			return out, "", nil
		}
		return out, archiveCursor, nil
	}
	if f.Cursor != archiveCursor && !strings.HasPrefix(f.Cursor, archiveCursor+":") {
		return nil, "", invalid("cursor " + f.Cursor)
	}
	b, err := p.cached()
	if err != nil {
		return nil, "", err
	}
	cards, cls, next, err := p.archivePage(b, strings.TrimPrefix(strings.TrimPrefix(f.Cursor, archiveCursor), ":"))
	if err != nil {
		return nil, "", err
	}
	add(b, cards, cls)
	return out, next, nil
}

func (p *Provider) get(id string) (pCard, []pCardLabel, *boardSnap, error) {
	var resp struct {
		Item     pCard `json:"item"`
		Included struct {
			CardLabels      []pCardLabel `json:"cardLabels"`
			Users           []pUser      `json:"users"`
			CardMemberships []pMember    `json:"cardMemberships"`
		} `json:"included"`
	}
	if strings.Trim(id, "0123456789") != "" || id == "" {
		return pCard{}, nil, nil, &tracker.AdapterError{Code: tracker.ErrCodeNotFound, Message: "issue " + id + " is not a Planka card id"}
	}
	if err := p.do(kit.Request{Method: "GET", Path: "/api/cards/" + id}, &resp); err != nil {
		return pCard{}, nil, nil, err
	}
	if resp.Item.BoardID != p.board {
		return pCard{}, nil, nil, &tracker.AdapterError{Code: tracker.ErrCodeNotFound, Message: "card " + id + " is not on board " + p.board}
	}
	b, err := p.load()
	if err != nil {
		return pCard{}, nil, nil, err
	}
	b.absorb(resp.Included.Users, resp.Included.CardMemberships)
	return resp.Item, resp.Included.CardLabels, b, nil
}

// GetIssue reads one card.
func (p *Provider) GetIssue(id string) (tracker.Issue, error) {
	c, cls, b, err := p.get(id)
	if err != nil {
		return tracker.Issue{}, err
	}
	return p.toIssue(c, b, cls), nil
}

// findByClientRef scans the board's active and closed cards, then the
// archive list, for a marker with clientRef. Planka reads from Postgres, so a
// new card is visible at once and one scan is enough.
func (p *Provider) findByClientRef(clientRef string) (*tracker.Issue, error) {
	b, err := p.load()
	if err != nil {
		return nil, err
	}
	check := func(cards []pCard, cls []pCardLabel) *tracker.Issue {
		for _, c := range cards {
			if _, m, ok := tracker.DecodeMarker(c.body()); ok && m.ClientRef == clientRef {
				is := p.toIssue(c, b, cls)
				return &is
			}
		}
		return nil
	}
	if is := check(b.cards, b.cardLabels); is != nil {
		return is, nil
	}
	before := ""
	for {
		cards, cls, next, err := p.archivePage(b, before)
		if err != nil {
			return nil, err
		}
		if is := check(cards, cls); is != nil {
			return is, nil
		}
		if next == "" {
			return nil, nil
		}
		before = strings.TrimPrefix(next, archiveCursor+":")
	}
}

// target picks the list for a category, or the list native names.
func (p *Provider) target(b *boardSnap, category, native string) (pList, error) {
	missing := func(what string) error {
		var names []string
		for _, l := range b.lists {
			names = append(names, l.name())
		}
		return &tracker.AdapterError{Code: tracker.ErrCodeInvalidTransition, Message: fmt.Sprintf("board %s has no %s", p.board, what), Allowed: names}
	}
	if native != "" {
		if l, ok := b.listNamed(native); ok {
			return l, nil
		}
		return pList{}, missing(fmt.Sprintf("list %q", native))
	}
	name := ""
	switch category {
	case tracker.CategoryBacklog:
		name = p.cfg.Lists.Backlog
	case tracker.CategoryUnstarted:
		name = p.cfg.Lists.Unstarted
	case tracker.CategoryStarted:
		name = p.cfg.Lists.Started
	case tracker.CategoryCompleted:
		if p.cfg.Lists.Completed != "" {
			for _, l := range b.lists {
				if l.Type == "closed" && strings.EqualFold(l.name(), p.cfg.Lists.Completed) {
					return l, nil
				}
			}
			return pList{}, missing(fmt.Sprintf("closed list %q", p.cfg.Lists.Completed))
		}
		var closed []pList
		for _, l := range b.lists {
			if l.Type == "closed" {
				closed = append(closed, l)
			}
		}
		if len(closed) == 1 {
			return closed[0], nil
		}
		if len(closed) == 0 {
			return pList{}, missing("closed list (add one, such as Done)")
		}
		return pList{}, missing("single closed list (set tracker.config.lists.completed)")
	case tracker.CategoryCanceled:
		if l, ok := b.listOfType("archive"); ok {
			return l, nil
		}
		return pList{}, missing("archive list")
	default:
		return pList{}, invalid("category " + category)
	}
	for _, l := range b.lists {
		if l.Type == "active" && strings.EqualFold(l.name(), name) {
			return l, nil
		}
	}
	return pList{}, missing(fmt.Sprintf("active list %q", name))
}

// endPosition is a position after every card in list l.
func endPosition(b *boardSnap, l pList) float64 {
	var max float64
	for _, c := range b.cards {
		if c.ListID == l.ID && c.Position != nil && *c.Position > max {
			max = *c.Position
		}
	}
	return max + 65536
}

func finite(l pList) bool { return l.Type == "active" || l.Type == "closed" }

// CreateIssue creates a card in the list for in.Category (backlog by
// default); completed and canceled are created in backlog and then moved.
// It is idempotent per client_ref unless in.Fresh. The POST is never retried.
func (p *Provider) CreateIssue(in tracker.CreateIssueInput) (tracker.Issue, error) {
	if in.ClientRef != "" && !in.Fresh {
		is, err := p.findByClientRef(in.ClientRef)
		if err != nil {
			return tracker.Issue{}, err
		}
		if is != nil {
			return *is, nil
		}
	}
	b, err := p.cached()
	if err != nil {
		return tracker.Issue{}, err
	}
	cat := in.Category
	if cat == "" || cat == tracker.CategoryCompleted || cat == tracker.CategoryCanceled {
		cat = tracker.CategoryBacklog
	}
	l, err := p.target(b, cat, "")
	if err != nil {
		return tracker.Issue{}, err
	}
	desc := tracker.EncodeMarker(tracker.EncodePrec(in.Description, tracker.Precedence{Priority: in.Priority}), tracker.Marker{ClientRef: in.ClientRef, Refs: in.Refs})
	var resp struct {
		Item pCard `json:"item"`
	}
	req := map[string]any{"type": "project", "position": endPosition(b, l), "name": in.Title, "description": desc}
	if err := p.do(kit.Request{Method: "POST", Path: "/api/lists/" + l.ID + "/cards", Body: req}, &resp); err != nil {
		return tracker.Issue{}, err
	}
	id := resp.Item.ID
	if len(in.Labels) > 0 {
		if err := p.setLabels(id, nil, in.Labels); err != nil {
			return tracker.Issue{}, err
		}
	}
	if in.Category == tracker.CategoryCompleted || in.Category == tracker.CategoryCanceled {
		return p.TransitionIssue(id, in.Category, "")
	}
	return p.GetIssue(id)
}

func (p *Provider) ensureLabel(name string) (string, error) {
	b, err := p.cached()
	if err != nil {
		return "", err
	}
	var max float64
	for _, l := range b.labels {
		if strings.EqualFold(l.Name, name) {
			return l.ID, nil
		}
		if l.Position > max {
			max = l.Position
		}
	}
	var resp struct {
		Item pLabel `json:"item"`
	}
	if err := p.do(kit.Request{Method: "POST", Path: "/api/boards/" + p.board + "/labels", Body: map[string]any{"position": max + 65536, "name": name, "color": "muddy-grey"}}, &resp); err != nil {
		return "", err
	}
	b.labels = append(b.labels, resp.Item)
	return resp.Item.ID, nil
}

// setLabels makes card id carry exactly want, given the label ids it has.
func (p *Provider) setLabels(id string, have []string, want []string) error {
	keep := map[string]bool{}
	for _, name := range want {
		lid, err := p.ensureLabel(name)
		if err != nil {
			return err
		}
		keep[lid] = true
		has := false
		for _, h := range have {
			has = has || h == lid
		}
		if !has {
			if err := p.do(kit.Request{Method: "POST", Path: "/api/cards/" + id + "/card-labels", Body: map[string]string{"labelId": lid}}, nil); err != nil {
				return err
			}
		}
	}
	for _, h := range have {
		if !keep[h] {
			if err := p.do(kit.Request{Method: "DELETE", Path: "/api/cards/" + id + "/card-labels/labelId:" + h}, nil); err != nil {
				var ae *tracker.AdapterError
				if !errors.As(err, &ae) || ae.Code != tracker.ErrCodeNotFound {
					return err
				}
			}
		}
	}
	return nil
}

// UpdateIssue patches title, description, labels, sdd refs, links and
// priority (the last three in the description's marker and sdd-prec line).
func (p *Provider) UpdateIssue(id string, in tracker.UpdateIssueInput) (tracker.Issue, error) {
	c, cls, snap, err := p.get(id)
	if err != nil {
		return tracker.Issue{}, err
	}
	desc, m, _ := tracker.DecodeMarker(c.body())
	desc, prec, _ := tracker.DecodePrec(desc)
	patch := map[string]any{}
	if in.Title != nil {
		patch["name"] = *in.Title
	}
	changed := false
	if in.Description != nil {
		desc, changed = *in.Description, true
	}
	is := tracker.Issue{Refs: m.Refs}
	if is.AddRefs(in.AddRefs) {
		changed = true
	}
	if prec.Apply(in) {
		changed = true
	}
	if changed {
		patch["description"] = tracker.EncodeMarker(tracker.EncodePrec(desc, prec), tracker.Marker{ClientRef: m.ClientRef, Refs: is.Refs})
	}
	if len(patch) > 0 {
		if err := p.do(kit.Request{Method: "PATCH", Path: "/api/cards/" + id, Body: patch}, nil); err != nil {
			return tracker.Issue{}, err
		}
	}
	if in.Labels != nil {
		var have []string
		for _, cl := range cls {
			if cl.CardID == id {
				have = append(have, cl.LabelID)
			}
		}
		if err := p.setLabels(id, have, in.Labels); err != nil {
			return tracker.Issue{}, err
		}
	}
	if in.SetAssignee != nil {
		if err := p.setAssignee(id, snap, *in.SetAssignee); err != nil {
			return tracker.Issue{}, err
		}
	}
	return p.GetIssue(id)
}

// setAssignee leaves the user the only member of the card, or with an empty
// id removes every member. A member already in place is not added again.
func (p *Provider) setAssignee(id string, b *boardSnap, user string) error {
	have, _ := b.assignees(id)
	for _, u := range have {
		if u == user {
			continue
		}
		path := "/api/cards/" + id + "/card-memberships/userId:" + url.PathEscape(u)
		if err := p.do(kit.Request{Method: "DELETE", Path: path}, nil); err != nil {
			return err
		}
	}
	if user == "" {
		return nil
	}
	for _, u := range have {
		if u == user {
			return nil
		}
	}
	return p.do(kit.Request{Method: "POST", Path: "/api/cards/" + id + "/card-memberships", Body: map[string]string{"userId": user}}, nil)
}

// TransitionIssue moves the card to the list for category, or to the list
// native names. Active and closed lists need a position; archive does not.
func (p *Provider) TransitionIssue(id, category, native string) (tracker.Issue, error) {
	c, _, b, err := p.get(id)
	if err != nil {
		return tracker.Issue{}, err
	}
	l, err := p.target(b, category, native)
	if err != nil {
		return tracker.Issue{}, err
	}
	if l.ID != c.ListID {
		patch := map[string]any{"listId": l.ID}
		if finite(l) {
			patch["position"] = endPosition(b, l)
		}
		if err := p.do(kit.Request{Method: "PATCH", Path: "/api/cards/" + id, Body: patch}, nil); err != nil {
			return tracker.Issue{}, err
		}
	}
	return p.GetIssue(id)
}

// Comment posts a card comment. It is not retried, so it never posts twice.
func (p *Provider) Comment(id, markdown, clientRef string) error {
	if strings.Trim(id, "0123456789") != "" || id == "" {
		return &tracker.AdapterError{Code: tracker.ErrCodeNotFound, Message: "issue " + id}
	}
	return p.do(kit.Request{Method: "POST", Path: "/api/cards/" + id + "/comments", Body: map[string]string{"text": markdown}}, nil)
}
