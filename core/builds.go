package core

// The build matrix: how every port does on every configured target, and how
// long it takes beside one big port everybody knows

import (
	"cmp"
	"math"
	"slices"

	"github.com/nein-ar/portsMaster/core/model"
	"github.com/nein-ar/portsMaster/core/stats"
)

const (
	stateBuilt  = "built"
	stateFailed = "failed"
	stateNone   = "none"

	slowestShown = 10
)

// TargetView is a port on one target
type TargetView struct {
	Target  string `json:"target"`
	Label   string `json:"label"`
	Via     string `json:"via,omitempty"` // the label of the target that serves it
	State   string `json:"state"`
	Stale   bool   `json:"stale,omitempty"` // built from an older recipe
	Version string `json:"version,omitempty"`
	Machine string `json:"machine,omitempty"` // that the time was measured on
	Seconds int64  `json:"seconds,omitempty"`
	// Relative is the time as a percentage of the reference port's on this
	// target, 0 when either was never timed
	Relative      float64 `json:"relative,omitempty"`
	InstalledSize int64   `json:"installed_size,omitempty"`
	Files         int     `json:"files,omitempty"`
}

// MatrixView sums one target up
type MatrixView struct {
	Target  string  `json:"target"`
	Label   string  `json:"label"`
	Built   int     `json:"built"`
	Failed  int     `json:"failed"`
	Stale   int     `json:"stale"`
	Percent float64 `json:"percent"` // of the tree that is built
}

// BuildsView is what a site with targets tells about building
type BuildsView struct {
	Targets     []MatrixView `json:"targets,omitempty"`
	Reference   string       `json:"reference,omitempty"`
	Machines    []string     `json:"machines,omitempty"`
	SuccessOnly bool         `json:"success_only,omitempty"`
	Failing     []string     `json:"failing,omitempty"` // keys
	Slowest     []PortRef    `json:"slowest,omitempty"`
}

// column is one target as the distribution sees it
type column struct {
	target, label string
	fallbacks     []string
}

func columns(targets []string, name func(string) (string, []string)) []column {
	out := make([]column, len(targets))
	for i, t := range targets {
		out[i] = column{target: t, label: t}
		if name != nil {
			out[i].label, out[i].fallbacks = name(t)
		}
	}
	return out
}

// build is what serves p on the column, and the target it is of
func (c column) build(p *model.Port) (*model.Build, string) {
	for _, t := range append([]string{c.target}, c.fallbacks...) {
		if b := p.BuildFor(t); b != nil {
			return b, t
		}
	}
	return nil, ""
}

func targetViews(p *model.Port, cols []column, name func(string) (string, []string), reference *model.Port) []TargetView {
	out := make([]TargetView, len(cols))
	for i, c := range cols {
		v := &out[i]
		v.Target, v.Label, v.State = c.target, c.label, stateNone
		b, via := c.build(p)
		if b == nil {
			continue
		}
		if via != c.target && name != nil {
			v.Via, _ = name(via)
		}
		v.State = stateBuilt
		if b.Status != model.Succeeded {
			v.State = stateFailed
		}
		v.Stale, v.Version, v.Machine = p.Stale(b), b.Version, b.Builder
		v.Seconds, v.InstalledSize, v.Files = seconds(b.Duration), b.InstalledSize, b.Files
		if reference == nil {
			continue
		}
		if r, _ := c.build(reference); r != nil && r.Duration > 0 {
			v.Relative = math.Round(float64(b.Duration)/float64(r.Duration)*1000) / 10
		}
	}
	return out
}

func findPort(t *model.Tree, name string) *model.Port {
	for _, p := range t.Ports {
		if p.Name == name {
			return p
		}
	}
	return nil
}

func buildsView(t *model.Tree, st *stats.Stats, cols []column, reference string, successOnly bool) BuildsView {
	v := BuildsView{Reference: reference, SuccessOnly: successOnly}
	for _, c := range cols {
		m := MatrixView{Target: c.target, Label: c.label}
		for _, p := range t.Ports {
			b, _ := c.build(p)
			if b == nil {
				continue
			}
			if b.Status != model.Succeeded {
				m.Failed++
				continue
			}
			m.Built++
			if p.Stale(b) {
				m.Stale++
			}
			if b.Builder != "" && !slices.Contains(v.Machines, b.Builder) {
				v.Machines = append(v.Machines, b.Builder)
			}
		}
		if st.Ports > 0 {
			m.Percent = math.Round(float64(m.Built)/float64(st.Ports)*1000) / 10
		}
		v.Targets = append(v.Targets, m)
	}
	slices.Sort(v.Machines)

	var timed []*model.Port
	for _, p := range t.Ports {
		if p.Failing() {
			v.Failing = append(v.Failing, p.Key())
		}
		if b := p.Build(); b != nil && b.Duration > 0 {
			timed = append(timed, p)
		}
	}
	slices.SortFunc(timed, func(a, b *model.Port) int {
		return cmp.Or(cmp.Compare(b.Build().Duration, a.Build().Duration), cmp.Compare(a.Key(), b.Key()))
	})
	for _, p := range timed[:min(len(timed), slowestShown)] {
		ref := portRef(p, st.RecipeLines)
		ref.Seconds = seconds(p.Build().Duration)
		v.Slowest = append(v.Slowest, ref)
	}
	return v
}

func (g *generator) siteView(t *model.Tree, st *stats.Stats) *SiteView {
	v := buildSiteView(t, st)
	v.Builds = buildsView(t, st, columns(g.cfg.Targets, g.target), g.cfg.BuildReference, g.successOnly)
	return v
}

func (g *generator) portsView(t *model.Tree, st *stats.Stats) *PortsView {
	v := buildPortsView(t, st)
	if len(g.cfg.Targets) == 0 {
		return v
	}
	reference := findPort(t, g.cfg.BuildReference)
	cols := columns(g.cfg.Targets, g.target)
	for _, p := range t.Ports {
		v.ByKey[p.Key()].Targets = targetViews(p, cols, g.target, reference)
	}
	return v
}
