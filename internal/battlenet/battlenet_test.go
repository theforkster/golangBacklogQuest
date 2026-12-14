package battlenet

import (
	"strings"
	"testing"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/auth"
)

func ident(b []byte) ([]byte, error) { return b, nil }

func TestParseInstall(t *testing.T) {
	in, ok := parseInstall("Diablo III", `G:\B\D3`, `"C:\x\Blizzard Uninstaller.exe" --lang=enUS --uid=diablo3 --displayname="Diablo III"`)
	if !ok || in.UID != "diablo3" || in.Name != "Diablo III" {
		t.Fatalf("got %+v %v", in, ok)
	}
	for _, bad := range []string{`x --uid=battle.net`, `x --uid=a&calc`, `no uid`} {
		if _, ok := parseInstall("N", "", bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, ok := parseInstall("", "", "--uid=s2"); ok {
		t.Error("accepted empty name")
	}
}

func TestLibraryAndRoundTrip(t *testing.T) {
	defer auth.SetForTest(t.TempDir()+"/a.bin", ident, ident)()
	docs := `["{\"games\":[{\"titleId\":5730135,\"localizedGameName\":\"World of Warcraft\"},{\"titleId\":42,\"localizedGameName\":\"Some New Game\"},{\"localizedGameName\":\"No Id\"}]}","{\"classicGames\":[{\"localizedGameName\":\"StarCraft II\"}]}"]`
	if _, err := ExtractCode("", docs); err != nil {
		t.Fatal(err)
	}
	if err := Login(docs); err != nil {
		t.Fatal(err)
	}
	if !Connected() {
		t.Fatal("not connected")
	}
	list, err := Owned()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, g := range list {
		got[g.ID] = g.Name
	}
	if len(got) != 4 || got["wow"] != "World of Warcraft" || got["t42"] != "Some New Game" || got["s2"] != "StarCraft II" {
		t.Fatalf("got %v", got)
	}
	if _, err := ExtractCode("", `["<html>login</html>"]`); err == nil {
		t.Error("accepted a non-library page")
	}
	if Logout() != nil || Connected() {
		t.Error("logout failed")
	}
}

func TestLaunchValidation(t *testing.T) {
	for _, bad := range []string{"", "a b", "x&y", strings.Repeat("a", 40), "Upper"} {
		if Launch(bad) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if code("diablo3") != "D3" || code("zzz") != "ZZZ" {
		t.Error("code mapping")
	}
}

func TestNorm(t *testing.T) {
	if norm("Diablo® II: Resurrected™") != norm("Diablo II Resurrected") {
		t.Error("names do not match")
	}
}
