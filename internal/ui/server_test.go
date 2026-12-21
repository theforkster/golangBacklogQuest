package ui

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/auth"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/backlog"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/config"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/custom"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/locations"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/score"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/steam"
)

func TestUIServerAuth(t *testing.T) {
	defer backlog.SetPath(filepath.Join(t.TempDir(), "backlog.json"))()
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	get := func(path, token, host string) int {
		req, _ := http.NewRequest("GET", "http://"+s.addr+path, nil)
		if token != "" {
			req.Header.Set("X-Token", token)
		}
		if host != "" {
			req.Host = host
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := get("/api/backlog", "", ""); c != 403 {
		t.Fatalf("no token: %d", c)
	}
	if c := get("/api/backlog", s.token, "evil.example"); c != 403 {
		t.Fatalf("bad host: %d", c)
	}
	if c := get("/api/backlog", s.token, ""); c != 200 {
		t.Fatalf("ok: %d", c)
	}
	if c := get("/?t=wrong", "", ""); c != 403 {
		t.Fatalf("index bad token: %d", c)
	}
	resp, _ := http.Get(s.URL())
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("index: %d", resp.StatusCode)
	}
}

func TestAuthEndpointsRejectUnknownStore(t *testing.T) {
	defer backlog.SetPath(filepath.Join(t.TempDir(), "backlog.json"))()
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	do := func(method, path, body string) int {
		req, _ := http.NewRequest(method, "http://"+s.addr+path, strings.NewReader(body))
		req.Header.Set("X-Token", s.token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := do("POST", "/api/auth/start", `{"store":"origin"}`); c != 400 {
		t.Fatalf("start unknown store: %d", c)
	}
	if c := do("GET", "/api/auth/status?store=steam", ""); c != 400 { // steam needs no sign-in
		t.Fatalf("status steam: %d", c)
	}
	if c := do("GET", "/api/owned?store=origin", ""); c != 400 {
		t.Fatalf("owned unknown store: %d", c)
	}
	if c := do("POST", "/api/backlog/add", `{"store":"epic","id":"a;b","name":"x"}`); c != 400 {
		t.Fatalf("add bad epic id: %d", c)
	}
	if c := do("POST", "/api/backlog/add", `{"store":"epic","id":"ns:item:App","name":"x"}`); c != 200 {
		t.Fatalf("add good epic id: %d", c)
	}
}

func TestCustomGamesAPI(t *testing.T) {
	dir := t.TempDir()
	defer backlog.SetPath(filepath.Join(dir, "backlog.json"))()
	defer custom.SetPath(filepath.Join(dir, "custom.json"))()
	exe := filepath.Join(dir, "old.exe")
	os.WriteFile(exe, []byte("x"), 0o644)
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	call := func(method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, "http://"+s.addr+path, strings.NewReader(body))
		req.Header.Set("X-Token", s.token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if c, _ := call("POST", "/api/custom/add", `{"name":"Old","path":"relative.exe"}`); c != 400 {
		t.Fatalf("relative path: %d", c)
	}
	c, b := call("POST", "/api/custom/add", `{"name":"Old","path":`+strconv.Quote(exe)+`}`)
	if c != 200 {
		t.Fatalf("add: %d %s", c, b)
	}
	var added struct{ ID string }
	json.Unmarshal([]byte(b), &added)
	if _, b := call("GET", "/api/owned?store=custom", ""); !strings.Contains(b, `"installed":true`) || !strings.Contains(b, added.ID) || strings.Contains(b, "steamid") {
		t.Fatalf("owned: %s", b)
	}
	if c, _ := call("POST", "/api/backlog/add", `{"store":"custom","id":"`+added.ID+`","name":"Old"}`); c != 200 {
		t.Fatalf("backlog add: %d", c)
	}
	if c, _ := call("POST", "/api/custom/remove", `{"id":"../x"}`); c != 400 {
		t.Fatalf("remove bad id: %d", c)
	}
	if c, _ := call("POST", "/api/custom/remove", `{"id":"`+added.ID+`"}`); c != 200 {
		t.Fatalf("remove: %d", c)
	}
	if l, _ := backlog.Load(); len(l) != 0 {
		t.Fatalf("removed game still in backlog: %v", l)
	}
}

func TestAddManyEndpoint(t *testing.T) {
	defer backlog.SetPath(filepath.Join(t.TempDir(), "backlog.json"))()
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	post := func(body string) int {
		req, _ := http.NewRequest("POST", "http://"+s.addr+"/api/backlog/addmany", strings.NewReader(body))
		req.Header.Set("X-Token", s.token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := post(`{"entries":[{"store":"steam","id":"620","name":"Portal 2"},{"store":"gog","id":"5","name":"G"}]}`); c != 200 {
		t.Fatalf("good batch: %d", c)
	}
	if c := post(`{"entries":[{"store":"steam","id":"7","name":"ok"},{"store":"steam","id":"x;y","name":"bad"}]}`); c != 400 {
		t.Fatalf("batch with a bad entry: %d", c)
	}
	if l, _ := backlog.Load(); len(l) != 2 {
		t.Fatalf("bad batch must add nothing, got %v", l)
	}
}

func TestClearEndpoint(t *testing.T) {
	defer backlog.SetPath(filepath.Join(t.TempDir(), "backlog.json"))()
	backlog.Add(backlog.Entry{Store: "steam", ID: "620", Name: "Portal 2"})
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req, _ := http.NewRequest("POST", "http://"+s.addr+"/api/backlog/clear", nil)
	if resp, _ := http.DefaultClient.Do(req); resp.StatusCode != 403 { // no token
		t.Fatalf("no token: %d", resp.StatusCode)
	}
	req.Header.Set("X-Token", s.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("clear: %v %v", resp, err)
	}
	if l, _ := backlog.Load(); len(l) != 0 {
		t.Fatalf("not cleared: %v", l)
	}
}

func TestConsoleGameAPI(t *testing.T) {
	dir := t.TempDir()
	defer backlog.SetPath(filepath.Join(dir, "backlog.json"))()
	defer custom.SetPath(filepath.Join(dir, "custom.json"))()
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	call := func(method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, "http://"+s.addr+path, strings.NewReader(body))
		req.Header.Set("X-Token", s.token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if c, _ := call("POST", "/api/custom/add", `{"name":"Zelda"}`); c != 400 {
		t.Fatalf("no path and no console: %d", c)
	}
	c, b := call("POST", "/api/custom/add", `{"name":"Zelda","platform":"Nintendo Switch"}`)
	if c != 200 {
		t.Fatalf("add console: %d %s", c, b)
	}
	if _, b := call("GET", "/api/owned?store=custom", ""); !strings.Contains(b, `"platform":"Nintendo Switch"`) || !strings.Contains(b, `"installed":true`) {
		t.Fatalf("owned: %s", b)
	}
}

func TestScanEndpointsAndLocalFallback(t *testing.T) {
	dir := t.TempDir()
	defer backlog.SetPath(filepath.Join(dir, "backlog.json"))()
	defer locations.SetPath(filepath.Join(dir, "loc.json"))()
	t.Setenv("STEAM_API_KEY", "") // no key: the account side can't be used
	ident := func(b []byte) ([]byte, error) { return b, nil }
	defer auth.SetForTest(filepath.Join(dir, "a.bin"), ident, ident)() // no saved key either
	oldLocal := localLibrary
	localLibrary = func(string) ([]games.OwnedGame, int, error) { return nil, 0, errors.New("no local data") }
	defer func() { localLibrary = oldLocal }()
	oldAcc := accounts
	accounts = func() ([]steam.Account, error) {
		return []steam.Account{{ID: "76561198000000002", Persona: "Me", MostRecent: true}}, nil
	}
	defer func() { accounts = oldAcc }()
	lib := filepath.Join(dir, "SteamLibrary")
	os.MkdirAll(filepath.Join(lib, "steamapps"), 0o755)
	os.WriteFile(filepath.Join(lib, "steamapps", "appmanifest_999999991.acf"),
		[]byte(`"AppState" { "appid" "999999991" "name" "Hand Added Game" "StateFlags" "4" }`), 0o644)
	if err := locations.Add("steam", lib); err != nil {
		t.Fatal(err)
	}
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	call := func(method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, "http://"+s.addr+path, strings.NewReader(body))
		req.Header.Set("X-Token", s.token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	if c, _ := call("POST", "/api/scan", `{"store":"custom"}`); c != 400 {
		t.Fatalf("scan unknown store: %d", c)
	}
	if c, _ := call("GET", "/api/scan/folders?store=origin", ""); c != 400 {
		t.Fatalf("folders unknown store: %d", c)
	}
	c, b := call("POST", "/api/scan", `{"store":"steam"}`)
	if c != 200 || !strings.Contains(b, "Installed games found") || !strings.Contains(b, "Folders you added") {
		t.Fatalf("scan: %d %s", c, b)
	}
	// with no API key the Steam tab still lists installed games, with a warning
	_, b = call("GET", "/api/owned?store=steam", "")
	if !strings.Contains(b, "Hand Added Game") || !strings.Contains(b, `"warning"`) || strings.Contains(b, `"error"`) {
		t.Fatalf("fallback: %s", b)
	}
	if c, b := call("POST", "/api/scan/clearfolders", `{"store":"steam"}`); c != 200 || strings.Contains(b, "Folders you added") {
		t.Fatalf("clear: %d %s", c, b)
	}
	if len(locations.List("steam")) != 0 {
		t.Fatal("folders not cleared")
	}
}

func TestProfileEndpoint(t *testing.T) {
	defer backlog.SetPath(filepath.Join(t.TempDir(), "backlog.json"))()
	defer score.SetPath(filepath.Join(t.TempDir(), "score.json"))()
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req, _ := http.NewRequest("GET", "http://"+s.addr+"/api/profile", nil)
	req.Header.Set("X-Token", s.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r struct {
		Score   struct{ Points int64 } `json:"score"`
		Backlog int                    `json:"backlog"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&r) != nil || r.Score.Points != 0 || r.Backlog != 0 {
		t.Fatalf("status %d %+v", resp.StatusCode, r)
	}
}

func TestSteamKeyAndAccounts(t *testing.T) {
	t.Setenv("STEAM_API_KEY", "")
	defer backlog.SetPath(filepath.Join(t.TempDir(), "backlog.json"))()
	ident := func(b []byte) ([]byte, error) { return b, nil }
	defer auth.SetForTest(filepath.Join(t.TempDir(), "a.bin"), ident, ident)()
	oldAcc := accounts
	accounts = func() ([]steam.Account, error) {
		return []steam.Account{{ID: "76561198000000002", Persona: "Me", MostRecent: true}, {ID: "76561198000000003", Persona: "Kiddo"}}, nil
	}
	defer func() { accounts = oldAcc }()
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	call := func(method, path, body string) (int, string) {
		req, _ := http.NewRequest(method, "http://"+s.addr+path, strings.NewReader(body))
		req.Header.Set("X-Token", s.token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
	const key = "0123456789abcdef0123456789ABCDEF"
	if c, _ := call("POST", "/api/steam/key", `{"key":"nope"}`); c != 400 {
		t.Fatalf("bad key accepted: %d", c)
	}
	if c, _ := call("POST", "/api/steam/key", `{"key":"`+key+`"}`); c != 200 {
		t.Fatalf("save: %d", c)
	}
	if config.KeySource() != "saved" && config.KeySource() != "file" {
		t.Fatalf("source %q", config.KeySource())
	}
	c, body := call("GET", "/api/steam/status", "")
	if c != 200 || strings.Contains(body, key) || strings.Contains(body, "7656119") || !strings.Contains(body, "Kiddo") {
		t.Fatalf("status leaked or wrong: %s", body)
	}
	if c, _ := call("POST", "/api/steam/account", `{"index":1}`); c != 200 {
		t.Fatalf("switch: %d", c)
	}
	if c, _ := call("POST", "/api/steam/account", `{"index":5}`); c != 400 {
		t.Fatalf("bad index: %d", c)
	}
	if _, body := call("GET", "/api/steam/status", ""); !strings.Contains(body, `"current":1`) {
		t.Fatalf("not switched: %s", body)
	}
	call("POST", "/api/steam/forgetkey", "")
	if _, ok, _ := auth.Get(steamKeyStore); ok {
		t.Fatal("key not forgotten")
	}
}

func TestAddShared(t *testing.T) {
	old := installedProviders["steam"]
	installedProviders["steam"] = fakeProvider{{Store: "steam", ID: "1", Name: "Owned"}, {Store: "steam", ID: "2", Name: "Shared"}}
	defer func() { installedProviders["steam"] = old }()
	out := addShared([]games.OwnedGame{{ID: "1", Name: "Owned"}, {ID: "3", Name: "Other"}})
	if len(out) != 3 || out[2].ID != "2" || !out[2].Shared || !out[2].Installed || out[0].Shared {
		t.Fatalf("got %+v", out)
	}
}

type fakeProvider []games.Game

func (f fakeProvider) Installed() ([]games.Game, error) { return f, nil }

func TestSteamLocalModeWithoutKey(t *testing.T) {
	dir := t.TempDir()
	defer backlog.SetPath(filepath.Join(dir, "backlog.json"))()
	defer score.SetPath(filepath.Join(dir, "score.json"))()
	t.Setenv("STEAM_API_KEY", "")
	ident := func(b []byte) ([]byte, error) { return b, nil }
	defer auth.SetForTest(filepath.Join(dir, "a.bin"), ident, ident)()
	oldLocal, oldAcc := localLibrary, accounts
	localLibrary = func(string) ([]games.OwnedGame, int, error) {
		return []games.OwnedGame{{ID: "620", Name: "Portal 2", PlaytimeMinutes: 120, Stats: true}, {ID: "7", Name: "App 7"}}, 1, nil
	}
	accounts = func() ([]steam.Account, error) {
		return []steam.Account{{ID: "76561198000000002", Persona: "Me", MostRecent: true}}, nil
	}
	defer func() { localLibrary, accounts = oldLocal, oldAcc }()
	s, err := startUIServer()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	req, _ := http.NewRequest("GET", "http://"+s.addr+"/api/owned?store=steam", nil)
	req.Header.Set("X-Token", s.token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	body := string(b)
	if !strings.Contains(body, "Portal 2") || !strings.Contains(body, `"needKey":true`) || !strings.Contains(body, "Add an API key") || !strings.Contains(body, "Looking up 1 game names") || strings.Contains(body, `"error"`) {
		t.Fatalf("local mode: %s", body)
	}
}
