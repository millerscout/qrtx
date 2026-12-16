package qrtx

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"testing"
)

// S6: login names the account of the verified ID token, and only when the
// token has one that prints on a single line.
func TestLoginAccountPrinted(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*fakeIssuer)
		want string
	}{
		"email":       {func(f *fakeIssuer) {}, "logged in to " + testHost + " as me@example.com\n"},
		"no email":    {func(f *fakeIssuer) { f.omitEmail = true }, "logged in to " + testHost + "\n"},
		"newline":     {func(f *fakeIssuer) { f.emailClaim = "a@b.c\nforged line" }, "logged in to " + testHost + "\n"},
		"very long":   {func(f *fakeIssuer) { f.emailClaim = strings.Repeat("a", 300) + "@x.y" }, "logged in to " + testHost + "\n"},
		"google-like": {func(f *fakeIssuer) { f.emailClaim = "ann@corp.example" }, "logged in to " + testHost + " as ann@corp.example\n"},
	} {
		t.Run(name, func(t *testing.T) {
			loginEnv(t)
			iss := newFakeIssuer(t)
			tc.edit(iss)
			openBrowser = browserVisit(t, nil)
			var out bytes.Buffer
			if err := RunLogin(testHost, iss.binding(), &out); err != nil {
				t.Fatal(err)
			}
			if !strings.HasSuffix(out.String(), tc.want) {
				t.Fatalf("stdout %q, want it to end with %q", out.String(), tc.want)
			}
		})
	}
}

// S7: when no browser can be launched, login prints the whole authorization
// URL, keeps waiting, and finishes once the person signs in at that address,
// with nothing on the machine but the binding.
func TestLoginPrintsURL(t *testing.T) {
	loginEnv(t)
	iss := newFakeIssuer(t)
	var asked string
	done := make(chan struct{})
	openBrowser = func(u string) error {
		asked = u
		go func() { // the person opens the printed address on another device
			defer close(done)
			if resp, err := http.Get(u); err == nil {
				resp.Body.Close()
			}
		}()
		return errors.New("no display")
	}
	var out bytes.Buffer
	if err := RunLogin(testHost, iss.binding(), &out); err != nil {
		t.Fatal(err)
	}
	<-done
	if asked == "" || !strings.Contains(out.String(), "Could not open a browser") || !strings.Contains(out.String(), asked) {
		t.Fatalf("the URL was not printed whole:\n%s\nasked %q", out.String(), asked)
	}
	if strings.Contains(out.String(), "Opening your browser") {
		t.Fatalf("claims to open a browser:\n%s", out.String())
	}
	if !strings.HasSuffix(out.String(), "logged in to "+testHost+" as me@example.com\n") {
		t.Fatalf("login did not finish:\n%s", out.String())
	}
	if e, err := vaultGet(testHost); err != nil || e.RefreshToken == "" {
		t.Fatalf("entry %+v, %v", e, err)
	}
}
