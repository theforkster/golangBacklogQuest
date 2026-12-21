package main

// Regenerate the Windows resources (exe icon, and the "Random Game Launcher and Backlog Manager"
// name Windows shows in Task Manager and notifications) after editing
// versioninfo.json or the icon. The .syso is linked into the exe automatically.
//
//go:generate go tool goversioninfo -64 -o resource_windows_amd64.syso
