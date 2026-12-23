// Package history reads what git knows about a port tree
package history

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/nein-ar/portsMaster/core/cache"
	"github.com/nein-ar/portsMaster/core/model"
)

// recentLimit is how many of the newest commits keep their changes
const recentLimit = 100

// renameScore is how alike a moved file must be to count as the same one
const renameScore = "60%"

// version changes with what a history holds, so that no old one is used
const version = "3"

// Order is how commits of merged branches are listed
type Order int

const (
	// ByDate is the order of git log
	ByDate Order = iota
	// MainLineFirst lists all that the first parents lead to before what a merge
	// brought in
	MainLineFirst
)

// Read returns the history of the tree at root, which may be a repository or a
// directory of one. The result is kept until the head or the ports change.
func Read(root string, order Order, ports []*model.Port, objects *cache.Objects) (model.History, error) {
	var h model.History
	// the head of the repository and where root is in it
	out, err := git(root, "rev-parse", "HEAD", "--show-prefix")
	if err != nil {
		return h, err
	}
	head, prefix, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")

	parts := [][]byte{[]byte(version), []byte(head), []byte(prefix), {byte(order)}}
	for _, p := range ports {
		parts = append(parts, []byte(p.Key()))
	}
	hash := cache.Hash(parts...)
	const key = "git:history"
	if objects != nil && objects.Get(key, hash, &h) {
		return h, nil
	}

	args := []string{"-c", "core.quotePath=false", "log", "-z", "--find-renames=" + renameScore, "--root",
		"--diff-merges=first-parent", "--relative", "--name-status",
		"--format=%x01%H%x00%an%x00%ae%x00%aI%x00%P%x00%B%x00", head}
	// in a larger repository only what touched the tree counts
	if prefix != "" {
		args = append(args, "--", ".")
	}
	if out, err = git(root, args...); err != nil {
		return h, err
	}
	commits, parents, err := parse(out)
	if err != nil {
		return h, fmt.Errorf("history of %s: %w", root, err)
	}
	if order == MainLineFirst {
		commits = mainLineFirst(commits, parents)
	}
	h = collate(commits, ports)

	if objects != nil {
		if err := objects.Put(key, hash, h); err != nil {
			return h, err
		}
	}
	return h, nil
}

func git(dir string, args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s in %s: %w: %s", args[0], dir, err, bytes.TrimSpace(stderr.Bytes()))
	}
	return out, nil
}

var actions = map[string]model.Action{"A": model.Added, "M": model.Modified, "T": model.Modified, "D": model.Deleted}

// parse reads the NUL separated log: a marked hash, five fields, then statuses
// with their paths until the next mark
func parse(out []byte) ([]*model.Commit, map[string][]string, error) {
	fields := strings.Split(string(out), "\x00")
	var commits []*model.Commit
	parents := make(map[string][]string)
	for i := 0; i < len(fields); i++ {
		field := strings.TrimLeft(fields[i], "\n")
		if hash, ok := strings.CutPrefix(field, "\x01"); ok {
			if i+5 >= len(fields) {
				return nil, nil, errors.New("log ends inside a commit")
			}
			date, err := time.Parse(time.RFC3339, fields[i+3])
			if err != nil {
				return nil, nil, fmt.Errorf("commit %s: %w", hash, err)
			}
			parents[hash] = strings.Fields(fields[i+4])
			commits = append(commits, &model.Commit{
				Hash:    hash,
				Author:  fields[i+1],
				Email:   fields[i+2],
				Date:    date,
				Message: strings.TrimSpace(fields[i+5]),
				Merge:   len(parents[hash]) > 1,
			})
			i += 5
			continue
		}
		// a moved file has its old path first and counts as changed where it is now
		moved := strings.HasPrefix(field, "R")
		action, ok := actions[field]
		if moved {
			action, ok = model.Modified, true
			i++
		}
		if !ok {
			if field != "" {
				return nil, nil, fmt.Errorf("unknown status %q in log", field)
			}
			continue
		}
		if len(commits) == 0 || i+1 >= len(fields) {
			return nil, nil, errors.New("a status without its commit or path")
		}
		c := commits[len(commits)-1]
		c.Changes = append(c.Changes, model.Change{Path: fields[i+1], Action: action})
		i++
	}
	return commits, parents, nil
}

// mainLineFirst walks from the newest commit depth first, the first parent
// before the others
func mainLineFirst(commits []*model.Commit, parents map[string][]string) []*model.Commit {
	if len(commits) == 0 {
		return commits
	}
	byHash := make(map[string]*model.Commit, len(commits))
	for _, c := range commits {
		byHash[c.Hash] = c
	}
	out := make([]*model.Commit, 0, len(commits))
	seen := make(map[string]bool, len(commits))
	// a stack of hashes still to take, the next one last
	todo := []string{commits[0].Hash}
	for len(todo) > 0 {
		hash := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		c, ok := byHash[hash]
		if !ok || seen[hash] {
			continue
		}
		seen[hash] = true
		out = append(out, c)
		up := parents[hash]
		for i := len(up) - 1; i >= 0; i-- {
			todo = append(todo, up[i])
		}
	}
	return out
}

// collate counts the authors, and files each commit under the ports it touched
func collate(commits []*model.Commit, ports []*model.Port) model.History {
	h := model.History{
		Ports:        make(map[string][]*model.Commit),
		Contributors: make(map[string]*model.Contributor),
	}
	wanted := make(map[string]bool, len(ports))
	for _, p := range ports {
		wanted[p.Key()] = true
	}
	for i, c := range commits {
		credit(h.Contributors, c)
		seen := make(map[string]bool)
		for _, ch := range c.Changes {
			parts := strings.Split(ch.Path, "/")
			if len(parts) < 2 {
				continue
			}
			key := model.Key(parts[0], parts[1])
			if wanted[key] && !seen[key] {
				seen[key] = true
				h.Ports[key] = append(h.Ports[key], c)
			}
		}
		if i < recentLimit {
			h.Recent = append(h.Recent, c)
		} else {
			c.Changes = nil
		}
	}
	return h
}

// credit counts a commit of an author, known by address, under every name the
// address was used with
func credit(all map[string]*model.Contributor, commit *model.Commit) {
	email := strings.ToLower(strings.TrimSpace(commit.Email))
	if email == "" {
		email = "unknown"
	}
	c, ok := all[email]
	if !ok {
		c = &model.Contributor{Name: commit.Author, Email: email}
		all[email] = c
	}
	c.Count++
	if commit.Author != c.Name && !slices.Contains(c.Aliases, commit.Author) {
		c.Aliases = append(c.Aliases, commit.Author)
	}
}
