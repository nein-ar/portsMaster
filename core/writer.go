package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/nein-ar/portsMaster/core/cache"
)

// writer writes generated source files only when their bytes changed. It also
// removes the files of the previous run that are no longer produced, so that a
// deleted port leaves no stale source behind.
type writer struct {
	root     string
	manifest string
	old      map[string]string
	next     map[string]string
}

type writerManifest struct {
	Files map[string]string `json:"files"`
}

func newWriter(root, manifest string) (*writer, error) {
	w := &writer{root: root, manifest: manifest, old: make(map[string]string), next: make(map[string]string)}
	data, err := os.ReadFile(manifest)
	if errors.Is(err, fs.ErrNotExist) {
		return w, nil
	}
	if err != nil {
		return nil, err
	}
	var m writerManifest
	// an unreadable manifest only means writing everything again
	if json.Unmarshal(data, &m) == nil && m.Files != nil {
		w.old = m.Files
	}
	return w, nil
}

func (w *writer) write(rel string, data []byte) error {
	if !filepath.IsLocal(filepath.FromSlash(rel)) {
		return fmt.Errorf("generated path %q leaves %s", rel, w.root)
	}
	sum := cache.Hash(data)
	w.next[rel] = sum

	full := filepath.Join(w.root, filepath.FromSlash(rel))
	if w.old[rel] == sum {
		if _, err := os.Stat(full); err == nil {
			return nil
		}
	}
	return replace(full, data)
}

func replace(name string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		return err
	}
	if err := os.WriteFile(name+".tmp", data, 0644); err != nil {
		return err
	}
	return os.Rename(name+".tmp", name)
}

func (w *writer) finish() error {
	var dirs []string
	for rel := range w.old {
		if _, ok := w.next[rel]; ok {
			continue
		}
		name := filepath.Join(w.root, filepath.FromSlash(rel))
		if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		dirs = append(dirs, filepath.Dir(name))
	}
	// directories that lost their last file go too, the deepest first
	slices.SortFunc(dirs, func(a, b string) int { return len(b) - len(a) })
	for _, dir := range dirs {
		for dir != filepath.Clean(w.root) && os.Remove(dir) == nil {
			dir = filepath.Dir(dir)
		}
	}
	data, err := json.MarshalIndent(writerManifest{Files: w.next}, "", "  ")
	if err != nil {
		return err
	}
	return replace(w.manifest, append(data, '\n'))
}
