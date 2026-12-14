// Package score keeps the local profile's Backlog Score: points earned for
// time played in games while they are in the backlog. It never watches
// anything; it compares each game's store-reported play time with what it saw
// last time, so minutes are credited whenever the numbers are next read.
package score

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
)

// PointsPerMinute is the starting rate: one point for each minute played.
const PointsPerMinute = 1

// Ref identifies a backlog game.
type Ref struct{ Store, ID, Name string }

// Game is what is remembered about one game.
type Game struct {
	Store   string `json:"store"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	Seen    int    `json:"seen"`    // play time (minutes) when last looked at
	Active  bool   `json:"active"`  // in the backlog at last look
	Minutes int64  `json:"minutes"` // minutes earned
	Points  int64  `json:"points"`
}

// State is the saved profile.
type State struct {
	Since time.Time `json:"since"`
	Games []Game    `json:"games"`
}

// Summary is what the profile page shows.
type Summary struct {
	Points  int64     `json:"points"`
	Minutes int64     `json:"minutes"`
	Since   time.Time `json:"since"`
	Rate    int       `json:"rate"`
	Title   string    `json:"title"`
	Games   []Game    `json:"games"` // earned points, best first
}

var mu sync.Mutex

var pathFunc = func() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "RandomSteamLauncher", "score.json"), nil
}

// SetPath overrides the save file (tests) and returns a restore func.
func SetPath(p string) (restore func()) {
	old := pathFunc
	pathFunc = func() (string, error) { return p, nil }
	return func() { pathFunc = old }
}

func load() (State, error) {
	p, err := pathFunc()
	if err != nil {
		return State{}, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return State{Since: time.Now()}, nil
	}
	if err != nil {
		return State{}, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return State{}, err
	}
	if s.Since.IsZero() {
		s.Since = time.Now()
	}
	return s, nil
}

func save(s State) error {
	p, err := pathFunc()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func find(s *State, store, id string) int {
	for i, g := range s.Games {
		if g.Store == store && g.ID == id {
			return i
		}
	}
	return -1
}

// Sync credits play time for one store. backlog is the whole backlog; list is
// that store's library as just read. Only games whose play time the store
// reports (Stats) count. A game newly in the backlog starts from its current
// play time, so earlier play earns nothing; a game that left the backlog stops
// earning, and starts fresh if it comes back. Returns the points gained.
func Sync(store string, backlog []Ref, list []games.OwnedGame) (int64, error) {
	mu.Lock()
	gained, err := syncLocked(store, backlog, list)
	hooks := append([]func(int64){}, onChange...)
	mu.Unlock()
	if gained > 0 {
		if sum, e := Get(); e == nil {
			for _, f := range hooks {
				f(sum.Points)
			}
		}
	}
	return gained, err
}

func syncLocked(store string, backlog []Ref, list []games.OwnedGame) (int64, error) {
	s, err := load()
	if err != nil {
		return 0, err
	}
	played := map[string]games.OwnedGame{}
	for _, g := range list {
		if g.Stats {
			played[g.ID] = g
		}
	}
	inBacklog := map[string]bool{}
	var gained int64
	for _, r := range backlog {
		if r.Store != store {
			continue
		}
		inBacklog[r.ID] = true
		g, ok := played[r.ID]
		if !ok {
			continue
		}
		i := find(&s, store, r.ID)
		if i < 0 {
			s.Games = append(s.Games, Game{Store: store, ID: r.ID})
			i = len(s.Games) - 1
		}
		e := &s.Games[i]
		e.Name = r.Name
		if e.Active {
			if d := g.PlaytimeMinutes - e.Seen; d > 0 {
				e.Minutes += int64(d)
				e.Points += int64(d) * PointsPerMinute
				gained += int64(d) * PointsPerMinute
			}
		}
		e.Seen, e.Active = g.PlaytimeMinutes, true
	}
	for i := range s.Games {
		if s.Games[i].Store == store && !inBacklog[s.Games[i].ID] {
			s.Games[i].Active = false
		}
	}
	return gained, save(s)
}

// Baseline starts tracking a just-added game from play time `minutes`, unless
// it is already being tracked. It lets the first Sync after adding count play
// that happened in between.
func Baseline(r Ref, minutes int) error {
	mu.Lock()
	defer mu.Unlock()
	s, err := load()
	if err != nil {
		return err
	}
	i := find(&s, r.Store, r.ID)
	if i >= 0 && s.Games[i].Active {
		return nil
	}
	if i < 0 {
		s.Games = append(s.Games, Game{Store: r.Store, ID: r.ID})
		i = len(s.Games) - 1
	}
	s.Games[i].Name, s.Games[i].Seen, s.Games[i].Active = r.Name, minutes, true
	return save(s)
}

// Get returns the totals and per-game breakdown.
func Get() (Summary, error) {
	mu.Lock()
	defer mu.Unlock()
	s, err := load()
	if err != nil {
		return Summary{}, err
	}
	sum := Summary{Since: s.Since, Rate: PointsPerMinute, Games: []Game{}}
	for _, g := range s.Games {
		sum.Points += g.Points
		sum.Minutes += g.Minutes
		if g.Points > 0 {
			sum.Games = append(sum.Games, g)
		}
	}
	sort.Slice(sum.Games, func(i, j int) bool { return sum.Games[i].Points > sum.Games[j].Points })
	sum.Title = TitleFor(sum.Points)
	return sum, nil
}

var onChange []func(int64)

// OnChange registers a function called with the new total after points are earned.
func OnChange(f func(int64)) {
	mu.Lock()
	onChange = append(onChange, f)
	mu.Unlock()
}

var titles = []struct {
	From  int64
	Title string
}{
	{0, "Fresh Recruit"}, {300, "Backlog Dabbler"}, {1000, "Backlog Regular"}, {3000, "Backlog Slayer"},
	{10000, "Backlog Veteran"}, {25000, "Backlog Champion"}, {60000, "Backlog Legend"}, {150000, "Backlog Overlord"},
}

// TitleFor returns the title earned at a point total.
func TitleFor(points int64) string {
	t := titles[0].Title
	for _, x := range titles {
		if points >= x.From {
			t = x.Title
		}
	}
	return t
}

// Label formats "Title: Score" (score with thousands separators).
func Label(points int64) string { return TitleFor(points) + ": " + Commas(points) }

// Commas formats n with thousands separators.
func Commas(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
