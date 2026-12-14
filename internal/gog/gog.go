// Package gog finds installed GOG games (registry) and, once signed in, the
// owned library (GOG's unofficial account API, as used by Heroic and others).
package gog

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/locations"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/platform"
)

var idRe = regexp.MustCompile(`^\d+$`)

// ValidID reports whether id is a numeric GOG product id.
func ValidID(id string) bool { return idRe.MatchString(id) }

type install struct{ ID, Name, Exe, Path string }

// goggameInfo is the subset of a game's goggame-<id>.info file we use. Offline
// installers and moved installs have one even when the registry entry is missing.
type goggameInfo struct {
	GameID     string `json:"gameId"`
	RootGameID string `json:"rootGameId"`
	Name       string `json:"name"`
	PlayTasks  []struct {
		IsPrimary  bool   `json:"isPrimary"`
		Path       string `json:"path"`
		WorkingDir string `json:"workingDir"`
	} `json:"playTasks"`
}

// parseInfo turns a goggame-*.info file in gameDir into an install. DLC (whose
// rootGameId points at another game), entries without a primary task, and
// executables outside gameDir are skipped.
func parseInfo(data []byte, gameDir string) (install, bool) {
	var gi goggameInfo
	if json.Unmarshal(data, &gi) != nil || !ValidID(gi.GameID) || gi.Name == "" {
		return install{}, false
	}
	if gi.RootGameID != "" && gi.RootGameID != gi.GameID {
		return install{}, false
	}
	for _, t := range gi.PlayTasks {
		if !t.IsPrimary || t.Path == "" {
			continue
		}
		exe := filepath.Join(gameDir, filepath.FromSlash(t.Path))
		if rel, err := filepath.Rel(gameDir, exe); err != nil || strings.HasPrefix(rel, "..") {
			return install{}, false
		}
		return install{ID: gi.GameID, Name: gi.Name, Exe: exe, Path: gameDir}, true
	}
	return install{}, false
}

// scanFolder finds GOG games installed under dir (dir itself, or one level down).
func scanFolder(dir string) []install {
	var out []install
	for _, pattern := range []string{"goggame-*.info", filepath.Join("*", "goggame-*.info")} {
		files, _ := filepath.Glob(filepath.Join(dir, pattern))
		for _, f := range files {
			if data, err := os.ReadFile(f); err == nil {
				if in, ok := parseInfo(data, filepath.Dir(f)); ok {
					out = append(out, in)
				}
			}
		}
	}
	return out
}

// allInstalled combines registry installs with games found in folders the user added.
func allInstalled() []install {
	out := readInstalled()
	seen := map[string]bool{}
	for _, in := range out {
		seen[in.ID] = true
	}
	for _, dir := range locations.List("gog") {
		for _, in := range scanFolder(dir) {
			if !seen[in.ID] {
				seen[in.ID] = true
				out = append(out, in)
			}
		}
	}
	return out
}

// Scan re-checks this PC for installed GOG games and returns a report.
func Scan() []string {
	reg := readInstalled()
	out := []string{"Games found in the GOG registry: " + strconv.Itoa(len(reg))}
	if extra := locations.List("gog"); len(extra) > 0 {
		n := 0
		for _, d := range extra {
			n += len(scanFolder(d))
		}
		out = append(out, "Folders you added: "+strings.Join(extra, "; "), "Games found in those folders: "+strconv.Itoa(n))
	}
	out = append(out, "Installed games found: "+strconv.Itoa(len(allInstalled())))
	if len(allInstalled()) == 0 {
		out = append(out, "No GOG games found. Use \"Add folder...\" and choose the folder your GOG games are installed in (each game folder contains a goggame-*.info file).")
	}
	return out
}

// parseInstall turns one registry key's values into an install. DLC entries
// (which set dependsOn) and incomplete entries are skipped.
func parseInstall(v map[string]string) (install, bool) {
	in := install{ID: v["gameID"], Name: v["gameName"], Exe: v["exe"], Path: v["path"]}
	if !ValidID(in.ID) || in.Name == "" || in.Exe == "" || in.Path == "" || v["dependsOn"] != "" {
		return install{}, false
	}
	// The exe must live inside the install folder.
	rel, err := filepath.Rel(in.Path, in.Exe)
	if err != nil || strings.HasPrefix(rel, "..") {
		return install{}, false
	}
	return in, true
}

// Provider lists installed GOG games.
type Provider struct{}

// Installed lists GOG games found in the registry. GOG not installed is not an error.
func (Provider) Installed() ([]games.Game, error) {
	var out []games.Game
	for _, in := range allInstalled() {
		id := in.ID
		out = append(out, games.Game{Store: "gog", ID: id, Name: in.Name, Launch: func() error { return Launch(id) }})
	}
	return out, nil
}

// Launch runs an installed game directly, or opens it in GOG Galaxy when it
// isn't installed on this PC.
func Launch(id string) error {
	if !ValidID(id) {
		return errors.New("invalid gog id")
	}
	for _, in := range allInstalled() {
		if in.ID == id {
			if _, err := os.Stat(in.Exe); err == nil {
				return platform.StartProcess(in.Exe, in.Path)
			}
		}
	}
	return platform.OpenURL("goggalaxy://openGameView/" + id)
}
