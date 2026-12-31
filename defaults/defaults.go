// Package defaults holds the config that ships inside Nordo.
package defaults

import _ "embed"

//go:embed nordo.cfg.lua
var Config string
