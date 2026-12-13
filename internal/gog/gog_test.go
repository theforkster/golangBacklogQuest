package gog

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/auth"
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
