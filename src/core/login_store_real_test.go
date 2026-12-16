package qrtx

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// realKeychainOn reports whether the real OS keychain test may run. It is off
// by default (a developer's keychain may prompt); the CI keychain job and a
// developer who asks for it set QRTX_REAL_KEYCHAIN=1.
func realKeychainOn() bool { return os.Getenv("QRTX_REAL_KEYCHAIN") == "1" }

// S15, S17: the real OS store round trip through keyringStore, the code login
// uses: set, get, replace, a second process reading the entry, delete, and
// the missing entry afterwards. The entry has a unique name and is removed
// even when an assertion fails.
func TestRealKeychainRoundTrip(t *testing.T) {
	if name := os.Getenv("QRTX_REAL_KEYCHAIN_READER"); name != "" {
		// Second-process mode: read the entry the parent wrote, print it.
		v, err := keyringStore{}.Get(loginKeychainService, name)
		if err != nil {
			os.Stderr.WriteString("reader: " + err.Error())
			os.Exit(3)
		}
		os.Stdout.WriteString(v)
		os.Exit(0)
	}
	if !realKeychainOn() {
		t.Skip("set QRTX_REAL_KEYCHAIN=1 to run against the real OS keychain")
	}
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	user := "qrtx-test-" + hex.EncodeToString(b)
	st := keyringStore{}
	t.Cleanup(func() { _ = st.Delete(loginKeychainService, user) })

	if _, err := st.Get(loginKeychainService, user); !errors.Is(err, errNoEntry) {
		t.Fatalf("a new name should have no entry, got %v", err)
	}
	if err := st.Set(loginKeychainService, user, `{"refresh_token":"fake-rt-1"}`); err != nil {
		t.Fatalf("set: %v", err)
	}
	if got, err := st.Get(loginKeychainService, user); err != nil || got != `{"refresh_token":"fake-rt-1"}` {
		t.Fatalf("get: %q, %v", got, err)
	}
	if err := st.Set(loginKeychainService, user, `{"refresh_token":"fake-rt-2"}`); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if got, err := st.Get(loginKeychainService, user); err != nil || got != `{"refresh_token":"fake-rt-2"}` {
		t.Fatalf("get after replace: %q, %v", got, err)
	}

	// A second process of the same OS user finds the entry.
	cmd := exec.Command(os.Args[0], "-test.run=^TestRealKeychainRoundTrip$")
	cmd.Env = append(os.Environ(), "QRTX_REAL_KEYCHAIN_READER="+user)
	out, err := cmd.Output()
	if err != nil || !strings.Contains(string(out), "fake-rt-2") {
		t.Fatalf("second process: %q, %v", out, err)
	}

	if err := st.Delete(loginKeychainService, user); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := st.Get(loginKeychainService, user); !errors.Is(err, errNoEntry) {
		t.Fatalf("get after delete: %v", err)
	}
}

// S17: the reader mode never runs without the real-keychain switch, so a plain
// `go test` of this file stays off the keychain.
func TestRealKeychainOffByDefault(t *testing.T) {
	if realKeychainOn() {
		t.Skip("the real keychain is on")
	}
	if os.Getenv("QRTX_REAL_KEYCHAIN_READER") != "" {
		t.Skip("reader mode")
	}
}
