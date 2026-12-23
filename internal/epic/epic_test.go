package epic

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/auth"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/locations"
)

func ident(b []byte) ([]byte, error) { return b, nil }

const gameItem = `{"DisplayName":"Cool Game","AppName":"Sugar","CatalogNamespace":"ns1","CatalogItemId":"item1","MainGameAppName":"Sugar","AppCategories":["public","games","applications"]}`

func TestParseManifest(t *testing.T) {
	id, name, ok := parseManifest([]byte(gameItem))
	if !ok || id != "ns1:item1:Sugar" || name != "Cool Game" {
		t.Fatalf("got %q %q %v", id, name, ok)
	}
	for _, bad := range []string{
		`{"DisplayName":"DLC","AppName":"D","CatalogNamespace":"n","CatalogItemId":"i","MainGameAppName":"Sugar","AppCategories":["games"]}`,
		`{"DisplayName":"App","AppName":"A","CatalogNamespace":"n","CatalogItemId":"i","AppCategories":["applications"]}`,
		`{"DisplayName":"Half","AppName":"A","CatalogNamespace":"n","CatalogItemId":"i","AppCategories":["games"],"bIsIncompleteInstall":true}`,
		`{"DisplayName":"Evil","AppName":"A&calc","CatalogNamespace":"n","CatalogItemId":"i","AppCategories":["games"]}`,
		`not json`,
	} {
		if _, _, ok := parseManifest([]byte(bad)); ok {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestInstalled(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.item"), []byte(gameItem), 0o644)
	old := manifestDir
	manifestDir = func() string { return dir }
	defer func() { manifestDir = old }()
	g, err := Provider{}.Installed()
	if err != nil || len(g) != 1 || g[0].Store != "epic" || g[0].Name != "Cool Game" {
		t.Fatalf("got %v %v", g, err)
	}
}

func TestSplitID(t *testing.T) {
	if !ValidID("a:b:c") || ValidID("a:b") || ValidID("a:b:c:d") || ValidID("a:b:c&x") || ValidID("") {
		t.Fatal("ValidID wrong")
	}
}

func TestExtractCode(t *testing.T) {
	c, err := ExtractCode("", ` {"redirectUrl":"x","authorizationCode":"abc","sid":null} `)
	if err != nil || c != "abc" {
		t.Fatalf("got %q %v", c, err)
	}
	if _, err := ExtractCode("", `{"errorCode":"x"}`); err == nil {
		t.Fatal("want error")
	}
}

func TestLoginAndOwned(t *testing.T) {
	defer auth.SetForTest(filepath.Join(t.TempDir(), "a.bin"), ident, ident)()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/account/api/oauth/token":
			if u, _, _ := r.BasicAuth(); u == "" {
				http.Error(w, "no", 401)
				return
			}
			r.ParseForm()
			if r.Form.Get("code") != "good" {
				http.Error(w, "no", 400)
				return
			}
			w.Write([]byte(`{"access_token":"A","refresh_token":"R","expires_in":3600,"account_id":"acct123"}`))
		case r.URL.Path == "/library/api/public/items":
			if r.Header.Get("Authorization") != "bearer A" {
				http.Error(w, "no", 401)
				return
			}
			if r.URL.Query().Get("cursor") == "" {
				w.Write([]byte(`{"records":[{"namespace":"n1","catalogItemId":"i1","appName":"G1"},{"namespace":"n1","catalogItemId":"i2","appName":"DLC1"}],"responseMetadata":{"nextCursor":"c2"}}`))
			} else {
				w.Write([]byte(`{"records":[{"namespace":"n2","catalogItemId":"i3","appName":"G3"}],"responseMetadata":{}}`))
			}
		case r.URL.Path == "/library/api/public/playtime/account/acct123/all":
			w.Write([]byte(`[{"artifactId":"G1","totalTime":7260},{"artifactId":"G3","totalTime":0}]`))
		case strings.HasPrefix(r.URL.Path, "/catalog/api/shared/namespace/n1/"):
			w.Write([]byte(`{"i1":{"title":"Zed Game","categories":[{"path":"games"}]},"i2":{"title":"Zed DLC","categories":[{"path":"addons"}],"mainGameItem":{}}}`))
		case strings.HasPrefix(r.URL.Path, "/catalog/api/shared/namespace/n2/"):
			w.Write([]byte(`{"i3":{"title":"Alpha","categories":[{"path":"games"}]}}`))
		}
	}))
	defer ts.Close()
	oa, ol, oc := accountBase, libraryBase, catalogBase
	accountBase, libraryBase, catalogBase = ts.URL, ts.URL, ts.URL
	defer func() { accountBase, libraryBase, catalogBase = oa, ol, oc }()

	if err := Login("bad"); err == nil {
		t.Fatal("bad code accepted")
	}
	if err := Login("good"); err != nil {
		t.Fatal(err)
	}
	g, err := Owned()
	if err != nil || len(g) != 2 || g[0].Name != "Alpha" || g[1].ID != "n1:i1:G1" || !g[1].Stats || g[1].PlaytimeMinutes != 121 || g[0].PlaytimeMinutes != 0 {
		t.Fatalf("got %v err=%v", g, err)
	}
}

func TestEndSession(t *testing.T) {
	var calls []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if r.Method == "POST" {
			w.Write([]byte(`{"access_token":"NEW","refresh_token":"R2","expires_in":3600}`))
			return
		}
		w.WriteHeader(204)
	}))
	defer ts.Close()
	old := accountBase
	accountBase = ts.URL
	defer func() { accountBase = old }()
	if err := endSession(auth.Token{Access: "LIVE", Expires: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := endSession(auth.Token{Access: "OLD", Refresh: "R"}); err != nil {
		t.Fatal(err)
	}
	want := "DELETE /account/api/oauth/sessions/kill/LIVE|POST /account/api/oauth/token|DELETE /account/api/oauth/sessions/kill/NEW"
	if got := strings.Join(calls, "|"); got != want {
		t.Fatalf("got %s", got)
	}
}

func TestScanFolderMancpn(t *testing.T) {
	root := t.TempDir()
	defer locations.SetPath(filepath.Join(root, "loc.json"))()
	game := filepath.Join(root, "Epic Games", "Fortnite-like")
	os.MkdirAll(filepath.Join(game, ".egstore"), 0o755)
	os.WriteFile(filepath.Join(game, ".egstore", "ABC.mancpn"), []byte(`{"FormatVersion":0,"AppName":"Sugar","CatalogItemId":"item1","CatalogNamespace":"ns1"}`), 0o644)
	bad := filepath.Join(root, "Epic Games", "Bad")
	os.MkdirAll(filepath.Join(bad, ".egstore"), 0o755)
	os.WriteFile(filepath.Join(bad, ".egstore", "X.mancpn"), []byte(`{"AppName":"a&b","CatalogItemId":"i","CatalogNamespace":"n"}`), 0o644)

	ids, names := scanFolder(filepath.Join(root, "Epic Games"))
	if len(ids) != 1 || ids[0] != "ns1:item1:Sugar" || names[0] != "Fortnite-like" {
		t.Fatalf("got %v %v", ids, names)
	}
	oldDir := manifestDir
	manifestDir = func() string { return filepath.Join(root, "none") }
	defer func() { manifestDir = oldDir }()
	locations.Add("epic", filepath.Join(root, "Epic Games"))
	g, _ := Provider{}.Installed()
	if len(g) != 1 || g[0].Name != "Fortnite-like" {
		t.Fatalf("installed %v", g)
	}
	if r := strings.Join(Scan(), "\n"); !strings.Contains(r, "Installed games found: 1") || !strings.Contains(r, "not found") {
		t.Fatalf("report: %s", r)
	}
}
