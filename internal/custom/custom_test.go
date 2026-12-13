package custom

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAddListRemove(t *testing.T) {
	dir := t.TempDir()
	defer SetPath(filepath.Join(dir, "custom.json"))()
	exe := filepath.Join(dir, "old.exe")
	os.WriteFile(exe, []byte("x"), 0o644)

	if _, err := Add("", exe); err == nil {
		t.Fatal("empty name accepted")
	}
	if _, err := Add("A", "relative.exe"); err == nil {
		t.Fatal("relative path accepted")
	}
	if _, err := Add("A", filepath.Join(dir, "missing.exe")); err == nil {
		t.Fatal("missing file accepted")
	}
	if _, err := Add("A", dir); err == nil {
		t.Fatal("directory accepted")
	}
	g, err := Add(" Old Game ", `"`+exe+`"`) // quotes (pasted from Explorer) are stripped
	if err != nil || g.Name != "Old Game" || !ValidID(g.ID) {
		t.Fatalf("got %+v %v", g, err)
	}
	o, _ := Owned()
	if len(o) != 1 || !o[0].Installed || !o[0].Stats {
		t.Fatalf("owned %+v", o)
	}
	inst, _ := Provider{}.Installed()
	if len(inst) != 1 || inst[0].Store != "custom" {
		t.Fatalf("installed %+v", inst)
	}
	os.Remove(exe)
	o, _ = Owned()
	inst, _ = Provider{}.Installed()
	if o[0].Installed || len(inst) != 0 {
		t.Fatal("missing file still counted as installed")
	}
	if err := Launch(g.ID); err == nil {
		t.Fatal("launched a missing file")
	}
	if err := Launch("../../x"); err == nil {
		t.Fatal("bad id accepted")
	}
	Remove(g.ID)
	if l, _ := List(); len(l) != 0 {
		t.Fatal("not removed")
	}
}
