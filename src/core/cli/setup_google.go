package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	qrtx "github.com/millerscout/qrtx/src/core"
	kit "github.com/millerscout/qrtx/src/qrtx-kit"
)

// googleIssuerURL is Google sign-in's issuer.
const googleIssuerURL = "https://accounts.google.com"

// googleIAPConflicts are the flags --login-google-iap writes itself, so it
// refuses them: the binding is one fixed shape (a Google login, as: gateway,
// on a keyless Kaneo host), and any other source of a key or token is a
// different setup.
var googleIAPConflicts = []string{
	"--login-issuer", "--login-client-id", "--login-client-secret-env", "--login-scope",
	"--login-as", "--login-exchange-audience", "--login-exchange-resource",
	"--oidc-helper", "--token-env", "--token-command", "--token-keychain", "--email-env",
}

// checkGoogleIAPFlags refuses --login-google-iap with a flag it replaces and
// on a backend other than kaneo, before anything is written.
func checkGoogleIAPFlags(args []string, backend string) error {
	for _, f := range googleIAPConflicts {
		if hasFlag(args, f) {
			return fmt.Errorf("tracker setup: --login-google-iap cannot be combined with %s: it writes the whole Google login and the keyless host itself; run a separate setup for another source", f)
		}
	}
	if hasFlag(args, "--oauth-client") && hasFlag(args, "--oauth-client-command") {
		return fmt.Errorf("tracker setup: --oauth-client and --oauth-client-command name the same client two ways; give one")
	}
	if backend != "kaneo" {
		return fmt.Errorf("tracker setup: --login-google-iap is supported for kaneo only (the host is bound keyless behind IAP)")
	}
	return nil
}

// googleIAPFromFlags builds the login.yaml binding for --login-google-iap
// (--oauth-client FILE | --oauth-client-command CMD) [--audience ID]: Google as
// issuer, the client id read from the OAuth client JSON (the file, or what the
// command prints), the client secret named by file or command (never read into
// the binding), the minted ID token in the gateway slot. The audience is the
// client id unless --audience names another.
func googleIAPFromFlags(args []string, scope, host string, stdout io.Writer) (kit.LoginBinding, error) {
	var (
		raw          []byte
		flag, given  string
		path         string
		secretSource func(*kit.LoginBinding)
	)
	if hasFlag(args, "--oauth-client-command") {
		flag = "--oauth-client-command"
		given = strings.TrimSpace(flagValue(args, flag))
		if given == "" || strings.HasPrefix(given, "--") {
			return kit.LoginBinding{}, fmt.Errorf("tracker setup: --oauth-client-command needs a command that prints the OAuth client JSON")
		}
		out, err := runOAuthClientCommand(given, host)
		if err != nil {
			return kit.LoginBinding{}, err
		}
		raw = out
		secretSource = func(b *kit.LoginBinding) { b.ClientSecretCommand = given }
	} else {
		flag = "--oauth-client"
		var err error
		given, err = need(args, flag, "Path of the Google OAuth client JSON", stdout)
		if err != nil {
			return kit.LoginBinding{}, err
		}
		path, err = kit.ExpandHome(given)
		if err != nil {
			return kit.LoginBinding{}, fmt.Errorf("tracker setup: --oauth-client %s: %v", given, err)
		}
		raw, err = os.ReadFile(path)
		if err != nil {
			return kit.LoginBinding{}, fmt.Errorf("tracker setup: --oauth-client %s cannot be read", given)
		}
		secretSource = func(b *kit.LoginBinding) { b.ClientSecretFile = portablePath(path, given) }
	}
	var doc struct {
		Installed *struct {
			ClientID     string `json:"client_id"`
			ClientSecret string `json:"client_secret"`
		} `json:"installed"`
		Web *struct {
			ClientID     string `json:"client_id"`
			ClientSecret string `json:"client_secret"`
		} `json:"web"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		if flag == "--oauth-client-command" {
			return kit.LoginBinding{}, fmt.Errorf("tracker setup: --oauth-client-command for %s (%s) did not print an OAuth client JSON: setup needs the JSON to read the client id", host, given)
		}
		return kit.LoginBinding{}, fmt.Errorf("tracker setup: --oauth-client %s is not an OAuth client JSON", given)
	}
	id, secret := "", ""
	switch {
	case doc.Installed != nil:
		id, secret = doc.Installed.ClientID, doc.Installed.ClientSecret
	case doc.Web != nil:
		id, secret = doc.Web.ClientID, doc.Web.ClientSecret
	}
	if id == "" || secret == "" {
		if flag == "--oauth-client-command" {
			return kit.LoginBinding{}, fmt.Errorf("tracker setup: --oauth-client-command for %s (%s) printed no installed (or web) client_id and client_secret: setup needs the OAuth client JSON", host, given)
		}
		return kit.LoginBinding{}, fmt.Errorf("tracker setup: --oauth-client %s has no installed (or web) client_id and client_secret", given)
	}
	aud := strings.TrimSpace(flagValue(args, "--audience"))
	if hasFlag(args, "--audience") && (aud == "" || strings.HasPrefix(aud, "--")) {
		return kit.LoginBinding{}, fmt.Errorf("tracker setup: --audience needs a non-empty audience")
	}
	if aud == "" {
		aud = id
	}
	b := kit.LoginBinding{
		Issuer:      googleIssuerURL,
		ClientID:    id,
		LoginScopes: []string{"email"},
		Audience:    aud,
		As:          "gateway",
		Scopes:      []string{scope},
	}
	secretSource(&b)
	if err := b.Validate("this host"); err != nil {
		return kit.LoginBinding{}, fmt.Errorf("tracker setup: %v", err)
	}
	return b, nil
}

// runOAuthClientCommand runs the --oauth-client-command and returns what it
// printed. Its errors name the host and the command, and carry the first line
// of stderr (stdout redacted), never stdout: the output holds the client secret.
func runOAuthClientCommand(command, host string) ([]byte, error) {
	stdout, stderr, err := kit.RunSecretCommand(command, append(os.Environ(), "QRTX_CRED_HOST="+host), kit.ClientSecretCommandTimeout)
	if err != nil {
		return nil, fmt.Errorf("tracker setup: --oauth-client-command for %s (%s) failed: %v: %s", host, command, err, kit.CommandDetail(stderr, stdout))
	}
	if strings.TrimSpace(stdout) == "" {
		return nil, fmt.Errorf("tracker setup: --oauth-client-command for %s (%s) printed nothing", host, command)
	}
	return []byte(stdout), nil
}

// portablePath is how a file is named in login.yaml: as typed when it
// already starts with ~ or an environment form, else ~/relative when it lies
// under the home directory (so the same login.yaml and a copied file work on
// another PC or OS), else the absolute path.
func portablePath(expanded, given string) string {
	if strings.HasPrefix(given, "~") || strings.HasPrefix(given, "$HOME") || strings.HasPrefix(given, "${HOME}") || strings.HasPrefix(strings.ToUpper(given), "%USERPROFILE%") {
		return given
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return expanded
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return abs
	}
	rel, err := filepath.Rel(home, abs)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return abs
	}
	return "~/" + filepath.ToSlash(rel)
}

// bindGoogleIAP writes login.yaml and the keyless credentials.yaml binding
// for p's host in one call. It refuses a host that oidc.yaml already binds
// (and never deletes that entry), and when the second write fails it puts the
// first file back as it was.
func bindGoogleIAP(p *setupPlan, args []string, stdout io.Writer) (steps []step, declined bool, err error) {
	loginPath, err := kit.LoginPath()
	if err != nil {
		return nil, false, err
	}
	credPath, err := kit.CredentialsPath()
	if err != nil {
		return nil, false, err
	}
	if op, oerr := kit.OIDCPath(); oerr == nil {
		if of, lerr := kit.LoadOIDC(op); lerr == nil {
			if _, bound := of.Hosts[p.host]; bound {
				return nil, false, fmt.Errorf("tracker setup: host %s is already bound in %s; remove that entry first (setup never deletes a binding), then run this again", p.host, op)
			}
		}
	}
	lf, err := kit.LoadLogin(loginPath)
	if err != nil {
		return nil, false, err
	}
	binds, err := kit.LoadBindings(credPath)
	if err != nil {
		return nil, false, err
	}
	b := *p.login
	loginSame := false
	if have, ok := lf.Hosts[p.host]; ok && describeLogin(have) == describeLogin(b) {
		loginSame = true
	}
	credSame := false
	if have, ok := binds[p.host]; ok && sameSources(have, p.bind) && containsFold(have.Scopes, p.scope) {
		credSame = true
	}
	if loginSame && credSame {
		return []step{
			{"unchanged", fmt.Sprintf("%s binding for %s (%s)", loginPath, p.host, p.scope)},
			{"unchanged", fmt.Sprintf("%s binding for %s (%s)", credPath, p.host, p.scope)},
		}, false, nil
	}
	fmt.Fprintf(stdout, "login file %s will bind host %s:\n  %s\ncredentials file %s will bind host %s:\n  %s\n", loginPath, p.host, describeLogin(b), credPath, p.host, describeBinding(p.bind))
	ok := hasFlag(args, "--yes")
	if !ok && isTerminal() {
		ok = strings.HasPrefix(strings.ToLower(ask(stdout, "Write these bindings? [y/N] ")), "y")
	} else if !ok {
		return nil, false, fmt.Errorf("pass --yes to write the login and credentials bindings (no terminal to ask)")
	}
	if !ok {
		fmt.Fprintf(stdout, "not written. To bind it by hand, add under hosts: in %s:\n  %s: {%s}\nand in %s:\n  %s: {%s}\n", loginPath, p.host, describeLogin(b), credPath, p.host, describeBinding(p.bind))
		return []step{{"skipped", "google login binding (declined)"}}, true, nil
	}
	// Keep the first file's bytes so a failure of the second can undo it.
	prior, perr := os.ReadFile(loginPath)
	existed := perr == nil
	if _, err := kit.BindLogin(loginPath, p.host, b); err != nil {
		return nil, false, err
	}
	if _, err := kit.BindHost(credPath, p.host, p.bind); err != nil {
		undo := ""
		if existed {
			if werr := kit.WriteSecretFile(loginPath, prior); werr != nil {
				undo = fmt.Sprintf("; %s could not be put back (%v), restore it by hand", loginPath, werr)
			}
		} else if rerr := os.Remove(loginPath); rerr != nil && !os.IsNotExist(rerr) {
			undo = fmt.Sprintf("; %s could not be removed (%v), remove it by hand", loginPath, rerr)
		}
		return nil, false, fmt.Errorf("tracker setup: writing %s failed (%v), so %s was left as it was%s", credPath, err, loginPath, undo)
	}
	steps = []step{
		{"updated", fmt.Sprintf("%s binding for %s (%s)", loginPath, p.host, p.scope)},
		{"updated", fmt.Sprintf("%s binding for %s (%s)", credPath, p.host, p.scope)},
	}
	fmt.Fprintf(stdout, "next: run `%s tracker login %s` to sign in\n", qrtx.CLIName, p.host)
	return steps, false, nil
}
