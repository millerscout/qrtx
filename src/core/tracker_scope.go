package qrtx

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// A backend's place is what its config points at, such as a repository or a
// board. The plugin names it in its capabilities (TrackerCaps.Scope), and a ref
// carries it as <backend>@<scope>:<id> when it is not the current one.

// IssueRef is a parsed issue ref. Scope is "" for the place an unscoped ref
// means: the configured one for the current backend, else the newest
// tracker.previous entry. Unstable until v1.
type IssueRef struct {
	Backend string
	Scope   string
	ID      string
}

// String writes r as a ref, with its scope when it has one.
func (r IssueRef) String() string { return formatRef(r.Backend, r.Scope, r.ID) }

// scopeRead is the cached answer of a plugin about its place.
type scopeRead struct {
	scope string
	err   error
}

// formatRef writes a ref, with its place when scope is set.
func formatRef(backend, scope, id string) string {
	if scope != "" {
		return backend + "@" + scope + ":" + id
	}
	return backend + ":" + id
}

// splitScopedRef splits "<backend>@<scope>:<id>" into the backend and the rest.
// The scope may hold ":" and "/", so only the known scopes can split the rest.
func splitScopedRef(ref string) (backend, rest string, ok bool) {
	ref = strings.TrimSpace(ref)
	at := strings.Index(ref, "@")
	colon := strings.Index(ref, ":")
	if at <= 0 || (colon >= 0 && colon < at) || !ValidBackendName(ref[:at]) {
		return "", "", false
	}
	rest = ref[at+1:]
	if i := strings.Index(rest, ":"); i <= 0 || i >= len(rest)-1 {
		return "", "", false
	}
	return ref[:at], rest, true
}

// refBackend is the backend ref names, scoped or not, or def for a bare id.
func refBackend(ref, def string) string {
	if b, _, ok := splitScopedRef(ref); ok {
		return b
	}
	b, _ := ParseIssueRef(ref, def)
	return b
}

// Scope returns the place the configured backend points at, or "" when the
// plugin names none or cannot be asked. It asks the plugin once, on first use.
// Unstable until v1.
func (t *Tracker) Scope() string {
	s, _ := t.readScope()
	return s
}

func (t *Tracker) readScope() (string, error) {
	if t.own == nil {
		r := scopeRead{}
		r.scope, r.err = implScope(t.IssueTracker)
		t.own = &r
	}
	return t.own.scope, t.own.err
}

func implScope(impl IssueTracker) (string, error) {
	if impl == nil {
		return "", nil
	}
	if _, ok := impl.(*fileTracker); ok {
		return "", nil
	}
	caps, err := impl.Capabilities()
	if err != nil {
		return "", err
	}
	return caps.Scope, nil
}

// entryScope is the place of a tracker.previous entry: the scope it records,
// else what its plugin reports for its config.
func (t *Tracker) entryScope(i int) string {
	p := t.settings.Previous[i]
	if p.Scope != "" {
		return p.Scope
	}
	name := strings.TrimSpace(p.Backend)
	if name == fileBackendName {
		return ""
	}
	if r, ok := t.entries[i]; ok {
		return r.scope
	}
	timeout := t.settings.Timeout
	if p.Timeout > 0 {
		timeout = p.Timeout
	}
	var r scopeRead
	impl, err := newExecTracker(name, p.Config, time.Duration(timeout)*time.Second)
	if err == nil {
		if t.bound != nil {
			t.bound.hold(impl)
		}
		r.scope, err = implScope(impl)
	}
	r.err = err
	if t.entries == nil {
		t.entries = map[int]scopeRead{}
	}
	t.entries[i] = r
	return r.scope
}

// previous returns the tracker.previous entry for backend's place scope. With
// no scope it is the newest entry. Otherwise it is the newest one recording
// that scope, else the newest one that records none and whose plugin does not
// report another place.
func (t *Tracker) previous(backend, scope string) (PreviousTracker, bool) {
	list := t.settings.Previous
	for i := len(list) - 1; i >= 0; i-- {
		if strings.TrimSpace(list[i].Backend) != backend {
			continue
		}
		if scope == "" || list[i].Scope == scope {
			return list[i], true
		}
	}
	for i := len(list) - 1; i >= 0 && scope != ""; i-- {
		if strings.TrimSpace(list[i].Backend) != backend || list[i].Scope != "" {
			continue
		}
		if s := t.entryScope(i); s == "" || s == scope {
			return list[i], true
		}
	}
	return PreviousTracker{}, false
}

// unscopedPlace is the scope an unscoped ref of backend stands for.
func (t *Tracker) unscopedPlace(backend string) string {
	if backend == t.Backend {
		return t.Scope()
	}
	for i := len(t.settings.Previous) - 1; i >= 0; i-- {
		if strings.TrimSpace(t.settings.Previous[i].Backend) == backend {
			return t.entryScope(i)
		}
	}
	return ""
}

// stampScope is the scope a queued write for a ref carries.
func (t *Tracker) stampScope(backend, scope string) string {
	if scope != "" {
		return scope
	}
	return t.unscopedPlace(backend)
}

// knownScopes lists the places refs of backend may name.
func (t *Tracker) knownScopes(backend string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	if backend == t.Backend {
		add(t.Scope())
	}
	for i, p := range t.settings.Previous {
		if strings.TrimSpace(p.Backend) == backend {
			add(t.entryScope(i))
		}
	}
	return out
}

// parseRef parses ref with t's backend as default. It does not follow moves. A
// ref naming the current place comes back unscoped.
func (t *Tracker) parseRef(ref string) (IssueRef, error) {
	backend, rest, ok := splitScopedRef(ref)
	if !ok {
		b, id := ParseIssueRef(ref, t.Backend)
		return IssueRef{Backend: b, ID: id}, nil
	}
	known := t.knownScopes(backend)
	sort.SliceStable(known, func(i, j int) bool { return len(known[i]) > len(known[j]) })
	for _, s := range known {
		if id, found := strings.CutPrefix(rest, s+":"); found && id != "" {
			return t.normalizeRef(IssueRef{Backend: backend, Scope: s, ID: id}), nil
		}
	}
	names := "none"
	if len(known) > 0 {
		quoted := make([]string, len(known))
		for i, s := range known {
			quoted[i] = strconv.Quote(s)
		}
		names = strings.Join(quoted, ", ")
	}
	why := ""
	if backend == t.Backend {
		if _, err := t.readScope(); err != nil {
			why = "; the current scope could not be read: " + err.Error()
		}
	}
	return IssueRef{Backend: backend, ID: rest}, fmt.Errorf("%s: unknown scope; known %s scopes: %s%s", strings.TrimSpace(ref), backend, names, why)
}

// normalizeRef drops the scope of a ref that names the current place.
func (t *Tracker) normalizeRef(r IssueRef) IssueRef {
	if r.Scope != "" && r.Backend == t.Backend && r.Scope == t.Scope() {
		r.Scope = ""
	}
	return r
}

// Ref formats an issue ref for backend (the configured one when empty), scope
// and id. The scope is left out when it is "" or the current one.
func (t *Tracker) Ref(backend, scope, id string) string {
	if backend == "" {
		backend = t.Backend
	}
	r := t.normalizeRef(IssueRef{Backend: backend, Scope: scope, ID: id})
	return formatRef(r.Backend, r.Scope, r.ID)
}

// canonicalRef rewrites ref in the form Ref prints, without following moves,
// so that two spellings of one issue compare equal. A ref it cannot parse is
// returned as written.
func (t *Tracker) canonicalRef(ref string) string {
	r, err := t.parseRef(ref)
	if err != nil {
		return strings.TrimSpace(ref)
	}
	return t.Ref(r.Backend, r.Scope, r.ID)
}

// canonicalMoved is canonicalRef without the error: a ref that cannot be
// resolved is kept.
func (t *Tracker) canonicalMoved(ref string) string {
	r, err := t.ResolveRef(ref)
	if err != nil {
		return ref
	}
	return t.Ref(r.Backend, r.Scope, r.ID)
}
