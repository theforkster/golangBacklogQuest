package ui

import (
	"errors"
	"net/http"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/backlog"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/config"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/custom"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/score"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/steam"
)

func backlogRefs() []score.Ref {
	list, _ := backlog.Load()
	out := make([]score.Ref, len(list))
	for i, e := range list {
		out[i] = score.Ref{Store: e.Store, ID: e.ID, Name: e.Name}
	}
	return out
}

// syncScore credits play time from a library that was just read.
func syncScore(store string, list []games.OwnedGame) {
	score.Sync(store, backlogRefs(), list)
}

// syncCached credits play time from the libraries already in memory (used
// before a removal, so play since the last look still counts).
func (s *uiServer) syncCached() {
	s.mu.Lock()
	lists := make(map[string][]games.OwnedGame, len(s.owned))
	for store, c := range s.owned {
		lists[store] = c.list
	}
	s.mu.Unlock()
	for store, list := range lists {
		syncScore(store, list)
	}
}

// baselineAdded starts tracking newly added games from the play time already
// known, so minutes between adding and the next sync are not lost.
func (s *uiServer) baselineAdded(entries []backlog.Entry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range entries {
		for _, g := range s.owned[e.Store].list {
			if g.ID == e.ID && g.Stats {
				score.Baseline(score.Ref{Store: e.Store, ID: e.ID, Name: e.Name}, g.PlaytimeMinutes)
			}
		}
	}
}

// fetchStore reads a store's library for scoring (cached for a few minutes).
func (s *uiServer) fetchStore(store string) ([]games.OwnedGame, error) {
	switch store {
	case "steam":
		id, err := s.currentSteamID()
		if err != nil {
			return nil, err
		}
		return s.cachedOwned("steam", func() ([]games.OwnedGame, error) { return steam.FetchOwnedGames(config.SteamAPIKey(), id) })
	case "custom":
		return custom.Owned()
	}
	sa, ok := signIns[store]
	if !ok || !sa.connected() {
		return nil, errors.New("not connected")
	}
	return s.cachedOwned(store, sa.owned)
}

func (s *uiServer) handleProfile(w http.ResponseWriter, r *http.Request) {
	refs := backlogRefs()
	stores := map[string]bool{}
	noStats := 0
	for _, ref := range refs {
		if ref.Store == "battlenet" {
			noStats++ // Battle.net reports no play time
			continue
		}
		stores[ref.Store] = true
	}
	for store := range stores {
		if list, err := s.fetchStore(store); err == nil {
			score.Sync(store, refs, list)
		}
	}
	sum, err := score.Get()
	if err != nil {
		writeErr(w, 500, err)
		return
	}
	writeJSON(w, 200, map[string]any{"score": sum, "backlog": len(refs), "noStats": noStats})
}
