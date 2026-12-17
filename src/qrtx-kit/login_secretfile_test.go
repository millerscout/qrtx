package kit

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

const secretFileHost = `hosts:
  kaneo.example.com:
    issuer: https://accounts.google.com
    client_id: abc.apps.googleusercontent.com
    %s
    scopes: ["*"]
`

func loadLoginBody(t *testing.T, body string) (LoginFile, error) {
	t.Helper()
	dir := loginDir(t)
	p := filepath.Join(dir, "login.yaml")
	writeFile(t, p, body)
	return LoadLogin(p)
}

// S1, S18: client_secret_file loads as a path; with client_secret_env it is
// refused naming the host; a null, list or map is refused; an unknown key is
// still refused (what an older core does with the new key).
func TestLoginClientSecretFile(t *testing.T) {
	f, err := loadLoginBody(t, strings.Replace(secretFileHost, "%s", "client_secret_file: ~/.config/qrtx/client.json", 1))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Hosts["kaneo.example.com"].ClientSecretFile; got != "~/.config/qrtx/client.json" {
		t.Fatalf("ClientSecretFile = %q", got)
	}

	_, err = loadLoginBody(t, strings.Replace(secretFileHost, "%s", "client_secret_file: /a/b.json\n    client_secret_env: GSEC", 1))
	if err == nil || !strings.Contains(err.Error(), "kaneo.example.com") || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("both set: %v", err)
	}

	for name, v := range map[string]string{
		"null":  "client_secret_file:",
		"list":  "client_secret_file: [a]",
		"map":   "client_secret_file: {a: b}",
		"blank": `client_secret_file: "  "`,
	} {
		if _, err := loadLoginBody(t, strings.Replace(secretFileHost, "%s", v, 1)); err == nil || !strings.Contains(err.Error(), "client_secret_file") {
			t.Fatalf("%s: %v", name, err)
		}
	}

	_, err = loadLoginBody(t, strings.Replace(secretFileHost, "%s", "client_secret_filez: /a", 1))
	if err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("unknown key: %v", err)
	}
	// A literal secret stays refused and points at both references.
	_, err = loadLoginBody(t, strings.Replace(secretFileHost, "%s", "client_secret: shh", 1))
	if err == nil || !strings.Contains(err.Error(), "client_secret_file") {
		t.Fatalf("literal secret: %v", err)
	}
}

// S11: ExpandHome expands ~, $HOME, ${HOME} and %USERPROFILE% and nothing else.
func TestExpandHome(t *testing.T) {
	old := homeDir
	defer func() { homeDir = old }()
	homeDir = func() (string, error) { return "/home/ann", nil }
	cases := map[string]string{
		"~/x.py":                  "/home/ann/x.py",
		"~":                       "/home/ann",
		`~\x`:                     `/home/ann\x`,
		"$HOME/d":                 "/home/ann/d",
		"${HOME}/d":               "/home/ann/d",
		"%USERPROFILE%/c.json":    "/home/ann/c.json",
		"%userprofile%/c.json":    "/home/ann/c.json",
		"--oauth=$HOME":           "--oauth=/home/ann",
		"$HOMEDIR/x":              "$HOMEDIR/x",
		"$OTHER/x":                "$OTHER/x",
		"${OTHER}/x":              "${OTHER}/x",
		"%OTHER%/x":               "%OTHER%/x",
		"plain":                   "plain",
		"a~b":                     "a~b",
		"~user/x":                 "~user/x",
		"python3":                 "python3",
		"--audience=abc.apps.goo": "--audience=abc.apps.goo",
	}
	for in, want := range cases {
		got, err := ExpandHome(in)
		if err != nil || got != want {
			t.Errorf("ExpandHome(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	homeDir = func() (string, error) { return "", errors.New("no home") }
	if _, err := ExpandHome("~/x"); err == nil {
		t.Fatal("unknown home must be an error")
	}
	if got, err := ExpandHome("plain"); err != nil || got != "plain" {
		t.Fatalf("plain with no home: %q, %v", got, err)
	}
}

// S1, S2: client_secret_command loads as a command; with either other key it
// is refused naming the host; a null, list, map or blank value is refused.
func TestLoginClientSecretCommand(t *testing.T) {
	f, err := loadLoginBody(t, strings.Replace(secretFileHost, "%s", "client_secret_command: gcloud secrets versions access latest --secret=x", 1))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Hosts["kaneo.example.com"].ClientSecretCommand; got != "gcloud secrets versions access latest --secret=x" {
		t.Fatalf("ClientSecretCommand = %q", got)
	}
	for _, other := range []string{"client_secret_file: /a/b.json", "client_secret_env: GSEC"} {
		_, err = loadLoginBody(t, strings.Replace(secretFileHost, "%s", "client_secret_command: echo x\n    "+other, 1))
		if err == nil || !strings.Contains(err.Error(), "kaneo.example.com") || !strings.Contains(err.Error(), "client_secret_command") {
			t.Fatalf("with %s: %v", other, err)
		}
	}
	for name, v := range map[string]string{
		"null":  "client_secret_command:",
		"list":  "client_secret_command: [a]",
		"map":   "client_secret_command: {a: b}",
		"blank": `client_secret_command: "  "`,
	} {
		if _, err := loadLoginBody(t, strings.Replace(secretFileHost, "%s", v, 1)); err == nil || !strings.Contains(err.Error(), "client_secret_command") {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
