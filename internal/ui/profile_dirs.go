package ui

import (
	"os"
	"path/filepath"
	"time"
)

// Browser profiles. The backlog window has a permanent one that only ever sees
// our own loopback page. Each sign-in window gets its own temporary one,
// deleted when the window closes, so store login cookies (which would give
// full access to the account) don't stay on disk.
const (
	windowProfile = "window"
	signInPrefix  = "signin-"
	legacyProfile = "webview2" // up to 0.1.0: shared by all windows and kept store cookies
)

func dataDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "RandomSteamLauncher"), nil
}

func newSignInProfile() (string, error) {
	dir, err := dataDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(dir, signInPrefix)
}

// removeProfile deletes a profile. The browser's processes hold its files open
// for a moment after the window closes, so it retries for a while.
func removeProfile(dir string) error {
	var err error
	for range 60 {
		if err = os.RemoveAll(dir); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}

// CleanProfiles removes sign-in profiles left behind (the app was closed or
// crashed mid sign-in) and the cookie-holding profile older versions kept.
// Call it once at startup, before any window opens.
func CleanProfiles() {
	dir, err := dataDir()
	if err != nil {
		return
	}
	left, _ := filepath.Glob(filepath.Join(dir, signInPrefix+"*"))
	for _, p := range append(left, filepath.Join(dir, legacyProfile)) {
		os.RemoveAll(p)
	}
}
