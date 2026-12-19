package steam

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/platform"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/vdf"
)

// This file builds a library without a Web API key, from the files the Steam
// client keeps for the signed-in account. It covers every game that has been
// played (play time, last played, achievements) plus installed games, but cannot
// see games that are owned and never played or installed.

const steamID64Base = 76561197960265728

// AccountNumber turns a SteamID64 into the account folder name under userdata.
func AccountNumber(steamID string) (string, error) {
	if !steamID64Re.MatchString(steamID) {
		return "", errors.New("invalid SteamID64")
	}
	n, err := strconv.ParseUint(steamID, 10, 64)
	if err != nil || n <= steamID64Base {
		return "", errors.New("invalid SteamID64")
	}
	return strconv.FormatUint(n-steamID64Base, 10), nil
}

type localGame struct {
	AppID      string
	Minutes    int
	LastPlayed int64
}

// parseLocalConfig reads play time and last played per app from localconfig.vdf.
func parseLocalConfig(src string) ([]localGame, error) {
	root, err := vdf.Parse(src)
	if err != nil {
		return nil, err
	}
	n := root["UserLocalConfigStore"]
	for _, k := range []string{"Software", "Valve", "Steam", "apps"} {
		n = n.Children[k]
	}
	var out []localGame
	for id, a := range n.Children {
		if !ValidAppID(id) {
			continue
		}
		lg := localGame{AppID: id}
		lg.Minutes, _ = strconv.Atoi(a.Children["Playtime"].Value)
		lg.LastPlayed, _ = strconv.ParseInt(a.Children["LastPlayed"].Value, 10, 64)
		if lg.Minutes > 0 || lg.LastPlayed > 0 {
			out = append(out, lg)
		}
	}
	return out, nil
}

// parseLocalAchievements reads the achievement counts Steam caches for one app:
// [["achievements",{"data":{"nTotal":N,"nAchieved":M}}], ...]
func parseLocalAchievements(data []byte) (Achievements, bool) {
	var entries []json.RawMessage
	if json.Unmarshal(data, &entries) != nil {
		return Achievements{}, false
	}
	for _, e := range entries {
		var pair []json.RawMessage
		if json.Unmarshal(e, &pair) != nil || len(pair) != 2 {
			continue
		}
		var name string
		if json.Unmarshal(pair[0], &name) != nil || name != "achievements" {
			continue
		}
		var v struct {
			Data struct {
				Total    int `json:"nTotal"`
				Achieved int `json:"nAchieved"`
			} `json:"data"`
		}
		if json.Unmarshal(pair[1], &v) == nil && v.Data.Total > 0 {
			return Achievements{Done: v.Data.Achieved, Total: v.Data.Total}, true
		}
	}
	return Achievements{}, false
}

// ---- names (the local files carry none) ----

// storeBase and namesPath can be overridden in tests.
var (
	storeBase = "https://store.steampowered.com"
	namesPath = func() (string, error) {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "RandomSteamLauncher", "names.json"), nil
	}
	namesMu       sync.Mutex
	namesResolver bool                      // a background lookup is running
	nameDelay     = 1500 * time.Millisecond // stays well under the store's informal request limit
)

// nameInfo is what the store told us about an app. Kind "" with an empty Name
// means the store doesn't know it (removed), so it is not asked again.
type nameInfo struct {
	Name string `json:"name"`
	Kind string `json:"type"`
}

func loadNames() map[string]nameInfo {
	m := map[string]nameInfo{}
	if p, err := namesPath(); err == nil {
		if data, err := os.ReadFile(p); err == nil {
			json.Unmarshal(data, &m)
		}
	}
	return m
}

func saveNames(m map[string]nameInfo) {
	p, err := namesPath()
	if err != nil {
		return
	}
	data, _ := json.Marshal(m)
	os.MkdirAll(filepath.Dir(p), 0o755)
	tmp := p + ".tmp"
	if os.WriteFile(tmp, data, 0o644) == nil {
		os.Rename(tmp, p)
	}
}

// maxNameLookups caps the store requests started by one library load.
const maxNameLookups = 150

// resolveNames looks up apps the store hasn't been asked about, politely, in
// the background. Results are kept in names.json (app id -> name and type only).
func resolveNames(ids []string) {
	namesMu.Lock()
	if namesResolver || len(ids) == 0 {
		namesMu.Unlock()
		return
	}
	namesResolver = true
	namesMu.Unlock()
	go func() {
		defer func() { namesMu.Lock(); namesResolver = false; namesMu.Unlock() }()
		if len(ids) > maxNameLookups {
			ids = ids[:maxNameLookups]
		}
		names := loadNames()
		for _, id := range ids {
			info, ok := fetchName(id)
			if !ok {
				break // network trouble: stop and retry next time
			}
			names[id] = info
			time.Sleep(nameDelay)
		}
		saveNames(names)
	}()
}

// fetchName asks the store for one app's name and type (no key needed).
func fetchName(id string) (nameInfo, bool) {
	resp, err := httpClient.Get(storeBase + "/api/appdetails?filters=basic&appids=" + url.QueryEscape(id))
	if err != nil {
		return nameInfo{}, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nameInfo{}, false
	}
	var r map[string]struct {
		Success bool `json:"success"`
		Data    struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"data"`
	}
	if json.NewDecoder(resp.Body).Decode(&r) != nil {
		return nameInfo{}, false
	}
	e, ok := r[id]
	if !ok || !e.Success {
		return nameInfo{}, true // unknown to the store: remember so we stop asking
	}
	return nameInfo{Name: e.Data.Name, Kind: e.Data.Type}, true
}

// skipKinds are store types that are not games a person would play.
var skipKinds = map[string]bool{"dlc": true, "music": true, "video": true, "series": true, "episode": true, "advertising": true, "hardware": true, "mod": true, "demo": true}

// LocalLibrary builds the library for an account from this PC's Steam files.
// pending is how many played apps still have no name (they show as "App <id>"
// until a background lookup finishes; load the list again to pick them up).
func LocalLibrary(steamID string) (list []games.OwnedGame, pending int, err error) {
	acct, err := AccountNumber(steamID)
	if err != nil {
		return nil, 0, err
	}
	root, err := platform.SteamPath()
	if err != nil {
		return nil, 0, err
	}
	cfg := filepath.Join(root, "userdata", acct, "config")
	data, err := os.ReadFile(filepath.Join(cfg, "localconfig.vdf"))
	if err != nil {
		return nil, 0, errors.New("this PC has no local Steam data for that account")
	}
	played, err := parseLocalConfig(string(data))
	if err != nil {
		return nil, 0, err
	}

	installed, _ := Provider{}.Installed()
	byID := map[string]games.OwnedGame{}
	for _, g := range installed {
		byID[g.ID] = games.OwnedGame{ID: g.ID, Name: g.Name, Installed: true}
	}
	names := loadNames()
	var unknown []string
	for _, p := range played {
		g, have := byID[p.AppID]
		g.ID, g.PlaytimeMinutes, g.LastPlayed, g.Stats = p.AppID, p.Minutes, p.LastPlayed, true
		if !have {
			info, known := names[p.AppID]
			switch {
			case known && skipKinds[info.Kind]:
				continue
			case known && info.Name != "":
				g.Name = info.Name
			default:
				g.Name = "App " + p.AppID
				if !known {
					unknown = append(unknown, p.AppID)
				}
			}
		}
		if a, ok := localAchievementsFor(cfg, p.AppID); ok {
			g.AchDone, g.AchTotal = a.Done, a.Total
		}
		byID[p.AppID] = g
	}
	for id, g := range byID {
		if IsTool(id, g.Name) {
			continue
		}
		list = append(list, g)
	}
	sort.Slice(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	resolveNames(unknown)
	return list, len(unknown), nil
}

func localAchievementsFor(cfg, appid string) (Achievements, bool) {
	data, err := os.ReadFile(filepath.Join(cfg, "librarycache", appid+".json"))
	if err != nil {
		return Achievements{}, false
	}
	return parseLocalAchievements(data)
}
