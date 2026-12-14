// Package locations remembers extra folders the user pointed the app at when
// automatic detection missed their games (e.g. a Steam library on another
// drive, or games installed outside the launcher's usual place).
package locations

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	mu       sync.Mutex
	pathFunc = func() (string, error) {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "RandomSteamLauncher", "locations.json"), nil
	}
	stores = map[string]bool{"steam": true, "gog": true, "epic": true}
)

// SetPath overrides the storage file (tests) and returns a restore func.
func SetPath(p string) (restore func()) {
	mu.Lock()
	defer mu.Unlock()
	old := pathFunc
	pathFunc = func() (string, error) { return p, nil }
	return func() { mu.Lock(); pathFunc = old; mu.Unlock() }
}

func loadLocked() map[string][]string {
	m := map[string][]string{}
	if p, err := pathFunc(); err == nil {
		if data, err := os.ReadFile(p); err == nil {
			json.Unmarshal(data, &m)
		}
	}
	return m
}

func saveLocked(m map[string][]string) error {
	p, err := pathFunc()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// List returns the extra folders saved for a store.
func List(store string) []string {
	mu.Lock()
	defer mu.Unlock()
	return append([]string(nil), loadLocked()[store]...)
}

// Add saves a folder (must be an existing absolute directory) for a store.
func Add(store, dir string) error {
	if !stores[store] {
		return errors.New("unknown store")
	}
	dir = filepath.Clean(strings.TrimSpace(dir))
	if !filepath.IsAbs(dir) {
		return errors.New("choose a full folder path")
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return errors.New("that folder doesn't exist")
	}
	mu.Lock()
	defer mu.Unlock()
	m := loadLocked()
	for _, x := range m[store] {
		if strings.EqualFold(x, dir) {
			return nil
		}
	}
	m[store] = append(m[store], dir)
	return saveLocked(m)
}

// Clear forgets all extra folders for a store.
func Clear(store string) error {
	if !stores[store] {
		return errors.New("unknown store")
	}
	mu.Lock()
	defer mu.Unlock()
	m := loadLocked()
	delete(m, store)
	return saveLocked(m)
}
