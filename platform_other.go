//go:build !windows

package main

import "errors"

// Stubs so the package builds and tests on non-Windows machines.
// The tray app itself is Windows-only.

func steamPath() (string, error) { return "", errors.New("windows only") }
func openURL(string) error       { return errors.New("windows only") }
func alreadyRunning() bool       { return false }
func openBacklogWindow() error   { return errors.New("windows only") }
