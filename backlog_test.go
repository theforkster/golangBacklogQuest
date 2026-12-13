package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func tempBacklog(t *testing.T) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "sub", "backlog.json")
	old := backlogPath
	backlogPath = func() (string, error) { return p, nil }
	t.Cleanup(func() { backlogPath = old })
}

func TestParseEnv(t *testing.T) {
	m := parseEnv("# c\nSTEAM_API_KEY='abc'\nexport B=\"x y\"\nC=plain\n\nbad\n")
	if m["STEAM_API_KEY"] != "abc" || m["B"] != "x y" || m["C"] != "plain" {
		t.Fatalf("got %v", m)
	}
}

func TestParseLoginUsers(t *testing.T) {
	src := `"users" { "76561198000000001" { "MostRecent" "0" } "76561198000000002" { "MostRecent" "1" } }`
	id, err := parseLoginUsers(src)
	if err != nil || id != "76561198000000002" {
		t.Fatalf("got %q %v", id, err)
	}
	id, _ = parseLoginUsers(`"users" { "76561198000000009" { "MostRecent" "0" } }`)
	if id != "76561198000000009" {
		t.Fatalf("fallback got %q", id)
	}
}

func TestFetchOwnedGames(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "k" || r.URL.Query().Get("steamid") != "76561198000000001" {
			http.Error(w, "no", 403)
			return
		}
		w.Write([]byte(`{"response":{"games":[{"appid":620,"name":"Portal 2","playtime_forever":120},{"appid":228980,"name":"Steamworks Common Redistributables"},{"appid":10,"name":"Counter-Strike"}]}}`))
	}))
	defer ts.Close()
	old := steamAPIBase
	steamAPIBase = ts.URL
	defer func() { steamAPIBase = old }()

	g, err := fetchOwnedGames("k", "76561198000000001")
	if err != nil || len(g) != 2 || g[0].Name != "Counter-Strike" || g[1].AppID != "620" || g[1].PlaytimeMinutes != 120 {
		t.Fatalf("got %v %v", g, err)
	}
	if _, err := fetchOwnedGames("bad", "76561198000000001"); err == nil || strings.Contains(err.Error(), "bad") {
		t.Fatalf("want key rejected without leaking key, got %v", err)
	}
	if _, err := fetchOwnedGames("k", "notanid"); err == nil {
		t.Fatal("want invalid id error")
	}
}

func TestBacklogRoundTrip(t *testing.T) {
	tempBacklog(t)
	if _, err := pickRandomBacklogEntry(); err != errEmptyBacklog {
		t.Fatalf("want empty error, got %v", err)
	}
	a := BacklogEntry{"steam", "620", "Portal 2"}
	b := BacklogEntry{"steam", "10", "Counter-Strike"}
	for _, e := range []BacklogEntry{a, b, a} { // duplicate ignored
		if err := addToBacklog(e); err != nil {
			t.Fatal(err)
		}
	}
	l, _ := loadBacklog()
	if len(l) != 2 {
		t.Fatalf("got %v", l)
	}
	e, err := pickRandomBacklogEntry()
	if err != nil || (e != a && e != b) {
		t.Fatalf("pick %v %v", e, err)
	}
	removeFromBacklog("steam", "620")
	l, _ = loadBacklog()
	if len(l) != 1 || l[0] != b {
		t.Fatalf("got %v", l)
	}
}

func TestUIServerAuth(t *testing.T) {
	tempBacklog(t)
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
