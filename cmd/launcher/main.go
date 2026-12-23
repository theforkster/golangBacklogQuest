package main

import (
	"os"

	"fyne.io/systray"

	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/assets"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/backlog"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/battlenet"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/custom"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/epic"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/games"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/gog"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/lastplayed"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/platform"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/score"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/steam"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/trayicon"
	"github.com/theforkster/golangLaunchGameFromTaskbar/internal/ui"
)

// providers is the list of stores to scan. Add Epic and GOG here later.
var providers = []games.Provider{steam.Provider{}, gog.Provider{}, epic.Provider{}, battlenet.Provider{}, custom.Provider{}}

func main() {
	platform.HardenDLLSearch() // before anything loads a DLL by name
	// "launcher.exe --unregister" removes the per-user notification registration.
	if len(os.Args) > 1 && os.Args[1] == "--unregister" {
		platform.UnregisterApp()
		return
	}
	if platform.AlreadyRunning() {
		return
	}
	ui.CleanProfiles()
	// Best effort: without it notifications fall back to showing the exe name.
	platform.RegisterApp("Random Game Launcher and Backlog Manager", assets.IconPNG)
	systray.Run(onReady, nil)
}

func onReady() {
	systray.SetIcon(assets.Icon)
	// The die changes face when the mouse moves onto the icon, and takes the
	// colours of the store of the last game launched from here.
	die := trayicon.NewController(systray.SetIcon, "steam")
	if lastplayed.Last().Store != "" {
		die.SetTheme(lastplayed.Last().Store)
	}
	lastplayed.OnChange(func(i lastplayed.Info) { die.SetTheme(i.Store) })
	trayicon.WatchHover(die.Hover)
	systray.SetTitle("Random Game Launcher and Backlog Manager")
	systray.SetTooltip("Random Game Launcher and Backlog Manager")

	launch := systray.AddMenuItem("Launch random game", "Pick an installed game at random and launch it")
	launchBacklog := systray.AddMenuItem("Launch random backlog game", "Pick a random game from your backlog")
	manage := systray.AddMenuItem("Manage backlog...", "Choose games from your Steam library for your backlog")
	last := systray.AddMenuItem("Last: none yet", "")
	last.Disable()
	scoreItem := systray.AddMenuItem("", "Your Backlog Score")
	scoreItem.Disable()
	showScore := func(points int64) { scoreItem.SetTitle(score.Label(points)) }
	if sum, err := score.Get(); err == nil {
		showScore(sum.Points)
	} else {
		showScore(0)
	}
	score.OnChange(showScore)
	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit", "")

	go func() {
		for {
			select {
			case <-launch.ClickedCh:
				g, err := games.PickRandom(providers)
				if err == nil {
					err = g.Launch()
				}
				if err != nil {
					last.SetTitle("Error: " + err.Error())
					continue
				}
				lastplayed.Record(g.Store, g.Name)
				last.SetTitle("Last: " + g.Name)
				systray.SetTooltip("Last launched: " + g.Name)
			case <-launchBacklog.ClickedCh:
				e, err := backlog.PickRandom()
				if err == nil {
					err = backlog.Launch(e)
				}
				if err != nil {
					last.SetTitle("Error: " + err.Error())
					continue
				}
				last.SetTitle("Last: " + e.Name)
				systray.SetTooltip("Last launched: " + e.Name)
			case <-manage.ClickedCh:
				if err := ui.Open(); err != nil {
					last.SetTitle("Error: " + err.Error())
				}
			case <-quit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}
