package cli

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"github.com/millerscout/qrtx/src/core"
	"github.com/millerscout/qrtx/src/qrtx-kit"
)

// loginHost reads the <host> argument of login and logout. A full URL is
// reduced to its host, as setup does.
func loginHost(args []string, verb string) (string, error) {
	pos := positionals(args)
	if len(pos) != 1 {
		return "", fmt.Errorf("tracker %s: pass the host to %s (for example: qrtx tracker %s kaneo.example.com)", verb, verb, verb)
	}
	host := strings.TrimSpace(pos[0])
	if strings.Contains(host, "://") {
		u, err := url.Parse(host)
		if err != nil || u.Host == "" {
			return "", fmt.Errorf("tracker %s: %q is not a host", verb, host)
		}
		host = u.Host
	}
	return strings.ToLower(host), nil
}

// loginBindingFor loads login.yaml and returns host's binding.
func loginBindingFor(host string) (kit.LoginBinding, string, bool, error) {
	path, err := kit.LoginPath()
	if err != nil {
		return kit.LoginBinding{}, "", false, err
	}
	f, err := kit.LoadLogin(path)
	if err != nil {
		return kit.LoginBinding{}, path, false, err
	}
	b, ok := f.Hosts[host]
	return b, path, ok, nil
}

// trackerLogin is `qrtx tracker login <host>`: the one command that opens a
// browser and a listener. It needs no repository.
func trackerLogin(args []string, stdout io.Writer) error {
	host, err := loginHost(args, "login")
	if err != nil {
		return err
	}
	b, path, ok, err := loginBindingFor(host)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("tracker login: %s has no binding in %s; add one with `%s tracker setup <backend> ... --login-issuer <issuer-url> --login-client-id <id>`", host, path, qrtx.CLIName)
	}
	return qrtx.RunLogin(host, b, stdout)
}

// trackerLogout is `qrtx tracker logout <host>`: it removes the stored login
// and revokes it at the issuer when one is advertised.
func trackerLogout(args []string, stdout io.Writer) error {
	host, err := loginHost(args, "logout")
	if err != nil {
		return err
	}
	b, _, ok, err := loginBindingFor(host)
	if err != nil {
		// An unreadable login.yaml must not keep a refresh token in the keychain:
		// log out without the binding (revocation then sends no client secret).
		fmt.Fprintf(os.Stderr, "warning: %v\n", err)
	}
	var bp *kit.LoginBinding
	if ok {
		bp = &b
	}
	return qrtx.RunLogout(host, bp, stdout)
}

// loginFromFlags builds the login.yaml binding for --login-issuer,
// --login-client-id, --login-scope (repeatable), --login-client-secret-env and
// --audience, --login-as bearer|gateway and --login-exchange-audience with an
// optional --login-exchange-resource (RFC 8693). A client secret is only ever named by environment variable.
func loginFromFlags(args []string, scope string, stdout io.Writer) (kit.LoginBinding, error) {
	issuer := flagValue(args, "--login-issuer")
	clientID, err := need(args, "--login-client-id", "Client id registered at the issuer", stdout)
	if err != nil {
		return kit.LoginBinding{}, err
	}
	b := kit.LoginBinding{
		Issuer:          issuer,
		ClientID:        clientID,
		ClientSecretEnv: flagValue(args, "--login-client-secret-env"),
		LoginScopes:     flagValues(args, "--login-scope"),
		Audience:        flagValue(args, "--audience"),
		Scopes:          []string{scope},
		As:              flagValue(args, "--login-as"),
	}
	exAud, exRes := hasFlag(args, "--login-exchange-audience"), hasFlag(args, "--login-exchange-resource")
	if exRes && !exAud {
		return kit.LoginBinding{}, fmt.Errorf("tracker setup: --login-exchange-resource needs --login-exchange-audience")
	}
	if exAud {
		aud := strings.TrimSpace(flagValue(args, "--login-exchange-audience"))
		if aud == "" || strings.HasPrefix(aud, "--") {
			return kit.LoginBinding{}, fmt.Errorf("tracker setup: --login-exchange-audience needs a non-empty audience")
		}
		b.Exchange = &kit.LoginExchange{Audience: aud}
		if exRes {
			res := strings.TrimSpace(flagValue(args, "--login-exchange-resource"))
			if res == "" || strings.HasPrefix(res, "--") {
				return kit.LoginBinding{}, fmt.Errorf("tracker setup: --login-exchange-resource needs a non-empty value")
			}
			b.Exchange.Resource = res
		}
	}
	if err := b.Validate("this host"); err != nil {
		return kit.LoginBinding{}, fmt.Errorf("tracker setup: %v", err)
	}
	if b.As == "bearer" {
		b.As = "" // the default is never written (an older core refuses an unknown key)
	}
	return b, nil
}

// bindLogin writes (or reuses) the login.yaml binding for p's host. It never
// touches credentials.yaml or oidc.yaml.
func bindLogin(p *setupPlan, args []string, stdout io.Writer) (steps []step, declined bool, err error) {
	path, err := kit.LoginPath()
	if err != nil {
		return nil, false, err
	}
	f, err := kit.LoadLogin(path)
	if err != nil {
		return nil, false, err
	}
	b := *p.login
	if have, ok := f.Hosts[p.host]; ok && describeLogin(have) == describeLogin(b) {
		return []step{{"unchanged", fmt.Sprintf("%s binding for %s (%s)", path, p.host, p.scope)}}, false, nil
	}
	fmt.Fprintf(stdout, "login file %s will bind host %s:\n  %s\n", path, p.host, describeLogin(b))
	ok := hasFlag(args, "--yes")
	if !ok && isTerminal() {
		ok = strings.HasPrefix(strings.ToLower(ask(stdout, "Write this binding? [y/N] ")), "y")
	} else if !ok {
		return nil, false, fmt.Errorf("pass --yes to write the login binding (no terminal to ask)")
	}
	if !ok {
		fmt.Fprintf(stdout, "not written. To bind it by hand, add under hosts: in %s:\n  %s: {%s}\n", path, p.host, describeLogin(b))
		return []step{{"skipped", "login binding (declined)"}}, true, nil
	}
	if _, err := kit.BindLogin(path, p.host, b); err != nil {
		return nil, false, err
	}
	steps = []step{{"updated", fmt.Sprintf("%s binding for %s (%s)", path, p.host, p.scope)}}
	fmt.Fprintf(stdout, "next: run `%s tracker login %s` to sign in\n", qrtx.CLIName, p.host)
	return steps, false, nil
}

// describeLogin is describeBinding for a login.yaml binding.
func describeLogin(b kit.LoginBinding) string {
	parts := []string{"issuer: " + b.Issuer, "client_id: " + b.ClientID}
	if b.ClientSecretEnv != "" {
		parts = append(parts, "client_secret_env: "+b.ClientSecretEnv)
	}
	if b.ClientSecretFile != "" {
		parts = append(parts, "client_secret_file: "+b.ClientSecretFile)
	}
	if b.ClientSecretCommand != "" {
		parts = append(parts, fmt.Sprintf("client_secret_command: %q", b.ClientSecretCommand))
	}
	if len(b.LoginScopes) > 0 {
		parts = append(parts, "login_scopes: ["+strings.Join(b.LoginScopes, ", ")+"]")
	}
	if b.Audience != "" {
		parts = append(parts, "audience: "+b.Audience)
	}
	if b.As != "" && b.As != "bearer" {
		parts = append(parts, "as: "+b.As)
	}
	if b.Exchange != nil {
		ex := "audience: " + b.Exchange.Audience
		if b.Exchange.Resource != "" {
			ex += ", resource: " + b.Exchange.Resource
		}
		parts = append(parts, "exchange: {"+ex+"}")
	}
	parts = append(parts, "scopes: ["+strings.Join(b.Scopes, ", ")+"]")
	return strings.Join(parts, ", ")
}
