// Package kaneo is the qrtx tracker provider for Kaneo projects (REST API,
// API-key auth), tested against Kaneo 2.50.0. It is served as the
// qrtx-tracker-kaneo plugin. One project holds one repo's issues; a task's
// status (a column, planned or archived) is the issue's status.
//
// qrtx's client ref, change refs and links live in a text custom field named
// qrtx, because Kaneo's editor drops HTML comments from descriptions.
package kaneo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// Columns names the column slugs qrtx moves tasks to.
type Columns struct {
	Unstarted string   `json:"unstarted"`
	Started   []string `json:"started"`
	Completed string   `json:"completed"`
}

// Config is .sdd.yaml tracker.config for backend kaneo.
type Config struct {
	URL     string `json:"url"`
	Project string `json:"project"`
	// Workspace, when set, is the credential scope in place of the project,
	// and the project must belong to it.
	Workspace string  `json:"workspace"`
	Columns   Columns `json:"columns"`
}

// pageSize is the most tasks Kaneo lists per page.
const pageSize = 100

// Provider implements kit.Provider for a Kaneo project.
type Provider struct {
	// PageSize overrides the list page size (tests only).
	PageSize int

	cfg      Config
	client   *kit.Client
	deadline time.Time
	denied   *permissionTransport
	// project is the configured project once read.
	project *kProject
}

// permissionTransport keeps the missingPermissions of a 403, which kit's
// error message leaves out. They are kept per method and path, so reads sent
// together never read or clear each other's.
type permissionTransport struct {
	next    http.RoundTripper
	mu      sync.Mutex
	missing map[string][]string
}

// keep stores the permissions for the call that started r, redirects included.
func (t *permissionTransport) keep(r *http.Request, missing []string) {
	for r.Response != nil && r.Response.Request != nil {
		r = r.Response.Request
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.missing == nil {
		t.missing = map[string][]string{}
	}
	t.missing[r.Method+" "+r.URL.Path] = missing
}

func (t *permissionTransport) of(method, path string) []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.missing[method+" "+path]
}

func (t *permissionTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	t.keep(r, nil)
	resp, err := t.next.RoundTrip(r)
	if err != nil || resp.StatusCode != http.StatusForbidden {
		return resp, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	var m struct {
		Missing []string `json:"missingPermissions"`
	}
	_ = json.Unmarshal(body, &m)
	t.keep(r, m.Missing)
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return resp, nil
}

func invalid(msg string) error {
	return &tracker.AdapterError{Code: tracker.ErrCodeInvalid, Message: msg}
}

func notFound(msg string) error {
	return &tracker.AdapterError{Code: tracker.ErrCodeNotFound, Message: msg}
}

// validID reports whether id can be a Kaneo id (safe as one path segment).
func validID(id string) bool {
	return id != "" && strings.Trim(id, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") == ""
}

// Init reads config and resolves the API key bound to the url's host:port for
// the project.
func (p *Provider) Init(raw json.RawMessage) error {
	var c Config
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &c); err != nil {
			return invalid("tracker.config: " + err.Error())
		}
	}
	if c.URL == "" {
		return invalid("tracker.config.url is required (for example http://localhost:5173)")
	}
	// An empty project is allowed here so list_places can run before one is
	// chosen; Ready refuses it for every other op.
	if c.Project != "" && !validID(c.Project) {
		return invalid(fmt.Sprintf("tracker.config.project %q must be a Kaneo project id", c.Project))
	}
	if c.Workspace != "" && !validID(c.Workspace) {
		return invalid(fmt.Sprintf("tracker.config.workspace %q must be a Kaneo workspace id", c.Workspace))
	}
	if c.Columns.Unstarted == "" {
		c.Columns.Unstarted = "to-do"
	}
	if len(c.Columns.Started) == 0 {
		c.Columns.Started = []string{"in-progress", "in-review"}
	}
	p.cfg, p.deadline = c, kit.Deadline()
	if c.Workspace != "" {
		return p.openClient(c.Workspace)
	}
	if c.Project == "" {
		// No project yet: no credential is resolved for one. Ready refuses
		// every op but list_places and ensure_place, which open their own.
		return nil
	}
	return p.openClient(c.Project)
}

// openClient builds the HTTP client whose credential is checked against scope.
func (p *Provider) openClient(scope string) error {
	client, err := kit.NewClient(p.cfg.URL, scope, "qrtx-tracker-kaneo", kit.BearerAuth)
	if err != nil {
		return err
	}
	p.denied = &permissionTransport{next: http.DefaultTransport}
	client.SetHTTPTransport(p.denied)
	p.client = client
	return nil
}

// Ready refuses every op that needs a project when the config has none.
func (p *Provider) Ready() error {
	if !validID(p.cfg.Project) {
		return invalid(fmt.Sprintf("tracker.config.project %q must be a Kaneo project id", p.cfg.Project))
	}
	return p.checkWorkspace()
}

// kProject is what a project read says about where the project sits.
type kProject struct {
	WorkspaceID string  `json:"workspaceId"`
	Name        string  `json:"name"`
	ArchivedAt  *string `json:"archivedAt"`
}

func (p *Provider) readProject() (kProject, error) {
	if p.project != nil {
		return *p.project, nil
	}
	var pr kProject
	if err := p.get("/api/project/"+p.cfg.Project, &pr); err != nil {
		return pr, err
	}
	p.project = &pr
	return pr, nil
}

// checkWorkspace refuses a project that is outside the configured workspace,
// which the credential scope does not cover, or archived. A config without a
// workspace is not checked.
func (p *Provider) checkWorkspace() error {
	if p.cfg.Workspace == "" {
		return nil
	}
	pr, err := p.readProject()
	if err != nil {
		return err
	}
	if pr.WorkspaceID != p.cfg.Workspace {
		return invalid(fmt.Sprintf("project %s is not in workspace %s (tracker.config.workspace)", p.cfg.Project, p.cfg.Workspace))
	}
	if pr.ArchivedAt != nil {
		return notFound(fmt.Sprintf("project %q (%s) is archived", pr.Name, p.cfg.Project))
	}
	return nil
}

// Capabilities declares every tracker op.
func (p *Provider) Capabilities() (tracker.TrackerCaps, error) {
	scope := ""
	if host := kit.PlaceHost(p.cfg.URL); host != "" && p.cfg.Project != "" {
		scope = host + "/" + p.cfg.Project
	}
	host := ""
	if p.cfg.Project == "" {
		// No client was opened, so the kit has no bound host to report; core
		// needs it to pick the oidc.yaml or login.yaml binding.
		host = kit.PlaceHost(p.cfg.URL)
	}
	return tracker.TrackerCaps{
		Host:  host,
		Scope: scope,
		// The key and a minted OIDC token both travel as Authorization: Bearer
		// (kit.BearerAuth), and a gateway identity as Proxy-Authorization.
		AuthSchemes: []string{"api_key", "bearer", "gateway"},
		Protocols:   []string{tracker.AdapterProtocol},
		Interfaces:  []string{"tracker@v1"},
		LinkTypes:   tracker.LinkTypes,
		// blocks and relates are Kaneo task relations.
		NativeLinks: true,
		// A parent is a subtask relation.
		Parent: true,
		// An assignee is the task's user, set with the task assignee endpoint.
		Assign: true,
		Ops: []string{tracker.OpCapabilities, tracker.OpListIssues, tracker.OpGetIssue, tracker.OpCreateIssue,
			tracker.OpUpdateIssue, tracker.OpTransitionIssue, tracker.OpComment, tracker.OpListPlaces, tracker.OpListParents, tracker.OpEnsurePlace},
	}, nil
}

// send makes one call and words auth failures.
func (p *Provider) send(req kit.Request, out any) error {
	_, err := p.client.Do(req, out)
	var ae *tracker.AdapterError
	if errors.As(err, &ae) && ae.Code == tracker.ErrCodeAuth {
		msg := "Kaneo refused the API key or token (missing, invalid, expired, or without access): " + ae.Message
		path, _, _ := strings.Cut(req.Path, "?")
		path = strings.TrimRight(p.client.Base.Path, "/") + "/" + strings.TrimLeft(path, "/")
		if missing := p.denied.of(req.Method, path); len(missing) > 0 {
			msg += " (missing permission " + strings.Join(missing, ", ") + ")"
		}
		// Keep RetryCredential: core replays a refused minted token once and
		// names its oidc.yaml binding only when the service answered 401 to it.
		return &tracker.AdapterError{Code: tracker.ErrCodeAuth, Message: msg, RetryCredential: ae.RetryCredential}
	}
	return err
}

// waitFor sleeps out a rate limit and reports true when err is one and the
// wait ends before the plugin deadline. Kaneo refuses a rate-limited request
// before handling it, so it is safe to send again.
func (p *Provider) waitFor(err error) bool {
	var ae *tracker.AdapterError
	if !errors.As(err, &ae) || ae.Code != tracker.ErrCodeRateLimited || ae.RetryAfter <= 0 {
		return false
	}
	wait := time.Duration(ae.RetryAfter) * time.Second
	if time.Now().Add(wait + time.Second).After(p.deadline) {
		return false
	}
	time.Sleep(wait)
	return true
}

// together sends independent reads at once and returns the first error in the
// order given, which is the one reading them in turn would have met.
func together(reads ...func() error) error {
	errs := make([]error, len(reads))
	var wg sync.WaitGroup
	for i, read := range reads {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = read()
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// do is send, waiting out rate limits.
func (p *Provider) do(req kit.Request, out any) error {
	for {
		err := p.send(req, out)
		if !p.waitFor(err) {
			return err
		}
	}
}

func (p *Provider) get(path string, out any) error {
	return p.do(kit.Request{Method: "GET", Path: path}, out)
}
