// Package auth stores OAuth tokens for stores that need a sign-in (GOG, Epic).
// The whole file is encrypted with Windows DPAPI, so it is only readable by
// the same Windows user on the same machine.
package auth

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Token is one store's OAuth token set.
type Token struct {
	Access  string    `json:"access"`
	Refresh string    `json:"refresh"`
	Account string    `json:"account,omitempty"` // store account id, when the API needs it
	Data    string    `json:"data,omitempty"`    // store-specific payload (Battle.net keeps its library here)
	Expires time.Time `json:"expires"`           // access token expiry
}

// Valid reports whether the access token is usable for at least 30 more seconds.
func (t Token) Valid() bool {
	return t.Access != "" && time.Now().Add(30*time.Second).Before(t.Expires)
}

var (
	mu       sync.Mutex
	pathFunc = func() (string, error) {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "RandomSteamLauncher", "accounts.bin"), nil
	}
	// protect/unprotect are DPAPI on Windows; tests replace them.
	protect   = dpapiProtect
	unprotect = dpapiUnprotect
)

func readAll() (map[string]Token, error) {
	p, err := pathFunc()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]Token{}, nil
	}
	if err != nil {
		return nil, err
	}
	plain, err := unprotect(data)
	if err != nil {
		return nil, errors.New("cannot decrypt saved accounts (different Windows user?)")
	}
	m := map[string]Token{}
	if err := json.Unmarshal(plain, &m); err != nil {
		return nil, err
	}
	return m, nil
}

func writeAll(m map[string]Token) error {
	p, err := pathFunc()
	if err != nil {
		return err
	}
	plain, err := json.Marshal(m)
	if err != nil {
		return err
	}
	enc, err := protect(plain)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, enc, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// Get returns the saved token for a store.
func Get(store string) (Token, bool, error) {
	mu.Lock()
	defer mu.Unlock()
	m, err := readAll()
	if err != nil {
		return Token{}, false, err
	}
	t, ok := m[store]
	return t, ok, nil
}

// Put saves a store's token.
func Put(store string, t Token) error {
	mu.Lock()
	defer mu.Unlock()
	m, err := readAll()
	if err != nil {
		m = map[string]Token{} // unreadable file: start fresh rather than lock the user out
	}
	m[store] = t
	return writeAll(m)
}

// ErrSignedOut is returned by Replace when the store has no saved token.
var ErrSignedOut = errors.New("signed out")

// Replace saves a refreshed token, but only while the store is still signed
// in, so a refresh that finishes after a sign-out can't bring the token back.
func Replace(store string, t Token) error {
	mu.Lock()
	defer mu.Unlock()
	m, err := readAll()
	if err != nil {
		return err
	}
	if _, ok := m[store]; !ok {
		return ErrSignedOut
	}
	m[store] = t
	return writeAll(m)
}

// Delete forgets a store's token (sign out).
func Delete(store string) error {
	mu.Lock()
	defer mu.Unlock()
	m, err := readAll()
	if err != nil {
		m = map[string]Token{}
	}
	delete(m, store)
	return writeAll(m)
}

// SetForTest overrides the file path and the encryption; returns a restore func.
func SetForTest(path string, p, u func([]byte) ([]byte, error)) (restore func()) {
	oldPath, oldP, oldU := pathFunc, protect, unprotect
	pathFunc = func() (string, error) { return path, nil }
	if p != nil {
		protect, unprotect = p, u
	}
	return func() { pathFunc, protect, unprotect = oldPath, oldP, oldU }
}
