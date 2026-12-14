// Package epic finds installed Epic Games Store games (launcher manifests) and,
// once signed in, the owned library (Epic's unofficial account API, as used by
// Legendary and Heroic).
package epic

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

var partRe = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// ID is "namespace:catalogItemId:appName", the three parts the Epic launcher
// needs to start a game.
func makeID(ns, item, app string) string { return ns + ":" + item + ":" + app }

func splitID(id string) (ns, item, app string, ok bool) {
	p := strings.Split(id, ":")
	if len(p) != 3 || !partRe.MatchString(p[0]) || !partRe.MatchString(p[1]) || !partRe.MatchString(p[2]) {
		return "", "", "", false
	}
	return p[0], p[1], p[2], true
}

// ValidID reports whether id has the namespace:catalogItemId:appName form.
func ValidID(id string) bool { _, _, _, ok := splitID(id); return ok }

// manifestDir can be overridden in tests.
var manifestDir = func() string {
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, "Epic", "EpicGamesLauncher", "Data", "Manifests")
}

type manifest struct {
	DisplayName         string   `json:"DisplayName"`
	AppName             string   `json:"AppName"`
	CatalogNamespace    string   `json:"CatalogNamespace"`
	CatalogItemID       string   `json:"CatalogItemId"`
	MainGameAppName     string   `json:"MainGameAppName"`
	AppCategories       []string `json:"AppCategories"`
	IsIncompleteInstall bool     `json:"bIsIncompleteInstall"`
}

// parseManifest returns the game ID and name, or ok=false for non-games
// (DLC, add-ons, apps) and unfinished installs.
func parseManifest(data []byte) (id, name string, ok bool) {
	var m manifest
	if json.Unmarshal(data, &m) != nil {
		return "", "", false
	}
	if m.IsIncompleteInstall || m.DisplayName == "" || (m.MainGameAppName != "" && m.MainGameAppName != m.AppName) {
		return "", "", false
	}
	isGame := false
	for _, c := range m.AppCategories {
		if c == "games" {
			isGame = true
		}
	}
	id = makeID(m.CatalogNamespace, m.CatalogItemID, m.AppName)
	if !isGame || !ValidID(id) {
		return "", "", false
	}
	return id, m.DisplayName, true
}

type mancpn struct {
	AppName          string `json:"AppName"`
	CatalogItemID    string `json:"CatalogItemId"`
	CatalogNamespace string `json:"CatalogNamespace"`
}

// scanFolder finds Epic games installed under dir by their .egstore\*.mancpn
// files (written into every Epic install). The folder name is used as the title.
func scanFolder(dir string) (ids, names []string) {
	for _, pattern := range []string{filepath.Join(".egstore", "*.mancpn"), filepath.Join("*", ".egstore", "*.mancpn")} {
		files, _ := filepath.Glob(filepath.Join(dir, pattern))
		for _, f := range files {
			data, err := os.ReadFile(f)
			var m mancpn
			if err != nil || json.Unmarshal(data, &m) != nil {
				continue
			}
			id := makeID(m.CatalogNamespace, m.CatalogItemID, m.AppName)
			if !ValidID(id) {
				continue
			}
			ids = append(ids, id)
			names = append(names, filepath.Base(filepath.Dir(filepath.Dir(f))))
		}
	}
	return ids, names
}

// Provider lists installed Epic games.
type Provider struct{}

// Installed lists games from the launcher's manifest files plus any folders
// the user added. Epic not installed is not an error.
func (Provider) Installed() ([]games.Game, error) {
	files, _ := filepath.Glob(filepath.Join(manifestDir(), "*.item"))
	var out []games.Game
	seen := map[string]bool{}
	add := func(id, name string) {
		if seen[id] {
			return
		}
		seen[id] = true
		gid := id
		out = append(out, games.Game{Store: "epic", ID: gid, Name: name, Launch: func() error { return Launch(gid) }})
	}
	for _, f := range files {
		if data, err := os.ReadFile(f); err == nil {
			if id, name, ok := parseManifest(data); ok {
				add(id, name)
			}
		}
	}
	for _, dir := range locations.List("epic") {
		ids, names := scanFolder(dir)
		for i := range ids {
			add(ids[i], names[i])
		}
	}
	return out, nil
}

// Scan re-checks this PC for installed Epic games and returns a report.
func Scan() []string {
	files, _ := filepath.Glob(filepath.Join(manifestDir(), "*.item"))
	out := []string{"Epic launcher manifests: " + manifestDir() + " (" + strconv.Itoa(len(files)) + " files)"}
	if _, err := os.Stat(manifestDir()); err != nil {
		out[0] = "Epic launcher manifests folder not found (" + manifestDir() + ")"
	}
	if extra := locations.List("epic"); len(extra) > 0 {
		n := 0
		for _, d := range extra {
			ids, _ := scanFolder(d)
			n += len(ids)
		}
		out = append(out, "Folders you added: "+strings.Join(extra, "; "), "Games found in those folders: "+strconv.Itoa(n))
	}
	inst, _ := Provider{}.Installed()
	out = append(out, "Installed games found: "+strconv.Itoa(len(inst)))
	if len(inst) == 0 {
		out = append(out, "No Epic games found. Use \"Add folder...\" and choose the folder your Epic games are installed in (each game folder contains a .egstore folder).")
	}
	return out
}

// Launch starts a game through the Epic launcher (which also offers to
// install it if it isn't installed).
func Launch(id string) error {
	ns, item, app, ok := splitID(id)
	if !ok {
		return errors.New("invalid epic id")
	}
	return platform.OpenURL("com.epicgames.launcher://apps/" + ns + "%3A" + item + "%3A" + app + "?action=launch&silent=true")
}
