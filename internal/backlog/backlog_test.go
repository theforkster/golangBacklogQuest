package backlog

import (
	"path/filepath"
	"testing"
)

func TestBacklogRoundTrip(t *testing.T) {
	defer SetPath(filepath.Join(t.TempDir(), "sub", "backlog.json"))()
	if _, err := PickRandom(); err != ErrEmpty {
		t.Fatalf("want empty error, got %v", err)
	}
	a := Entry{"steam", "620", "Portal 2"}
	b := Entry{"steam", "10", "Counter-Strike"}
	for _, e := range []Entry{a, b, a} { // duplicate ignored
		if err := Add(e); err != nil {
			t.Fatal(err)
		}
	}
	l, _ := Load()
	if len(l) != 2 {
		t.Fatalf("got %v", l)
	}
	e, err := PickRandom()
	if err != nil || (e != a && e != b) {
		t.Fatalf("pick %v %v", e, err)
	}
	Remove("steam", "620")
	l, _ = Load()
	if len(l) != 1 || l[0] != b {
		t.Fatalf("got %v", l)
	}
}

func TestValidEntry(t *testing.T) {
	ok := []Entry{{"steam", "620", "x"}, {"gog", "1207658924", "x"}, {"epic", "ns:item:App", "x"}, {"custom", "0123456789ab", "x"}}
	bad := []Entry{{"steam", "6a", ""}, {"gog", "1;calc", ""}, {"epic", "a:b", ""}, {"epic", "a:b:c d", ""}, {"origin", "1", ""}, {"custom", "../etc", ""}}
	for _, e := range ok {
		if !ValidEntry(e) {
			t.Errorf("rejected %v", e)
		}
	}
	for _, e := range bad {
		if ValidEntry(e) {
			t.Errorf("accepted %v", e)
		}
	}
}

func TestAddMany(t *testing.T) {
	defer SetPath(filepath.Join(t.TempDir(), "b.json"))()
	Add(Entry{"steam", "620", "Portal 2"})
	err := AddMany([]Entry{{"steam", "620", "Portal 2"}, {"steam", "10", "CS"}, {"gog", "10", "Other"}, {"steam", "10", "CS"}})
	if err != nil {
		t.Fatal(err)
	}
	l, _ := Load()
	if len(l) != 3 || l[0].ID != "620" || l[1].ID != "10" || l[2].Store != "gog" {
		t.Fatalf("got %v", l)
	}
}

func TestClear(t *testing.T) {
	defer SetPath(filepath.Join(t.TempDir(), "b.json"))()
	Add(Entry{"steam", "620", "Portal 2"})
	if err := Clear(); err != nil {
		t.Fatal(err)
	}
	if l, err := Load(); err != nil || len(l) != 0 {
		t.Fatalf("got %v %v", l, err)
	}
	if err := Clear(); err != nil { // clearing an empty backlog is fine
		t.Fatal(err)
	}
}
