package core

import (
	"testing"
	"time"

	"github.com/nein-ar/portsMaster/core/model"
	"github.com/nein-ar/portsMaster/core/stats"
)

func TestViews(t *testing.T) {
	when := time.Unix(1700000000, 0)
	commit := &model.Commit{Hash: "abc", Date: when, Message: "one", Changes: []model.Change{{Path: "z/a/info", Action: model.Added}}}
	info := model.File{Name: "info", Content: []byte("x")}
	a := &model.Port{Name: "a", Category: "z", Summary: "first", RecipeLines: 3, Files: []model.File{info}, History: []*model.Commit{commit}}
	b := &model.Port{Name: "b", Category: "z", Summary: "second", RecipeLines: 1, Files: []model.File{info},
		Builds: []*model.Build{{Status: model.Failed, LogText: []byte("no")}}}
	tree := &model.Tree{
		Categories: []*model.Category{{Name: "z", Ports: []*model.Port{a, b}}},
		Ports:      []*model.Port{a, b},
		History: model.History{
			Recent:       []*model.Commit{commit},
			Contributors: map[string]*model.Contributor{"d@e": {Name: "dev", Email: "d@e", Count: 3}},
		},
		Updated: when,
	}
	st := stats.Of(tree, when.Add(time.Hour))

	ports := buildPortsView(tree, st)
	if len(ports.List) != 2 || ports.ByName["a"] != "z/a" || ports.ByName["b"] != "z/b" {
		t.Fatalf("index: %v %v", ports.List, ports.ByName)
	}
	if got := ports.ByKey["z/a"].LastCommit; got == nil || got.AddedFiles != nil {
		t.Fatalf("last commit: %+v", got)
	}
	if got := ports.ByKey["z/b"].LogURL; got != "/ports/z/b/viewer_ci_log.txt.html" {
		t.Fatalf("log url: %q", got)
	}
	site := buildSiteView(tree, st)
	if site.Recent[0] != "z/a" || site.BrokenCount != 1 || site.TotalCommits != 3 || site.Categories[0].Count != 2 {
		t.Fatalf("site: %+v", site)
	}
	if got := site.Daily[len(site.Daily)-1]; got.Count != 1 || got.Updates != 1 {
		t.Fatalf("activity: %+v", got)
	}
	if got := shownFiles(b); got["ci_log.txt"] != "no" || got["info"] != "x" {
		t.Fatalf("files: %v", got)
	}
}

func TestStale(t *testing.T) {
	pinned := &model.Port{Version: "git:27282b6f", Release: "2"}
	for built, want := range map[string]bool{"git-2": false, "git:27282b6f-2": false, "git-1": true, "git:aaaa-2": true, "": false} {
		if got := pinned.Stale(&model.Build{Version: built}); got != want {
			t.Fatalf("stale %q: %v", built, got)
		}
	}
}
