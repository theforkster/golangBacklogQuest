package lastplayed

import (
	"path/filepath"
	"testing"
)

func TestRecordAndLast(t *testing.T) {
	defer SetPath(filepath.Join(t.TempDir(), "sub", "last.json"))()
	if l := Last(); l.Store != "" {
		t.Fatalf("fresh: %+v", l)
	}
	var got Info
	OnChange(func(i Info) { got = i })
	Record("gog", "Kenshi")
	if got.Store != "gog" || got.Name != "Kenshi" || got.At == 0 {
		t.Fatalf("hook got %+v", got)
	}
	if l := Last(); l.Store != "gog" || l.Name != "Kenshi" {
		t.Fatalf("persisted %+v", l)
	}
	Record("epic", "")
	if l := Last(); l.Store != "epic" {
		t.Fatalf("persisted %+v", l)
	}
}
