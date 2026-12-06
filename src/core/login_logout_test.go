package qrtx

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// S11 at the core level: logout revokes and deletes, the next call fails with
// the login hint, and a corrupt entry is removed too.
func TestLoginRefreshLogout(t *testing.T) {
	_, store := loginEnv(t)
	iss := newFakeIssuer(t)
	seed := seedLogin(t, iss, "rt-0", time.Hour)
	seed.RevocationEndpoint = iss.srv.URL + "/revoke"
	if err := vaultPut(testHost, seed); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	b := iss.binding()
	if err := RunLogout(testHost, &b, &out); err != nil || !strings.Contains(out.String(), "revoked") {
		t.Fatalf("%q %v", out.String(), err)
	}
	if len(iss.revokeForms) != 1 || iss.revokeForms[0].Get("token") != "rt-0" {
		t.Fatalf("revocation calls %v", iss.revokeForms)
	}
	_, _, err := mintLogin(testHost, b, false)
	if ae := authCode(t, err); !strings.Contains(ae.Message, hint()) {
		t.Fatalf("%q", ae.Message)
	}
	// A corrupt entry reads as missing and is still deleted.
	store.mu.Lock()
	store.m[loginKeychainService+"/"+testHost] = "{not json"
	store.mu.Unlock()
	out.Reset()
	if err := RunLogout(testHost, nil, &out); err != nil || !strings.Contains(out.String(), "nothing stored") {
		t.Fatalf("%q %v", out.String(), err)
	}
	if store.raw(testHost) != "" {
		t.Fatal("the corrupt entry was kept")
	}
}
