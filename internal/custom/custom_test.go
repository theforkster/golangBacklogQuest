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

	if _, err := Add("", exe, ""); err == nil {
		t.Fatal("empty name accepted")
	}
	if _, err := Add("A", "relative.exe", ""); err == nil {
		t.Fatal("relative path accepted")
	}
	if _, err := Add("A", filepath.Join(dir, "missing.exe"), ""); err == nil {
		t.Fatal("missing file accepted")
	}
	if _, err := Add("A", dir, ""); err == nil {
		t.Fatal("directory accepted")
	}
	g, err := Add(" Old Game ", `"`+exe+`"`, "") // quotes (pasted from Explorer) are stripped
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

func TestConsoleGames(t *testing.T) {
	defer SetPath(filepath.Join(t.TempDir(), "custom.json"))()
	var title, msg string
	old := notify
	notify = func(t, m string) error { title, msg = t, m; return nil }
	defer func() { notify = old }()

	if _, err := Add("Zelda", "", "  "); err == nil {
		t.Fatal("a game with neither path nor console accepted")
	}
	if _, err := Add("Zelda", "", "Switch\x00bad"); err == nil {
		t.Fatal("control characters accepted in console name")
	}
	g, err := Add(" Zelda ", `C:\ignored.exe`, " Nintendo Switch ")
	if err != nil || g.Path != "" || g.Platform != "Nintendo Switch" || !g.IsConsole() {
		t.Fatalf("got %+v %v", g, err)
	}
	o, _ := Owned()
	if len(o) != 1 || !o[0].Installed || o[0].Platform != "Nintendo Switch" || o[0].Stats {
		t.Fatalf("owned %+v", o)
	}
	inst, _ := Provider{}.Installed()
	if len(inst) != 1 || inst[0].Name != "Zelda (Nintendo Switch)" {
		t.Fatalf("installed %+v", inst)
	}
	if err := Launch(g.ID); err != nil || msg != "Zelda on Nintendo Switch" || title == "" {
		t.Fatalf("launch: %v %q %q", err, title, msg)
	}
	if l, _ := List(); l[0].LastPlayed != 0 {
		t.Fatal("a notification must not count as playing")
	}
}
