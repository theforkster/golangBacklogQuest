//go:build !windows

package ui

import "errors"

// Open is Windows-only.
func Open() error { return errors.New("windows only") }
