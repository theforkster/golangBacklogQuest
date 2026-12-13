package main

import (
	_ "embed"

	"fyne.io/systray"
)

//go:embed icon.ico
var iconData []byte

func main() {
	if alreadyRunning() {
		return
	}
	systray.Run(onReady, nil)
}

func onReady() {
	systray.SetIcon(iconData)
	systray.SetTitle("Random Steam Launcher")
	systray.SetTooltip("Random Steam Launcher")

	launch := systray.AddMenuItem("Launch random game", "Pick an installed game at random and launch it")
	launchBacklog := systray.AddMenuItem("Launch random backlog game", "Pick a random game from your backlog")
	manage := systray.AddMenuItem("Manage backlog...", "Choose games from your Steam library for your backlog")
	last := systray.AddMenuItem("Last: none yet", "")
	last.Disable()
	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit", "")

	go func() {
		for {
			select {
			case <-launch.ClickedCh:
				g, err := pickRandomGame()
				if err == nil {
					err = g.Launch()
				}
				if err != nil {
					last.SetTitle("Error: " + err.Error())
					continue
				}
				last.SetTitle("Last: " + g.Name)
				systray.SetTooltip("Last launched: " + g.Name)
			case <-launchBacklog.ClickedCh:
				e, err := pickRandomBacklogEntry()
				if err == nil {
					err = launchBacklogEntry(e)
				}
				if err != nil {
					last.SetTitle("Error: " + err.Error())
					continue
				}
				last.SetTitle("Last: " + e.Name)
				systray.SetTooltip("Last launched: " + e.Name)
			case <-manage.ClickedCh:
				if err := openBacklogWindow(); err != nil {
					last.SetTitle("Error: " + err.Error())
				}
			case <-quit.ClickedCh:
				systray.Quit()
				return
			}
		}
	}()
}
