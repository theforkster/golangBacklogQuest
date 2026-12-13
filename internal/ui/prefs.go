package ui

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// Window preferences that should survive restarts (the page's own storage
// can't, because the loopback port changes on every run).
type prefs struct {
	ColWidths map[string]int `json:"col_widths"`
}

var (
	prefsMu       sync.Mutex
	prefsPathFunc = func() (string, error) {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "RandomSteamLauncher", "prefs.json"), nil
	}
	// Resizable columns and the pixel range they may take.
	colKeys        = map[string]bool{"played": true, "last": true, "ach": true, "inst": true, "acts": true}
	colMin, colMax = 40, 600
)

func loadPrefs() prefs {
	prefsMu.Lock()
	defer prefsMu.Unlock()
	p := prefs{ColWidths: map[string]int{}}
	path, err := prefsPathFunc()
	if err != nil {
		return p
	}
	if data, err := os.ReadFile(path); err == nil {
		json.Unmarshal(data, &p)
	}
	clean := map[string]int{}
	for k, v := range p.ColWidths {
		if colKeys[k] && v >= colMin && v <= colMax {
			clean[k] = v
		}
	}
	p.ColWidths = clean
	return p
}

func savePrefs(p prefs) error {
	for k, v := range p.ColWidths {
		if !colKeys[k] || v < colMin || v > colMax {
			return errors.New("invalid column width")
		}
	}
	prefsMu.Lock()
	defer prefsMu.Unlock()
	path, err := prefsPathFunc()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, _ := json.Marshal(p)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s *uiServer) handleGetPrefs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, loadPrefs())
}

func (s *uiServer) handleSetPrefs(w http.ResponseWriter, r *http.Request) {
	var p prefs
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, 400, errors.New("bad request"))
		return
	}
	if err := savePrefs(p); err != nil {
		writeErr(w, 400, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
