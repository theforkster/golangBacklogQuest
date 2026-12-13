// Package assets holds files embedded into the executable.
package assets

import _ "embed"

// Icon is the multi-size tray icon.
//
//go:embed icon.ico
var Icon []byte
