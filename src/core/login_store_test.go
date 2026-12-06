package qrtx

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeStore is the in-memory secretStore every login test uses; no test
// touches a real keychain.
type fakeStore struct {
	mu      sync.Mutex
	m       map[string]string
	calls   atomic.Int32
	err     error         // returned by every call when set
	maxSize int           // Set refuses a value longer than this with errTooBig (0 = no limit)
	block   chan struct{} // when set, every call waits for it to close
	sets    int
}

func newFakeStore() *fakeStore { return &fakeStore{m: map[string]string{}} }

func (f *fakeStore) enter() error {
	f.calls.Add(1)
	if f.block != nil {
		<-f.block
	}
	return f.err
}

func (f *fakeStore) Get(service, user string) (string, error) {
	if err := f.enter(); err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.m[service+"/"+user]
	if !ok {
		return "", errNoEntry
	}
	return v, nil
}

func (f *fakeStore) Set(service, user, value string) error {
	if err := f.enter(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.maxSize > 0 && len(value) > f.maxSize {
		return errTooBig
	}
	f.sets++
	f.m[service+"/"+user] = value
	return nil
}

func (f *fakeStore) Delete(service, user string) error {
	if err := f.enter(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.m[service+"/"+user]; !ok {
		return errNoEntry
	}
	delete(f.m, service+"/"+user)
	return nil
}

func (f *fakeStore) raw(host string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.m[loginKeychainService+"/"+host]
}

// useFakeStore swaps the login store for a fake and resets remembered
// keychain timeouts; a blocked fake is released at cleanup so no goroutine leaks.
func useFakeStore(t *testing.T) *fakeStore {
	t.Helper()
	f := newFakeStore()
	old, oldTimeout := loginStore, keychainTimeout
	loginStore = f
	resetKeychainTimeouts()
	t.Cleanup(func() {
		if f.block != nil {
			select {
			case <-f.block:
			default:
				close(f.block)
			}
		}
		loginStore, keychainTimeout = old, oldTimeout
		resetKeychainTimeouts()
	})
	return f
}

func TestLoginStoreRoundTrip(t *testing.T) {
	f := useFakeStore(t)
	e := loginEntry{RefreshToken: "rt-1", Token: "tok-1", Exp: 42, Issuer: "https://i", ClientID: "c", TokenEndpoint: "https://i/token", RevocationEndpoint: "https://i/revoke"}
	if err := vaultPut("h.example.com", e); err != nil {
		t.Fatal(err)
	}
	got, err := vaultGet("h.example.com")
	if err != nil || got != e {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := vaultGet("other"); !errors.Is(err, errNoEntry) {
		t.Fatalf("want errNoEntry, got %v", err)
	}
	if err := vaultDelete("h.example.com"); err != nil {
		t.Fatal(err)
	}
	if err := vaultDelete("h.example.com"); err != nil {
		t.Fatalf("deleting a missing entry: %v", err)
	}
	if f.raw("h.example.com") != "" {
		t.Fatal("entry survived delete")
	}
}

// S16: a value the keychain refuses as too large is stored with the refresh
// token only.
func TestLoginStoreTooBig(t *testing.T) {
	f := useFakeStore(t)
	e := loginEntry{RefreshToken: "rt", Token: strings.Repeat("t", 500), Exp: 9, Issuer: "https://i", ClientID: "c", TokenEndpoint: "https://i/token"}
	f.maxSize = 300
	if err := vaultPut("h", e); err != nil {
		t.Fatalf("put: %v", err)
	}
	got, err := vaultGet("h")
	if err != nil || got.RefreshToken != "rt" || got.Token != "" || got.Exp != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
	// A refresh token that alone is too big is an error, not a silent drop.
	f.maxSize = 10
	if err := vaultPut("h2", e); !errors.Is(err, errTooBig) {
		t.Fatalf("want errTooBig, got %v", err)
	}
}

// S12: an unavailable keychain is seen by the probe before anything opens.
func TestLoginStoreProbe(t *testing.T) {
	f := useFakeStore(t)
	if err := vaultProbe(); err != nil {
		t.Fatalf("probe on a working store: %v", err)
	}
	f.err = errKeychainUnavailable
	if err := vaultProbe(); !errors.Is(err, errKeychainUnavailable) {
		t.Fatalf("probe = %v", err)
	}
}

// S20, S23: a hung keychain ends within the timeout, is remembered, and later
// calls fail at once with no further call reaching the store.
func TestLoginStoreTimeout(t *testing.T) {
	f := useFakeStore(t)
	f.block = make(chan struct{})
	keychainTimeout = 50 * time.Millisecond

	start := time.Now()
	_, err := vaultGet("h")
	if !errors.Is(err, errKeychainTimeout) || !errors.Is(err, errKeychainUnavailable) {
		t.Fatalf("want a timeout, got %v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %s", d)
	}
	if !keychainTimedOut("h") || keychainTimedOut("other") {
		t.Fatal("timeout not remembered per host")
	}
	for i := 0; i < 5; i++ {
		start := time.Now()
		if _, err := vaultGet("h"); !errors.Is(err, errKeychainTimeout) {
			t.Fatalf("drain %d: %v", i, err)
		}
		if time.Since(start) > 20*time.Millisecond {
			t.Fatalf("drain %d did not fail at once", i)
		}
	}
	if err := vaultPut("h", loginEntry{RefreshToken: "x"}); !errors.Is(err, errKeychainTimeout) {
		t.Fatalf("put after timeout: %v", err)
	}
	if n := f.calls.Load(); n != 1 {
		t.Fatalf("%d keychain calls reached the store, want 1", n)
	}
}

func TestLoginStoreInterface(t *testing.T) {
	var _ secretStore = keyringStore{}
	var _ secretStore = (*fakeStore)(nil)
}
