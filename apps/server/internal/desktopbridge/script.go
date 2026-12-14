package desktopbridge

import _ "embed"

// Script is injected into every page the desktop window loads.
//
//go:embed script.js
var Script string
