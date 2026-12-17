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

// pickKaneoProject asks which Kaneo project to use. It runs only on a
// terminal with no --project. It first settles how the host is bound (key,
// OIDC helper, login or keyless), because listing needs the credential, then
// lists the projects through the plugin and lets the user pick one. Any
// failure to list is one printed line and an empty answer, so the caller asks
// for the id by hand as before. The bindings it builds are kept in p and get
// the real scope later.
func pickKaneoProject(p *setupPlan, args []string, stdout io.Writer, site string) (string, error) {
	oidcOn := flagValue(args, "--oidc-helper") != "" || flagValue(args, "--login-issuer") != ""
	if p.bind.TokenEnv == "" && p.bind.TokenCommand == "" && p.bind.TokenKeychain == "" && !oidcOn && !p.bind.Keyless {
		var err error
		if p.bind.TokenEnv, err = need(args, "--token-env", "Environment variable holding your Kaneo API key", stdout); err != nil {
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
	fmt.Fprintf(stdout, "Looking up the projects on %s ...\n", p.host)
	places, err := listKaneoPlaces(p, site)
	switch {
	case err != nil:
		reason := err.Error()
		if p.login != nil {
			reason += fmt.Sprintf("; sign in with `qrtx tracker login %s` and run setup again to pick from a list", p.host)
		}
		fmt.Fprintf(stdout, "could not list the projects (%s); enter the project id instead\n", reason)
		return "", nil
	case len(places) == 0:
		fmt.Fprintln(stdout, "this key sees no projects; enter the project id instead")
		return "", nil
	}
	id, _ := pickPlace(stdout, "project", places)
	return id, nil
}

// listKaneoPlaces runs the plugin's list_places with the plan's binding kept
// in a throwaway directory: the real credentials.yaml, oidc.yaml and
// login.yaml are only read for it (never written), and the directory is removed
// afterwards, on an interrupt too. It holds the same references the real
// binding would (a variable name, a command, a keychain name), never a value.
func listKaneoPlaces(p *setupPlan, site string) (places []qrtx.Place, err error) {
	dir, err := os.MkdirTemp("", "qrtx-places-")
	if err != nil {
		return nil, err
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
		return nil, err
	}
	restore := setEnv(map[string]string{"QRTX_CREDENTIALS": creds, "QRTX_OIDC": oidc, "QRTX_LOGIN": login})
	defer restore()

	cfg := map[string]any{"url": site}
	ok, err := qrtx.PluginListsPlaces("kaneo", cfg, placesTimeout)
	var ae *tracker.AdapterError
	if errors.As(err, &ae) && ae.Code == tracker.ErrCodeInvalid && strings.Contains(ae.Message, "must be a Kaneo project id") {
		// A plugin from before list_places refuses a config with no project
		// already when it answers capabilities.
		return nil, errors.New("this qrtx-tracker-kaneo cannot list projects yet; run `qrtx plugin update`")
	}
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("this qrtx-tracker-kaneo does not list projects; run `qrtx plugin update`")
	}
	return qrtx.ListPlaces("kaneo", cfg, placesTimeout)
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
	b := p.bind
	b.Scopes = star
	if _, err := kit.BindHost(creds, p.host, b); err != nil {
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
