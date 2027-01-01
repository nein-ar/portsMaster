package core

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nein-ar/portsMaster/core/cache"
	"github.com/nein-ar/portsMaster/core/config"
	"github.com/nein-ar/portsMaster/core/fetch"
	"github.com/nein-ar/portsMaster/core/history"
	"github.com/nein-ar/portsMaster/core/model"
	"github.com/nein-ar/portsMaster/core/scan"
)

const logWorkers = 32

// collect reads the tree and the evidence about it: packages, builds, history
// and logs. Only the tree itself is required, the rest is warned about.
func collect(ctx context.Context, cfg *config.Config, d *Distro, objects *cache.Objects) (*model.Tree, error) {
	categories, ports, err := scan.Scan(ctx, cfg.PortsPath, d.Reader, objects)
	if err != nil {
		if ports == nil {
			return nil, err
		}
		log.Printf("warning: %v", err)
	}
	tree := &model.Tree{Categories: categories, Ports: ports}

	if root := cfg.Metadata.PkgsPath; d.Packages != nil && root != "" && !fetch.IsRemote(root) {
		if err := d.Packages(root, ports); err != nil {
			log.Printf("warning: packages: %v", err)
		}
	}
	if status := cfg.BuildStatus(); d.Builds != nil && status != "" {
		if err := addBuilds(d, status, filepath.Join(cfg.CacheDir, "ci"), cfg.Targets, ports); err != nil {
			log.Printf("warning: build status: %v", err)
		}
	}
	if dir := cfg.ReleasesPath; d.Releases != nil && dir != "" {
		if tree.Releases, err = d.Releases(dir, cfg.PortsPath); err != nil {
			log.Printf("warning: releases: %v", err)
		}
		addShipped(tree.Releases, cfg.Targets, ports)
	}
	if tree.History, err = history.Read(cfg.PortsPath, d.History, ports, objects); err != nil {
		log.Printf("warning: %v", err)
	}
	for _, p := range ports {
		p.History = tree.History.Ports[p.Key()]
	}
	readLogs(cfg, ports, objects)

	tree.Updated = updated(ports)
	return tree, nil
}

// byTargets puts the builds in the order of the configured targets, so that
// the first speaks for the port. others follow as they came
func byTargets(builds []*model.Build, targets []string) {
	at := func(b *model.Build) int {
		if i := slices.Index(targets, b.Target); i >= 0 {
			return i
		}
		return len(targets)
	}
	slices.SortStableFunc(builds, func(a, b *model.Build) int { return at(a) - at(b) })
}

func addBuilds(d *Distro, status, dir string, targets []string, ports []*model.Port) error {
	data, err := fetch.Cached(status, dir)
	if data == nil {
		return err
	}
	if err != nil {
		log.Printf("warning: using the last build status: %v", err)
	}
	builds, err := d.Builds(data)
	if err != nil {
		return fmt.Errorf("%s: %w", status, err)
	}
	for _, p := range ports {
		if p.Builds = builds[p.Key()]; p.Builds == nil {
			p.Builds = builds[p.Name]
		}
		byTargets(p.Builds, targets)
	}
	return nil
}

// addShipped counts what the releases carry as built: a package of a release was built for its target. the build
// status tells more of a build, so it speaks unless it is behind the recipe. releases come newest first
func addShipped(releases []*model.Release, targets []string, ports []*model.Port) {
	byKey := make(map[string]*model.Port, len(ports))
	for _, p := range ports {
		byKey[p.Key()] = p
	}
	seen := make(map[[2]string]bool)
	for _, r := range releases {
		for _, img := range r.Images {
			for _, s := range img.Packages {
				p := byKey[s.Port]
				if p == nil || s.Target == "" || seen[[2]string{s.Port, s.Target}] {
					continue
				}
				seen[[2]string{s.Port, s.Target}] = true
				shipped := model.Build{Target: s.Target, Version: s.Version, Status: model.Succeeded}
				if b := p.BuildFor(s.Target); b == nil {
					p.Builds = append(slices.Clip(p.Builds), &shipped)
					byTargets(p.Builds, targets)
				} else if p.Stale(b) {
					*b = shipped
				}
			}
		}
	}
}

// updated is the newest observable fact about the tree. It is not the time of
// the build: an unchanged tree must give an unchanged site, so that the next
// build can tell there is nothing to do.
func updated(ports []*model.Port) time.Time {
	latest := time.Unix(0, 0)
	later := func(t time.Time) {
		if t.After(latest) {
			latest = t
		}
	}
	for _, p := range ports {
		if c := p.LastCommit(); c != nil {
			later(c.Date)
		}
		for _, b := range p.Builds {
			later(b.Started)
		}
		if stat, err := os.Stat(p.Dir); err == nil {
			later(stat.ModTime())
		}
	}
	return latest
}

func readLogs(cfg *config.Config, ports []*model.Port, objects *cache.Objects) {
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		failed []error
	)
	free := make(chan struct{}, logWorkers)
	for _, p := range ports {
		if p.Build() == nil || p.Build().Log == "" {
			continue
		}
		root := cfg.Metadata.LogsPath
		if b := p.Build(); root != "" && !fetch.IsRemote(b.Log) && !filepath.IsAbs(b.Log) {
			b.Log = strings.TrimRight(root, "/") + "/" + b.Log
		}
		free <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-free; wg.Done() }()
			if err := readLog(p, objects); err != nil {
				mu.Lock()
				failed = append(failed, err)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(failed) > 0 {
		log.Printf("warning: %d build logs not read, one of them: %v", len(failed), failed[0])
	}
}

// readLog keeps the log of one build, which does not change after it
func readLog(p *model.Port, objects *cache.Objects) error {
	b := p.Build()
	key := "log:" + p.Key()
	stamp := strconv.FormatInt(unix(b.Started), 10)
	var text string
	if !b.Started.IsZero() && objects.Get(key, stamp, &text) && text != "" {
		b.LogText = []byte(text)
		return nil
	}
	raw, err := fetch.Read(b.Log)
	if err != nil {
		return err
	}
	// servers answer for a missing log with a page
	start := bytes.ToLower(bytes.TrimSpace(raw))
	if len(raw) == 0 || bytes.HasPrefix(start, []byte("<!doctype")) || bytes.HasPrefix(start, []byte("<html")) {
		return nil
	}
	b.LogText = raw
	if b.Started.IsZero() {
		return nil
	}
	return objects.Put(key, stamp, string(raw))
}
