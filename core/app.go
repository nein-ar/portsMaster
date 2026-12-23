package core

import (
	"context"
	"log"
	"os"

	"github.com/nein-ar/portsMaster/core/config"

	"github.com/nein-ar/dejot/ssg"
)

// Main is the command of a distribution: build the site, and serve or watch it
// when asked
func Main(d *Distro) {
	cfg := config.New()
	if d.Defaults != nil {
		d.Defaults(cfg)
	}
	// flags come first to find the file, then again to win over it
	path, err := cfg.ParseFlags(os.Args[1:])
	if err != nil {
		log.Fatalf("fatal: %v", err)
	}
	if err := cfg.LoadFile(path); err != nil {
		log.Fatalf("fatal: %v", err)
	}
	if _, err := cfg.ParseFlags(os.Args[1:]); err != nil {
		log.Fatalf("fatal: %v", err)
	}
	if err := cfg.Finalize(); err != nil {
		log.Fatalf("fatal: %v", err)
	}
	if err := cfg.ResolveTheme(d.ThemeName); err != nil {
		log.Fatalf("fatal: theme preference: %v", err)
	}

	if err := run(context.Background(), cfg, NewEngine(cfg, d), path); err != nil {
		log.Fatalf("fatal: %v", err)
	}
}

// run builds once, or keeps building when asked to serve or watch
func run(ctx context.Context, cfg *config.Config, engine *Engine, path string) error {
	if !cfg.Serve && !cfg.Watch {
		return engine.Run(ctx)
	}
	load := func() (*ssg.Site, error) { return engine.Load(ctx) }
	sources := []string{path, cfg.PortsPath, cfg.AssetsDir}
	if cfg.Serve {
		return ssg.Serve(ctx, cfg.ServeAddr, load, sources...)
	}
	return ssg.Watch(ctx, load, sources...)
}
