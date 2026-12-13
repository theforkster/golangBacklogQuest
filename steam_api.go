package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// steamAPIBase can be overridden in tests.
var steamAPIBase = "https://api.steampowered.com"

var steamHTTP = &http.Client{Timeout: 10 * time.Second}

// OwnedGame is a game in the user's Steam library (installed or not).
type OwnedGame struct {
	AppID           string `json:"appid"`
	Name            string `json:"name"`
	PlaytimeMinutes int    `json:"playtime_minutes"`
}

var steamID64Re = regexp.MustCompile(`^\d{17}$`)

func steamGet(path string, q url.Values, v any) error {
	resp, err := steamHTTP.Get(steamAPIBase + path + "?" + q.Encode())
	if err != nil {
		// Strip the URL (it contains the API key) from the error.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("steam api request failed: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return errors.New("steam api rejected the key (check STEAM_API_KEY)")
	default:
		return fmt.Errorf("steam api returned status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// fetchOwnedGames lists every game on the account. The profile's game details
// must be public, otherwise Steam returns an empty response.
func fetchOwnedGames(key, steamID string) ([]OwnedGame, error) {
	if key == "" {
		return nil, errors.New("STEAM_API_KEY not set (put it in .env)")
	}
	if !steamID64Re.MatchString(steamID) {
		return nil, errors.New("invalid SteamID64")
	}
	var r struct {
		Response struct {
			Games []struct {
				AppID    uint64 `json:"appid"`
				Name     string `json:"name"`
				Playtime int    `json:"playtime_forever"`
			} `json:"games"`
		} `json:"response"`
	}
	q := url.Values{"key": {key}, "steamid": {steamID}, "include_appinfo": {"1"}, "include_played_free_games": {"1"}, "format": {"json"}}
	if err := steamGet("/IPlayerService/GetOwnedGames/v1/", q, &r); err != nil {
		return nil, err
	}
	if len(r.Response.Games) == 0 {
		return nil, errors.New("no games returned: set your Steam profile's game details to public")
	}
	var out []OwnedGame
	for _, g := range r.Response.Games {
		id := strconv.FormatUint(g.AppID, 10)
		if g.Name == "" || isSteamTool(id, g.Name) {
			continue
		}
		out = append(out, OwnedGame{AppID: id, Name: g.Name, PlaytimeMinutes: g.Playtime})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// resolveVanity turns a profile name (or a SteamID64) into a SteamID64.
func resolveVanity(key, name string) (string, error) {
	name = strings.TrimSpace(name)
	if steamID64Re.MatchString(name) {
		return name, nil
	}
	if key == "" {
		return "", errors.New("STEAM_API_KEY not set (put it in .env)")
	}
	var r struct {
		Response struct {
			Success int    `json:"success"`
			SteamID string `json:"steamid"`
		} `json:"response"`
	}
	if err := steamGet("/ISteamUser/ResolveVanityURL/v1/", url.Values{"key": {key}, "vanityurl": {name}}, &r); err != nil {
		return "", err
	}
	if r.Response.Success != 1 {
		return "", errors.New("profile name not found")
	}
	return r.Response.SteamID, nil
}

// parseLoginUsers returns the SteamID64 of the most recently used account in
// config/loginusers.vdf, falling back to the only/first account listed.
func parseLoginUsers(src string) (string, error) {
	v, err := parseVDF(src)
	if err != nil {
		return "", err
	}
	users := v["users"].Children
	first := ""
	for id, u := range users {
		if !steamID64Re.MatchString(id) {
			continue
		}
		if u.Children["MostRecent"].Value == "1" {
			return id, nil
		}
		if first == "" || id < first {
			first = id
		}
	}
	if first == "" {
		return "", errors.New("no steam accounts in loginusers.vdf")
	}
	return first, nil
}

// detectSteamID finds the locally logged-in Steam account.
func detectSteamID() (string, error) {
	root, err := steamPath()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(root, "config", "loginusers.vdf"))
	if err != nil {
		return "", err
	}
	return parseLoginUsers(string(data))
}
