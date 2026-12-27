package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	qrtx "github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/core/tracker"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// placesTimeout bounds the one list_places call.
const placesTimeout = 30 * time.Second

// placeSource says which backend a picker lists and how it words itself.
type placeSource struct {
	backend     string // the qrtx-tracker-<backend> plugin
	noun        string // what the user picks: "project" or "board"
	tokenPrompt string // asked when no token source is given yet
	keyless     bool   // whether the backend's setup accepts --keyless
	login       bool   // whether signing in (`qrtx tracker login`) can make the list work
	// older is the message a plugin from before list_places gives when
	// capabilities is asked with no place configured.
	older string
}

var (
	kaneoSource  = placeSource{backend: "kaneo", noun: "project", tokenPrompt: "Environment variable holding your Kaneo API key", keyless: true, login: true, older: "must be a Kaneo project id"}
	plankaSource = placeSource{backend: "planka", noun: "board", tokenPrompt: "Environment variable holding your Planka API key", older: "must be a Planka board id"}
)

// pickKaneoProject asks which Kaneo project to use; see pickFromSource.
func pickKaneoProject(p *setupPlan, args []string, stdout io.Writer, site string) (string, error) {
	return pickFromSource(kaneoSource, p, args, stdout, site)
}

// listKaneoPlaces lists the Kaneo projects; see listPlaces.
func listKaneoPlaces(p *setupPlan, site string) ([]qrtx.Place, error) {
	return listPlaces(kaneoSource, p, site)
}

// pickFromSource asks which place (project, board) to use. It runs only on a
// terminal with no place flag. It first settles how the host is bound (key,
// OIDC helper, login or keyless), because listing needs the credential, then
// lists the places through the plugin and lets the user pick one. Any
// failure to list is one printed line and an empty answer, so the caller asks
// for the id by hand as before. The bindings it builds are kept in p and get
// the real scope later.
func pickFromSource(src placeSource, p *setupPlan, args []string, stdout io.Writer, site string) (string, error) {
	oidcOn := flagValue(args, "--oidc-helper") != "" || flagValue(args, "--login-issuer") != ""
	if p.bind.TokenEnv == "" && p.bind.TokenCommand == "" && p.bind.TokenKeychain == "" && !oidcOn && !(src.keyless && p.bind.Keyless) {
		var err error
		if p.bind.TokenEnv, err = need(args, "--token-env", src.tokenPrompt, stdout); err != nil {
			return "", fmt.Errorf("missing --token-env or --token-command")
		}
	}
	if oidcOn && p.oidc == nil && p.login == nil {
		if flagValue(args, "--login-issuer") != "" {
			lb, err := loginFromFlags(args, "*", stdout)
			if err != nil {
				return "", err
			}
			p.login = &lb
		} else {
			b, err := oidcFromFlags(args, "*", stdout)
			if err != nil {
				return "", err
			}
			p.oidc = &b
		}
	}
	places, err := pickerPlaces(src, p, site, stdout)
	switch {
	case err != nil:
		reason := err.Error()
		if p.login != nil && src.login {
			reason += fmt.Sprintf("; sign in with `qrtx tracker login %s` and run setup again to pick from a list", p.host)
		}
		fmt.Fprintf(stdout, "could not list the %ss (%s); enter the %s id instead\n", src.noun, reason, src.noun)
		return "", nil
	case len(places) == 0:
		fmt.Fprintf(stdout, "this key sees no %ss; enter the %s id instead\n", src.noun, src.noun)
		return "", nil
	}
	if w := activeWizard; w != nil {
		return w.pick(src.backend+"/place", src.noun, places)
	}
	id, _ := pickPlace(stdout, src.noun, places)
	return id, nil
}

// pickerPlaces is listPlaces, once per URL and credential source in a wizard:
// Back runs the plan again and must not call the plugin again.
func pickerPlaces(src placeSource, p *setupPlan, site string, stdout io.Writer) ([]qrtx.Place, error) {
	list := func() ([]qrtx.Place, error) {
		fmt.Fprintf(stdout, "Looking up the %ss on %s ...\n", src.noun, p.host)
		return listPlaces(src, p, site)
	}
	w := activeWizard
	if w == nil {
		return list()
	}
	key := strings.Join([]string{src.backend, site, p.grant, describeBinding(p.bind)}, "\x00")
	if p.login != nil {
		key += "\x00" + describeLogin(*p.login)
	}
	if p.oidc != nil {
		key += "\x00" + describeOIDC(*p.oidc)
	}
	got, ok := w.places[key]
	if !ok {
		got.places, got.err = list()
		w.places[key] = got
	}
	return got.places, got.err
}

// listPlaces runs the plugin's list_places with the plan's binding kept
// in a throwaway directory: the real credentials.yaml, oidc.yaml and
// login.yaml are only read for it (never written), and the directory is removed
// afterwards, on an interrupt too. It holds the same references the real
// binding would (a variable name, a command, a keychain name), never a value.
func listPlaces(src placeSource, p *setupPlan, site string) (places []qrtx.Place, err error) {
	err = withPlaceBindings(p, func() error {
		places, err = listPlacesNow(src, p, site)
		return err
	})
	return places, err
}

// listPlacesNow is listPlaces once the throwaway bindings are in place.
func listPlacesNow(src placeSource, p *setupPlan, site string) ([]qrtx.Place, error) {
	cfg := map[string]any{"url": site}
	if p.grant != "" {
		cfg["workspace"] = p.grant
	}
	ok, err := qrtx.PluginListsPlaces(src.backend, cfg, placesTimeout)
	var ae *tracker.AdapterError
	if errors.As(err, &ae) && ae.Code == tracker.ErrCodeInvalid && strings.Contains(ae.Message, src.older) {
		// A plugin from before list_places refuses a config with no place
		// already when it answers capabilities.
		return nil, fmt.Errorf("this qrtx-tracker-%s cannot list %ss yet; run `qrtx plugin update`", src.backend, src.noun)
	}
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("this qrtx-tracker-%s does not list %ss; run `qrtx plugin update`", src.backend, src.noun)
	}
	return qrtx.ListPlaces(src.backend, cfg, placesTimeout)
}

// withPlaceBindings runs fn with the three credential files pointed at
// throwaway copies holding the plan's binding for every scope.
func withPlaceBindings(p *setupPlan, fn func() error) error {
	dir, err := os.MkdirTemp("", "qrtx-places-")
	if err != nil {
		return err
	}
	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)
	done := make(chan struct{})
	go func() {
		select {
		case <-interrupt:
			_ = os.RemoveAll(dir)
			os.Exit(130)
		case <-done:
		}
	}()
	defer func() {
		signal.Stop(interrupt)
		close(done)
		_ = os.RemoveAll(dir)
	}()

	creds, oidc, login := filepath.Join(dir, "credentials.yaml"), filepath.Join(dir, "oidc.yaml"), filepath.Join(dir, "login.yaml")
	if err := writePlacesBindings(p, creds, oidc, login); err != nil {
		return err
	}
	restore := setEnv(map[string]string{"QRTX_CREDENTIALS": creds, "QRTX_OIDC": oidc, "QRTX_LOGIN": login})
	defer restore()
	return fn()
}

// writePlacesBindings writes the three throwaway files as the real ones will
// read after this setup: the plan's own binding on top, and for the host's
// other slots (a key beside a login or OIDC gateway, a gateway beside a key
// or keyless host) what the real files hold now, read only. Every scope is
// widened to "*" because no project is chosen yet. A host is bound in
// oidc.yaml or login.yaml, never both, so the plan's own kind wins and the
// other file is left without the host. The real files are only read.
func writePlacesBindings(p *setupPlan, creds, oidc, login string) error {
	star := []string{"*"}
	var realCreds map[string]kit.Binding
	var realOIDC kit.OIDCFile
	var realLogin kit.LoginFile
	if path, err := kit.CredentialsPath(); err == nil {
		realCreds, _ = kit.LoadBindings(path)
	}
	if path, err := kit.OIDCPath(); err == nil {
		realOIDC, _ = kit.LoadOIDC(path)
	}
	if path, err := kit.LoginPath(); err == nil {
		realLogin, _ = kit.LoadLogin(path)
	}
	key := func() error {
		b, ok := realCreds[p.host]
		if !ok {
			return nil
		}
		b.Scopes = star
		_, err := kit.BindHost(creds, p.host, b)
		return err
	}
	switch {
	case p.login != nil:
		b := *p.login
		b.Scopes = star
		if _, err := kit.BindLogin(login, p.host, b); err != nil {
			return err
		}
		return key()
	case p.oidc != nil:
		b := *p.oidc
		b.Scopes = star
		if _, err := kit.BindOIDC(oidc, p.host, b); err != nil {
			return err
		}
		return key()
	}
	// A rule's row names no source: the host's own bindings are what lists.
	if hasKeySource(p.bind) {
		b := p.bind
		b.Scopes = star
		if _, err := kit.BindHost(creds, p.host, b); err != nil {
			return err
		}
	} else if err := key(); err != nil {
		return err
	}
	if o, ok := realOIDC.Hosts[p.host]; ok {
		o.Scopes = star
		_, err := kit.BindOIDC(oidc, p.host, o)
		return err
	}
	if l, ok := realLogin.Hosts[p.host]; ok {
		l.Scopes = star
		_, err := kit.BindLogin(login, p.host, l)
		return err
	}
	return nil
}

// setEnv sets the variables and returns a func that puts them back.
func setEnv(set map[string]string) func() {
	type old struct {
		v  string
		ok bool
	}
	was := map[string]old{}
	for k, v := range set {
		o, ok := os.LookupEnv(k)
		was[k] = old{o, ok}
		_ = os.Setenv(k, v)
	}
	return func() {
		for k, o := range was {
			if o.ok {
				_ = os.Setenv(k, o.v)
			} else {
				_ = os.Unsetenv(k)
			}
		}
	}
}
