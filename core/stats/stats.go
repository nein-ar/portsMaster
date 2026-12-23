// Package stats derives every number a theme can show, so that templates stay
// presentation
package stats

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/nein-ar/portsMaster/core/model"
)

const (
	day          = "2006-01-02"
	updatedSince = 7  // days a port counts as updated
	newSince     = 30 // days a port counts as new
	chartDays    = 60
	topPorts     = 10
	topShare     = 5 // ports whose share of all recipe lines is shown
	recentPorts  = 12
)

type Stats struct {
	Ports, Broken, Unmaintained, Updated, New int

	NewKeys      map[string]bool // the new ports, by key
	Commits      int
	RecipeLines  int
	TopLineShare float64 // percent of all lines in the longest recipes
	Build        Builds
	Licenses     map[string]int
	Daily        []Day
	MaxDaily     int

	Contributors []*model.Contributor // most commits first
	Longest      []*model.Port        // by recipe lines
	Largest      []*model.Port        // by package size
	Recent       []*model.Port        // by last commit
}

type Builds struct {
	Total, Success, Failed int
	Time                   time.Duration // of the successful ones
	Average                time.Duration
}

type Day struct {
	Date                   string
	Commits, Ports, Builds int
}

// Of counts the tree as seen at now
func Of(t *model.Tree, now time.Time) *Stats {
	s := &Stats{Ports: len(t.Ports), NewKeys: make(map[string]bool), Licenses: make(map[string]int)}
	commits := make(map[string]int)
	updates := make(map[string]int)
	builds := make(map[string]int)
	for _, c := range t.History.Recent {
		commits[c.Date.Format(day)]++
	}

	week := now.AddDate(0, 0, -updatedSince)
	month := now.AddDate(0, 0, -newSince)
	for _, p := range t.Ports {
		s.RecipeLines += p.RecipeLines
		if p.Failing() {
			s.Broken++
		}
		if p.Unmaintained {
			s.Unmaintained++
		}
		if c := p.LastCommit(); c != nil {
			updates[c.Date.Format(day)]++
			if c.Date.After(week) {
				s.Updated++
			}
		}
		if n := len(p.History); n > 0 && p.History[n-1].Date.After(month) {
			s.New++
			s.NewKeys[p.Key()] = true
		}
		if p.License != "" {
			for _, l := range strings.Split(p.License, ",") {
				s.Licenses[strings.TrimSpace(l)]++
			}
		}
		if b := p.Build; b != nil {
			s.Build.Total++
			if b.Status == model.Succeeded {
				s.Build.Success++
				s.Build.Time += b.Duration
			} else {
				s.Build.Failed++
			}
			if !b.Started.IsZero() {
				builds[b.Started.Format(day)]++
			}
		}
	}
	if s.Build.Success > 0 {
		s.Build.Average = (s.Build.Time / time.Duration(s.Build.Success)).Truncate(time.Second)
	}

	for _, c := range t.History.Contributors {
		s.Contributors = append(s.Contributors, c)
		s.Commits += c.Count
	}
	slices.SortFunc(s.Contributors, func(a, b *model.Contributor) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.Name, b.Name))
	})

	s.Longest = top(t.Ports, func(p *model.Port) int64 { return int64(p.RecipeLines) })
	sum := 0
	for _, p := range s.Longest[:min(topShare, len(s.Longest))] {
		sum += p.RecipeLines
	}
	if s.RecipeLines > 0 {
		s.TopLineShare = float64(sum) / float64(s.RecipeLines) * 100
	}
	s.Longest = s.Longest[:min(topPorts, len(s.Longest))]

	sized := slices.DeleteFunc(slices.Clone(t.Ports), func(p *model.Port) bool {
		return p.Build == nil || p.Build.Size <= 0
	})
	s.Largest = top(sized, func(p *model.Port) int64 { return p.Build.Size })
	s.Largest = s.Largest[:min(topPorts, len(s.Largest))]

	s.Recent = slices.Clone(t.Ports)
	slices.SortStableFunc(s.Recent, func(a, b *model.Port) int {
		return cmp.Or(lastDate(b).Compare(lastDate(a)), strings.Compare(a.Name, b.Name))
	})
	s.Recent = s.Recent[:min(recentPorts, len(s.Recent))]

	s.MaxDaily = 1
	for d := now.AddDate(0, 0, -chartDays); !d.After(now); d = d.AddDate(0, 0, 1) {
		date := d.Format(day)
		entry := Day{Date: date, Commits: commits[date], Ports: updates[date], Builds: builds[date]}
		s.MaxDaily = max(s.MaxDaily, entry.Commits, entry.Ports, entry.Builds)
		s.Daily = append(s.Daily, entry)
	}
	return s
}

// top orders ports by a measure, the largest first and then by key
func top(ports []*model.Port, measure func(*model.Port) int64) []*model.Port {
	out := slices.Clone(ports)
	slices.SortFunc(out, func(a, b *model.Port) int {
		return cmp.Or(cmp.Compare(measure(b), measure(a)), strings.Compare(a.Key(), b.Key()))
	})
	return out
}

func lastDate(p *model.Port) time.Time {
	if c := p.LastCommit(); c != nil {
		return c.Date
	}
	return time.Time{}
}
