package derive

import (
	"github.com/nein-ar/portsMaster/core"
	"github.com/nein-ar/portsMaster/core/config"
	"github.com/nein-ar/portsMaster/core/history"
)

// The two skins of the site. Both are in every page, the theme sets which one
// a visitor sees first.
const (
	shrubSkin  = "shrub"
	xplshnSkin = "xplshn"
)

// Distro describes Derive Linux
func Distro() *core.Distro {
	return &core.Distro{
		Reader:   spc{},
		Builds:   builds,
		Packages: packages,
		// the site has always listed merged branches last
		History:  history.MainLineFirst,
		Defaults: func(c *config.Config) { c.Theme = shrubSkin },
		Params: func(c *config.Config) map[string]any {
			skin := shrubSkin
			if c.Theme == xplshnSkin {
				skin = xplshnSkin
			}
			// the skins have always linked a feed
			return map[string]any{"default_theme": skin, "quick_links_skin": xplshnSkin, "feed": true}
		},
		// names remembered from before the themes were split
		ThemeName: func(name string) string {
			switch name {
			case "derive", "base", "":
				return shrubSkin
			case "classic":
				return xplshnSkin
			}
			return name
		},
	}
}
