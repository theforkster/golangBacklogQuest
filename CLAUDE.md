# Random Steam Launcher (Go, Windows tray app)

A tiny system-tray app. Right-click the icon in the Windows hidden-icons area
and choose "Launch random game" to start a random installed game.
Goal: very low idle memory (target well under 10 MB), single standalone `.exe`.

## Decisions already made
- Language: Go. Tray: `fyne.io/systray` (no CGO on Windows). Registry and
  ShellExecute: `golang.org/x/sys/windows`.
- Not Electron (too heavy), not the Steamworks SDK (that is for games Steam
  launches, not external launchers).
- Nothing is cached. Games are scanned on demand at click time, so memory
  stays low and newly installed games show up immediately.
- Each store is a `Provider` (see `games.go`). Steam is done; Epic and GOG next.

## Status
- Written but NOT yet compiled or run on Windows. The first sandbox could not
  download Go modules. Only `vdf.go` / `steam.go` logic was unit-tested.
- First steps: `go mod tidy`, `go vet ./...`, `go test ./...`, then build.

## Build / run
```
go mod tidy
go test ./...
go build -ldflags "-H=windowsgui -s -w" -o launcher.exe
```
`-H=windowsgui` is required so no console window appears. A tray app shows no
window, so `go run .` just puts an icon in the tray; Quit from its menu.

## Layout
- `main.go`: tray icon, menu, click handling
- `games.go`: `Game`, `Provider`, `pickRandomGame`
- `steam.go`: Steam provider (libraries, manifests, filtering)
- `vdf.go` + `vdf_test.go`: small Valve KeyValues parser (no dependency)
- `platform_windows.go`: Steam path from registry, `ShellExecute` for URLs,
  single-instance mutex
- `platform_other.go`: stubs so tests run on non-Windows machines
- `config.go`: reads `STEAM_API_KEY` from env or `.env`
- `steam_api.go`: owned games (Web API), vanity resolve, `loginusers.vdf` account detection
- `backlog.go`: backlog JSON in `%APPDATA%\RandomSteamLauncher\backlog.json`
- `ui_server.go` + `ui/index.html`: loopback server (random port, per-run token, idle shutdown) for the backlog window
- `window_webview2.go`: embedded WebView2 window that shows the backlog page (needs the Edge WebView2 runtime)
- `icon.ico`: embedded multi-size icon (16/24/32/48)

## Steam facts
- Install path: `HKCU\Software\Valve\Steam` value `SteamPath`
  (fallback `C:\Program Files (x86)\Steam`).
- `steamapps\libraryfolders.vdf` lists all library folders (other drives too).
- Each library has `steamapps\appmanifest_<appid>.acf` with `appid`, `name`,
  `StateFlags`. Bit 4 set means fully installed.
- Filter out non-games: appid 228980 (Steamworks Common Redistributables) and
  names starting with Proton, Steam Linux Runtime, Steamworks Common.
- Launch with `steam://rungameid/<appid>`; appid is validated as digits only.

## Next steps
1. Compile and test on Windows; confirm it appears in the tray and launches.
2. Epic provider: JSON `.item` files in
   `C:\ProgramData\Epic\EpicGamesLauncher\Data\Manifests\` (`DisplayName`,
   `AppName`, `InstallLocation`, `LaunchExecutable`); launch with
   `com.epicgames.launcher://apps/<AppName>?action=launch&silent=true`.
   Skip non-games (check `bIsApplication` / `AppCategories`).
3. GOG provider: registry `HKLM\SOFTWARE\WOW6432Node\GOG.com\Games\<id>`
   (`gameName`, `exe`, `path`); run the exe with `path` as working directory.
4. Optional: run at login (registry Run key), per-store submenus, a
   "recently launched" list. Keep memory use low; avoid polling.
