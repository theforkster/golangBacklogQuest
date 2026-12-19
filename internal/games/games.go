package games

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

// OwnedGame is a game in a store library, installed or not.
type OwnedGame struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	PlaytimeMinutes int    `json:"playtime_minutes"`
	LastPlayed      int64  `json:"last_played"` // unix seconds, 0 = unknown/never
	Stats           bool   `json:"stats"`       // true when the store supplied play stats for this game
	AchDone         int    `json:"ach_done"`    // achievements unlocked
	AchTotal        int    `json:"ach_total"`   // 0 = no/unknown achievement data
	Installed       bool   `json:"installed"`
	Platform        string `json:"platform,omitempty"` // set for console games (no executable)
	Shared          bool   `json:"shared,omitempty"`   // installed here but not owned (e.g. Steam Family Sharing)
}

// Provider finds installed games for one store. A store that isn't installed
// should return an empty list and a nil error.
type Provider interface {
	Installed() ([]Game, error)
}

var ErrNoGames = errors.New("no installed games found")

// PickRandom scans every provider on demand (nothing is cached, to keep
// idle memory low) and returns one game at random.
func PickRandom(providers []Provider) (Game, error) {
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
		return Game{}, ErrNoGames
	}
	return all[rand.IntN(len(all))], nil
}
