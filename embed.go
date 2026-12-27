package main

import "embed"

// runtimeFS holds the runtime package and the module files. The compile command
// writes them to a temporary module, so that a generated program can be built
// anywhere. The pattern names the directory, not runtime/*.go: a data file that
// the runtime embeds later is then included as well.
//
//go:embed runtime go.mod go.sum
var runtimeFS embed.FS
