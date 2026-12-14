package backlog

import (
	"math/rand/v2"

	"encoding/json"
	"errors"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/battlenet"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/custom"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/epic"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/gog"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/lastplayed"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/steam"
	"os"
	"path/filepath"
	"sync"
)

// Entry is a game the user chose to play later.
type Entry struct {
	Store string `json:"store"`
	ID    string `json:"id"`
	Name  string `json:"name"`
}

var mu sync.Mutex

// pathFunc can be overridden in tests via SetPath.
var pathFunc = func() (string, error) {
	dir, err := os.UserConfigDir() // %APPDATA% on Windows
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "RandomSteamLauncher", "backlog.json"), nil
}

func loadLocked() ([]Entry, error) {
	p, err := pathFunc()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		return []Entry{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Entry
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []Entry{}
	}
	return out, nil
}

func saveLocked(list []Entry) error {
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

func Load() ([]Entry, error) {
	mu.Lock()
	defer mu.Unlock()
	return loadLocked()
}

func Add(e Entry) error {
	mu.Lock()
	defer mu.Unlock()
	list, err := loadLocked()
	if err != nil {
		return err
	}
	for _, x := range list {
		if x.Store == e.Store && x.ID == e.ID {
			return nil
		}
	}
	return saveLocked(append(list, e))
}

// Clear empties the backlog.
func Clear() error {
	mu.Lock()
	defer mu.Unlock()
	return saveLocked([]Entry{})
}

// AddMany adds several games with a single file write, skipping ones already
// in the backlog (and duplicates within the request).
func AddMany(entries []Entry) error {
	mu.Lock()
	defer mu.Unlock()
	list, err := loadLocked()
	if err != nil {
		return err
	}
	have := make(map[[2]string]bool, len(list)+len(entries))
	for _, x := range list {
		have[[2]string{x.Store, x.ID}] = true
	}
	changed := false
	for _, e := range entries {
		k := [2]string{e.Store, e.ID}
		if !have[k] {
			have[k] = true
			list = append(list, e)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return saveLocked(list)
}

func Remove(store, id string) error {
	mu.Lock()
	defer mu.Unlock()
	list, err := loadLocked()
	if err != nil {
		return err
	}
	out := list[:0]
	for _, x := range list {
		if !(x.Store == store && x.ID == id) {
			out = append(out, x)
		}
	}
	return saveLocked(out)
}

// SetPath overrides where the backlog file lives and returns a restore func.
// Intended for tests.
func SetPath(p string) (restore func()) {
	old := pathFunc
	pathFunc = func() (string, error) { return p, nil }
	return func() { pathFunc = old }
}

// ErrEmpty is returned when there is nothing in the backlog to pick.
var ErrEmpty = errors.New("backlog is empty: add games via Manage backlog")

// ValidEntry reports whether the store is known and the id is well-formed
// for it. Every id is checked before it reaches a launch URL or command.
func ValidEntry(e Entry) bool {
	switch e.Store {
	case "steam":
		return steam.ValidAppID(e.ID)
	case "gog":
		return gog.ValidID(e.ID)
	case "epic":
		return epic.ValidID(e.ID)
	case "battlenet":
		return battlenet.ValidID(e.ID)
	case "custom":
		return custom.ValidID(e.ID)
	}
	return false
}

// Launch starts a backlog game and remembers its store (for the tray icon's
// colours). The name is only used for display and may be empty.
func Launch(e Entry) error {
	var err error
	switch e.Store {
	case "steam":
		err = steam.Launch(e.ID)
	case "gog":
		err = gog.Launch(e.ID)
	case "epic":
		err = epic.Launch(e.ID)
	case "battlenet":
		err = battlenet.Launch(e.ID)
	case "custom":
		err = custom.Launch(e.ID)
	default:
		return errors.New("unsupported store: " + e.Store)
	}
	if err == nil {
		lastplayed.Record(e.Store, e.Name)
	}
	return err
}

// PickRandom returns one backlog entry at random.
func PickRandom() (Entry, error) {
	list, err := Load()
	if err != nil {
		return Entry{}, err
	}
	if len(list) == 0 {
		return Entry{}, ErrEmpty
	}
	return list[rand.IntN(len(list))], nil
}
