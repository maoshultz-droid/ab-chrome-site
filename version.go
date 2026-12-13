// Package abchrome embeds the same version used by the desktop installers.
package abchrome

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var version string

func Version() string { return strings.TrimSpace(version) }
