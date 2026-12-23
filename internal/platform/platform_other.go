//go:build !windows

package platform

import "errors"

// Stubs so the package builds and tests on non-Windows machines.
// The tray app itself is Windows-only.

func HardenDLLSearch() error            { return nil }
func SteamPath() (string, error)        { return "", errors.New("windows only") }
func OpenURL(string) error              { return errors.New("windows only") }
func AlreadyRunning() bool              { return false }
func StartProcess(string, string) error { return errors.New("windows only") }
func PickFile(string) (string, error)   { return "", errors.New("windows only") }
func Notify(string, string) error       { return errors.New("windows only") }
func RegisterApp(string, []byte) error  { return errors.New("windows only") }
func UnregisterApp() error              { return errors.New("windows only") }
func PickFolder(string) (string, error) { return "", errors.New("windows only") }
