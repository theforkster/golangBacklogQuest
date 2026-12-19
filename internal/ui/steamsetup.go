package ui

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/auth"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/config"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/steam"
)

// steamKeyStore is where a key entered in the window is kept (DPAPI-encrypted).
const steamKeyStore = "steamkey"

func init() {
	config.SetSavedKey(func() string {
		t, ok, err := auth.Get(steamKeyStore)
		if err != nil || !ok {
			return ""
		}
		return t.Data
	})
}

var steamKeyRe = regexp.MustCompile(`^[0-9A-Fa-f]{32}$`)

// accounts lists Steam accounts on this PC; overridable in tests.
var accounts = steam.Accounts

func personaFor(id string) string {
	list, _ := accounts()
	for _, a := range list {
		if a.ID == id {
			return a.Persona
		}
	}
	return ""
}

// handleSteamStatus says where the key comes from (never the key itself) and
// which local accounts exist, by display name only (SteamIDs stay hidden).
func (s *uiServer) handleSteamStatus(w http.ResponseWriter, r *http.Request) {
	list, _ := accounts()
	cur, _ := s.currentSteamID()
	names := make([]string, len(list))
	current := -1
	for i, a := range list {
		names[i] = a.Persona
		if a.ID == cur {
			current = i
		}
	}
	writeJSON(w, 200, map[string]any{"keySource": config.KeySource(), "accounts": names, "current": current})
}

func (s *uiServer) handleSteamKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key string `json:"key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, errors.New("bad request"))
		return
	}
	key := strings.TrimSpace(req.Key)
	if !steamKeyRe.MatchString(key) {
		writeErr(w, 400, errors.New("that doesn't look like a Steam API key (32 letters and digits)"))
		return
	}
	if err := auth.Put(steamKeyStore, auth.Token{Data: key}); err != nil {
		writeErr(w, 500, err)
		return
	}
	s.forget("steam")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *uiServer) handleSteamForgetKey(w http.ResponseWriter, r *http.Request) {
	if err := auth.Delete(steamKeyStore); err != nil {
		writeErr(w, 500, err)
		return
	}
	s.forget("steam")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// handleSteamAccount switches to another local account, chosen by its position
// in the status list, for the rest of this window session.
func (s *uiServer) handleSteamAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Index int `json:"index"`
	}
	list, _ := accounts()
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Index < 0 || req.Index >= len(list) {
		writeErr(w, 400, errors.New("unknown account"))
		return
	}
	s.mu.Lock()
	s.steamID = list[req.Index].ID
	s.mu.Unlock()
	s.forget("steam")
	writeJSON(w, 200, map[string]bool{"ok": true})
}
