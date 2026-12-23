// Package theme carries the base theme of port sites: layouts, the search,
// commit log and file viewer scripts. A theme extends it and adds a look.
package theme

import (
	"embed"
	"io/fs"
)

//go:embed all:base
var files embed.FS

// Base is the theme to extend
func Base() fs.FS {
	sub, err := fs.Sub(files, "base")
	if err != nil {
		panic(err) // the path is a constant
	}
	return sub
}
