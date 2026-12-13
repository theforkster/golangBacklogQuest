package steam

import (
	"errors"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/platform"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/vdf"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Provider lists installed Steam games.
type Provider struct{}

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

func IsTool(appid, name string) bool {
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

// ValidAppID reports whether id is a digits-only Steam appid.
func ValidAppID(id string) bool { return digitsRe.MatchString(id) }

// Launch starts (or prompts to install) a game by appid. The id is
// validated as digits only so the URL can't be abused.
func Launch(appid string) error {
	if !digitsRe.MatchString(appid) {
		return errors.New("invalid steam appid")
	}
	return platform.OpenURL("steam://rungameid/" + appid)
}

// Installed lists fully installed Steam games across every library folder.
func (Provider) Installed() ([]games.Game, error) {
	root, err := platform.SteamPath()
	if err != nil {
		return nil, nil // Steam not installed: not an error, just no games
	}

	var list []games.Game
	seen := map[string]bool{}
	for _, lib := range steamLibraries(root) {
		dir := filepath.Join(lib, "steamapps")
		files, _ := filepath.Glob(filepath.Join(dir, "appmanifest_*.acf"))
		for _, f := range files {
			appid, name, ok := readManifest(f)
			if !ok || seen[appid] || IsTool(appid, name) {
				continue
			}
			seen[appid] = true
			id := appid
			list = append(list, games.Game{
				Store:  "steam",
				ID:     id,
				Name:   name,
				Launch: func() error { return Launch(id) },
			})
		}
	}
	return list, nil
}

// steamLibraries returns every library folder, always including the Steam
// install folder itself.
func steamLibraries(steamRoot string) []string {
	libs := []string{steamRoot}
	data, err := os.ReadFile(filepath.Join(steamRoot, "steamapps", "libraryfolders.vdf"))
	if err != nil {
		return libs
	}
	vdf, err := vdf.Parse(string(data))
	if err != nil {
		return libs
	}
	lf, ok := vdf["libraryfolders"]
	if !ok {
		return libs
	}
	for _, entry := range lf.Children {
		var p string
		if entry.IsBlock() {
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
	vdf, err := vdf.Parse(string(data))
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
