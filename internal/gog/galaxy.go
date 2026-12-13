package gog

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // pure-Go driver, no CGO

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
)

// GOG's web API has no play stats, but GOG Galaxy records them locally in
// galaxy-2.0.db. Only play time tracked by Galaxy appears there.

// galaxyDBPath can be overridden in tests.
var galaxyDBPath = func() string {
	pd := os.Getenv("ProgramData")
	if pd == "" {
		pd = `C:\ProgramData`
	}
	return filepath.Join(pd, "GOG.com", "Galaxy", "storage", "galaxy-2.0.db")
}

type stat struct {
	minutes    int
	lastPlayed int64
	achDone    int
	achTotal   int
}

// readGalaxyStats returns play stats keyed by GOG product id, or nil when
// Galaxy's database isn't there. The file is opened read-only and immutable so
// a running Galaxy is never disturbed.
func readGalaxyStats() map[string]stat {
	p := galaxyDBPath()
	if _, err := os.Stat(p); err != nil {
		return nil
	}
	u := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(p), RawQuery: "mode=ro&immutable=1"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil
	}
	defer db.Close()
	out := map[string]stat{}
	rows, err := db.Query(`SELECT releaseKey, MAX(minutesInGame) FROM GameTimes WHERE releaseKey LIKE 'gog\_%' ESCAPE '\' GROUP BY releaseKey`)
	if err != nil {
		return nil
	}
	for rows.Next() {
		var key string
		var mins int
		if rows.Scan(&key, &mins) == nil {
			s := out[strings.TrimPrefix(key, "gog_")]
			s.minutes = mins
			out[strings.TrimPrefix(key, "gog_")] = s
		}
	}
	rows.Close()
	rows, err = db.Query(`SELECT gameReleaseKey, MAX(lastPlayedDate) FROM LastPlayedDates WHERE gameReleaseKey LIKE 'gog\_%' ESCAPE '\' GROUP BY gameReleaseKey`)
	if err == nil {
		for rows.Next() {
			var key, when string
			if rows.Scan(&key, &when) == nil {
				if t, err := time.Parse("2006-01-02 15:04:05", when); err == nil {
					id := strings.TrimPrefix(key, "gog_")
					s := out[id]
					s.lastPlayed = t.Unix()
					out[id] = s
				}
			}
		}
		rows.Close()
	}
	rows, err = db.Query(`SELECT gameReleaseKey, COUNT(*), SUM(isUnlocked) FROM UserAchievements WHERE gameReleaseKey LIKE 'gog\_%' ESCAPE '\' GROUP BY gameReleaseKey`)
	if err == nil {
		for rows.Next() {
			var key string
			var total int
			var done sql.NullInt64
			if rows.Scan(&key, &total, &done) == nil {
				id := strings.TrimPrefix(key, "gog_")
				s := out[id]
				s.achTotal, s.achDone = total, int(done.Int64)
				out[id] = s
			}
		}
		rows.Close()
	}
	return out
}

func applyStats(list []games.OwnedGame) {
	st := readGalaxyStats()
	if st == nil {
		return
	}
	for i := range list {
		s := st[list[i].ID]
		list[i].PlaytimeMinutes, list[i].LastPlayed, list[i].Stats = s.minutes, s.lastPlayed, true
		list[i].AchDone, list[i].AchTotal = s.achDone, s.achTotal
	}
}
