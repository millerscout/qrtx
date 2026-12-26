package cli

// `tracker setup --global` writes a rule of trackers.yaml, and the bindings it
// needs; --forget drops the project kept for one repository.

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	qrtx "github.com/millerscout/qrtx/src/core"
	kit "github.com/millerscout/qrtx/src/qrtx-kit"
)

// trackerSetupGlobal runs `tracker setup [backend] --global`.
func trackerSetupGlobal(args []string, stdout io.Writer) error {
	if hasFlag(args, "--forget") {
		return forgetPlace(args, stdout)
	}
	var backend string
	if pos := positionals(args); len(pos) > 0 {
		backend = pos[0]
	}
	switch {
	case backend == "" || backend == "file":
		return fmt.Errorf("tracker setup --global: name the backend the rule uses, such as kaneo")
	case !qrtx.ValidBackendName(backend):
		return fmt.Errorf("tracker setup: %q is not a backend name (lowercase letters, digits and dashes)", backend)
	}
	if backend != "kaneo" {
		return saveFixedRule(backend, args, stdout)
	}

	var p *setupPlan
	var match, site string
	collect := func() (err error) {
		p, match, site, err = planRule(args, stdout)
		return err
	}
	var err error
	if wizardCapable(stdout) {
		w := newWizard(stdout)
		err = w.run(func() error {
			w.backend = backend
			if err := collect(); err != nil {
				return err
			}
			return askBinding(p, args, w)
		})
		if err == nil && p.confirmed != nil && !*p.confirmed {
			return fmt.Errorf("tracker setup --global: declined; nothing was written")
		}
	} else {
		var missing []string
		for _, f := range []string{"--match", "--url", "--workspace"} {
			if flagValue(args, f) == "" {
				missing = append(missing, f)
			}
		}
		if len(missing) > 0 {
			return fmt.Errorf("tracker setup --global: missing %s", strings.Join(missing, ", "))
		}
		err = collect()
	}
	if err != nil {
		return err
	}
	steps, declined, err := bindGrant(p, args, stdout)
	if err != nil {
		return err
	}
	if declined {
		printSteps(stdout, steps)
		return fmt.Errorf("tracker setup --global: declined; nothing was written")
	}
	file, changed, err := qrtx.SaveTrackerRule(match, backend, map[string]any{"url": site, "workspace": p.grant}, kaneoTimeout)
	if err != nil {
		return err
	}
	printSteps(stdout, append(steps, step{actionOf(changed), fmt.Sprintf("%s rule %s (%s workspace %s)", file, match, site, p.grant)}))
	return nil
}

// saveFixedRule writes a rule for a backend whose plugin cannot make a place
// per repository: every matching repository shares the one --config names.
func saveFixedRule(backend string, args []string, stdout io.Writer) error {
	cfg, err := configFlags(args)
	if err != nil {
		return err
	}
	match := flagValue(args, "--match")
	if match == "" || cfg == nil {
		return fmt.Errorf("tracker setup --global: %s cannot make a project for each repository, so every matching one shares a place; pass --match <pattern> and --config key=value naming it", backend)
	}
	file, changed, err := qrtx.SaveTrackerRule(match, backend, cfg, 0)
	if err != nil {
		return err
	}
	printSteps(stdout, []step{{actionOf(changed), fmt.Sprintf("%s rule %s (%s, one place for every matching repository; bind its host as `tracker setup %s` does)", file, match, backend, backend)}})
	return nil
}

// planRule collects what a Kaneo rule needs, asking a wizard for what the
// flags leave out. It writes nothing.
func planRule(args []string, stdout io.Writer) (p *setupPlan, match, site string, err error) {
	p = &setupPlan{backend: "kaneo"}
	_, oidcOn, loginOn, err := sourceFlags(p, args)
	if err != nil {
		return nil, "", "", err
	}
	if hasFlag(args, "--login-google-iap") {
		return nil, "", "", fmt.Errorf("tracker setup --global: bind the host with --login-google-iap in a repository first, then run this without it")
	}
	if match = flagValue(args, "--match"); match == "" {
		if match, err = activeWizard.ask("global/match", func() *field {
			f := &field{title: "Repositories the rule covers (host/owner/name, * in the name)", def: activeWizard.dropped["global/match"], check: func(v string) error {
				if v == "" {
					return errors.New("a pattern is needed here")
				}
				return qrtx.CheckTrackerRulePattern(v)
			}}
			if f.def == "" {
				f.def = defaultPattern()
			}
			return f
		}); err != nil {
			return nil, "", "", err
		}
	}
	if err := qrtx.CheckTrackerRulePattern(match); err != nil {
		return nil, "", "", fmt.Errorf("tracker setup --global: --match %w", err)
	}
	if site, err = need(args, "--url", "Kaneo URL (for example http://localhost:5173)", stdout); err != nil {
		return nil, "", "", err
	}
	site = strings.TrimRight(site, "/")
	if p.host, err = hostOf(site); err != nil {
		return nil, "", "", err
	}
	if err := ruleSources(p, args, stdout, oidcOn, loginOn); err != nil {
		return nil, "", "", err
	}
	if p.grant = flagValue(args, "--workspace"); p.grant == "" {
		if p.grant, err = pickWorkspace(p, site, stdout); err != nil {
			return nil, "", "", err
		}
	}
	p.scope = p.grant
	return p, match, site, nil
}

// ruleSources settles where the credential of a rule's host comes from: what
// the host is bound with already, else the flags, else (in a wizard) a key
// variable that is asked for.
func ruleSources(p *setupPlan, args []string, stdout io.Writer, oidcOn, loginOn bool) error {
	bound, err := hostBound(p.host)
	if err != nil {
		return err
	}
	if !bound && !oidcOn && !hasKeySource(p.bind) {
		if activeWizard == nil {
			return fmt.Errorf("tracker setup: %s has no credential binding; pass --token-env, --token-command, --token-keychain or --keyless", p.host)
		}
		if p.bind.TokenEnv, err = need(args, "--token-env", kaneoSource.tokenPrompt, stdout); err != nil {
			return err
		}
	}
	switch {
	case loginOn:
		b, err := loginFromFlags(args, "*", stdout)
		if err != nil {
			return err
		}
		p.login = &b
	case oidcOn:
		b, err := oidcFromFlags(args, "*", stdout)
		if err != nil {
			return err
		}
		p.oidc = &b
	}
	return nil
}

// defaultPattern is <host>/<owner>/* of this directory's origin, else "".
func defaultPattern() string {
	root, err := qrtx.RepoRoot()
	if err != nil {
		return ""
	}
	repo, ok := qrtx.OriginRepo(root)
	if i := strings.LastIndex(repo, "/"); ok && i > 0 {
		return repo[:i] + "/*"
	}
	return ""
}

// pickWorkspace lists the workspaces, empty ones too; the id is typed when the
// plugin cannot list them. Only a wizard reaches it.
func pickWorkspace(p *setupPlan, site string, stdout io.Writer) (string, error) {
	w := activeWizard
	key := strings.Join([]string{"parents", site, describeBinding(p.bind)}, "\x00")
	got, ok := w.places[key]
	if !ok {
		fmt.Fprintf(stdout, "Looking up the workspaces on %s ...\n", p.host)
		got.err = withPlaceBindings(p, func() (err error) {
			got.places, err = qrtx.ListParents(kaneoSource.backend, map[string]any{"url": site}, placesTimeout)
			return err
		})
		w.places[key] = got
	}
	if got.err != nil {
		fmt.Fprintf(stdout, "could not list the workspaces (%v); enter the workspace id instead\n", got.err)
	}
	if got.err == nil && len(got.places) > 0 {
		id, err := w.pick("global/workspace", "workspace", got.places)
		if err != nil || id != "" {
			return id, err
		}
	}
	return w.text("global/workspace/id", "Kaneo workspace id", func(v string) error {
		if v == "" {
			return errors.New("a value is needed here")
		}
		return nil
	})
}

func hasKeySource(b kit.Binding) bool {
	return b.TokenEnv != "" || b.TokenCommand != "" || b.TokenKeychain != "" || b.Keyless
}

// hostBinding is what the three user-level files hold for one host now.
type hostBinding struct {
	credsPath, oidcPath, loginPath string
	creds                          *kit.Binding
	oidc                           *kit.OIDCBinding
	login                          *kit.LoginBinding
}

func readHostBinding(host string) (h hostBinding, err error) {
	if h.credsPath, err = kit.CredentialsPath(); err != nil {
		return h, err
	}
	if h.oidcPath, err = kit.OIDCPath(); err != nil {
		return h, err
	}
	if h.loginPath, err = kit.LoginPath(); err != nil {
		return h, err
	}
	creds, err := kit.LoadBindings(h.credsPath)
	if err != nil {
		return h, err
	}
	oidc, err := kit.LoadOIDC(h.oidcPath)
	if err != nil {
		return h, err
	}
	login, err := kit.LoadLogin(h.loginPath)
	if err != nil {
		return h, err
	}
	if b, ok := creds[host]; ok {
		h.creds = &b
	}
	if b, ok := oidc.Hosts[host]; ok {
		h.oidc = &b
	}
	if b, ok := login.Hosts[host]; ok {
		h.login = &b
	}
	return h, nil
}

func hostBound(host string) (bool, error) {
	h, err := readHostBinding(host)
	return h.creds != nil || h.oidc != nil || h.login != nil, err
}

// widen is have plus scope, and whether that changed it.
func widen(have []string, scope string) ([]string, bool) {
	if containsFold(have, scope) {
		return have, false
	}
	return append(slices.Clone(have), scope), true
}

// bindGrant adds p.grant to the scopes of every binding the host has, keeping
// each entry's sources and other scopes. A source the plan names (from flags)
// is written in place of that file's. It asks once for all of it.
func bindGrant(p *setupPlan, args []string, stdout io.Writer) (steps []step, declined bool, err error) {
	h, err := readHostBinding(p.host)
	if err != nil {
		return nil, false, err
	}
	var show strings.Builder
	var writes []func() error
	var done []step
	change := func(path, kind, entry string, write func() error) {
		fmt.Fprintf(&show, "%s file %s will bind host %s:\n  %s\n", kind, path, p.host, entry)
		writes = append(writes, write)
		done = append(done, step{"updated", fmt.Sprintf("%s binding for %s (%s)", path, p.host, p.grant)})
	}
	if hasKeySource(p.bind) {
		b := p.bind
		var have []string
		if h.creds != nil {
			have = h.creds.Scopes
			b.Owner, b.Expires, b.Rotated = h.creds.Owner, h.creds.Expires, h.creds.Rotated
		}
		scopes, added := widen(have, p.grant)
		b.Scopes = scopes
		if added || !sameSources(*h.creds, b) {
			change(h.credsPath, "credentials", describeBinding(b), func() error { _, err := kit.BindHost(h.credsPath, p.host, b); return err })
		}
	} else if h.creds != nil {
		b := *h.creds
		if scopes, added := widen(b.Scopes, p.grant); added {
			b.Scopes = scopes
			change(h.credsPath, "credentials", describeBinding(b), func() error { _, err := kit.BindHost(h.credsPath, p.host, b); return err })
		}
	}
	if o := h.oidc; p.oidc != nil || o != nil {
		var b kit.OIDCBinding
		var have []string
		if o != nil {
			b, have = *o, o.Scopes
		}
		if p.oidc != nil {
			gateway := b.Gateway
			b = *p.oidc
			if b.Gateway == nil {
				b.Gateway = gateway
			}
		}
		scopes, added := widen(have, p.grant)
		b.Scopes = scopes
		if o == nil || added || describeOIDC(*o) != describeOIDC(b) {
			change(h.oidcPath, "oidc", describeOIDC(b), func() error { _, err := kit.BindOIDC(h.oidcPath, p.host, b); return err })
		}
	}
	if l := h.login; p.login != nil || l != nil {
		var b kit.LoginBinding
		var have []string
		if l != nil {
			b, have = *l, l.Scopes
		}
		if p.login != nil {
			b = *p.login
		}
		scopes, added := widen(have, p.grant)
		b.Scopes = scopes
		if l == nil || added || describeLogin(*l) != describeLogin(b) {
			change(h.loginPath, "login", describeLogin(b), func() error { _, err := kit.BindLogin(h.loginPath, p.host, b); return err })
		}
	}
	if len(writes) == 0 {
		if h.creds == nil && h.oidc == nil && h.login == nil {
			return nil, false, fmt.Errorf("tracker setup: %s has no credential binding", p.host)
		}
		return []step{{"unchanged", fmt.Sprintf("bindings for %s cover %s", p.host, p.grant)}}, false, nil
	}
	ok, err := confirmWrite(p, args, stdout, show.String(), "Write this binding?", "pass --yes to write the bindings (no terminal to ask)")
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return []step{{"skipped", "credentials binding (declined)"}}, true, nil
	}
	for i, write := range writes {
		if err := write(); err != nil {
			return done[:i], false, err
		}
	}
	return done, false, nil
}

// forgetPlace is `tracker setup --global --forget <repository>`.
func forgetPlace(args []string, stdout io.Writer) error {
	repo := flagValue(args, "--forget")
	if repo == "" {
		return fmt.Errorf("tracker setup --global: --forget needs the repository, as host/owner/name")
	}
	root, err := qrtx.RepoRoot()
	if err != nil {
		return err
	}
	p, found, plans, err := qrtx.ForgetTrackerPlace(root, repo)
	if err != nil {
		return fmt.Errorf("tracker setup --global: %w", err)
	}
	if !found {
		fmt.Fprintf(stdout, "unchanged  no project is kept for %s\n", repo)
		return nil
	}
	fmt.Fprintf(stdout, "removed    %s: project %q (%s) on %s workspace %s; the next tracker command resolves it again\n", repo, p.Name, p.ID, p.URL, p.Parent)
	if len(plans) > 0 {
		fmt.Fprintf(stdout, "note: refs of these active plans name the old project: %s\n", strings.Join(plans, ", "))
	}
	return nil
}

// placeResult is `tracker check`'s line for where a rule's tracker points; a
// repository with no rule in force gets none.
func placeResult(root string) []qrtx.CheckResult {
	r, err := qrtx.RuleInForce(root)
	if err != nil || r == nil {
		return nil
	}
	id := r.Project
	if r.NeedsPlace() {
		if p, ok, err := qrtx.StoredTrackerPlace(root); err == nil && ok {
			id = p.ID
		}
	}
	res := qrtx.CheckResult{Op: "place", OK: true}
	if id == "" && r.NeedsPlace() {
		res.OK, id = false, "not resolved"
	}
	res.Detail = strings.TrimSpace(fmt.Sprintf("%s %s project %s (rule %s in %s)", r.Backend, r.URL, id, r.Match, r.File))
	return []qrtx.CheckResult{res}
}
