package core

import (
	"cmp"
	"encoding/json"
	"errors"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nein-ar/portsMaster/core/config"
	"github.com/nein-ar/portsMaster/core/model"
	"github.com/nein-ar/portsMaster/core/stats"
)

// outputs are machine resources that are not pages. The engine hands them to
// the site generator as ordinary output files.
type outputs struct {
	search  []byte
	commits []byte
	recent  []CommitView
}

// generator materialises the Djot content tree and its data files
type generator struct {
	cfg *config.Config
	// successOnly is the distribution's, see Distro
	successOnly bool
	target      func(string) (string, []string)
	content     *writer
	data        *writer
}

func newGenerator(cfg *config.Config) (*generator, error) {
	content, err := newWriter(cfg.ContentDir, filepath.Join(cfg.CacheDir, "content-manifest.json"))
	if err != nil {
		return nil, err
	}
	data, err := newWriter(cfg.DataDir, filepath.Join(cfg.CacheDir, "data-manifest.json"))
	if err != nil {
		return nil, err
	}
	return &generator{cfg: cfg, content: content, data: data}, nil
}

// generate writes only the sources that changed, and nothing when none did
func (g *generator) generate(t *model.Tree, st *stats.Stats) (outputs, error) {
	commits := make([]CommitView, 0, len(t.History.Recent))
	for _, c := range t.History.Recent {
		commits = append(commits, commitView(c))
	}
	for name, value := range map[string]any{
		"site.json":    g.siteView(t, st),
		"ports.json":   g.portsView(t, st),
		"commits.json": commits,
	} {
		if err := g.writeJSON(name, value); err != nil {
			return outputs{}, err
		}
	}

	pages := map[string]string{
		"_index.djot":     homeSource(g.cfg),
		"categories.djot": pageSource("Categories", "categories", nil),
		"commits.djot":    pageSource("Recent commits", "commits", nil),
		"stats.djot":      pageSource("Statistics", "stats", nil),
		"search.djot":     pageSource("Search", "search", nil),
	}
	if len(g.cfg.Targets) > 0 {
		pages["builds.djot"] = pageSource("Build matrix", "builds", nil)
	}
	for _, c := range t.Categories {
		pages[path.Join("categories", c.Name+".djot")] =
			pageSource("Category: "+c.Name, "category", map[string]string{"category": c.Name})
	}

	portFiles := make(map[string]map[string]string)
	for _, p := range t.Ports {
		key := p.Key()
		title := cmp.Or(p.Title, p.Name)
		pages[path.Join("ports", key+".djot")] = pageSource(title, "port", map[string]string{"key": key})

		files := shownFiles(p)
		if len(files) == 0 {
			continue
		}
		portFiles[key] = files
		for name := range files {
			pages[path.Join("ports", key, "viewer_"+name+".djot")] =
				viewerSource(key, name, viewerURL(p, name), model.IsImage(name))
		}
	}
	if v := releasePages(t.Releases, pages); v != nil {
		if err := g.writeJSON("releases.json", v); err != nil {
			return outputs{}, err
		}
	}
	for name, source := range pages {
		if err := g.content.write(name, []byte(source)); err != nil {
			return outputs{}, err
		}
	}
	if err := g.writeJSON("portfiles.json", portFiles); err != nil {
		return outputs{}, err
	}

	search, err := json.Marshal(buildSearchIndex(t.Ports))
	if err != nil {
		return outputs{}, err
	}
	commitJSON, err := json.Marshal(commits)
	if err != nil {
		return outputs{}, err
	}
	return outputs{search: search, commits: commitJSON, recent: commits}, nil
}

// finish removes the generated sources that are no longer produced
func (g *generator) finish() error {
	return errors.Join(g.content.finish(), g.data.finish())
}

func (g *generator) writeJSON(name string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return g.data.write(name, append(data, '\n'))
}

func homeSource(cfg *config.Config) string {
	return "---\n" + kv("title", cfg.Title) + "\n" + kv("layout", "home") + "\n---\n\n"
}

func pageSource(title, layout string, fields map[string]string) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString(kv("title", title))
	b.WriteString("\n")
	b.WriteString(kv("layout", layout))
	b.WriteString("\n")
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.WriteString(kv(k, fields[k]))
		b.WriteString("\n")
	}
	b.WriteString("---\n\n")
	return b.String()
}

func viewerSource(key, filename, url string, image bool) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString(kv("title", "File Viewer: "+filename) + "\n")
	b.WriteString(kv("layout", "viewer") + "\n")
	b.WriteString(kv("key", key) + "\n")
	b.WriteString(kv("filename", filename) + "\n")
	b.WriteString("is_image = " + strconv.FormatBool(image) + "\n")
	b.WriteString(kv("url", url) + "\n")
	b.WriteString("---\n\n")
	return b.String()
}

func kv(key, value string) string {
	return key + " = " + strconv.Quote(value)
}

type searchEntry struct {
	N  string   `json:"n"`
	C  string   `json:"c"`
	D  string   `json:"d"`
	V  string   `json:"v"`
	L  string   `json:"l,omitempty"`
	Ps []string `json:"pds,omitempty"`
	Ds []string `json:"dps,omitempty"`
	Br bool     `json:"br,omitempty"`
	Un bool     `json:"un,omitempty"`
	Dt int64    `json:"dt,omitempty"`
	A  string   `json:"a,omitempty"`
	St string   `json:"st,omitempty"`
}

func buildSearchIndex(ports []*model.Port) []searchEntry {
	out := make([]searchEntry, 0, len(ports))
	for _, p := range ports {
		deps := make([]string, len(p.Deps))
		for i, d := range p.Deps {
			deps[i] = d.Name
		}
		e := searchEntry{
			N: p.Name, C: p.Category, D: p.Summary, V: p.Version, L: p.License,
			Ps: p.Provides, Ds: deps, Br: p.Broken, Un: p.Unmaintained, A: p.Maintainer,
		}
		if c := p.LastCommit(); c != nil {
			e.Dt = c.Date.Unix()
		}
		if b := p.Build(); b != nil {
			e.St = string(b.Status)
		}
		out = append(out, e)
	}
	return out
}
