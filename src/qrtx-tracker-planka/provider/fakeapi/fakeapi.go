// Package fakeapi is an in-memory fake of the Planka v2.3.1 REST endpoints
// that qrtx-tracker-planka uses, for tests. It is written from Planka's route
// list and observed behaviour; no Planka code is copied.
package fakeapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// PageSize is how many cards GET /api/lists/:id/cards returns at most.
const PageSize = 50

// List is one board list. Type is active, closed, archive or trash. Archive
// and trash lists have no name (null), as Planka creates them.
type List struct {
	ID       string   `json:"id"`
	BoardID  string   `json:"boardId"`
	Type     string   `json:"type"`
	Position *float64 `json:"position"`
	Name     *string  `json:"name"`
}

// Card is one stored card.
type Card struct {
	ID            string   `json:"id"`
	BoardID       string   `json:"boardId"`
	ListID        string   `json:"listId"`
	Type          string   `json:"type"`
	Position      *float64 `json:"position"`
	Name          string   `json:"name"`
	Description   *string  `json:"description"`
	IsClosed      bool     `json:"isClosed"`
	ListChangedAt string   `json:"listChangedAt"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     *string  `json:"updatedAt"`
	Comments      []string `json:"-"`
}

// Label is a board label.
type Label struct {
	ID       string  `json:"id"`
	BoardID  string  `json:"boardId"`
	Position float64 `json:"position"`
	Name     string  `json:"name"`
	Color    string  `json:"color"`
}

// CardLabel links a card and a label.
type CardLabel struct {
	ID      string `json:"id"`
	CardID  string `json:"cardId"`
	LabelID string `json:"labelId"`
}

// User is a Planka user.
type User struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
}

// CardMembership puts a user on a card.
type CardMembership struct {
	ID     string `json:"id"`
	CardID string `json:"cardId"`
	UserID string `json:"userId"`
}

// Project is a Planka project: it holds boards.
type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Board is a board the key can see, in a project. Role is the key's user's
// membership on it ("editor", "viewer") or "" for none, as an admin sees a
// shared project's boards.
type Board struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Name      string `json:"name"`
	Role      string `json:"-"`
}

type boardMembership struct {
	BoardID string `json:"boardId"`
	Role    string `json:"role"`
}

// Server is the fake. Lock Mu before touching fields while it serves.
type Server struct {
	*httptest.Server
	Mu      sync.Mutex
	BoardID string
	// Projects and Boards are what GET /api/projects answers. New adds the
	// project "Acme" with the served board as "Main", the key's user an editor.
	Projects   []*Project
	Boards     []*Board
	APIKey     string
	Lists      []*List
	Cards      []*Card
	Labels     []*Label
	CardLabels []*CardLabel
	Users      []*User
	Members    []*CardMembership
	// Requests is "METHOD path?query" per request.
	Requests []string
	// Keys is the X-Api-Key and Authorization headers seen, per request.
	Keys []string
	// StallCreate makes the next card create store the card and then sleep
	// this long before answering.
	StallCreate time.Duration
	nextID      int64
	clock       time.Time
}

// New starts a fake serving one board with an archive and a trash list, as
// Planka creates a board. Requests need X-Api-Key: apiKey.
func New(apiKey string) *Server {
	s := &Server{APIKey: apiKey, nextID: 1357158568008091000, clock: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}
	s.BoardID = s.id()
	s.Lists = append(s.Lists, &List{ID: s.id(), BoardID: s.BoardID, Type: "archive"}, &List{ID: s.id(), BoardID: s.BoardID, Type: "trash"})
	acme := s.AddProject("Acme")
	s.Boards = append(s.Boards, &Board{ID: s.BoardID, ProjectID: acme.ID, Name: "Main", Role: "editor"})
	s.Server = httptest.NewServer(http.HandlerFunc(s.handle))
	return s
}

// AddProject adds a project to the GET /api/projects answer.
func (s *Server) AddProject(name string) *Project {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	pr := &Project{ID: s.id(), Name: name}
	s.Projects = append(s.Projects, pr)
	return pr
}

// AddBoard adds a board the key can see to the project, with the key's role on
// it ("editor", "viewer" or "" for no membership), and returns its id.
func (s *Server) AddBoard(project *Project, name, role string) string {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	id := s.id()
	s.Boards = append(s.Boards, &Board{ID: id, ProjectID: project.ID, Name: name, Role: role})
	return id
}

// AddBoardID is AddBoard with a chosen id, for ids that are not digits.
func (s *Server) AddBoardID(project *Project, id, name, role string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Boards = append(s.Boards, &Board{ID: id, ProjectID: project.ID, Name: name, Role: role})
}

// RequestLog returns "METHOD path?query" for every request so far.
func (s *Server) RequestLog() []string {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return append([]string(nil), s.Requests...)
}

func (s *Server) id() string { s.nextID++; return strconv.FormatInt(s.nextID, 10) }

func (s *Server) now() string {
	s.clock = s.clock.Add(time.Second)
	return s.clock.Format("2006-01-02T15:04:05.000Z")
}

// AddList adds a list of type active or closed and returns it.
func (s *Server) AddList(typ, name string) *List {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	pos := float64(65536 * (len(s.Lists) + 1))
	l := &List{ID: s.id(), BoardID: s.BoardID, Type: typ, Position: &pos, Name: &name}
	s.Lists = append(s.Lists, l)
	return l
}

// ListOfType returns the board's first list of typ (archive, trash...).
func (s *Server) ListOfType(typ string) *List {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	for _, l := range s.Lists {
		if l.Type == typ {
			return l
		}
	}
	return nil
}

// AddCard stores a card in list and returns it.
func (s *Server) AddCard(listID, name, description string) *Card {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return s.addCard(listID, name, description)
}

func (s *Server) addCard(listID, name, description string) *Card {
	now := s.now()
	c := &Card{ID: s.id(), BoardID: s.BoardID, ListID: listID, Type: "project", Name: name, Description: &description, ListChangedAt: now, CreatedAt: now}
	if l := s.list(listID); l != nil && l.Type != "archive" && l.Type != "trash" {
		pos := 65536.0
		c.Position = &pos
		c.IsClosed = l.Type == "closed"
	}
	s.Cards = append(s.Cards, c)
	return c
}

// CountCards returns the number of stored cards.
func (s *Server) CountCards() int {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return len(s.Cards)
}

// Card returns the card with id, or nil.
func (s *Server) Card(id string) *Card {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return s.card(id)
}

func (s *Server) card(id string) *Card {
	for _, c := range s.Cards {
		if c.ID == id {
			return c
		}
	}
	return nil
}

func (s *Server) list(id string) *List {
	for _, l := range s.Lists {
		if l.ID == id {
			return l
		}
	}
	return nil
}

func finite(l *List) bool { return l.Type == "active" || l.Type == "closed" }

func encode(v any) []byte {
	var b bytes.Buffer
	_ = json.NewEncoder(&b).Encode(v)
	return b.Bytes()
}

func write(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func failure(code, msg string) map[string]string {
	return map[string]string{"code": code, "message": msg}
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	write(w, status, encode(failure(code, msg)))
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	s.Mu.Lock()
	s.Requests = append(s.Requests, r.Method+" "+r.URL.RequestURI())
	s.Keys = append(s.Keys, "x-api-key="+r.Header.Get("X-Api-Key")+" authorization="+r.Header.Get("Authorization"))
	if r.Header.Get("X-Api-Key") != s.APIKey {
		s.Mu.Unlock()
		fail(w, http.StatusUnauthorized, "E_UNAUTHORIZED", "Access token is missing, invalid or expired")
		return
	}
	var body map[string]any
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if r.Method == http.MethodGet && len(parts) == 2 && parts[0] == "api" && parts[1] == "projects" {
		// Planka v2.3.1 GET /api/projects: the visible projects, with their
		// boards and the current user's memberships on them.
		var boards []*Board
		var members []boardMembership
		for _, b := range s.Boards {
			boards = append(boards, b)
			if b.Role != "" {
				members = append(members, boardMembership{BoardID: b.ID, Role: b.Role})
			}
		}
		res := encode(map[string]any{"items": nonNil(s.Projects), "included": map[string]any{
			"boards": nonNil(boards), "boardMemberships": nonNil(members),
		}})
		s.Mu.Unlock()
		write(w, http.StatusOK, res)
		return
	}
	if len(parts) < 3 || parts[0] != "api" {
		s.Mu.Unlock()
		fail(w, http.StatusNotFound, "E_NOT_FOUND", "no route")
		return
	}
	route := r.Method + " " + parts[1]
	if len(parts) > 3 {
		route += "/:id/" + parts[3]
	}
	id := parts[2]
	stall := time.Duration(0)
	status, out := s.route(route, id, parts, r, body, &stall)
	if status >= 400 {
		msg, _ := out.(string)
		out = failure("E_FAIL", msg)
	}
	// out points at stored objects, so it is encoded before another request
	// can change them.
	res := encode(out)
	s.Mu.Unlock()
	if stall > 0 {
		time.Sleep(stall)
	}
	write(w, status, res)
}

func (s *Server) route(route, id string, parts []string, r *http.Request, body map[string]any, stall *time.Duration) (int, any) {
	switch route {
	case "GET boards":
		// Every board the fake lists answers with the same lists and cards, so
		// a setup that picked any of them can run its read-only check.
		known := id == s.BoardID
		for _, b := range s.Boards {
			known = known || b.ID == id
		}
		if !known {
			return 404, "Board not found"
		}
		var lists []*List
		var cards []*Card
		for _, l := range s.Lists {
			lists = append(lists, l)
		}
		for _, c := range s.Cards {
			if l := s.list(c.ListID); l != nil && finite(l) {
				cards = append(cards, c)
			}
		}
		return 200, map[string]any{"item": map[string]string{"id": s.BoardID}, "included": map[string]any{
			"lists": lists, "cards": nonNil(cards), "labels": nonNil(s.Labels), "cardLabels": s.cardLabelsOf(cards),
			"users": nonNil(s.Users), "cardMemberships": s.membersOf(cards),
		}}
	case "GET lists/:id/cards":
		l := s.list(id)
		if l == nil {
			return 404, "List not found"
		}
		var cards []*Card
		for _, c := range s.Cards {
			if c.ListID == id {
				cards = append(cards, c)
			}
		}
		sort.Slice(cards, func(i, j int) bool {
			if cards[i].ListChangedAt != cards[j].ListChangedAt {
				return cards[i].ListChangedAt > cards[j].ListChangedAt
			}
			return cards[i].ID > cards[j].ID
		})
		q := r.URL.Query()
		if at, bid := q.Get("before[listChangedAt]"), q.Get("before[id]"); at != "" || bid != "" {
			if at == "" || bid == "" {
				return 400, "before needs listChangedAt and id"
			}
			var rest []*Card
			for _, c := range cards {
				if c.ListChangedAt < at || (c.ListChangedAt == at && idLess(c.ID, bid)) {
					rest = append(rest, c)
				}
			}
			cards = rest
		}
		if len(cards) > PageSize {
			cards = cards[:PageSize]
		}
		return 200, map[string]any{"items": nonNil(cards), "included": map[string]any{"cardLabels": s.cardLabelsOf(cards), "cardMemberships": s.membersOf(cards), "users": nonNil(s.Users)}}
	case "POST lists/:id/cards":
		l := s.list(id)
		if l == nil {
			return 404, "List not found"
		}
		typ, _ := body["type"].(string)
		if typ != "project" && typ != "story" {
			return 400, "type is required"
		}
		if _, ok := body["position"].(float64); !ok && finite(l) {
			return 422, "positionMustBeInValues"
		}
		name, _ := body["name"].(string)
		desc, _ := body["description"].(string)
		c := s.addCard(id, name, desc)
		*stall = s.StallCreate
		s.StallCreate = 0
		return 200, map[string]any{"item": c}
	case "GET cards":
		c := s.card(id)
		if c == nil {
			return 404, "Card not found"
		}
		return 200, map[string]any{"item": c, "included": map[string]any{"cardLabels": s.cardLabelsOf([]*Card{c}), "cardMemberships": s.membersOf([]*Card{c}), "users": nonNil(s.Users)}}
	case "PATCH cards":
		c := s.card(id)
		if c == nil {
			return 404, "Card not found"
		}
		if v, ok := body["listId"].(string); ok && v != c.ListID {
			l := s.list(v)
			if l == nil {
				return 404, "List not found"
			}
			if _, ok := body["position"].(float64); !ok && finite(l) {
				return 422, "positionMustBeInValues"
			}
			c.ListID, c.ListChangedAt = v, s.now()
			c.IsClosed = l.Type == "closed"
			if finite(l) {
				pos := body["position"].(float64)
				c.Position = &pos
			} else {
				c.Position = nil
			}
		}
		if v, ok := body["name"].(string); ok {
			c.Name = v
		}
		if v, ok := body["description"].(string); ok {
			c.Description = &v
		}
		now := s.now()
		c.UpdatedAt = &now
		return 200, map[string]any{"item": c}
	case "POST boards/:id/labels":
		if id != s.BoardID {
			return 404, "Board not found"
		}
		name, _ := body["name"].(string)
		color, _ := body["color"].(string)
		pos, ok := body["position"].(float64)
		if !ok || color == "" {
			return 400, "position and color are required"
		}
		lb := &Label{ID: s.id(), BoardID: id, Position: pos, Name: name, Color: color}
		s.Labels = append(s.Labels, lb)
		return 200, map[string]any{"item": lb}
	case "POST cards/:id/card-labels":
		if s.card(id) == nil {
			return 404, "Card not found"
		}
		lid, _ := body["labelId"].(string)
		for _, cl := range s.CardLabels {
			if cl.CardID == id && cl.LabelID == lid {
				return 409, "labelAlreadyInCard"
			}
		}
		cl := &CardLabel{ID: s.id(), CardID: id, LabelID: lid}
		s.CardLabels = append(s.CardLabels, cl)
		return 200, map[string]any{"item": cl}
	case "DELETE cards/:id/card-labels":
		lid := strings.TrimPrefix(strings.Join(parts[4:], "/"), "labelId:")
		for i, cl := range s.CardLabels {
			if cl.CardID == id && cl.LabelID == lid {
				s.CardLabels = append(s.CardLabels[:i], s.CardLabels[i+1:]...)
				return 200, map[string]any{"item": cl}
			}
		}
		return 404, "Label not in card"
	case "POST cards/:id/card-memberships":
		if s.card(id) == nil {
			return 404, "Card not found"
		}
		uid, _ := body["userId"].(string)
		if s.user(uid) == nil {
			return 404, "User not found"
		}
		for _, m := range s.Members {
			if m.CardID == id && m.UserID == uid {
				return 409, "userAlreadyCardMember"
			}
		}
		m := &CardMembership{ID: s.id(), CardID: id, UserID: uid}
		s.Members = append(s.Members, m)
		return 200, map[string]any{"item": m}
	case "DELETE cards/:id/card-memberships":
		uid := strings.TrimPrefix(strings.Join(parts[4:], "/"), "userId:")
		for i, m := range s.Members {
			if m.CardID == id && m.UserID == uid {
				s.Members = append(s.Members[:i], s.Members[i+1:]...)
				return 200, map[string]any{"item": m}
			}
		}
		return 404, "User not in card"
	case "POST cards/:id/comments":
		c := s.card(id)
		if c == nil {
			return 404, "Card not found"
		}
		text, _ := body["text"].(string)
		c.Comments = append(c.Comments, text)
		return 200, map[string]any{"item": map[string]string{"id": s.id(), "cardId": id, "text": text}}
	}
	return 404, fmt.Sprintf("no route %s", route)
}

// idLess compares snowflake ids numerically.
func idLess(a, b string) bool {
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

func (s *Server) cardLabelsOf(cards []*Card) []*CardLabel {
	out := []*CardLabel{}
	for _, cl := range s.CardLabels {
		for _, c := range cards {
			if cl.CardID == c.ID {
				out = append(out, cl)
			}
		}
	}
	return out
}

func (s *Server) membersOf(cards []*Card) []*CardMembership {
	out := []*CardMembership{}
	for _, m := range s.Members {
		for _, c := range cards {
			if m.CardID == c.ID {
				out = append(out, m)
			}
		}
	}
	return out
}

func (s *Server) user(id string) *User {
	for _, u := range s.Users {
		if u.ID == id {
			return u
		}
	}
	return nil
}

// AddUser stores a user and returns it.
func (s *Server) AddUser(name string) *User {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	u := &User{ID: s.id(), Name: name, Username: strings.ToLower(name)}
	s.Users = append(s.Users, u)
	return u
}

// Assign puts a user on a card.
func (s *Server) Assign(cardID, userID string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Members = append(s.Members, &CardMembership{ID: s.id(), CardID: cardID, UserID: userID})
}

func nonNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}
