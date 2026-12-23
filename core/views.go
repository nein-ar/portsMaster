package core

import (
	"encoding/base64"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/nein-ar/portsMaster/core/model"
	"github.com/nein-ar/portsMaster/core/stats"
)

// The view types are the JSON contract between the generator and the theme.
// They intentionally contain only what a template needs: no file contents, no
// pointers into the scanner's model, no behaviour.

type SiteView struct {
	TotalPorts        int               `json:"total_ports"`
	BrokenCount       int               `json:"broken_count"`
	UnmaintainedCount int               `json:"unmaintained_count"`
	UpdatedThisWeek   int               `json:"updated_this_week"`
	NewPortsCount     int               `json:"new_ports_count"`
	TotalCommits      int               `json:"total_commits"`
	TotalRecipeLines  int               `json:"total_recipe_lines"`
	Top5LinePercent   float64           `json:"top5_line_percent"`
	Build             BuildView         `json:"build"`
	LicenseStats      map[string]int    `json:"license_stats"`
	Daily             []DailyView       `json:"daily"`
	MaxDailyCommits   int               `json:"max_daily_commits"`
	LastUpdate        time.Time         `json:"last_update"`
	Categories        []CategoryView    `json:"categories"`
	Contributors      []ContributorView `json:"contributors"`
	TopRecipes        []PortRef         `json:"top_recipes"`
	TopSizes          []PortRef         `json:"top_sizes"`
	Recent            []string          `json:"recent"`
	Builds            BuildsView        `json:"builds"`
}

type BuildView struct {
	Total     int   `json:"total"`
	Success   int   `json:"success"`
	Failed    int   `json:"failed"`
	TotalTime int64 `json:"total_time"`
	AvgTime   int64 `json:"avg_time"`
}

type DailyView struct {
	Date    string `json:"date"`
	Count   int    `json:"count"`
	Updates int    `json:"updates"`
	Builds  int    `json:"builds"`
}

type CategoryView struct {
	Name  string   `json:"name"`
	Count int      `json:"count"`
	Ports []string `json:"ports"`
}

type ContributorView struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Count   int    `json:"count"`
	Tooltip string `json:"tooltip"`
}

type PortRef struct {
	Seconds     int64   `json:"seconds,omitempty"`
	Key         string  `json:"key"`
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	RecipeLines int     `json:"recipe_lines"`
	LinePercent float64 `json:"line_percent"`
	Size        int64   `json:"size"`
}

type PortView struct {
	Key            string        `json:"key"`
	Name           string        `json:"name"`
	DisplayName    string        `json:"display_name,omitempty"`
	Category       string        `json:"category"`
	Description    string        `json:"description"`
	Version        string        `json:"version"`
	Release        string        `json:"release,omitempty"`
	License        string        `json:"license,omitempty"`
	Upstream       string        `json:"upstream,omitempty"`
	Maintainer     string        `json:"maintainer,omitempty"`
	FilePath       string        `json:"file_path"`
	Hash           string        `json:"hash,omitempty"`
	IsBroken       bool          `json:"is_broken"`
	IsUnmaintained bool          `json:"is_unmaintained"`
	RecipeLines    int           `json:"recipe_lines"`
	Provides       []string      `json:"provides"`
	Deps           []DepView     `json:"deps"`
	Packages       []PackageView `json:"packages"`
	Commits        []CommitView  `json:"commits"`
	LastCommit     *CommitView   `json:"last_commit,omitempty"`
	Targets        []TargetView  `json:"targets,omitempty"`
	CI             *CIView       `json:"ci,omitempty"`
	Files          []FileView    `json:"files"`
	HasLog         bool          `json:"has_log"`
	LogURL         string        `json:"log_url,omitempty"`
	Facts          []model.Fact  `json:"facts,omitempty"`
	RequiredBy     []string      `json:"required_by,omitempty"` // keys
	CommitShare    float64       `json:"commit_share"`
	LineShare      float64       `json:"line_share"`
}

type DepView struct {
	Name string `json:"name"`
	Type string `json:"type"`
	What string `json:"what,omitempty"`
	Use  string `json:"use,omitempty"`
}

type PackageView struct {
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
}

type CIView struct {
	Status            string `json:"status"`
	BuildLog          string `json:"build_log,omitempty"`
	BuildDuration     int64  `json:"build_duration"`
	BuildStarted      int64  `json:"build_started"`
	Size              int64  `json:"size"`
	BuilderInfo       string `json:"builder_info,omitempty"`
	InstalledSize     int64  `json:"installed_size"`
	DepsSize          int64  `json:"deps_size"`
	DepsInstalledSize int64  `json:"deps_installed_size"`
	TotalSize         int64  `json:"total_size"`
	TotalInstalled    int64  `json:"total_installed"`
}

type CommitView struct {
	Hash          string    `json:"hash"`
	Author        string    `json:"author"`
	Email         string    `json:"email"`
	Date          time.Time `json:"date"`
	Message       string    `json:"message"`
	AddedFiles    []string  `json:"added_files,omitempty"`
	ModifiedFiles []string  `json:"modified_files,omitempty"`
	DeletedFiles  []string  `json:"deleted_files,omitempty"`
	IsMerge       bool      `json:"is_merge"`
}

type FileView struct {
	Name    string `json:"name"`
	URL     string `json:"url,omitempty"`
	IsImage bool   `json:"is_image"`
}

type PortsView struct {
	ByKey  map[string]*PortView `json:"by_key"`
	ByName map[string]string    `json:"by_name"`
	List   []string             `json:"list"`
}

const logName = "ci_log.txt"

func buildSiteView(t *model.Tree, st *stats.Stats) *SiteView {
	s := &SiteView{
		Categories:        []CategoryView{},
		Contributors:      []ContributorView{},
		TopRecipes:        []PortRef{},
		TopSizes:          []PortRef{},
		Daily:             []DailyView{},
		Recent:            []string{},
		LicenseStats:      st.Licenses,
		TotalPorts:        st.Ports,
		BrokenCount:       st.Broken,
		UnmaintainedCount: st.Unmaintained,
		UpdatedThisWeek:   st.Updated,
		NewPortsCount:     st.New,
		TotalCommits:      st.Commits,
		TotalRecipeLines:  st.RecipeLines,
		Top5LinePercent:   st.TopLineShare,
		Build: BuildView{
			Total:     st.Build.Total,
			Success:   st.Build.Success,
			Failed:    st.Build.Failed,
			TotalTime: seconds(st.Build.Time),
			AvgTime:   seconds(st.Build.Average),
		},
		MaxDailyCommits: st.MaxDaily,
		LastUpdate:      t.Updated.UTC(),
	}
	for _, c := range t.Categories {
		keys := make([]string, 0, len(c.Ports))
		for _, p := range c.Ports {
			keys = append(keys, p.Key())
		}
		s.Categories = append(s.Categories, CategoryView{Name: c.Name, Count: len(c.Ports), Ports: keys})
	}
	for _, c := range st.Contributors {
		s.Contributors = append(s.Contributors, ContributorView{
			Name: c.Name, Email: c.Email, Count: c.Count, Tooltip: contributorTooltip(c),
		})
	}
	for _, d := range st.Daily {
		s.Daily = append(s.Daily, DailyView{Date: d.Date, Count: d.Commits, Updates: d.Ports, Builds: d.Builds})
	}
	for _, p := range st.Longest {
		s.TopRecipes = append(s.TopRecipes, portRef(p, st.RecipeLines))
	}
	for _, p := range st.Largest {
		s.TopSizes = append(s.TopSizes, portRef(p, st.RecipeLines))
	}
	for _, p := range st.Recent {
		s.Recent = append(s.Recent, p.Key())
	}
	return s
}

func seconds(d time.Duration) int64 { return int64(d / time.Second) }

func unix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func contributorTooltip(c *model.Contributor) string {
	var others []string
	for _, n := range c.Aliases {
		n = strings.TrimSpace(n)
		if n != "" && n != c.Name && !slices.Contains(others, n) {
			others = append(others, n)
		}
	}
	if len(others) == 0 {
		return c.Email
	}
	return fmt.Sprintf("aka: %s | %s", strings.Join(others, ", "), c.Email)
}

func portRef(p *model.Port, totalLines int) PortRef {
	ref := PortRef{Key: p.Key(), Name: p.Name, Category: p.Category, RecipeLines: p.RecipeLines}
	if totalLines > 0 {
		ref.LinePercent = float64(p.RecipeLines) / float64(totalLines) * 100
	}
	if b := p.Build(); b != nil {
		ref.Size = b.Size
	}
	return ref
}

func buildPortsView(t *model.Tree, st *stats.Stats) *PortsView {
	v := &PortsView{
		ByKey:  make(map[string]*PortView, len(t.Ports)),
		ByName: make(map[string]string),
	}
	for _, p := range t.Ports {
		key := p.Key()
		v.ByKey[key] = buildPortView(p, st)
		v.List = append(v.List, key)
		for _, name := range append([]string{p.Name}, p.Provides...) {
			if _, taken := v.ByName[name]; !taken {
				v.ByName[name] = key
			}
		}
	}
	slices.Sort(v.List)
	// the list is in order, so are the dependents
	for _, key := range v.List {
		for _, d := range v.ByKey[key].Deps {
			needed, ok := v.ByName[d.Name]
			if !ok || needed == key {
				continue
			}
			if by := v.ByKey[needed]; !slices.Contains(by.RequiredBy, key) {
				by.RequiredBy = append(by.RequiredBy, key)
			}
		}
	}
	return v
}

func buildPortView(p *model.Port, st *stats.Stats) *PortView {
	v := &PortView{
		Key:            p.Key(),
		Name:           p.Name,
		DisplayName:    p.Title,
		Category:       p.Category,
		Description:    p.Summary,
		Version:        p.Version,
		Release:        p.Release,
		License:        p.License,
		Upstream:       p.Homepage,
		Maintainer:     p.Maintainer,
		FilePath:       p.Dir,
		Hash:           p.Hash,
		IsBroken:       p.Broken,
		IsUnmaintained: p.Unmaintained,
		RecipeLines:    p.RecipeLines,
		Provides:       append([]string{}, p.Provides...),
		Deps:           []DepView{},
		Packages:       []PackageView{},
		Commits:        []CommitView{},
		Files:          []FileView{},
	}
	if st.Commits > 0 {
		v.CommitShare = float64(len(p.History)) / float64(st.Commits) * 100
	}
	if st.RecipeLines > 0 {
		v.LineShare = float64(p.RecipeLines) / float64(st.RecipeLines) * 100
	}
	for _, d := range p.Deps {
		v.Deps = append(v.Deps, DepView{Name: d.Name, Type: string(d.Kind), What: d.What, Use: d.Use})
	}
	v.Facts = p.Facts
	for _, pkg := range p.Packages {
		v.Packages = append(v.Packages, PackageView{Filename: pkg.Filename, Size: pkg.Size})
	}
	for _, c := range p.History {
		v.Commits = append(v.Commits, commitView(c))
	}
	if c := p.LastCommit(); c != nil {
		last := commitView(c)
		last.AddedFiles, last.ModifiedFiles, last.DeletedFiles, last.IsMerge = nil, nil, nil, false
		v.LastCommit = &last
	}
	if b := p.Build(); b != nil {
		v.CI = &CIView{
			Status: string(b.Status), BuildLog: b.Log, BuildDuration: seconds(b.Duration),
			BuildStarted: unix(b.Started), Size: b.Size, BuilderInfo: b.Builder,
			InstalledSize: b.InstalledSize, DepsSize: b.DepsSize,
			DepsInstalledSize: b.DepsInstalledSize,
			TotalSize:         b.Size + b.DepsSize,
			TotalInstalled:    b.InstalledSize + b.DepsInstalledSize,
		}
		v.HasLog = b.Log != ""
	}
	for _, f := range p.Files {
		view := FileView{Name: f.Name, IsImage: model.IsImage(f.Name)}
		if f.Content != nil {
			view.URL = viewerURL(p, f.Name)
		}
		v.Files = append(v.Files, view)
	}
	if p.Build() != nil && p.Build().LogText != nil {
		v.LogURL = viewerURL(p, logName)
	}
	return v
}

func viewerURL(p *model.Port, name string) string {
	return fmt.Sprintf("/ports/%s/viewer_%s.html", p.Key(), name)
}

func commitView(c *model.Commit) CommitView {
	return CommitView{
		Hash: c.Hash, Author: c.Author, Email: c.Email, Date: c.Date, Message: c.Message,
		AddedFiles:    c.Files(model.Added),
		ModifiedFiles: c.Files(model.Modified),
		DeletedFiles:  c.Files(model.Deleted),
		IsMerge:       c.Merge,
	}
}

// shownFiles are the files of a port a viewer page shows, its build log among
// them, by name. Pictures are kept as data URIs.
func shownFiles(p *model.Port) map[string]string {
	files := make(map[string]string, len(p.Files))
	for _, f := range p.Files {
		if f.Content == nil {
			continue
		}
		if !model.IsImage(f.Name) {
			files[f.Name] = string(f.Content)
			continue
		}
		kind := strings.TrimPrefix(path.Ext(f.Name), ".")
		if kind == "jpg" {
			kind = "jpeg"
		}
		files[f.Name] = "data:image/" + kind + ";base64," + base64.StdEncoding.EncodeToString(f.Content)
	}
	if p.Build() != nil && p.Build().LogText != nil {
		files[logName] = string(p.Build().LogText)
	}
	return files
}
