package core

import (
	"context"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nein-ar/portsMaster/core/config"

	"github.com/fsnotify/fsnotify"
)

// settle is how long changes must pause before building again
const settle = 300 * time.Millisecond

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

	engine := NewEngine(cfg, d)
	built := engine.Run(context.Background())
	if built != nil {
		log.Printf("error: %v", built)
		if !cfg.Serve && !cfg.Watch {
			os.Exit(1)
		}
	}

	if cfg.Serve {
		serve(cfg)
	}
	if cfg.Watch {
		if err := watch(cfg, engine); err != nil {
			log.Fatalf("fatal: watch: %v", err)
		}
	} else if cfg.Serve {
		select {}
	}
}

func serve(cfg *config.Config) {
	listener, err := net.Listen("tcp", cfg.ServeAddr)
	if err != nil {
		log.Fatalf("fatal: serve: %v", err)
	}
	log.Printf("server: listening on http://%s", listener.Addr())
	go func() {
		log.Fatalf("fatal: serve: %v", http.Serve(listener, http.FileServer(http.Dir(cfg.OutDir))))
	}()
}

// watch builds again when a source changes
func watch(cfg *config.Config, engine *Engine) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()

	var made []string
	for _, dir := range []string{cfg.OutDir, cfg.CacheDir} {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return err
		}
		made = append(made, abs)
	}
	isMade := func(path string) bool {
		abs, err := filepath.Abs(path)
		if err != nil {
			return false
		}
		for _, dir := range made {
			if abs == dir || strings.HasPrefix(abs, dir+string(filepath.Separator)) {
				return true
			}
		}
		return false
	}

	for _, root := range []string{
		".", cfg.PortsPath, cfg.AssetsDir, cfg.ContentDir, cfg.DataDir,
		cfg.ThemesDir, cfg.LayoutsDir, cfg.StaticDir,
	} {
		if _, err := os.Stat(root); root == "" || err != nil {
			continue
		}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return err
			}
			name := d.Name()
			if isMade(path) || (strings.HasPrefix(name, ".") && name != "." && name != "..") {
				return filepath.SkipDir
			}
			return w.Add(path)
		})
		if err != nil {
			return err
		}
	}

	log.Println("watcher: active")
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	for {
		select {
		case event, ok := <-w.Events:
			if !ok {
				return nil
			}
			changed := event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) != 0
			if changed && !isMade(event.Name) {
				timer.Reset(settle)
			}
		case err, ok := <-w.Errors:
			if ok {
				log.Printf("watcher: %v", err)
			}
		case <-timer.C:
			log.Println("watcher: rebuilding")
			if err := engine.Run(context.Background()); err != nil {
				log.Printf("watcher: %v", err)
			}
		}
	}
}
