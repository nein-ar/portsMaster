// Package scan reads a tree of category/port recipe directories
package scan

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/nein-ar/portsMaster/core/cache"
	"github.com/nein-ar/portsMaster/core/model"

	"lukechampine.com/blake3"
)

// Reader knows one recipe format
type Reader interface {
	// Read fills a port from its recipe directory. p has its category, name,
	// directory and files set
	Read(p *model.Port) error
	// Lists reports whether the files of a subdirectory of a port are its own,
	// to be shown with it
	Lists(dir string) bool
	// Skip reports what is not part of the tree, by path from its root
	Skip(rel string) bool
}

// ErrNotPort is returned by a reader for a directory that holds no recipe
var ErrNotPort = errors.New("not a port")

// version changes with what a parsed port holds, so that no old one is used
const version = "2"

const (
	// larger files are listed but not shown
	showLimit = 5 << 20
	workers   = 32
)

// Scan reads every port below root, in order of category and name. A port that
// cannot be read is left out and said in the error, which does not spoil the
// rest.
func Scan(ctx context.Context, root string, r Reader, objects *cache.Objects) ([]*model.Category, []*model.Port, error) {
	categories, err := dirs(root, "", r)
	if err != nil {
		return nil, nil, err
	}

	type found struct {
		category, name string
		port           *model.Port
		err            error
	}
	var all []*found
	var errs []error
	for _, category := range categories {
		names, err := dirs(root, category, r)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, name := range names {
			all = append(all, &found{category: category, name: name})
		}
	}

	var wg sync.WaitGroup
	free := make(chan struct{}, workers)
	for _, f := range all {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		free <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-free; wg.Done() }()
			f.port, f.err = read(root, f.category, f.name, r, objects)
		}()
	}
	wg.Wait()

	var cats []*model.Category
	var ports []*model.Port
	for _, f := range all {
		if errors.Is(f.err, ErrNotPort) {
			continue
		}
		if f.err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", model.Key(f.category, f.name), f.err))
			continue
		}
		if len(cats) == 0 || cats[len(cats)-1].Name != f.category {
			cats = append(cats, &model.Category{Name: f.category})
		}
		c := cats[len(cats)-1]
		c.Ports = append(c.Ports, f.port)
		ports = append(ports, f.port)
	}
	return cats, ports, errors.Join(errs...)
}

// dirs are the directories below root/rel, sorted, hidden and skipped ones left
// out
func dirs(root, rel string, r Reader) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(root, rel))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !r.Skip(path.Join(rel, e.Name())) {
			out = append(out, e.Name())
		}
	}
	slices.Sort(out)
	return out, nil
}

func read(root, category, name string, r Reader, objects *cache.Objects) (*model.Port, error) {
	p := &model.Port{Category: category, Name: name, Dir: filepath.Join(root, category, name)}
	hash, files, err := walk(p, r)
	if err != nil {
		return nil, err
	}

	key := "port:" + p.Key()
	stored := cache.Hash([]byte(version), []byte(p.Dir), []byte(hash))
	var cached model.Port
	if objects != nil && objects.Get(key, stored, &cached) {
		return &cached, nil
	}

	p.Hash = hash
	p.Files = files
	if err := r.Read(p); err != nil {
		return nil, err
	}
	if objects != nil {
		if err := objects.Put(key, stored, p); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// walk hashes the recipe directory and collects its own files, in one pass.
// The hash is of the name, length and hash of every file, in order of name.
func walk(p *model.Port, r Reader) (string, []model.File, error) {
	var entries []string
	var files []model.File
	err := filepath.WalkDir(p.Dir, func(at string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(p.Dir, at)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel != "." && r.Skip(path.Join(p.Key(), rel)) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := os.Stat(at)
		// a link to nowhere or to a directory is no file
		if errors.Is(err, fs.ErrNotExist) || (err == nil && info.IsDir()) {
			return nil
		}
		if err != nil {
			return err
		}
		data, err := os.ReadFile(at)
		if err != nil {
			return err
		}
		sum := blake3.Sum256(data)
		entries = append(entries, fmt.Sprintf("%s|%d|%x;", rel, len(data), sum))
		if dir := path.Dir(rel); dir == "." || r.Lists(dir) {
			f := model.File{Name: rel}
			if info.Size() < showLimit {
				// an empty file is shown, so its content is not nil
				f.Content = append([]byte{}, data...)
			}
			files = append(files, f)
		}
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	slices.SortFunc(files, func(a, b model.File) int { return strings.Compare(a.Name, b.Name) })
	// "a-b" sorts before "a/b" here, but after it in the order of the walk
	slices.SortFunc(entries, func(a, b string) int {
		an, _, _ := strings.Cut(a, "|")
		bn, _, _ := strings.Cut(b, "|")
		return strings.Compare(an, bn)
	})
	total := blake3.Sum256([]byte(strings.Join(entries, "")))
	return fmt.Sprintf("%x", total), files, nil
}

// Lines counts the lines of a file of a port, 0 when it has no such file
func Lines(p *model.Port, name string) int {
	for _, f := range p.Files {
		if f.Name == name {
			n := bytes.Count(f.Content, []byte("\n"))
			if len(f.Content) > 0 && f.Content[len(f.Content)-1] != '\n' {
				n++
			}
			return n
		}
	}
	return 0
}

// Content of one of the files of a port, nil when there is none
func Content(p *model.Port, name string) []byte {
	for _, f := range p.Files {
		if f.Name == name {
			return f.Content
		}
	}
	return nil
}
