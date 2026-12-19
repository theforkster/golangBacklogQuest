package steam

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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
		w.Write([]byte(`{"response":{"games":[{"appid":620,"name":"Portal 2","playtime_forever":120,"rtime_last_played":1700000000},{"appid":228980,"name":"Steamworks Common Redistributables"},{"appid":10,"name":"Counter-Strike"}]}}`))
	}))
	defer ts.Close()
	old := apiBase
	apiBase = ts.URL
	defer func() { apiBase = old }()

	g, err := FetchOwnedGames("k", "76561198000000001")
	if err != nil || len(g) != 2 || g[0].Name != "Counter-Strike" || g[1].ID != "620" || g[1].PlaytimeMinutes != 120 || g[1].LastPlayed != 1700000000 || !g[1].Stats {
		t.Fatalf("got %v %v", g, err)
	}
	if _, err := FetchOwnedGames("bad", "76561198000000001"); err == nil || strings.Contains(err.Error(), "bad") {
		t.Fatalf("want key rejected without leaking key, got %v", err)
	}
	if _, err := FetchOwnedGames("k", "notanid"); err == nil {
		t.Fatal("want invalid id error")
	}
}

func TestFetchAchievements(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("appid") {
		case "620":
			w.Write([]byte(`{"playerstats":{"success":true,"achievements":[{"achieved":1},{"achieved":0},{"achieved":1},{"achieved":0}]}}`))
		case "10":
			w.Write([]byte(`{"playerstats":{"success":false,"error":"Requested app has no stats"}}`))
		default:
			http.Error(w, "no", 400)
		}
	}))
	defer ts.Close()
	old := apiBase
	apiBase = ts.URL
	defer func() { apiBase = old }()

	got := FetchAchievements("k", "76561198000000001", []string{"620", "10", "99", "x;y"})
	if len(got) != 1 || got["620"] != (Achievements{Done: 2, Total: 4}) {
		t.Fatalf("got %v", got)
	}
	if len(FetchAchievements("", "76561198000000001", []string{"620"})) != 0 {
		t.Fatal("no key should return nothing")
	}
}

func TestParseAccounts(t *testing.T) {
	src := `"users" {
		"76561198000000003" { "AccountName" "kid" "PersonaName" "Kiddo" "MostRecent" "0" }
		"76561198000000001" { "AccountName" "dad" "MostRecent" "0" }
		"76561198000000002" { "PersonaName" "Me" "MostRecent" "1" } }`
	list, err := parseAccounts(src)
	if err != nil || len(list) != 3 || list[0].Persona != "Me" || list[1].Persona != "dad" || list[2].Persona != "Kiddo" {
		t.Fatalf("got %+v %v", list, err)
	}
}

func TestFetchOwnedGamesErrors(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("skip_unvetted_apps") != "false" {
			t.Error("skip_unvetted_apps not sent")
		}
		w.Write([]byte(`{"response":{}}`)) // what Steam sends for a non-public profile
	}))
	defer ts.Close()
	old := apiBase
	apiBase = ts.URL
	defer func() { apiBase = old }()
	if _, err := FetchOwnedGames("k", "76561198000000001"); !errors.Is(err, ErrNoGames) {
		t.Fatalf("got %v", err)
	}
	if _, err := FetchOwnedGames("", "76561198000000001"); !errors.Is(err, ErrNoKey) {
		t.Fatalf("got %v", err)
	}
}
