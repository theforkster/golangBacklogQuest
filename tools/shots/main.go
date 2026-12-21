//go:build windows

// Command shots opens the backlog window on made-up sample data so README
// screenshots never show a real library. All app data is redirected to a
// temporary folder (it sets APPDATA before anything reads it), so nothing real
// is read or changed. Run from the repo root: go run ./tools/shots [tab]
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/backlog"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/custom"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/score"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/ui"
)

func write(dir, name string, v any) {
	data, _ := json.MarshalIndent(v, "", "  ")
	os.WriteFile(filepath.Join(dir, name), data, 0o644)
}

func main() {
	tab := "custom"
	if len(os.Args) > 1 {
		tab = os.Args[1]
	}
	tmp, err := os.MkdirTemp("", "rgl-shots-")
	if err != nil {
		panic(err)
	}
	os.Setenv("APPDATA", tmp)
	data := filepath.Join(tmp, "RandomSteamLauncher")
	os.MkdirAll(data, 0o755)
	exe := func(n string) string { p := filepath.Join(tmp, n+".exe"); os.WriteFile(p, []byte("MZ"), 0o644); return p }
	ago := func(days int) int64 { return time.Now().Add(-time.Duration(days) * 24 * time.Hour).Unix() }

	list := []custom.Game{
		{ID: "a1b2c3d4e5f6", Name: "Starlight Drifter", Path: exe("starlight"), Minutes: 2600, LastPlayed: ago(3)},
		{ID: "a1b2c3d4e5f7", Name: "Dungeon of Echoes", Path: exe("dungeon"), Minutes: 1500, LastPlayed: ago(45)},
		{ID: "a1b2c3d4e5f8", Name: "Clockwork Harbor", Path: exe("harbor")},
		{ID: "a1b2c3d4e5f9", Name: "Neon Circuit Racing", Path: exe("neon"), Minutes: 1100, LastPlayed: ago(200)},
		{ID: "a1b2c3d4e600", Name: "Moonbase Tactics", Platform: "PlayStation 5"},
		{ID: "a1b2c3d4e601", Name: "Pocket Farmers", Platform: "Nintendo Switch"},
		{ID: "a1b2c3d4e602", Name: "Kingdom of Embers", Platform: "Xbox Series X|S"},
	}
	write(data, "custom.json", list)
	var bl []backlog.Entry
	for _, i := range []int{2, 4, 5, 1, 6} {
		bl = append(bl, backlog.Entry{Store: "custom", ID: list[i].ID, Name: list[i].Name})
	}
	write(data, "backlog.json", bl)
	write(data, "score.json", score.State{Since: time.Now().Add(-40 * 24 * time.Hour), Games: []score.Game{
		{Store: "custom", ID: list[0].ID, Name: list[0].Name, Seen: 2600, Active: true, Minutes: 1240, Points: 1240},
		{Store: "custom", ID: list[1].ID, Name: list[1].Name, Seen: 1500, Active: true, Minutes: 820, Points: 820},
		{Store: "custom", ID: list[3].ID, Name: list[3].Name, Seen: 1100, Active: true, Minutes: 800, Points: 800},
	}})

	if err := ui.OpenTab(tab); err != nil {
		panic(err)
	}
	fmt.Println("window open; data in", tmp)
	select {} // until the process is stopped
}
