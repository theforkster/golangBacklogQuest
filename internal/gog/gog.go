// Package gog finds installed GOG games (registry) and, once signed in, the
// owned library (GOG's unofficial account API, as used by Heroic and others).
package gog

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/platform"
)

var idRe = regexp.MustCompile(`^\d+$`)

// ValidID reports whether id is a numeric GOG product id.
func ValidID(id string) bool { return idRe.MatchString(id) }

type install struct{ ID, Name, Exe, Path string }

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
	for _, in := range readInstalled() {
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
	for _, in := range readInstalled() {
		if in.ID == id {
			if _, err := os.Stat(in.Exe); err == nil {
				return platform.StartProcess(in.Exe, in.Path)
			}
		}
	}
	return platform.OpenURL("goggalaxy://openGameView/" + id)
}
