// Package scenarios embeds the curated scenario files.
package scenarios

import "embed"

// Files holds every curated scenario.
//
//go:embed *.yaml
var Files embed.FS
