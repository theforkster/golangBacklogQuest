# AI Disclosure from the Prompter and Project Background
Yeah, this repository was vibe-coded with Claude. But the idea of the project is
freaking AWESOME! I was approached by a friend about creating a tool together that would
encourage him to play games in his ever-growing Steam backlog. I thought the idea
was cool and decided to do it. This idea originally started out as a web-page running
locally on a machine, grabbing pictures from SteamDB and being able to interact with
your Steam library. That project has since been scrapped. But one day I had the idea of
having a Taskbar application to launch a random installed Steam game.
I asked Claude if it would be possible to do that and lo and behold, this project was born.

For those that are Anti-AI, I get it. But I don't think this is in the category of *AI Slop*.
I used AI as a tool to "create" something that I wanted to use, but didn't really have the time
to program it myself. I think this is a fun, quirky, and unique piece of software that
people can actually use. Hopefully, some of you will be able to use it and have fun with it!

Live long and prosper!

~ theforkster

# Random Steam Launcher

A small Windows system-tray app that picks a game for you. Right-click the tray
icon, choose **Launch random game**, and it starts a random game from your
installed Steam, GOG and Epic libraries (plus any custom games you've added).
It also keeps a **backlog** you build from your accounts, and can launch a random
game from that.

Single `.exe`, written in Go, no background polling. Windows only.

## Features

- **Tray menu**
  - *Launch random game*: random pick from everything installed on this PC.
  - *Launch random backlog game*: random pick from your backlog (installed or not;
    the store offers to install it if needed).
  - *Manage backlog...*: opens the library/backlog window.
- **Stores**: Steam, GOG and Epic Games, each with its own tab and colour theme.
  Libraries show every game you own, whether it is installed, time played, time
  since last played, and achievement progress where the store provides it.
- **Backlog window**
  - Sortable, resizable columns (Game Name, Game time, Time since last played,
    Achievements, Installed). Click a heading to sort; drag the handle on a
    column's left edge to resize (double-click to reset). Widths are remembered.
  - Search and an *Installed only* filter.
  - *Add all to backlog* (everything currently shown), *Add by rules...* (playtime
    range, last played, achievement %, installed state) and *Remove all* (with
    confirmation and a short Undo).
- **Scan / Add folder (Steam, GOG, Epic tabs)**: *Scan* re-checks this PC and shows
  a short report (where Steam was found, how many libraries and games), which is
  handy for diagnosing missing games. *Add folder...* points the app at a folder it
  missed, such as a Steam library on another drive (choose the folder containing
  `steamapps`), a GOG games folder (each game has a `goggame-*.info`) or an Epic
  games folder (each game has a `.egstore` folder). *Clear folders* forgets them.
  With no Steam API key (or a private profile) the Steam tab still works: it lists
  every game you have played or installed, with play time, last played and
  achievements, read from this PC's Steam files.
- **Custom games**: add old Windows games (any `.exe` or shortcut) with a file
  picker, or **console games** (name + console). Launching a console game shows a
  desktop notification telling you what to play and on which console.

- **Animated tray icon**: the icon is a die. Moving the mouse onto it rolls it to a
  different face, and it takes the colours of the store of the last game you
  launched from the app (Steam blue, GOG purple, Epic blue/grey, custom amber).
  Hover only registers while the icon is actually under the mouse, so for the
  effect to be visible, drag the icon out of the hidden-icons flyout onto the
  taskbar.

## Requirements

- Windows 10/11.
- The [Microsoft Edge WebView2 runtime](https://developer.microsoft.com/microsoft-edge/webview2/)
  for the backlog window (already installed on Windows 11).
- To build: Go 1.26 or newer. No C compiler needed.

## Build and run

```
go test ./...
go build -ldflags "-H=windowsgui -s -w" -o launcher.exe ./cmd/launcher
```

`-H=windowsgui` stops a console window from appearing. Run `launcher.exe`; the
icon appears in the tray (check the hidden-icons area). Only one copy runs at a
time. Choose **Quit** from the tray menu to exit.

## Installer

`installer\build.ps1` builds `launcher.exe` and then `dist\RandomSteamLauncher-Setup.exe` with
[Inno Setup 6](https://jrsoftware.org/isinfo.php) (`winget install JRSoftware.InnoSetup`). The setup
installs per user (no admin prompt), adds a Start-menu shortcut, optionally starts the app with
Windows, installs the WebView2 runtime if it is missing, and on uninstall removes the notification
registration and asks whether to delete your saved data. It never includes a `.env` file. The
installer is unsigned, so Windows SmartScreen may warn: choose **More info**, then **Run anyway**.

## Connecting your accounts

### Steam

A key is **optional**. Without one, the Steam tab lists games you have played or
installed (read from this PC's Steam files). A key adds the games you own but have
never played or installed. Every user needs their own free key (Valve's terms
don't allow sharing one).

1. Create a Steam Web API key at <https://steamcommunity.com/dev/apikey>, then
   paste it into the box on the Steam tab (it is saved encrypted), or:
2. Put it in a `.env` file next to `launcher.exe` (or in the folder you run it
   from), or set it as an environment variable:

   ```
   STEAM_API_KEY='your-key-here'
   ```

3. Set your Steam profile's **game details** to public (Steam > Profile > Edit
   Profile > Privacy Settings), otherwise Steam returns an empty library.

Your Steam account is detected from the local Steam login. If that fails, the
Steam tab lets you enter a profile name or SteamID64. The ID is never shown in the
window. Keep `.env` private: it is listed in `.gitignore`.

### GOG and Epic Games

Open **Manage backlog...**, pick the GOG or Epic tab and press **Connect**. A
sign-in window shows the store's own login page; you type your password there and
this app never sees it. Afterwards the app keeps only the OAuth tokens, encrypted
with Windows DPAPI (readable only by your Windows user on this PC). **Disconnect**
forgets them.

> GOG and Epic have no public personal-library API. This app uses the same
> unofficial sign-in flows as community tools such as Heroic and Legendary. They
> can stop working without notice, and Epic's terms of service are a gray area for
> this kind of use. Use at your own discretion.

## What data it reads and where it keeps things

Reads (read-only):

| Source | Used for |
| --- | --- |
| Steam install folder, `appmanifest_*.acf`, `loginusers.vdf` | installed Steam games, account detection |
| Steam Web API | owned games, play time, last played, achievements |
| `HKLM\SOFTWARE\WOW6432Node\GOG.com\Games` | installed GOG games |
| GOG Galaxy's `galaxy-2.0.db` | GOG play time, last played, achievements (only what Galaxy tracked) |
| Epic launcher manifests in `%ProgramData%\Epic\...\Manifests` | installed Epic games |
| GOG and Epic account APIs | owned libraries; Epic play time (Epic has no last-played date or achievements) |

Stores (all under `%APPDATA%\RandomSteamLauncher`):

| File | Contents |
| --- | --- |
| `backlog.json` | your backlog |
| `custom.json` | custom and console games (play time and last played for these are tracked by this app only) |
| `accounts.bin` | encrypted GOG/Epic tokens |
| `prefs.json` | column widths |
| `locations.json` | folders you added with *Add folder...* |
| `last.json` | store/name of the last game launched (for the icon colours) |
| `icon.png`, `webview2\` | notification icon copy, WebView2 browser data |

Game libraries are not saved to disk; they are fetched when the window opens and
held in memory for a few minutes while it is open.

## Notifications and app registration

On startup the app registers itself with Windows (a small per-user registry entry
at `HKCU\Software\Classes\AppUserModelId\RandomSteamLauncher`) so notifications
show "Random Steam Launcher" and its icon instead of `launcher.exe`. To remove it:

```
launcher.exe --unregister
```

## Project layout

```
cmd/launcher/     entry point, tray menu, exe icon and version info (generate.go)
internal/games    Game/Provider types and random pick
internal/steam    Steam installed games, Web API, achievements, VDF-based account detection
internal/gog      GOG installed games, sign-in, library, Galaxy database stats
internal/epic     Epic installed games, sign-in, library, playtime
internal/custom   custom PC and console games
internal/backlog  backlog storage and launching
internal/auth     DPAPI-encrypted token store
internal/ui       local server and WebView2 windows (backlog page, sign-in)
internal/platform Windows specifics: registry, ShellExecute, file picker, notifications
internal/vdf      small Valve KeyValues parser
internal/config   reads STEAM_API_KEY
internal/assets   embedded icon
internal/trayicon draws the die icon (faces, store colours) and detects hover
internal/lastplayed remembers the store of the last launched game
```

After changing the icon or the app name, regenerate the Windows resources with
`go generate ./cmd/launcher` and commit the updated `resource_windows_amd64.syso`.

## How the backlog window works

The tray app starts a tiny web server on `127.0.0.1` (random port, per-run secret
token, Host-header check) only while the window is open, shows its page in an
embedded WebView2 window, and shuts the server down shortly after the window
closes. Nothing listens in the background otherwise.
