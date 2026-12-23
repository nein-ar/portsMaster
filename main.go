// portsMaster builds the Derive Linux ports site. The generic engine it is
// made of is the core module.
package main

import (
	"github.com/nein-ar/portsMaster/core"
	"github.com/nein-ar/portsMaster/derive"
)

func main() {
	core.Main(derive.Distro())
}
