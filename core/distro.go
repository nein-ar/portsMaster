// Package core builds the site of a port tree. A distribution gives it the
// reader of its recipe format and its theme, and runs Main.
package core

import (
	"io/fs"

	"github.com/nein-ar/portsMaster/core/config"
	"github.com/nein-ar/portsMaster/core/history"
	"github.com/nein-ar/portsMaster/core/model"
	"github.com/nein-ar/portsMaster/core/scan"
)

// Distro is what sets one port tree apart. Only Reader is required.
type Distro struct {
	Reader scan.Reader
	// Builds decodes the build status file named by ci_status, by port key or name
	Builds func(data []byte) (map[string][]*model.Build, error)
	// SuccessOnly says that file records what was built and never what failed,
	// so no rate of success can be told from it
	SuccessOnly bool
	// Target names a column of the build matrix, and the targets whose build
	// serves it when it has none of its own, best first
	Target func(target string) (label string, fallbacks []string)
	// Icons names the picon+ drawing of the files a recipe is made of, by name
	Icons map[string]string
	// Releases reads what was published under dir, newest first. ports is the
	// directory the ports are read from
	Releases func(dir, ports string) ([]*model.Release, error)
	// Packages adds the built packages found below root to their ports
	Packages func(root string, ports []*model.Port) error
	// Themes the program carries, by name, besides the base theme
	Themes map[string]fs.FS
	// Defaults changes the configuration before the file and flags are read
	Defaults func(*config.Config)
	// Params are theme parameters only this distribution has
	Params func(*config.Config) map[string]any
	// History is the order commits of merged branches are listed in
	History history.Order
	// ThemeName maps a theme name the user remembered to one that exists
	ThemeName func(string) string
}
