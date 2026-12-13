//go:build windows

package main

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// steamPath finds the Steam install folder from the registry, falling back
// to the default location.
func steamPath() (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Valve\Steam`, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		if p, _, err := k.GetStringValue("SteamPath"); err == nil && p != "" {
			return p, nil
		}
	}
	def := `C:\Program Files (x86)\Steam`
	if _, err := os.Stat(def); err == nil {
		return def, nil
	}
	return "", errors.New("steam not found")
}

// openURL hands a URL (e.g. steam://...) to the shell without a console window.
func openURL(url string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, target, nil, nil, windows.SW_SHOWNORMAL)
}

// alreadyRunning uses a named mutex so a second copy doesn't add a second
// tray icon. The handle is intentionally kept open for the process lifetime.
func alreadyRunning() bool {
	name, _ := windows.UTF16PtrFromString(`Local\RandomSteamLauncherTray`)
	_, err := windows.CreateMutex(nil, false, name)
	return err == windows.ERROR_ALREADY_EXISTS
}
