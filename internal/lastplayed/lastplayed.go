// Package lastplayed remembers the store of the last game launched from this
// app, so the tray icon can take on that store's colours.
package lastplayed

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Info describes the last launch. Name may be empty.
type Info struct {
	Store string `json:"store"`
	Name  string `json:"name"`
	At    int64  `json:"at"`
}

var (
	mu       sync.Mutex
	hooks    []func(Info)
	pathFunc = func() (string, error) {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "RandomSteamLauncher", "last.json"), nil
	}
)

// SetPath overrides the storage file (tests) and returns a restore func.
func SetPath(p string) (restore func()) {
	mu.Lock()
	defer mu.Unlock()
	old := pathFunc
	pathFunc = func() (string, error) { return p, nil }
	return func() { mu.Lock(); pathFunc = old; mu.Unlock() }
}

// OnChange registers a function called after every Record.
func OnChange(f func(Info)) {
	mu.Lock()
	hooks = append(hooks, f)
	mu.Unlock()
}

// Last returns the last recorded launch (zero value if none).
func Last() Info {
	mu.Lock()
	defer mu.Unlock()
	p, err := pathFunc()
	if err != nil {
		return Info{}
	}
	var i Info
	if data, err := os.ReadFile(p); err == nil {
		json.Unmarshal(data, &i)
	}
	return i
}

// Record stores a launch and notifies listeners. Failures to save are ignored:
// the colour theme is cosmetic and must never get in the way of launching.
func Record(store, name string) {
	i := Info{Store: store, Name: name, At: time.Now().Unix()}
	mu.Lock()
	if p, err := pathFunc(); err == nil {
		if os.MkdirAll(filepath.Dir(p), 0o755) == nil {
			if data, err := json.Marshal(i); err == nil {
				tmp := p + ".tmp"
				if os.WriteFile(tmp, data, 0o644) == nil {
					os.Rename(tmp, p)
				}
			}
		}
	}
	hs := append([]func(Info){}, hooks...)
	mu.Unlock()
	for _, h := range hs {
		h(i)
	}
}
