<div align="center">

<img src="docs/images/banner.png" alt="Dice in the colours of Steam, GOG, Epic Games, Battle.net and custom games" width="640">

# Random Game Launcher and Backlog Manager

**Can't decide what to play? Let the dice choose.**

[![License: Apache 2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)
![Platform: Windows 10/11](https://img.shields.io/badge/Platform-Windows_10%2F11-0078D6)
![Built with Go](https://img.shields.io/badge/Built_with-Go-00ADD8)

</div>

A small Windows system-tray app that launches a random game from your libraries and helps
you work through your backlog.

Most game store launchers have no quick way to just *pick something and play*, and none of
them manage a backlog across every store you use. This project fills that gap: right-click
the tray icon, choose **Launch random game**, and you're playing.

<div align="center">
<img src="docs/images/backlog.png" alt="The backlog window showing the library on top and the backlog below" width="760">
</div>

## Features

- **One-click random game** from the tray menu: any installed game, or only games in your backlog.
- **Five sources**: Steam, GOG, Epic Games, Battle.net, plus custom games (any Windows
  program, or console games that simply remind you what to play).
- **Backlog window**: browse every library with time played, last played, achievements and
  installed state. Sort, search, filter, and build your backlog by hand, with *Add all*, or
  with *Add by rules* (for example: under 2 hours played, not touched in a year).
- **Backlog Score**: earn one point for every minute you play a game while it is in your
  backlog, and climb from *Fresh Recruit* to *Backlog Overlord*. Your title and score show
  in the tray menu.
- **Low footprint**: a single `.exe`, with nothing running in the background beyond the tray icon.

<div align="center">
<img src="docs/images/score.png" alt="The Backlog Score panel" width="760">
</div>

## Install

**Installer:** download `RandomSteamLauncher-Setup.exe` from the [Releases](../../releases)
page and run it. It installs for your user only (no administrator prompt), can start with
Windows, and installs the Microsoft Edge WebView2 runtime if your PC doesn't have it. The
installer is not code-signed, so Windows SmartScreen may warn you: choose **More info**, then
**Run anyway**.

**From source:** see [Building](#building).

Requires Windows 10 or 11.

## Connect your accounts

Installed games from every store are found automatically. To also see games you own but
haven't installed, connect your accounts from the **Manage backlog...** window.

| Store | Installed games | Owned library | Play time and last played | Achievements |
| --- | --- | --- | --- | --- |
| Steam | Yes | With an API key (see below) | Yes | Yes |
| GOG | Yes | Sign in | From GOG Galaxy's local data | From GOG Galaxy's local data |
| Epic Games | Yes | Sign in | Play time only | No |
| Battle.net | Yes | Sign in | No (not provided by Blizzard) | No |
| Custom | Yes | n/a | Tracked by this app | No |

### Steam

A Steam API key is **optional**. Without one, the Steam tab lists every game you have played
or installed, with play time, last played and achievements, read from the files Steam keeps
on your PC. A key adds the games you own but have never played or installed.

Each person needs their own key, and it's free:

1. Open <https://steamcommunity.com/dev/apikey> and sign in to Steam. (Steam may not issue
   keys to limited accounts.)
2. Fill in the **Domain Name** field. Steam requires it but doesn't check it: type anything
   (for example `localhost`), tick the agreement box and register.
3. Copy the key, open the **Steam** tab in the app and paste it into the key box. It is
   saved encrypted on your PC.

Your profile's **Game details** must be set to *Public* (in Steam: Profile, Edit Profile,
Privacy Settings) for the key to see your owned games.

### GOG, Epic Games and Battle.net

Open the store's tab and press **Connect**. The store's own sign-in page opens inside the
app, so your password goes straight to the store and never to this app.

These stores don't offer a public API for your personal library, so the app uses the same
unofficial sign-in approach as community tools such as
[Heroic Games Launcher](https://github.com/Heroic-Games-Launcher/HeroicGamesLauncher) and
[Legendary](https://github.com/legendary-gl/legendary). It can stop working if a store
changes something; see the [Disclaimer](#disclaimer).

## Privacy and data

There is **no telemetry, no analytics and no account with the developer**. Nothing is ever
sent to the author. Everything stays on your PC, and the app only talks to the stores you use.

**Kept on your PC**, in `%APPDATA%\RandomSteamLauncher`:

| What | Where | Notes |
| --- | --- | --- |
| Login cookies for GOG, Epic Games and Battle.net | `signin-*\` | Only while a sign-in window is open. The folder is deleted when the window closes (or at the next start, if that fails) |
| Sign-in tokens, your Battle.net library list, a Steam API key you pasted | `accounts.bin` | Encrypted with Windows DPAPI: readable only by your Windows user on this PC. **Disconnect** removes the store's entry; for Epic Games it also asks Epic to end the session |
| Backlog, Backlog Score, custom games, column widths, folders you added, last launched store, game names | `*.json` | Plain files. They hold no passwords, tokens or keys |
| Browser cache of the backlog window | `window\` | Only ever shows the app's own page |

**Sent over the network**, only to:

| To | Why |
| --- | --- |
| Valve (`api.steampowered.com`) | Your owned games, play time and achievements. Sends your API key and SteamID |
| Valve (`store.steampowered.com`) | Looking up the names of games found in local Steam files (game IDs only) |
| GOG, Epic Games, Blizzard | Sign-in and your owned library |
| Microsoft | The installer downloads WebView2 if it is missing |

To remove everything: press **Disconnect** on each store tab, then uninstall. Uninstalling always
deletes saved sign-ins and the Steam API key, and offers to delete the rest. You can also delete the
`%APPDATA%\RandomSteamLauncher` folder yourself.

**What this can't protect against:** Windows encryption keeps your sign-ins safe from other users
and from someone who copies the file to another PC, but not from malware running under your own
Windows account. If you think your PC was compromised, change your store passwords (and sign out
other sessions where the store offers it), and revoke your Steam key at
<https://steamcommunity.com/dev/apikey>. A key in a `.env` file or environment variable is not
encrypted; pasting it into the app is safer.

## Disclaimer

This software is provided "as is", without warranty of any kind. Use it at your own risk; the
author is not liable for any damage or loss arising from its use. See the [LICENSE](LICENSE).

This is an independent, unofficial project. It is **not affiliated with, endorsed by or
sponsored by** Valve, GOG, Epic Games, Blizzard Entertainment or Microsoft. Steam, GOG, Epic
Games, Battle.net and all related names and logos are trademarks of their respective owners.

Reading your library from GOG, Epic Games and Battle.net relies on unofficial interfaces. They
can change or stop working at any time, and using them may not be permitted by a store's terms
of service (Epic's in particular are unclear). You are responsible for deciding whether to
connect those accounts.

## About this project

*A note from the author, in their own words.*

"Author" my butt. The correct word is, "Prompter", Claude. 
Yeah, this repository was vibe-coded with Claude. But the idea of the project is freaking AWESOME! I was approached by a friend about creating a tool together that would encourage him to play games in his ever-growing Steam backlog. I thought the idea was cool and decided to do it. This idea originally started out as a web-page running locally on a machine, grabbing pictures from Steam with it's API and being able to interact with your Steam library. That project has since been scrapped. But one day I had the idea of having a Taskbar application to launch a random installed Steam game. I asked Claude if it would be possible to do that and lo and behold, this project was born. A couple of prompts later and there was a running Random Steam Launcher, that's the original name that Claude decided for some reason.

Linux and MacOS users, sorry that you're being left out. Maybe one day, I'll spin up a Linux VM and see what I can do about getting this program to work on popular Desktop Environments. MacOS? That'll probably won't happen with how restrictive MacOS is with software.

For those that are Anti-AI, I get it. But I don't think this is in the category of *AI Slop*. At least, I tried to make sure it's not slop. I used AI as a tool to "create" something that I wanted to use, but didn't really have the time to program it myself. A tool that is poorly used will produce poor work. I've looked over the code, and I believe that it's decently written, one standout of poorly written is ***/interal/ui/web/index.html***, holy crap that looks like garbage and it could be adjusted to make it easier to read. Overall, I think this is a fun and unique piece of software that people can actually use. I haven't seen something like this ( at least one that has hit the mainstream ) and I think this could fill a need within the Gaming Hobby. 2 clicks and you're playing a randomly installed game or a random game from your backlog! Gone are the days of scrolling through your game library trying to figure out what to play. Hopefully, some of you will be able to use it and have fun with it! I've been using it for a while now and I haven't seen any glaring issues since this last approved implementation. Sincerely, I hope that someone will discover this and use it to help stop the endless scrolling that typically happens when trying to play games nowadays.

It's up to you if you decide to use this software. As with all software that can be found for free on the Internet, be cautious and use it wisely. I hope that you can spend more time playing games than scrolling mindlessly. Keep on playing!

Live long and prosper!

~ theforkster

## Building

Requires Go 1.26 or newer (no C compiler needed). Go fetches the patched toolchain named in `go.mod`
if yours is older.

```
go test ./...
go build -trimpath -ldflags "-H=windowsgui -s -w" -o launcher.exe ./cmd/launcher
```

To build the installer, install [Inno Setup 6](https://jrsoftware.org/isinfo.php)
(`winget install JRSoftware.InnoSetup`) and run `installer\build.ps1`. The result is
`dist\RandomSteamLauncher-Setup.exe`.

## Acknowledgements

- [Heroic Games Launcher](https://github.com/Heroic-Games-Launcher/HeroicGamesLauncher) and
  [Legendary](https://github.com/legendary-gl/legendary) for documenting how the GOG and Epic
  sign-in flows work.
- Built on [fyne.io/systray](https://github.com/fyne-io/systray),
  [go-webview2](https://github.com/jchv/go-webview2) and
  [modernc.org/sqlite](https://gitlab.com/cznic/sqlite), among others. Their licenses are in
  [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt).

## License

Licensed under the [Apache License 2.0](LICENSE). See [NOTICE](NOTICE) for the copyright
notice.
