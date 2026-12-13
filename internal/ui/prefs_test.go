package ui

import (
	"path/filepath"
	"testing"
)

func TestPrefs(t *testing.T) {
	p := filepath.Join(t.TempDir(), "prefs.json")
	old := prefsPathFunc
	prefsPathFunc = func() (string, error) { return p, nil }
	defer func() { prefsPathFunc = old }()

	if got := loadPrefs(); len(got.ColWidths) != 0 {
		t.Fatalf("fresh: %v", got)
	}
	if err := savePrefs(prefs{ColWidths: map[string]int{"last": 200, "acts": 160}}); err != nil {
		t.Fatal(err)
	}
	if got := loadPrefs(); got.ColWidths["last"] != 200 || got.ColWidths["acts"] != 160 {
		t.Fatalf("round trip: %v", got)
	}
	for _, bad := range []map[string]int{{"name": 100}, {"last": 5}, {"last": 99999}, {"../x": 100}} {
		if savePrefs(prefs{ColWidths: bad}) == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}
