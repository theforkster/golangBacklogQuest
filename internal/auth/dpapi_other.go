//go:build !windows

package auth

import "errors"

// Off Windows there is no DPAPI; refuse to store tokens rather than write them in the clear.
func dpapiProtect([]byte) ([]byte, error)   { return nil, errors.New("windows only") }
func dpapiUnprotect([]byte) ([]byte, error) { return nil, errors.New("windows only") }
