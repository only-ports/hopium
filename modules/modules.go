// Package modules holds the built-in protocols. Each is a folder that describes a protocol
// without any code, see docs/modules.md.
package modules

import "embed"

//go:embed */*
var FS embed.FS
