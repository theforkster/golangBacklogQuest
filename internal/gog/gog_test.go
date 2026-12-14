package gog

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/auth"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/locations"
)

func id(b []byte) ([]byte, error) { return b, nil }

func TestParseInstall(t *testing.T) {
	ok := map[string]string{"gameID": "1207658924", "gameName": "Game", "exe": `C:\GOG\Game\game.exe`, "path": `C:\GOG\Game`}
	if _, good := parseInstall(ok); !good && filepath.Separator == '\\' {
		t.Fatal("valid install rejected")
	}
	dlc := map[string]string{"gameID": "1", "gameName": "DLC", "exe": `C:\a\b.exe`, "path": `C:\a`, "dependsOn": "2"}
	if _, good := parseInstall(dlc); good {
		t.Fatal("DLC accepted")
	}
	bad := map[string]string{"gameID": "x1", "gameName": "G", "exe": "/a/b", "path": "/a"}
	if _, good := parseInstall(bad); good {
		t.Fatal("bad id accepted")
	}
	esc := map[string]string{"gameID": "1", "gameName": "G", "exe": "/etc/evil", "path": "/a/b"}
	if _, good := parseInstall(esc); good {
		t.Fatal("exe outside install dir accepted")
	}
}

func TestExtractCode(t *testing.T) {
	c, err := ExtractCode("https://embed.gog.com/on_login_success?origin=client&code=abc123", "")
	if err != nil || c != "abc123" {
		t.Fatalf("got %q %v", c, err)
	}
	if _, err := ExtractCode("https://embed.gog.com/on_login_success", ""); err == nil {
		t.Fatal("want error")
	}
}

func TestLoginAndOwned(t *testing.T) {
	defer auth.SetForTest(filepath.Join(t.TempDir(), "a.bin"), id, id)()
	var refreshed bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			q := r.URL.Query()
			if q.Get("grant_type") == "refresh_token" {
				refreshed = true
				w.Write([]byte(`{"access_token":"A2","refresh_token":"R2","expires_in":3600}`))
				return
			}
			if q.Get("code") != "good" {
				http.Error(w, "no", 400)
				return
			}
			w.Write([]byte(`{"access_token":"A1","refresh_token":"R1","expires_in":1}`)) // expires immediately
		case r.URL.Path == "/account/getFilteredProducts":
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer A") {
				http.Error(w, "no", 401)
				return
			}
			if r.URL.Query().Get("page") == "1" {
				w.Write([]byte(`{"totalPages":2,"products":[{"id":2,"title":"Zeta"},{"id":1,"title":"alpha"}]}`))
			} else {
				w.Write([]byte(`{"totalPages":2,"products":[{"id":3,"title":"Mid"}]}`))
			}
		}
	}))
	defer ts.Close()
	oa, oe := authBase, embedBase
	authBase, embedBase = ts.URL, ts.URL
	defer func() { authBase, embedBase = oa, oe }()

	if Connected() {
		t.Fatal("connected before login")
	}
	if err := Login("bad"); err == nil {
		t.Fatal("bad code accepted")
	}
	if err := Login("good"); err != nil {
		t.Fatal(err)
	}
	if !Connected() {
		t.Fatal("not connected after login")
	}
	g, err := Owned()
	if err != nil || !refreshed || len(g) != 3 || g[0].Name != "alpha" || g[1].Name != "Mid" || g[2].ID != "2" {
		t.Fatalf("got %v err=%v refreshed=%v", g, err, refreshed)
	}
	Logout()
	if Connected() {
		t.Fatal("still connected")
	}
	if _, err := Owned(); err == nil {
		t.Fatal("want not-connected error")
	}
}

func TestParseInfoAndScanFolder(t *testing.T) {
	root := t.TempDir()
	write := func(game, file, body string) string {
		d := filepath.Join(root, game)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, file), []byte(body), 0o644)
		return d
	}
	write("Kenshi", "goggame-1193046833.info", `{"gameId":"1193046833","rootGameId":"1193046833","name":"Kenshi","playTasks":[{"isPrimary":false,"path":"tool.exe"},{"isPrimary":true,"path":"kenshi_x64.exe"}]}`)
	write("Kenshi DLC", "goggame-555.info", `{"gameId":"555","rootGameId":"1193046833","name":"Kenshi DLC","playTasks":[{"isPrimary":true,"path":"x.exe"}]}`)
	write("Escape", "goggame-777.info", `{"gameId":"777","name":"Escape","playTasks":[{"isPrimary":true,"path":"..\\..\\evil.exe"}]}`)
	write("NoTask", "goggame-888.info", `{"gameId":"888","name":"No Task","playTasks":[]}`)
	write("Broken", "goggame-999.info", `not json`)

	got := scanFolder(root)
	if len(got) != 1 || got[0].ID != "1193046833" || got[0].Name != "Kenshi" || filepath.Base(got[0].Exe) != "kenshi_x64.exe" || got[0].Path != filepath.Join(root, "Kenshi") {
		t.Fatalf("got %+v", got)
	}
}

func TestExtraFoldersFeedInstalled(t *testing.T) {
	root := t.TempDir()
	defer locations.SetPath(filepath.Join(root, "loc.json"))()
	d := filepath.Join(root, "Games", "Old Game")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "goggame-424242.info"), []byte(`{"gameId":"424242","name":"Old Game","playTasks":[{"isPrimary":true,"path":"old.exe"}]}`), 0o644)
	if err := locations.Add("gog", filepath.Join(root, "Games")); err != nil {
		t.Fatal(err)
	}
	g, _ := Provider{}.Installed()
	found := false
	for _, x := range g {
		found = found || (x.ID == "424242" && x.Name == "Old Game")
	}
	if !found {
		t.Fatal("game from the added folder was not listed")
	}
	if r := strings.Join(Scan(), "\n"); !strings.Contains(r, "Games found in those folders: 1") {
		t.Fatalf("report: %s", r)
	}
}
