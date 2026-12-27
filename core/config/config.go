// Package config is the configuration of a port site
package config

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nein-ar/portsMaster/core/fetch"

	"github.com/pelletier/go-toml/v2"
)

type NavLink struct {
	Text string `toml:"text"`
	URL  string `toml:"url"`
}

type Config struct {
	Title          string `toml:"title"`
	Description    string `toml:"description"`
	HeaderTitle    string `toml:"header_title"`
	HeaderPrefix   string `toml:"header_prefix"`
	Subtitle       string `toml:"subtitle"`
	SubtitlePrefix string `toml:"subtitle_prefix"`
	Domain         string `toml:"domain"`
	FooterText     string `toml:"footer_text"`
	FooterURL      string `toml:"footer_url"`
	BaseURL        string `toml:"base_url"`
	SourceCodeURL  string `toml:"source_code_url"`
	Favicon        string `toml:"favicon"`

	NavLinks []NavLink `toml:"nav_links"`

	PortsPath string `toml:"ports_path"`
	OutDir    string `toml:"out_dir"`
	CacheDir  string `toml:"cache_dir"`
	AssetsDir string `toml:"assets_dir"`
	CIStatus  string `toml:"ci_status"`
	// ReleasesPath holds what each release published, none for no release pages
	ReleasesPath string `toml:"releases_path"`

	// Targets are the columns of the build matrix, none for no matrix
	Targets []string `toml:"targets"`
	// BuildReference is the port other build times are given relative to
	BuildReference string `toml:"build_reference"`

	// Static site generator
	Theme      string `toml:"theme"`
	ThemesDir  string `toml:"themes_dir"`
	LayoutsDir string `toml:"layouts_dir"`
	ContentDir string `toml:"content_dir"`
	DataDir    string `toml:"data_dir"`
	StaticDir  string `toml:"static_dir"`

	ThemeExplicit bool `toml:"-"`

	Metadata struct {
		PkgsPath string `toml:"pkg_root"`
		LogsPath string `toml:"log_root"`
		CIStatus string `toml:"ci_status"`
	} `toml:"metadata"`

	Port      int    `toml:"port"`
	ServeAddr string `toml:"serve_addr"`
	Watch     bool   `toml:"watch"`
	Serve     bool   `toml:"serve"`

	// Feed writes feed.xml, an RSS feed of the recent commits
	Feed bool `toml:"feed"`

	ExtraCSS []string `toml:"extra_css"`
	ExtraJS  []string `toml:"extra_js"`
}

func New() *Config {
	return &Config{
		Title:       "portsMaster",
		Description: "Universal package repository generator",
		FooterText:  "Powered by portsMaster",
		Port:        1313,
		OutDir:      "public",
		CacheDir:    ".cache",
		PortsPath:   "ports",
		AssetsDir:   "assets",
		Theme:       "base",
		ExtraJS:     []string{"assets/search.js", "assets/ago.js", "assets/commits.js", "assets/builds.js"},
		ThemesDir:   "themes",
		LayoutsDir:  "layouts",
		ContentDir:  "content",
		DataDir:     "data",
		StaticDir:   "static",
	}
}

// BuildStatus is where the build status file is, "" when there is none
func (c *Config) BuildStatus() string {
	if c.CIStatus != "" {
		return c.CIStatus
	}
	return c.Metadata.CIStatus
}

// LoadFile reads the configuration file, which may be missing
func (c *Config) LoadFile(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := toml.Unmarshal(data, c); err != nil {
		return fmt.Errorf("config: %s: %w", path, err)
	}
	return nil
}

// ParseFlags applies the flags the user gave and returns the config file
func (c *Config) ParseFlags(args []string) (string, error) {
	set := flag.NewFlagSet("portsMaster", flag.ContinueOnError)
	var path string
	set.StringVar(&path, "config", "config.toml", "Path to configuration file")

	texts := map[string]*string{}
	text := func(name string, dst *string, usage string) {
		texts[name] = dst
		set.String(name, "", usage)
	}
	text("title", &c.Title, "Site title")
	text("description", &c.Description, "Site description")
	text("out", &c.OutDir, "Output directory")
	text("ports", &c.PortsPath, "Ports tree directory")
	text("ci-status", &c.Metadata.CIStatus, "Path to the build status file")
	text("theme", &c.Theme, "Theme name (remembered for next runs)")
	text("themes", &c.ThemesDir, "Themes directory")
	text("layouts", &c.LayoutsDir, "Project layouts directory")
	text("content", &c.ContentDir, "Generated Djot content directory")
	text("data", &c.DataDir, "Generated data directory")
	text("static", &c.StaticDir, "Static files directory")
	watch := set.Bool("watch", false, "Watch for changes and rebuild")
	serve := set.Bool("serve", false, "Start a local web server")
	port := set.Int("port", 0, "Server port")

	if err := set.Parse(args); err != nil {
		return "", err
	}
	set.Visit(func(f *flag.Flag) {
		if dst, ok := texts[f.Name]; ok {
			*dst = f.Value.String()
		}
		switch f.Name {
		case "theme":
			c.ThemeExplicit = true
		case "watch":
			c.Watch = *watch
		case "serve":
			c.Serve = *serve
		case "port":
			c.Port = *port
		}
	})
	return path, nil
}

// Finalize expands what depends on the others and on the home directory
func (c *Config) Finalize() error {
	if c.BaseURL == "/" {
		c.BaseURL = ""
	}
	if c.Serve && c.ServeAddr == "" {
		c.ServeAddr = fmt.Sprintf(":%d", c.Port)
	}
	for _, p := range []*string{
		&c.PortsPath, &c.Metadata.PkgsPath, &c.Metadata.LogsPath, &c.Metadata.CIStatus,
		&c.CIStatus, &c.OutDir, &c.CacheDir, &c.AssetsDir, &c.ThemesDir, &c.LayoutsDir,
		&c.ContentDir, &c.DataDir, &c.StaticDir,
	} {
		if fetch.IsRemote(*p) || !strings.HasPrefix(*p, "~") {
			continue
		}
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("config: %s: %w", *p, err)
		}
		*p = filepath.Join(home, (*p)[1:])
	}
	return nil
}

// ResolveTheme applies the remembered theme unless one was chosen on this run,
// which is then the one remembered. rename maps names that are gone.
func (c *Config) ResolveTheme(rename func(string) string) error {
	if rename == nil {
		rename = func(name string) string { return name }
	}
	file := filepath.Join(c.CacheDir, "theme")
	c.Theme = rename(c.Theme)
	if c.ThemeExplicit {
		if err := os.MkdirAll(c.CacheDir, 0755); err != nil {
			return err
		}
		return os.WriteFile(file, []byte(c.Theme+"\n"), 0644)
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if name := strings.TrimSpace(string(data)); name != "" {
		c.Theme = rename(name)
	}
	return nil
}
