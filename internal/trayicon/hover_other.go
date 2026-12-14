//go:build !windows

package trayicon

// WatchHover is Windows-only.
func WatchHover(func()) bool { return false }
