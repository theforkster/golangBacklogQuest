package locations

import (
	"path/filepath"
	"testing"
)

func TestAddListClear(t *testing.T) {
	dir := t.TempDir()
	defer SetPath(filepath.Join(dir, "loc.json"))()
	if err := Add("origin", dir); err == nil {
		t.Fatal("unknown store accepted")
	}
	if err := Add("steam", "relative/path"); err == nil {
		t.Fatal("relative path accepted")
	}
	if err := Add("steam", filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing folder accepted")
	}
	if err := Add("steam", dir); err != nil {
		t.Fatal(err)
	}
	Add("steam", dir) // duplicate ignored
	Add("gog", dir)
	if l := List("steam"); len(l) != 1 || l[0] != dir {
		t.Fatalf("steam: %v", l)
	}
	Clear("steam")
	if len(List("steam")) != 0 || len(List("gog")) != 1 {
		t.Fatal("clear affected the wrong store")
	}
}
