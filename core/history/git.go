// Package history reads what git knows about a port tree
package history

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nein-ar/portsMaster/core/cache"
	"github.com/nein-ar/portsMaster/core/model"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/utils/merkletrie"
)

// recentLimit is how many of the newest commits keep their changes
const recentLimit = 100

// Read returns the history of the tree at root, which may be a repository or a
// directory of one. The result is kept until the head or the ports change.
func Read(root string, ports []*model.Port, objects *cache.Objects) (model.History, error) {
	var h model.History
	repo, err := git.PlainOpenWithOptions(root, &git.PlainOpenOptions{DetectDotGit: true})
	if err != nil {
		return h, fmt.Errorf("history of %s: %w", root, err)
	}
	prefix, err := within(repo, root)
	if err != nil {
		return h, fmt.Errorf("history of %s: %w", root, err)
	}
	head, err := repo.Head()
	if err != nil {
		return h, fmt.Errorf("history of %s: %w", root, err)
	}

	parts := [][]byte{[]byte("2"), []byte(head.Hash().String()), []byte(prefix)}
	for _, p := range ports {
		parts = append(parts, []byte(p.Key()))
	}
	hash := cache.Hash(parts...)
	const key = "git:history"
	if objects != nil && objects.Get(key, hash, &h) {
		return h, nil
	}

	h, err = walk(repo, head.Hash(), prefix, ports)
	if err != nil {
		return h, fmt.Errorf("history of %s: %w", root, err)
	}
	if objects != nil {
		if err := objects.Put(key, hash, h); err != nil {
			return h, err
		}
	}
	return h, nil
}

// within returns where dir is in the work tree of the repository, "" for its
// top, else ending in a slash
func within(repo *git.Repository, dir string) (string, error) {
	tree, err := repo.Worktree()
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if abs, err = filepath.EvalSymlinks(abs); err != nil {
		return "", err
	}
	top, err := filepath.EvalSymlinks(tree.Filesystem.Root())
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(top, abs)
	if err != nil {
		return "", err
	}
	if rel == "." {
		return "", nil
	}
	return filepath.ToSlash(rel) + "/", nil
}

func walk(repo *git.Repository, from plumbing.Hash, prefix string, ports []*model.Port) (model.History, error) {
	h := model.History{
		Ports:        make(map[string][]*model.Commit),
		Contributors: make(map[string]*model.Contributor),
	}
	commits, err := repo.Log(&git.LogOptions{From: from})
	if err != nil {
		return h, err
	}
	wanted := make(map[string]bool, len(ports))
	for _, p := range ports {
		wanted[p.Key()] = true
	}

	count := 0
	err = commits.ForEach(func(c *object.Commit) error {
		changes, err := changesOf(c, prefix)
		if err != nil {
			return fmt.Errorf("commit %s: %w", c.Hash, err)
		}
		// in a larger repository only what touched the tree counts
		if prefix != "" && len(changes) == 0 {
			return nil
		}
		credit(h.Contributors, c.Author)

		mc := &model.Commit{
			Hash:    c.Hash.String(),
			Author:  c.Author.Name,
			Email:   c.Author.Email,
			Date:    c.Author.When,
			Message: strings.TrimSpace(c.Message),
			Merge:   c.NumParents() > 1,
		}
		if count < recentLimit {
			mc.Changes = changes
			h.Recent = append(h.Recent, mc)
		}
		count++

		seen := make(map[string]bool)
		for _, ch := range changes {
			parts := strings.Split(ch.Path, "/")
			if len(parts) < 2 {
				continue
			}
			key := model.Key(parts[0], parts[1])
			if wanted[key] && !seen[key] {
				seen[key] = true
				h.Ports[key] = append(h.Ports[key], mc)
			}
		}
		return nil
	})
	return h, err
}

// changesOf compares a commit with its first parent, keeping what is below
// prefix, by path from there
func changesOf(c *object.Commit, prefix string) ([]model.Change, error) {
	tree, err := c.Tree()
	if err != nil {
		return nil, err
	}
	var out []model.Change
	add := func(name string, action model.Action) {
		if rel, ok := strings.CutPrefix(name, prefix); ok {
			out = append(out, model.Change{Path: rel, Action: action})
		}
	}

	parent, err := c.Parent(0)
	if errors.Is(err, object.ErrParentNotFound) {
		// the first commit adds every file
		err = tree.Files().ForEach(func(f *object.File) error {
			add(f.Name, model.Added)
			return nil
		})
		return out, err
	}
	if err != nil {
		return nil, err
	}
	before, err := parent.Tree()
	if err != nil {
		return nil, err
	}
	changes, err := before.Diff(tree)
	if err != nil {
		return nil, err
	}
	for _, ch := range changes {
		action, err := ch.Action()
		if err != nil {
			return nil, err
		}
		switch action {
		case merkletrie.Insert:
			add(ch.To.Name, model.Added)
		case merkletrie.Delete:
			add(ch.From.Name, model.Deleted)
		default:
			add(ch.To.Name, model.Modified)
		}
	}
	return out, nil
}

// credit counts a commit of an author, known by address, under every name the
// address was used with
func credit(all map[string]*model.Contributor, a object.Signature) {
	email := strings.ToLower(strings.TrimSpace(a.Email))
	if email == "" {
		email = "unknown"
	}
	c, ok := all[email]
	if !ok {
		c = &model.Contributor{Name: a.Name, Email: email}
		all[email] = c
	}
	c.Count++
	if a.Name != c.Name && !slices.Contains(c.Aliases, a.Name) {
		c.Aliases = append(c.Aliases, a.Name)
	}
}
