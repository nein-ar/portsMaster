// Package model is what is known about a port tree, whatever its recipe format
package model

import (
	"path"
	"strings"
	"time"
)

type DepKind string

const (
	DepBuild DepKind = "build"
	DepRun   DepKind = "run"
	DepLink  DepKind = "link"
)

type Dependency struct {
	Name string  `json:"name"`
	Kind DepKind `json:"kind"`
	What string  `json:"what,omitempty"` // which part of it is used
	Use  string  `json:"use,omitempty"`  // the flag it is wanted under
}

// Fact is something a recipe format says that the others do not
type Fact struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// File is one file of a recipe directory, Content nil when it is too large to
// show
type File struct {
	Name    string `json:"name"`
	Content []byte `json:"content"`
}

// IsImage reports whether a file is shown as a picture
func IsImage(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".bmp", ".svg", ".webp":
		return true
	}
	return false
}

// Status of a build, as the builder names it
type Status string

const (
	Succeeded Status = "success"
	Failed    Status = "failed"
)

// Build is the latest result of building a port for one target
type Build struct {
	Target   string        `json:"target,omitempty"`  // "" when the source knows of one only
	Version  string        `json:"version,omitempty"` // of what was built, "" when the source does not say
	Files    int           `json:"files,omitempty"`   // how many it installs
	Status   Status        `json:"status"`
	Log      string        `json:"log"` // where the log is, a path or URL
	LogText  []byte        `json:"-"`
	Duration time.Duration `json:"duration"`
	Started  time.Time     `json:"started"` // zero when unknown
	Builder  string        `json:"builder"`

	Size              int64 `json:"size"`
	InstalledSize     int64 `json:"installed_size"`
	DepsSize          int64 `json:"deps_size"`
	DepsInstalledSize int64 `json:"deps_installed_size"`
}

// Package is a built binary package of a port
type Package struct {
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
}

type Port struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	Title    string `json:"title,omitempty"` // the name upstream writes

	Summary    string `json:"summary"`
	Version    string `json:"version"`
	Release    string `json:"release"`
	License    string `json:"license"`
	Homepage   string `json:"homepage"`
	Maintainer string `json:"maintainer"`

	Unmaintained bool `json:"unmaintained"`
	// Broken is set by the recipe itself, see Failing
	Broken bool `json:"broken"`

	Provides    []string     `json:"provides,omitempty"`
	Deps        []Dependency `json:"deps,omitempty"`
	Facts       []Fact       `json:"facts,omitempty"`
	Files       []File       `json:"files,omitempty"`
	RecipeLines int          `json:"recipe_lines"`

	Dir  string `json:"dir"`
	Hash string `json:"hash"` // of the recipe directory

	History  []*Commit `json:"-"` // newest first
	Builds   []*Build  `json:"-"` // one a target, the first says how the port does
	Packages []Package `json:"-"`
}

// Key names a port within its tree
func (p *Port) Key() string { return Key(p.Category, p.Name) }

func Key(category, name string) string { return category + "/" + name }

// Build is the build that speaks for the port, or nil
func (p *Port) Build() *Build {
	if len(p.Builds) == 0 {
		return nil
	}
	return p.Builds[0]
}

// BuildFor is the build for target, or nil
func (p *Port) BuildFor(target string) *Build {
	for _, b := range p.Builds {
		if b.Target == target {
			return b
		}
	}
	return nil
}

// Stale reports a build of another version than the recipe now names. A build
// of a pinned git recipe may say only that it is git, then the release decides
func (p *Port) Stale(b *Build) bool {
	version := p.Version
	if !strings.Contains(b.Version, ":") {
		version, _, _ = strings.Cut(version, ":")
	}
	return b.Version != "" && b.Version != version+"-"+p.Release
}

// Failing reports a port that is marked broken or failed its last build
func (p *Port) Failing() bool {
	b := p.Build()
	return p.Broken || (b != nil && b.Status == Failed)
}

// LastCommit is the newest commit that touched the port, or nil
func (p *Port) LastCommit() *Commit {
	if len(p.History) == 0 {
		return nil
	}
	return p.History[0]
}

type Category struct {
	Name  string
	Ports []*Port
}

type Action string

const (
	Added    Action = "add"
	Modified Action = "modify"
	Deleted  Action = "delete"
)

type Change struct {
	Path   string `json:"path"` // relative to the port tree
	Action Action `json:"action"`
}

type Commit struct {
	Hash    string    `json:"hash"`
	Author  string    `json:"author"`
	Email   string    `json:"email"`
	Date    time.Time `json:"date"`
	Message string    `json:"message"`
	Merge   bool      `json:"merge"`
	// Changes are kept for the recent commits only
	Changes []Change `json:"changes,omitempty"`
}

// Files are the paths of the changes of one kind
func (c *Commit) Files(a Action) []string {
	var out []string
	for _, ch := range c.Changes {
		if ch.Action == a {
			out = append(out, ch.Path)
		}
	}
	return out
}

type Contributor struct {
	Name    string   `json:"name"`
	Email   string   `json:"email"`
	Count   int      `json:"count"`
	Aliases []string `json:"aliases,omitempty"`
}

// History is what version control knows about a tree
type History struct {
	Recent       []*Commit               `json:"recent"`
	Ports        map[string][]*Commit    `json:"ports"`
	Contributors map[string]*Contributor `json:"contributors"` // by email
}

// Tree is a port tree and all that is known about it
type Tree struct {
	Categories []*Category
	Ports      []*Port
	History    History
	Releases   []*Release // newest first
	// Updated is the newest fact about the tree
	Updated time.Time
}
