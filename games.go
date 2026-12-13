package main

import (
	"errors"
	"math/rand/v2"
)

// Game is one launchable installed game from any store.
type Game struct {
	Store  string // "steam", later "epic", "gog"
	ID     string // store-specific id (Steam appid)
	Name   string
	Launch func() error
}

// Provider finds installed games for one store. A store that isn't installed
// should return an empty list and a nil error.
type Provider interface {
	Installed() ([]Game, error)
}

// providers is the list of stores to scan. Add Epic and GOG here later.
var providers = []Provider{
	steamProvider{},
}

var errNoGames = errors.New("no installed games found")

// pickRandomGame scans every provider on demand (nothing is cached, to keep
// idle memory low) and returns one game at random.
func pickRandomGame() (Game, error) {
	var all []Game
	var firstErr error
	for _, p := range providers {
		games, err := p.Installed()
		if err != nil && firstErr == nil {
			firstErr = err
		}
		all = append(all, games...)
	}
	if len(all) == 0 {
		if firstErr != nil {
			return Game{}, firstErr
		}
		return Game{}, errNoGames
	}
	return all[rand.IntN(len(all))], nil
}

var errEmptyBacklog = errors.New("backlog is empty: add games via Manage backlog")

// launchBacklogEntry starts a backlog game. Only Steam exists for now.
func launchBacklogEntry(e BacklogEntry) error {
	switch e.Store {
	case "steam":
		return steamLaunch(e.ID)
	}
	return errors.New("unsupported store: " + e.Store)
}

// pickRandomBacklogEntry returns one backlog entry at random.
func pickRandomBacklogEntry() (BacklogEntry, error) {
	list, err := loadBacklog()
	if err != nil {
		return BacklogEntry{}, err
	}
	if len(list) == 0 {
		return BacklogEntry{}, errEmptyBacklog
	}
	return list[rand.IntN(len(list))], nil
}
