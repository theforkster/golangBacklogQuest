package steam

import "testing"

func TestIsSteamTool(t *testing.T) {
	if !IsTool("228980", "Steamworks Common Redistributables") || !IsTool("1", "Proton 9.0") {
		t.Error("tools should be filtered")
	}
	if IsTool("1145360", "Hades") {
		t.Error("games should not be filtered")
	}
}
