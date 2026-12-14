package score

import (
	"path/filepath"
	"testing"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
)

func og(id string, mins int, stats bool) games.OwnedGame {
	return games.OwnedGame{ID: id, PlaytimeMinutes: mins, Stats: stats}
}

func TestScoring(t *testing.T) {
	defer SetPath(filepath.Join(t.TempDir(), "score.json"))()
	bl := []Ref{{"steam", "1", "A"}, {"steam", "2", "B"}}

	// First sight: baseline only, earlier play is worth nothing.
	if g, _ := Sync("steam", bl, []games.OwnedGame{og("1", 600, true), og("2", 50, true)}); g != 0 {
		t.Fatalf("baseline gained %d", g)
	}
	// 30 more minutes on A, B untouched.
	if g, _ := Sync("steam", bl, []games.OwnedGame{og("1", 630, true), og("2", 50, true)}); g != 30 {
		t.Fatalf("gained %d, want 30", g)
	}
	// A leaves the backlog: its play no longer counts, and re-adding re-baselines.
	Sync("steam", bl[1:], []games.OwnedGame{og("1", 700, true), og("2", 50, true)})
	Sync("steam", bl, []games.OwnedGame{og("1", 710, true), og("2", 60, true)})
	if g, _ := Sync("steam", bl, []games.OwnedGame{og("1", 715, true), og("2", 60, true)}); g != 5 {
		t.Fatalf("gained %d, want 5", g)
	}
	sum, _ := Get()
	if sum.Points != 45 || sum.Minutes != 45 || len(sum.Games) != 2 || sum.Games[0].ID != "1" {
		t.Fatalf("summary %+v", sum)
	}
}

func TestNoStatsAndOtherStores(t *testing.T) {
	defer SetPath(filepath.Join(t.TempDir(), "score.json"))()
	bl := []Ref{{"battlenet", "s2", "SC2"}, {"gog", "9", "G"}}
	Sync("gog", bl, []games.OwnedGame{og("9", 10, true)})
	// A store with no stats earns nothing; a sync for one store ignores other stores' games.
	if g, _ := Sync("gog", bl, []games.OwnedGame{og("9", 25, true), og("s2", 999, false)}); g != 15 {
		t.Fatalf("gained %d", g)
	}
	// Play time going down (reset) never subtracts.
	if g, _ := Sync("gog", bl, []games.OwnedGame{og("9", 5, true)}); g != 0 {
		t.Fatalf("gained %d", g)
	}
}

func TestBaseline(t *testing.T) {
	defer SetPath(filepath.Join(t.TempDir(), "score.json"))()
	Baseline(Ref{"steam", "1", "A"}, 100)
	Baseline(Ref{"steam", "1", "A"}, 400) // already tracked: unchanged
	if g, _ := Sync("steam", []Ref{{"steam", "1", "A"}}, []games.OwnedGame{og("1", 120, true)}); g != 20 {
		t.Fatalf("gained %d, want 20", g)
	}
}

func TestTitles(t *testing.T) {
	if TitleFor(0) != "Fresh Recruit" || TitleFor(999) != "Backlog Dabbler" || TitleFor(1000) != "Backlog Regular" || TitleFor(1e9) != "Backlog Overlord" {
		t.Error("title thresholds")
	}
	if Label(1234567) != "Backlog Overlord: 1,234,567" || Commas(12) != "12" || Commas(1000) != "1,000" {
		t.Error("label", Label(1234567))
	}
}
