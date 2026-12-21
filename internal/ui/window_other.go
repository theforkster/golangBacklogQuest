//go:build !windows

package ui

import "errors"

// Open is Windows-only.
func Open() error { return errors.New("windows only") }

// OpenTab is Windows-only.
func OpenTab(string) error { return errors.New("windows only") }
