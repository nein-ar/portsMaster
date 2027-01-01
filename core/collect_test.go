package core

import (
	"testing"

	"github.com/nein-ar/portsMaster/core/model"
)

func TestAddShipped(t *testing.T) {
	p := &model.Port{Category: "base", Name: "aruu", Version: "2", Release: "1"}
	q := &model.Port{Category: "base", Name: "dtr", Version: "3", Release: "1"}
	p.Builds = []*model.Build{{Target: "linux", Version: "1-1", Status: model.Succeeded, Files: 7}}
	q.Builds = []*model.Build{{Target: "linux", Version: "3-1", Status: model.Succeeded, Files: 7}}
	shipped := func(port, target, version string) model.Shipped {
		return model.Shipped{Port: port, Target: target, Version: version}
	}
	releases := []*model.Release{
		{Images: []*model.Image{{Packages: []model.Shipped{
			shipped(p.Key(), "linux", "2-1"), shipped(p.Key(), "freebsd", "2-1"), shipped(q.Key(), "linux", "3-1"),
		}}}},
		{Images: []*model.Image{{Packages: []model.Shipped{shipped(p.Key(), "freebsd", "1-1")}}}},
	}
	addShipped(releases, []string{"linux", "freebsd"}, []*model.Port{p, q})
	if len(p.Builds) != 2 || p.Builds[0].Version != "2-1" || p.Builds[1].Target != "freebsd" || p.Builds[1].Version != "2-1" {
		t.Fatalf("a stale status and a new target: %+v %+v", p.Builds[0], p.Builds[1])
	}
	if len(q.Builds) != 1 || q.Builds[0].Files != 7 {
		t.Fatalf("a status of the recipe version stays: %+v", q.Builds[0])
	}
}
