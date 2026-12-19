package steam

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestAccountNumber(t *testing.T) {
	if n, err := AccountNumber("76561197960265729"); err != nil || n != "1" {
		t.Fatalf("got %q %v", n, err)
	}
	for _, bad := range []string{"", "123", "76561197960265728", "abc76561198000000001"} {
		if _, err := AccountNumber(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

const sampleLocalConfig = `"UserLocalConfigStore" { "Software" { "Valve" { "Steam" { "apps" {
	"620" { "LastPlayed" "1700000000" "Playtime" "120" }
	"730" { "Playtime" "0" }
	"10"  { "LastPlayed" "1600000000" }
	"abc" { "Playtime" "5" }
} } } } }`

func TestParseLocalConfig(t *testing.T) {
	list, err := parseLocalConfig(sampleLocalConfig)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]localGame{}
	for _, g := range list {
		got[g.AppID] = g
	}
	if len(got) != 2 || got["620"].Minutes != 120 || got["620"].LastPlayed != 1700000000 || got["10"].LastPlayed != 1600000000 {
		t.Fatalf("got %+v", got)
	}
}

func TestParseLocalAchievements(t *testing.T) {
	a, ok := parseLocalAchievements([]byte(`[["achievementmap",{"x":1}],["achievements",{"version":2,"data":{"nTotal":50,"nAchieved":12}}]]`))
	if !ok || a.Done != 12 || a.Total != 50 {
		t.Fatalf("got %+v %v", a, ok)
	}
	if _, ok := parseLocalAchievements([]byte(`[["achievements",{"data":{"nTotal":0,"nAchieved":0}}]]`)); ok {
		t.Error("accepted a game with no achievements")
	}
	if _, ok := parseLocalAchievements([]byte(`not json`)); ok {
		t.Error("accepted junk")
	}
}

func TestFetchNameAndResolve(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("appids") {
		case "620":
			w.Write([]byte(`{"620":{"success":true,"data":{"name":"Portal 2","type":"game"}}}`))
		case "999":
			w.Write([]byte(`{"999":{"success":false}}`))
		default:
			http.Error(w, "no", 500)
		}
	}))
	defer ts.Close()
	oldBase, oldPath, oldDelay := storeBase, namesPath, nameDelay
	storeBase, nameDelay = ts.URL, time.Millisecond
	file := filepath.Join(t.TempDir(), "names.json")
	namesPath = func() (string, error) { return file, nil }
	defer func() { storeBase, namesPath, nameDelay = oldBase, oldPath, oldDelay }()

	if i, ok := fetchName("620"); !ok || i.Name != "Portal 2" || i.Kind != "game" {
		t.Fatalf("got %+v %v", i, ok)
	}
	if i, ok := fetchName("999"); !ok || i.Name != "" {
		t.Fatalf("unknown app: %+v %v", i, ok)
	}
	if _, ok := fetchName("1"); ok {
		t.Fatal("server error should report failure")
	}

	resolveNames([]string{"620", "999"})
	for i := 0; i < 200; i++ {
		namesMu.Lock()
		busy := namesResolver
		namesMu.Unlock()
		if !busy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	m := loadNames()
	if m["620"].Name != "Portal 2" {
		t.Fatalf("names not saved: %+v", m)
	}
	if _, ok := m["999"]; !ok {
		t.Fatal("unknown app should be remembered so it isn't asked again")
	}
}
