package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type steamProvider struct{}

// Steam entries that have an appmanifest but are not games.
var steamIgnoredIDs = map[string]bool{
	"228980": true, // Steamworks Common Redistributables
}

var steamIgnoredNamePrefixes = []string{
	"Proton",
	"Steam Linux Runtime",
	"Steamworks Common",
	"Steam Controller Configs",
}

func isSteamTool(appid, name string) bool {
	if steamIgnoredIDs[appid] {
		return true
	}
	for _, p := range steamIgnoredNamePrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

var digitsRe = regexp.MustCompile(`^\d+$`)

// steamLaunch starts (or prompts to install) a game by appid. The id is
// validated as digits only so the URL can't be abused.
func steamLaunch(appid string) error {
	if !digitsRe.MatchString(appid) {
		return errors.New("invalid steam appid")
	}
	return openURL("steam://rungameid/" + appid)
}

// Installed lists fully installed Steam games across every library folder.
func (steamProvider) Installed() ([]Game, error) {
	root, err := steamPath()
	if err != nil {
		return nil, nil // Steam not installed: not an error, just no games
	}

	var games []Game
	seen := map[string]bool{}
	for _, lib := range steamLibraries(root) {
		dir := filepath.Join(lib, "steamapps")
		files, _ := filepath.Glob(filepath.Join(dir, "appmanifest_*.acf"))
		for _, f := range files {
			appid, name, ok := readManifest(f)
			if !ok || seen[appid] || isSteamTool(appid, name) {
				continue
			}
			seen[appid] = true
			id := appid
			games = append(games, Game{
				Store: "steam",
				ID:    id,
				Name:  name,
				Launch: func() error {
					// appid is digits only (validated in readManifest), so the URL is safe.
					return openURL("steam://rungameid/" + id)
				},
			})
		}
	}
	return games, nil
}

// steamLibraries returns every library folder, always including the Steam
// install folder itself.
func steamLibraries(steamRoot string) []string {
	libs := []string{steamRoot}
	data, err := os.ReadFile(filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"))
	if err != nil {
		return libs
	}
	vdf, err := parseVDF(string(data))
	if err != nil {
		return libs
	}
	lf, ok := vdf["libraryfolders"]
	if !ok {
		return libs
	}
	for _, entry := range lf.Children {
		var p string
		if entry.isBlock() {
			p = entry.Children["path"].Value // current format
		} else {
			p = entry.Value // old format: "1" "D:\\SteamLibrary"
		}
		if p != "" && !strings.EqualFold(filepath.Clean(p), filepath.Clean(steamRoot)) {
			libs = append(libs, p)
		}
	}
	return libs
}

// readManifest returns the appid and name of a fully installed app.
func readManifest(path string) (appid, name string, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", false
	}
	vdf, err := parseVDF(string(data))
	if err != nil {
		return "", "", false
	}
	st := vdf["AppState"].Children
	appid, name = st["appid"].Value, st["name"].Value
	if _, err := strconv.ParseUint(appid, 10, 64); err != nil || name == "" {
		return "", "", false
	}
	// StateFlags is a bitmask; bit 4 = fully installed.
	flags, err := strconv.Atoi(st["StateFlags"].Value)
	if err != nil || flags&4 == 0 {
		return "", "", false
	}
	return appid, name, true
}
