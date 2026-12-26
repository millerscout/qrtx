// Package fakeapi is an in-memory fake of the Kaneo 2.50.0 REST endpoints
// that qrtx-tracker-kaneo uses, for tests. It is written from Kaneo's route
// list and observed behaviour; no Kaneo code is copied.
package fakeapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

const (
	deferBytes   = 64 * 1024
	relatedLimit = 100
)

// Column is a board column. Its slug is the status of the tasks in it.
type Column struct {
	ID       string `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	IsFinal  bool   `json:"isFinal"`
}

// Task is one stored task.
type Task struct {
	ID          string `json:"id"`
	ProjectID   string `json:"projectId"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Priority    string `json:"priority"`
	CreatedAt   string `json:"createdAt"`
	// UserID is the assignee; the name comes from Server.Users.
	UserID       *string `json:"userId"`
	AssigneeID   *string `json:"assigneeId"`
	AssigneeName *string `json:"assigneeName"`
}

// Field is a project custom field.
type Field struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Position  int    `json:"position"`
}

// Value is a task's value of a custom field.
type Value struct {
	ID      string
	TaskID  string
	FieldID string
	Value   string
}

// Label is a task label.
type Label struct {
	ID          string `json:"id"`
	TaskID      string `json:"taskId"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
	Color       string `json:"color"`
}

// Relation joins two tasks. Type is blocks, related or subtask.
type Relation struct {
	ID     string `json:"id"`
	Source string `json:"sourceTaskId"`
	Target string `json:"targetTaskId"`
	Type   string `json:"relationType"`
	// CreatedAt rises with the relation's id; it leaves the task clock alone.
	CreatedAt string `json:"createdAt"`
}

// Workspace is a workspace the key can list.
type Workspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// Project is a project in the workspace list. The fake's own ProjectID is the
// first one.
type Project struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Archived    bool   `json:"-"`
	// ArchivedAt is what Kaneo answers for an archived project.
	ArchivedAt *string `json:"archivedAt"`
}

// AddWorkspace adds a workspace, with no project, unless it is already there.
func (s *Server) AddWorkspace(id, name string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.addWorkspace(id, name)
}

func (s *Server) addWorkspace(id, name string) {
	for _, w := range s.Workspaces {
		if w.ID == id {
			return
		}
	}
	s.Workspaces = append(s.Workspaces, &Workspace{ID: id, Name: name, Slug: strings.ToLower(name)})
}

// AddProject adds a project (and its workspace when new) to the lists
// GET /api/workspace and GET /api/project?workspaceId= serve.
func (s *Server) AddProject(workspaceID, workspaceName, id, name string, archived bool) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.addWorkspace(workspaceID, workspaceName)
	pr := &Project{ID: id, WorkspaceID: workspaceID, Name: name, Slug: strings.ToUpper(name[:3])}
	s.Projects = append(s.Projects, pr)
	if archived {
		s.archive(pr)
	}
}

// Archive archives project id.
func (s *Server) Archive(id string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if p := s.project(id); p != nil {
		s.archive(p)
	}
}

func (s *Server) archive(p *Project) {
	at := s.now()
	p.Archived, p.ArchivedAt = true, &at
}

func (s *Server) project(id string) *Project {
	for _, p := range s.Projects {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// Server is the fake. Lock Mu before touching fields while it serves.
type Server struct {
	*httptest.Server
	Mu          sync.Mutex
	ProjectID   string
	WorkspaceID string
	APIKey      string
	Columns     []*Column
	Tasks       []*Task
	Fields      []*Field
	Values      []*Value
	Labels      []*Label
	Relations   []*Relation
	Workspaces  []*Workspace
	Projects    []*Project
	// Users maps a user id to the name Kaneo shows; assigning an id it lacks
	// is refused with 400.
	Users map[string]string
	// Comments holds the posted comments per task id.
	Comments map[string][]string
	// Requests is "METHOD path?query" per request, refused ones included.
	Requests []string

	// Fault, when set, may answer a request itself; it returns true when it
	// did. It is called with Mu held.
	Fault func(w http.ResponseWriter, r *http.Request) bool
	// RateEvery answers every Nth request with 429. RetryAfter is the
	// seconds it asks for; FirstRetryAfter, when set, is used the first time.
	RateEvery       int
	RetryAfter      int
	FirstRetryAfter int
	rated           int
	// Forbidden, when set, answers writes with 403 naming this permission.
	Forbidden string
	// StallCreate makes the next task create store the task and then sleep
	// this long before answering.
	StallCreate time.Duration

	next  int
	clock time.Time
}

// New starts a fake with one project holding Kaneo's default columns.
// Requests need Authorization: Bearer apiKey.
func New(apiKey string) *Server {
	s := &Server{APIKey: apiKey, ProjectID: "proj1", WorkspaceID: "ws1", Comments: map[string][]string{}, RetryAfter: 1,
		clock: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}
	s.Workspaces = []*Workspace{{ID: "ws1", Name: "Acme", Slug: "acme"}}
	s.Projects = []*Project{{ID: "proj1", WorkspaceID: "ws1", Name: "fake", Slug: "FAK"}}
	s.AddColumn("to-do", "To Do", false)
	s.AddColumn("in-progress", "In Progress", false)
	s.AddColumn("in-review", "In Review", false)
	s.AddColumn("done", "Done", true)
	s.Server = httptest.NewServer(http.HandlerFunc(s.handle))
	return s
}

func (s *Server) id(prefix string) string { s.next++; return fmt.Sprintf("%s%06d", prefix, s.next) }

func (s *Server) now() string {
	s.clock = s.clock.Add(time.Second)
	return s.clock.Format("2006-01-02T15:04:05.000Z")
}

// AddColumn adds a column.
func (s *Server) AddColumn(slug, name string, final bool) *Column {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	c := &Column{ID: s.id("col"), Slug: slug, Name: name, Position: len(s.Columns), IsFinal: final}
	s.Columns = append(s.Columns, c)
	return c
}

// AddTask stores a task in the fake's project.
func (s *Server) AddTask(status, title, description string) *Task {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return s.addTask(s.ProjectID, status, title, description, "no-priority")
}

// AddForeignTask stores a task of another project.
func (s *Server) AddForeignTask(title string) *Task {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return s.addTask("other", "to-do", title, "", "no-priority")
}

func (s *Server) addTask(project, status, title, description, priority string) *Task {
	n := 1
	for _, t := range s.Tasks {
		if t.ProjectID == project && t.Number >= n {
			n = t.Number + 1
		}
	}
	t := &Task{ID: s.id("task"), ProjectID: project, Number: n, Title: title, Description: description, Status: status, Priority: priority, CreatedAt: s.now()}
	s.Tasks = append(s.Tasks, t)
	return t
}

// Task returns a copy of task id, or nil.
func (s *Server) Task(id string) *Task {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if t := s.task(id); t != nil {
		c := *t
		return &c
	}
	return nil
}

func (s *Server) task(id string) *Task {
	for _, t := range s.Tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// EditInEditor rewrites a description the way Kaneo's editor saves it: HTML
// comment lines are dropped and an empty paragraph is left at the end.
func (s *Server) EditInEditor(id string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	t := s.task(id)
	var keep []string
	for _, line := range strings.Split(t.Description, "\n") {
		if !strings.HasPrefix(line, "<!--") {
			keep = append(keep, line)
		}
	}
	t.Description = strings.TrimRight(strings.Join(keep, "\n"), "\n") + "\n\n\n\n&nbsp;"
}

// AddRelation stores a relation, as drawn in Kaneo's UI.
func (s *Server) AddRelation(source, target, typ string) *Relation {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	r := s.newRelation(source, target, typ)
	s.Relations = append(s.Relations, r)
	return r
}

func (s *Server) newRelation(source, target, typ string) *Relation {
	id := s.id("rel")
	at := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC).Add(time.Duration(s.next) * time.Second)
	return &Relation{ID: id, Source: source, Target: target, Type: typ, CreatedAt: at.Format(time.RFC3339Nano)}
}

// RequestLog returns a copy of the requests seen.
func (s *Server) RequestLog() []string {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return append([]string(nil), s.Requests...)
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]any{"message": msg})
}

var priorities = map[string]bool{"no-priority": true, "low": true, "medium": true, "high": true, "urgent": true}

func (s *Server) validStatus(status string) bool {
	if status == "planned" || status == "archived" {
		return true
	}
	for _, c := range s.Columns {
		if c.Slug == status {
			return true
		}
	}
	return false
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	var body map[string]json.RawMessage
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	str := func(k string) (string, bool) {
		var v string
		raw, ok := body[k]
		if !ok || json.Unmarshal(raw, &v) != nil {
			return "", false
		}
		return v, true
	}
	stall := time.Duration(0)
	defer func() {
		if stall > 0 {
			time.Sleep(stall)
		}
	}()
	// The response is buffered by net/http until the handler returns, so a
	// stall (run after unlock) delays it.
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Requests = append(s.Requests, r.Method+" "+r.URL.RequestURI())
	if r.Header.Get("Authorization") != "Bearer "+s.APIKey {
		fail(w, 401, "Unauthorized")
		return
	}
	if s.RateEvery > 0 && len(s.Requests)%s.RateEvery == 0 {
		wait := s.RetryAfter
		if s.rated == 0 && s.FirstRetryAfter > 0 {
			wait = s.FirstRetryAfter
		}
		s.rated++
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		fail(w, 429, "Rate limit exceeded")
		return
	}
	if s.Fault != nil && s.Fault(w, r) {
		return
	}
	if s.Forbidden != "" && r.Method != http.MethodGet {
		reply(w, 403, map[string]any{"message": "Insufficient permissions", "missingPermissions": []string{s.Forbidden}})
		return
	}
	seg := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/"), "/"), "/")
	route := r.Method + " " + seg[0]
	switch {
	case route == "GET workspace" && len(seg) == 1:
		reply(w, 200, s.Workspaces)
	case route == "GET project" && len(seg) == 1:
		ws := r.URL.Query().Get("workspaceId")
		out := []*Project{}
		for _, p := range s.Projects {
			if p.WorkspaceID == ws && (!p.Archived || r.URL.Query().Get("includeArchived") == "true") {
				out = append(out, p)
			}
		}
		reply(w, 200, out)
	case route == "GET project" && len(seg) == 2:
		p := s.project(seg[1])
		if p == nil {
			fail(w, 404, "Project not found")
			return
		}
		reply(w, 200, p)
	case route == "POST project" && len(seg) == 1:
		name, ok1 := str("name")
		ws, ok2 := str("workspaceId")
		slug, ok3 := str("slug")
		_, ok4 := str("icon")
		if !ok1 || !ok2 || !ok3 || !ok4 {
			fail(w, 400, "invalid project")
			return
		}
		for _, p := range s.Projects {
			if p.WorkspaceID == ws && strings.EqualFold(p.Slug, slug) {
				reply(w, 409, map[string]any{"message": "This workspace already has a project using the key \"" + slug + "\"", "code": "CONFLICT"})
				return
			}
		}
		p := &Project{ID: s.id("proj"), WorkspaceID: ws, Name: name, Slug: slug}
		s.Projects = append(s.Projects, p)
		reply(w, 200, p)
	case route == "GET column" && len(seg) == 2 && seg[1] == s.ProjectID:
		reply(w, 200, s.Columns)
	case route == "GET task" && len(seg) == 3 && seg[1] == "tasks" && seg[2] == s.ProjectID:
		s.list(w, r)
	case route == "POST task" && len(seg) == 2 && seg[1] == s.ProjectID:
		title, ok1 := str("title")
		desc, ok2 := str("description")
		prio, ok3 := str("priority")
		status, ok4 := str("status")
		if !ok1 || !ok2 || !ok3 || !ok4 || !priorities[prio] || !s.validStatus(status) {
			fail(w, 400, "invalid task")
			return
		}
		var custom []struct{ FieldID, Value string }
		_ = json.Unmarshal(body["customFields"], &custom)
		for _, c := range custom {
			if s.field(c.FieldID) == nil {
				fail(w, 400, "unknown custom field")
				return
			}
		}
		t := s.addTask(s.ProjectID, status, title, desc, prio)
		for _, c := range custom {
			s.setValue(t.ID, c.FieldID, c.Value)
		}
		stall, s.StallCreate = s.StallCreate, 0
		reply(w, 200, t)
	case route == "GET task" && len(seg) == 2:
		t := s.task(seg[1])
		if t == nil {
			fail(w, 404, "Task not found")
			return
		}
		out := map[string]any{"workspaceId": s.WorkspaceID}
		raw, _ := json.Marshal(t)
		_ = json.Unmarshal(raw, &out)
		reply(w, 200, out)
	case route == "PUT task" && len(seg) == 3 && seg[1] == "assignee":
		t := s.task(seg[2])
		if t == nil {
			fail(w, 404, "Task not found")
			return
		}
		var user *string
		if raw, ok := body["userId"]; !ok || json.Unmarshal(raw, &user) != nil {
			fail(w, 400, "missing userId")
			return
		}
		t.UserID, t.AssigneeID, t.AssigneeName = nil, nil, nil
		if user != nil {
			name, known := s.Users[*user]
			if !known {
				fail(w, 400, "unknown user")
				return
			}
			id := *user
			t.UserID, t.AssigneeID, t.AssigneeName = &id, &id, &name
		}
		reply(w, 200, t)
	case route == "PUT task" && len(seg) == 3:
		t := s.task(seg[2])
		if t == nil {
			fail(w, 404, "Task not found")
			return
		}
		v, ok := str(seg[1])
		switch {
		case !ok:
			fail(w, 400, "missing "+seg[1])
			return
		case seg[1] == "title":
			t.Title = v
		case seg[1] == "description":
			t.Description = v
		case seg[1] == "priority" && priorities[v]:
			t.Priority = v
		case seg[1] == "status" && s.validStatus(v):
			t.Status = v
		default:
			fail(w, 400, "invalid "+seg[1])
			return
		}
		reply(w, 200, t)
	case route == "GET custom-field" && len(seg) == 3 && seg[1] == "project":
		out := []*Field{}
		for _, f := range s.Fields {
			if f.ProjectID == seg[2] {
				out = append(out, f)
			}
		}
		reply(w, 200, out)
	case route == "GET custom-field" && len(seg) == 4 && seg[1] == "project" && seg[3] == "values":
		reply(w, 200, s.values(func(v *Value) bool { t := s.task(v.TaskID); return t != nil && t.ProjectID == seg[2] }))
	case route == "GET custom-field" && len(seg) == 3 && seg[1] == "task":
		reply(w, 200, s.values(func(v *Value) bool { return v.TaskID == seg[2] }))
	case route == "POST custom-field" && len(seg) == 1:
		project, _ := str("projectId")
		name, _ := str("name")
		typ, _ := str("type")
		if project != s.ProjectID || name == "" || typ != "text" {
			fail(w, 400, "invalid custom field")
			return
		}
		f := &Field{ID: s.id("field"), ProjectID: project, Name: name, Type: typ, Position: len(s.Fields) + 1}
		s.Fields = append(s.Fields, f)
		reply(w, 200, f)
	case route == "PUT custom-field" && len(seg) == 2 && seg[1] == "value":
		task, _ := str("taskId")
		field, _ := str("fieldId")
		value, ok := str("value")
		if s.task(task) == nil || s.field(field) == nil || !ok {
			fail(w, 404, "Custom field not found")
			return
		}
		s.setValue(task, field, value)
		reply(w, 200, map[string]any{"taskId": task, "fieldId": field})
	case route == "GET task-relation" && len(seg) == 3 && seg[1] == "project":
		in := func(id string) bool { t := s.task(id); return t != nil && t.ProjectID == seg[2] }
		out := []*Relation{}
		for _, rel := range s.Relations {
			if in(rel.Source) && in(rel.Target) {
				out = append(out, rel)
			}
		}
		reply(w, 200, out)
	case route == "POST task-relation" && len(seg) == 1:
		source, _ := str("sourceTaskId")
		target, _ := str("targetTaskId")
		typ, _ := str("relationType")
		switch {
		case source == target || typ != "blocks" && typ != "related" && typ != "subtask":
			fail(w, 400, "invalid relation")
			return
		case s.task(source) == nil || s.task(target) == nil:
			fail(w, 404, "Task not found")
			return
		}
		for _, rel := range s.Relations {
			if rel.Type == typ && (rel.Source == source && rel.Target == target || rel.Source == target && rel.Target == source) {
				fail(w, 409, "This relation already exists")
				return
			}
		}
		rel := s.newRelation(source, target, typ)
		s.Relations = append(s.Relations, rel)
		reply(w, 200, rel)
	case route == "DELETE task-relation" && len(seg) == 2:
		for i, rel := range s.Relations {
			if rel.ID == seg[1] {
				s.Relations = append(s.Relations[:i], s.Relations[i+1:]...)
				reply(w, 200, rel)
				return
			}
		}
		fail(w, 404, "Task relation not found")
	case route == "GET label" && len(seg) == 3 && seg[1] == "workspace":
		out := []*Label{}
		for _, l := range s.Labels {
			if l.WorkspaceID == seg[2] {
				out = append(out, l)
			}
		}
		reply(w, 200, out)
	case route == "GET label" && len(seg) == 3 && seg[1] == "task":
		out := []*Label{}
		// Kaneo gives these in no particular order: newest first here.
		for i := len(s.Labels) - 1; i >= 0; i-- {
			if s.Labels[i].TaskID == seg[2] {
				out = append(out, s.Labels[i])
			}
		}
		reply(w, 200, out)
	case route == "POST label" && len(seg) == 1:
		name, _ := str("name")
		color, _ := str("color")
		ws, _ := str("workspaceId")
		task, _ := str("taskId")
		if name == "" || color == "" || ws != s.WorkspaceID || task != "" && s.task(task) == nil {
			fail(w, 400, "invalid label")
			return
		}
		for _, l := range s.Labels {
			if l.TaskID == task && l.Name == name {
				reply(w, 200, l)
				return
			}
		}
		l := &Label{ID: s.id("label"), TaskID: task, WorkspaceID: ws, Name: name, Color: color}
		s.Labels = append(s.Labels, l)
		reply(w, 200, l)
	case route == "DELETE label" && len(seg) == 3 && seg[2] == "task":
		for i, l := range s.Labels {
			if l.ID == seg[1] {
				s.Labels = append(s.Labels[:i], s.Labels[i+1:]...)
				reply(w, 200, l)
				return
			}
		}
		fail(w, 404, "Label not found")
	case route == "POST comment" && len(seg) == 2:
		content, _ := str("content")
		if n := len(utf16.Encode([]rune(content))); s.task(seg[1]) == nil || n < 1 || n > 10000 {
			fail(w, 400, "content: Too big or empty")
			return
		}
		s.Comments[seg[1]] = append(s.Comments[seg[1]], content)
		reply(w, 200, map[string]any{"id": s.id("comment")})
	default:
		fail(w, 404, "Not found")
	}
}

func (s *Server) field(id string) *Field {
	for _, f := range s.Fields {
		if f.ID == id {
			return f
		}
	}
	return nil
}

func (s *Server) setValue(task, field, value string) {
	value = strings.TrimSpace(value)
	for _, v := range s.Values {
		if v.TaskID == task && v.FieldID == field {
			v.Value = value
			return
		}
	}
	s.Values = append(s.Values, &Value{ID: s.id("value"), TaskID: task, FieldID: field, Value: value})
}

func (s *Server) values(keep func(*Value) bool) []map[string]any {
	out := []map[string]any{}
	for _, v := range s.Values {
		f := s.field(v.FieldID)
		if f != nil && keep(v) {
			out = append(out, map[string]any{"id": v.ID, "taskId": v.TaskID, "fieldId": v.FieldID, "value": v.Value,
				"fieldName": f.Name, "fieldPosition": f.Position, "fieldType": f.Type})
		}
	}
	return out
}

func atoi(v string, def int) int {
	if n, err := strconv.Atoi(v); err == nil && n > 0 {
		return n
	}
	return def
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := atoi(q.Get("limit"), 50)
	if limit > 100 {
		fail(w, 400, "limit")
		return
	}
	page, related := atoi(q.Get("page"), 1), atoi(q.Get("relatedPage"), 1)
	var all []*Task
	for _, t := range s.Tasks {
		if t.ProjectID == s.ProjectID {
			all = append(all, t)
		}
	}
	desc := q.Get("sortOrder") == "desc"
	sort.Slice(all, func(i, j int) bool { return (all[i].Number < all[j].Number) != desc })
	total := len(all)
	from, to := (page-1)*limit, page*limit
	if from > total {
		from = total
	}
	if to > total {
		to = total
	}
	shown := all[from:to]
	ids := map[string]bool{}
	for _, t := range shown {
		ids[t.ID] = true
	}
	var labels []*Label
	for _, l := range s.Labels {
		if ids[l.TaskID] {
			labels = append(labels, l)
		}
	}
	sort.Slice(labels, func(i, j int) bool { return labels[i].ID < labels[j].ID })
	labelTotal := len(labels)
	lf, lt := (related-1)*relatedLimit, related*relatedLimit
	if lf > labelTotal {
		lf = labelTotal
	}
	if lt > labelTotal {
		lt = labelTotal
	}
	labels = labels[lf:lt]
	view := func(status string) []map[string]any {
		out := []map[string]any{}
		for _, t := range shown {
			if t.Status != status {
				continue
			}
			m := map[string]any{}
			raw, _ := json.Marshal(t)
			_ = json.Unmarshal(raw, &m)
			m["descriptionDeferred"] = len(t.Description) > deferBytes
			if len(t.Description) > deferBytes {
				m["description"] = nil
			}
			tl := []*Label{}
			for _, l := range labels {
				if l.TaskID == t.ID {
					tl = append(tl, l)
				}
			}
			m["labels"] = tl
			out = append(out, m)
		}
		return out
	}
	cols := []map[string]any{}
	for _, c := range s.Columns {
		cols = append(cols, map[string]any{"id": c.Slug, "slug": c.Slug, "name": c.Name, "position": c.Position, "isFinal": c.IsFinal, "tasks": view(c.Slug)})
	}
	pages := func(n, size int) int {
		if n == 0 {
			return 1
		}
		return (n + size - 1) / size
	}
	reply(w, 200, map[string]any{
		"data": map[string]any{"id": s.ProjectID, "workspaceId": s.WorkspaceID, "columns": cols,
			"plannedTasks": view("planned"), "archivedTasks": view("archived")},
		"pagination": map[string]any{"total": total, "page": page, "pageSize": limit, "totalPages": pages(total, limit),
			"relatedPage": related, "relatedTotalPages": pages(labelTotal, relatedLimit)},
	})
}
