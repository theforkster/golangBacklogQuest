// Package custom keeps user-added games (old Windows games, anything not in a
// store). Each is just an executable (or shortcut/batch file) the user picked.
package custom

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/platform"
)

// Game is one custom game. LastPlayed and Minutes are tracked by this app only.
type Game struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`               // empty for console games
	Platform   string `json:"platform,omitempty"` // e.g. "Nintendo Switch"; set only for console games
	LastPlayed int64  `json:"last_played,omitempty"`
	Minutes    int    `json:"minutes,omitempty"`
}

// notify shows a desktop notification; replaced in tests.
var notify = platform.Notify

var idRe = regexp.MustCompile(`^[0-9a-f]{12}$`)

// ValidID reports whether id looks like an id this package generated.
func ValidID(id string) bool { return idRe.MatchString(id) }

var (
	mu       sync.Mutex
	pathFunc = func() (string, error) {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "RandomSteamLauncher", "custom.json"), nil
	}
)

// SetPath overrides the storage file (tests) and returns a restore func.
func SetPath(p string) (restore func()) {
	old := pathFunc
	pathFunc = func() (string, error) { return p, nil }
	return func() { pathFunc = old }
}

func loadLocked() ([]Game, error) {
	p, err := pathFunc()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return []Game{}, nil
	}
	if err != nil {
		return nil, err
	}
	var list []Game
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	if list == nil {
		list = []Game{}
	}
	return list, nil
}

func saveLocked(list []Game) error {
	p, err := pathFunc()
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

// List returns all custom games.
func List() ([]Game, error) {
	mu.Lock()
	defer mu.Unlock()
	return loadLocked()
}

// IsConsole reports whether this is a console game: it has no file to run, so
// "launching" it only shows a notification saying what to play and where.
func (g Game) IsConsole() bool { return g.Platform != "" }

const maxName = 100

// cleanText trims and rejects control characters and over-long text.
func cleanText(s string, max int) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len([]rune(s)) > max {
		return "", false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	return s, true
}

// Add saves a new custom game. With a platform it is a console game and the
// path is ignored; otherwise the path must be an existing absolute file.
func Add(name, path, platform string) (Game, error) {
	name, ok := cleanText(name, maxName)
	if !ok {
		return Game{}, errors.New("enter a name")
	}
	g := Game{Name: name}
	if strings.TrimSpace(platform) != "" {
		p, ok := cleanText(platform, 40)
		if !ok {
			return Game{}, errors.New("enter a valid console name")
		}
		g.Platform = p
	} else {
		path = strings.TrimSpace(strings.Trim(strings.TrimSpace(path), `"`))
		if !filepath.IsAbs(path) {
			return Game{}, errors.New("enter the full path to the game's file")
		}
		if st, err := os.Stat(path); err != nil || st.IsDir() {
			return Game{}, errors.New("that file doesn't exist")
		}
		g.Path = filepath.Clean(path)
	}
	b := make([]byte, 6)
	rand.Read(b)
	g.ID = hex.EncodeToString(b)
	mu.Lock()
	defer mu.Unlock()
	list, err := loadLocked()
	if err != nil {
		return Game{}, err
	}
	return g, saveLocked(append(list, g))
}

// Remove deletes a custom game (the file itself is untouched).
func Remove(id string) error {
	mu.Lock()
	defer mu.Unlock()
	list, err := loadLocked()
	if err != nil {
		return err
	}
	out := list[:0]
	for _, g := range list {
		if g.ID != id {
			out = append(out, g)
		}
	}
	return saveLocked(out)
}

func update(id string, f func(*Game)) {
	mu.Lock()
	defer mu.Unlock()
	list, err := loadLocked()
	if err != nil {
		return
	}
	for i := range list {
		if list[i].ID == id {
			f(&list[i])
		}
	}
	saveLocked(list)
}

func exists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// Owned lists custom games in the same shape as a store library.
func Owned() ([]games.OwnedGame, error) {
	list, err := List()
	if err != nil {
		return nil, err
	}
	out := make([]games.OwnedGame, 0, len(list))
	for _, g := range list {
		if g.IsConsole() { // always available to play; we can't track play time on a console
			out = append(out, games.OwnedGame{ID: g.ID, Name: g.Name, Installed: true, Platform: g.Platform})
			continue
		}
		out = append(out, games.OwnedGame{ID: g.ID, Name: g.Name, PlaytimeMinutes: g.Minutes, LastPlayed: g.LastPlayed, Stats: true, Installed: exists(g.Path)})
	}
	return out, nil
}

// Provider lists custom games whose file still exists.
type Provider struct{}

// Installed implements games.Provider.
func (Provider) Installed() ([]games.Game, error) {
	list, err := List()
	if err != nil {
		return nil, err
	}
	var out []games.Game
	for _, g := range list {
		id := g.ID
		switch {
		case g.IsConsole():
			out = append(out, games.Game{Store: "custom", ID: id, Name: g.Name + " (" + g.Platform + ")", Launch: func() error { return Launch(id) }})
		case exists(g.Path):
			out = append(out, games.Game{Store: "custom", ID: id, Name: g.Name, Launch: func() error { return Launch(id) }})
		}
	}
	return out, nil
}

// Launch starts a custom game and records the launch time. For .exe files it
// also counts play time while this app keeps running (best effort: games that
// hand off to another process, or this app quitting, undercount).
func Launch(id string) error {
	if !ValidID(id) {
		return errors.New("invalid custom game")
	}
	list, err := List()
	if err != nil {
		return err
	}
	for _, g := range list {
		if g.ID != id {
			continue
		}
		if g.IsConsole() {
			return notify("The Wheel has spoken!", g.Name+" on "+g.Platform)
		}
		if !exists(g.Path) {
			return errors.New("game file not found: " + g.Path)
		}
		dir := filepath.Dir(g.Path)
		started := time.Now()
		update(id, func(x *Game) { x.LastPlayed = started.Unix() })
		if strings.EqualFold(filepath.Ext(g.Path), ".exe") {
			cmd := exec.Command(g.Path)
			cmd.Dir = dir
			if err := cmd.Start(); err == nil {
				go func() {
					cmd.Wait()
					if mins := int(time.Since(started).Minutes()); mins > 0 {
						update(id, func(x *Game) { x.Minutes += mins })
					}
				}()
				return nil
			}
			// e.g. needs elevation: let the shell handle it (no play time tracking)
		}
		return platform.StartProcess(g.Path, dir)
	}
	return errors.New("custom game not found")
}
