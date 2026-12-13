package gog

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
)

func TestGalaxyStats(t *testing.T) {
	p := filepath.Join(t.TempDir(), "galaxy-2.0.db")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE GameTimes (userId INTEGER, releaseKey TEXT, minutesInGame INTEGER)`,
		`CREATE TABLE LastPlayedDates (userId INTEGER, gameReleaseKey TEXT, lastPlayedDate TEXT)`,
		`CREATE TABLE UserAchievements (gameReleaseKey TEXT, userId INTEGER, apikey TEXT, unlockTime TEXT, isUnlocked BOOLEAN)`,
		`INSERT INTO UserAchievements VALUES ('gog_620',1,'a','x',1),('gog_620',1,'b',NULL,0),('gog_620',1,'c','x',1),('steam_10',1,'z','x',1)`,
		`INSERT INTO GameTimes VALUES (1,'gog_620',90),(1,'steam_10',500),(2,'gog_620',120)`,
		`INSERT INTO LastPlayedDates VALUES (1,'gog_620','2025-05-28 02:53:46'),(1,'steam_10','2026-01-01 00:00:00')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	old := galaxyDBPath
	galaxyDBPath = func() string { return p }
	defer func() { galaxyDBPath = old }()

	list := []games.OwnedGame{{ID: "620"}, {ID: "999"}}
	applyStats(list)
	want := time.Date(2025, 5, 28, 2, 53, 46, 0, time.UTC).Unix()
	if !list[0].Stats || list[0].PlaytimeMinutes != 120 || list[0].LastPlayed != want || list[0].AchDone != 2 || list[0].AchTotal != 3 {
		t.Fatalf("got %+v", list[0])
	}
	if !list[1].Stats || list[1].PlaytimeMinutes != 0 || list[1].LastPlayed != 0 {
		t.Fatalf("unplayed game: %+v", list[1])
	}

	galaxyDBPath = func() string { return filepath.Join(t.TempDir(), "missing.db") }
	list = []games.OwnedGame{{ID: "620"}}
	applyStats(list)
	if list[0].Stats {
		t.Fatal("stats claimed without a database")
	}
}
