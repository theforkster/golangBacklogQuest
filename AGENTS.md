## Development Environment
- Should you need to check for more information about the development environment, use the necessary commands to verify the versions of packages. Do NOT attempt to use sudo or install packages without permission.
- Version control: git. The repository is initialized on the `main` branch.

## Operating principles
- Working code only. Plausibility is not correctness; verify before reporting task completion.
- Never fabricate file paths, APIs, commit hashes, command output, or test results. Read the file, run the command, or say what is unknown.
- Say when a premise appears wrong before implementing around it.
- Ask before proceeding only when a request has multiple plausible interpretations and the choice materially affects the result.
- Keep communication direct and concise. Skip flattery, filler, ceremonial openings, and emoticons/emojis.

## Technology
- Main Programming Language: Golang


## Desired Project Features
- Launch a game from their taskbar via the application icon's context menu. This will feature a number of options.
- Ability to create a backlog of games that the user chooses from connected accounts in a separate window access via the application icon's context menu. The user will be able to launch a random game from their backlog via the application icon's context menu.

## Completed Features
- Launch a game from the taskbar via the application icon's context menu: "Launch random game" (random installed Steam game).
- Backlog of games chosen from a connected Steam account, managed in a separate window opened from the icon's context menu ("Manage backlog..."). Steam account is auto-detected from `loginusers.vdf`; owned games come from the Steam Web API using `STEAM_API_KEY` in `.env`. The window is an embedded WebView2 window showing a page served from a short-lived loopback server. Backlog is stored in `%APPDATA%\RandomSteamLauncher\backlog.json`.
- Launch a random game from the backlog via the icon's context menu ("Launch random backlog game").

## Target Endpoint Environments
- Windows
