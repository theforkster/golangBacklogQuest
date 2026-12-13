//go:build !windows

package ui

import "errors"

func runLogin(string, signIn) error { return errors.New("windows only") }
