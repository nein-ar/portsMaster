package core

import (
	"context"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/nein-ar/portsMaster/core/cache"
	"github.com/nein-ar/portsMaster/core/config"
	"github.com/nein-ar/portsMaster/core/fetch"
	"github.com/nein-ar/portsMaster/core/stats"
	"github.com/nein-ar/portsMaster/core/theme"

	"github.com/nein-ar/dejot/ssg"
)

const (
	baseTheme = "base"
	feedName  = "feed.xml"
)

// Engine owns one build: collect, materialise Djot sources and hand them to
// the site generator. Each stage has its own cache and can prove it has nothing
// to do without doing it.
type Engine struct {
	cfg     *config.Config
	distro  *Distro
	objects *cache.Objects
}

func NewEngine(cfg *config.Config, d *Distro) *Engine {
	return &Engine{cfg: cfg, distro: d, objects: cache.New(filepath.Join(cfg.CacheDir, "objects"))}
}

// Run executes one build
func (e *Engine) Run(ctx context.Context) error {
	site, err := e.Load(ctx)
	if err != nil {
		return err
	}
	result, err := site.Build()
	if err != nil {
		return fmt.Errorf("site build: %w", err)
	}
	if result.Skipped {
		fmt.Println("site: up to date")
	} else {
		fmt.Printf("site: %d pages, %d written, %d removed\n", result.Pages, result.Written, result.Removed)
	}
	if err := e.objects.GC(); err != nil {
		return fmt.Errorf("cache cleanup: %w", err)
	}
	return nil
}

// Load collects the tree, writes the sources and returns the site of them,
// ready to build
func (e *Engine) Load(ctx context.Context) (*ssg.Site, error) {
	tree, err := collect(ctx, e.cfg, e.distro, e.objects)
	if err != nil {
		return nil, fmt.Errorf("collection: %w", err)
	}

	gen, err := newGenerator(e.cfg)
	if err != nil {
		return nil, fmt.Errorf("source generation: %w", err)
	}
	gen.successOnly, gen.target = e.distro.SuccessOnly, e.distro.Target
	out, err := gen.generate(tree, stats.Of(tree, time.Now()))
	if err != nil {
		return nil, fmt.Errorf("source generation: %w", err)
	}
	if err := gen.finish(); err != nil {
		return nil, fmt.Errorf("source cleanup: %w", err)
	}

	siteCfg := e.siteConfig()
	site, err := ssg.Load(siteCfg)
	if err != nil {
		return nil, fmt.Errorf("content load: %w", err)
	}
	site.AddOutput("ports.json", out.search)
	site.AddOutput("commits.json", out.commits)
	if e.cfg.Feed {
		site.AddTemplateOutput(feedName, feedName, map[string]any{
			"title":       e.cfg.Title,
			"description": e.cfg.Description,
			"domain":      e.cfg.Domain,
			"source":      e.cfg.SourceCodeURL,
			"commits":     out.recent,
		})
	}
	return site, nil
}

func (e *Engine) siteConfig() *ssg.Config {
	cfg := e.cfg
	sc := ssg.NewConfig()
	sc.Title = cfg.Title
	sc.Description = cfg.Description
	sc.BaseURL = cfg.BaseURL
	sc.Theme = cfg.Theme
	sc.ThemesDir = cfg.ThemesDir
	sc.LayoutsDir = cfg.LayoutsDir
	sc.ContentDir = cfg.ContentDir
	sc.DataDir = cfg.DataDir
	sc.StaticDir = cfg.StaticDir
	sc.OutputDir = cfg.OutDir
	sc.CacheDir = cfg.CacheDir
	sc.Themes = map[string]fs.FS{baseTheme: theme.Base()}
	maps.Copy(sc.Themes, e.distro.Themes)

	nav := make([]map[string]string, 0, len(cfg.NavLinks))
	for _, link := range cfg.NavLinks {
		nav = append(nav, map[string]string{"text": link.Text, "url": link.URL})
	}
	sc.Params = map[string]any{
		"domain":          cfg.Domain,
		"header_title":    cfg.HeaderTitle,
		"header_prefix":   cfg.HeaderPrefix,
		"subtitle":        cfg.Subtitle,
		"subtitle_prefix": cfg.SubtitlePrefix,
		"footer_text":     cfg.FooterText,
		"footer_url":      cfg.FooterURL,
		"source_code_url": cfg.SourceCodeURL,
		"favicon":         cfg.Favicon,
		"feed":            cfg.Feed,
		"extra_css":       cfg.ExtraCSS,
		"extra_js":        cfg.ExtraJS,
		"nav_links":       nav,
		"file_icons":      e.distro.Icons,
	}
	if e.distro.Params != nil {
		maps.Copy(sc.Params, e.distro.Params(cfg))
	}

	if fetch.IsRemote(cfg.AssetsDir) {
		sc.Params["assets_url"] = strings.TrimRight(cfg.AssetsDir, "/")
	} else if stat, err := os.Stat(cfg.AssetsDir); err == nil && stat.IsDir() {
		sc.StaticDirs = append(sc.StaticDirs, cfg.AssetsDir)
	}
	return sc
}
