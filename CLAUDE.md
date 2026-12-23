# Random Game Launcher and Backlog Manager (Go, Windows tray app)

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
- Each store is a `Provider` (see `internal/games`). Steam, GOG, Epic and Battle.net exist.
- GOG/Epic owned libraries use unofficial OAuth flows (launcher client credentials, as in Heroic/Legendary); they can break without notice.

## Status
- Compiled, tested and in daily use on Windows. All planned features are implemented. `go vet ./...`, `go test ./...`
  and `go build` are the checks to run after changes.
- Display name is "Random Game Launcher and Backlog Manager". Internal identifiers keep the old name on purpose so existing
  installs and data keep working: `%APPDATA%\RandomSteamLauncher`, the `RandomSteamLauncher` AppUserModelId key, the
  `RandomSteamLauncherTray` mutex, the installer AppId and file names. Do not rename those.
- License: Apache-2.0 (`LICENSE`, `NOTICE`); dependency licences in `THIRD_PARTY_NOTICES.txt`, regenerated with
  `powershell -File tools\gen-notices.ps1` after changing dependencies.

## Build / run
```
go mod tidy
go test ./...
go build -trimpath -ldflags "-H=windowsgui -s -w" -o launcher.exe ./cmd/launcher
```
`-H=windowsgui` is required so no console window appears. A tray app shows no
window, so `go run .` just puts an icon in the tray; Quit from its menu.

## Layout
- `cmd/launcher/main.go`: entry point; tray icon, menu, click handling, provider list
- `cmd/launcher/versioninfo.json` + `generate.go` + `resource_windows_amd64.syso`: exe icon and "Random Game Launcher and Backlog Manager"
  name (shown in Task Manager and notifications). Regenerate with `go generate ./cmd/launcher` after editing; commit the .syso
- `internal/games`: `Game`, `Provider`, `PickRandom`
- `internal/steam`: Steam provider (`steam.go`: libraries, manifests, filtering, `Launch`);
  Web API (library, achievements) + `loginusers.vdf` account detection (`api.go`)
- `internal/steam/local.go`: no-key library from the Steam client's own files (`userdata/<acct>/config/localconfig.vdf` play time + last played,
  `librarycache/<appid>.json` achievements); names from manifests, else `store.steampowered.com/api/appdetails` (background, paced, cached in
  `names.json`). Misses owned games that were never played or installed. Used when there is no key, the key is rejected, or the profile is private
- `internal/vdf`: small Valve KeyValues parser (no dependency)
- `internal/gog`: installed games (registry), owned library + sign-in (unofficial GOG API),
  play stats from GOG Galaxy's local `galaxy-2.0.db` (pure-Go SQLite, read-only; also achievements)
- `internal/epic`: installed games (launcher manifests), owned library + sign-in + playtime (unofficial Epic API)
- `internal/battlenet`: installed Blizzard games (uninstall registry entries, `--uid=`), launch via `battlenet://<code>`;
  owned library read from account.battle.net pages fetched inside the sign-in window (unofficial, unverified against a live account;
  no play stats). Library saved encrypted in `accounts.bin` (`Token.Data`)
- `internal/score`: Backlog Score profile (`score.json`): 1 point per minute played while a game is in the backlog. No polling;
  each sync compares the store's play time with the last value seen (`Sync`/`Baseline`); only games with `Stats` count. Synced when
  libraries load, on add/remove, and on `/api/profile` (header "Score" button)
- `internal/custom`: user-added games: PC games (any exe/shortcut) and console games (name + console, no file;
  "launching" shows a Windows notification via `platform.Notify`), stored in `%APPDATA%\RandomSteamLauncher\custom.json`;
  last played / play time tracked by this app only
- `internal/trayicon`: renders the die icon (6 faces x store colour themes, no assets) and `WatchHover`, which
  wraps the tray library's hidden window procedure to see the mouse-move callback it ignores
- `internal/lastplayed`: last launched game's store (`last.json`); drives the tray icon colours
- `internal/locations`: extra folders the user added per store (`locations.json`), read by each provider's scan
- `internal/auth`: DPAPI-encrypted OAuth token store (`%APPDATA%\RandomSteamLauncher\accounts.bin`)
- `internal/storehttp`: HTTP client for requests carrying credentials; never follows redirects
- `internal/backlog`: backlog JSON in `%APPDATA%\RandomSteamLauncher\backlog.json`,
  random pick, launch
- `internal/config`: reads `STEAM_API_KEY` from env, `.env`, or a key saved in the window (`ui/steamsetup.go`, DPAPI store `steamkey`).
  Steam tab shows key source, an account picker (`loginusers.vdf`, names only), and badges installed-but-unowned games "Family shared"
- `internal/ui`: loopback server (random port, per-run token, idle shutdown),
  `web/index.html` page (Steam/GOG/Epic/Custom tabs, per-store colour themes, sortable, resizable columns; widths saved in `prefs.json` via `prefs.go`), `window_webview2.go` embedded WebView2 window,
  `login_webview2.go` store sign-in window (temporary browser profile per sign-in, deleted on close: `profile_dirs.go`; the capture
  function has a random name hidden from page scripts: `capture.go`). The page has a strict CSP: inline script only via its nonce
  (needs the Edge WebView2 runtime); `window_other.go` stub off Windows
- `internal/platform`: Steam path from registry, `ShellExecute` for URLs,
  single-instance mutex, native file picker, notifications, per-user app registration
  (`HKCU\Software\Classes\AppUserModelId\RandomSteamLauncher`, removed by `launcher.exe --unregister`) (Windows); stubs so tests run elsewhere
- `installer/`: Inno Setup script (`RandomSteamLauncher.iss`) + `build.ps1` -> `dist\RandomSteamLauncher-Setup.exe`; per-user install,
  `AppMutex=RandomSteamLauncherTray` (must match `platform.AlreadyRunning`), runs `launcher.exe --unregister` on uninstall, installs WebView2 if missing
- `docs/images/`: README images. `tools/banner` draws the dice banner; `tools/shots` opens the window on made-up sample data
  (isolated `APPDATA`) for screenshots so a real library is never shown; `tools/gen-notices.ps1` builds `THIRD_PARTY_NOTICES.txt`
- `internal/assets`: embedded multi-size tray icon (`icon.ico`, 16/24/32/48)

## Security rules
- Store cookies must not outlive a sign-in window; tokens and keys only go in `internal/auth`, never in logs, errors or the page.
- Requests with credentials use `storehttp.NewClient`. Save refreshed tokens with `auth.Replace`, not `Put`.
- `platform.HardenDLLSearch` stays the first call in `main`.
- Before a release run `govulncheck ./...`; stdlib fixes come from the `toolchain` line in `go.mod`.
- `RGL_WINDOW_TEST=1 go test ./internal/ui -run TestWindow -v` checks sign-in and the page in real windows.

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
