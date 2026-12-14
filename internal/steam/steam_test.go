package steam

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/locations"
)

func TestIsSteamTool(t *testing.T) {
	if !IsTool("228980", "Steamworks Common Redistributables") || !IsTool("1", "Proton 9.0") {
		t.Error("tools should be filtered")
	}
	if IsTool("1145360", "Hades") {
		t.Error("games should not be filtered")
	}
}

func TestExtraLibraryFolders(t *testing.T) {
	dir := t.TempDir()
	defer locations.SetPath(filepath.Join(dir, "loc.json"))()
	lib := filepath.Join(dir, "SteamLibrary")
	os.MkdirAll(filepath.Join(lib, "steamapps"), 0o755)
	os.WriteFile(filepath.Join(lib, "steamapps", "appmanifest_999999991.acf"),
		[]byte(`"AppState" { "appid" "999999991" "name" "Hand Added Game" "StateFlags" "4" }`), 0o644)

	has := func() bool {
		g, _ := Provider{}.Installed()
		for _, x := range g {
			if x.ID == "999999991" && x.Name == "Hand Added Game" {
				return true
			}
		}
		return false
	}
	if has() {
		t.Fatal("game visible before the folder was added")
	}
	// the user may pick the library folder, or its steamapps folder: both work
	for _, pick := range []string{lib, filepath.Join(lib, "steamapps")} {
		locations.Clear("steam")
		if err := locations.Add("steam", pick); err != nil {
			t.Fatal(err)
		}
		if !has() {
			t.Fatalf("game not found after adding %s", pick)
		}
	}
	report := strings.Join(Scan(), "\n")
	if !strings.Contains(report, "Folders you added") || !strings.Contains(report, "Installed games found") {
		t.Fatalf("report: %s", report)
	}
}
