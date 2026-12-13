package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// BacklogEntry is a game the user chose to play later.
type BacklogEntry struct {
	Store string `json:"store"`
	ID    string `json:"id"`
	Name  string `json:"name"`
}

var backlogMu sync.Mutex

// backlogPath can be overridden in tests.
var backlogPath = func() (string, error) {
	dir, err := os.UserConfigDir() // %APPDATA% on Windows
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "RandomSteamLauncher", "backlog.json"), nil
}

func loadBacklogLocked() ([]BacklogEntry, error) {
	p, err := backlogPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return []BacklogEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out []BacklogEntry
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []BacklogEntry{}
	}
	return out, nil
}

func saveBacklogLocked(list []BacklogEntry) error {
	p, err := backlogPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func loadBacklog() ([]BacklogEntry, error) {
	backlogMu.Lock()
	defer backlogMu.Unlock()
	return loadBacklogLocked()
}

func addToBacklog(e BacklogEntry) error {
	backlogMu.Lock()
	defer backlogMu.Unlock()
	list, err := loadBacklogLocked()
	if err != nil {
		return err
	}
	for _, x := range list {
		if x.Store == e.Store && x.ID == e.ID {
			return nil
		}
	}
	return saveBacklogLocked(append(list, e))
}

func removeFromBacklog(store, id string) error {
	backlogMu.Lock()
	defer backlogMu.Unlock()
	list, err := loadBacklogLocked()
	if err != nil {
		return err
	}
	out := list[:0]
	for _, x := range list {
		if !(x.Store == store && x.ID == id) {
			out = append(out, x)
		}
	}
	return saveBacklogLocked(out)
}
