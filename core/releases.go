package core

import (
	"path"
	"strings"

	"github.com/nein-ar/portsMaster/core/model"
)

type imageView struct {
	*model.Image
	Page      string `json:"page"`
	Installed int    `json:"installed"`
}

type releaseView struct {
	Tag    string      `json:"tag"`
	URL    string      `json:"url"`
	Commit string      `json:"commit"`
	Images []imageView `json:"images"`
}

// shippedIn is an image that carries a port
type shippedIn struct {
	Tag   string `json:"tag"`
	Image string `json:"image"`
	Page  string `json:"page"`
	model.Shipped
}

type releasesView struct {
	List []releaseView `json:"list"`
	// an image and the release it is of, by the key its page names
	Images map[string]releaseView `json:"images"`
	ByPort map[string][]shippedIn `json:"by_port"`
}

// releasePages adds the pages of the releases to pages and returns their data.
// a tree with none adds nothing, so its site is as if there were no such thing
func releasePages(releases []*model.Release, pages map[string]string) *releasesView {
	if len(releases) == 0 {
		return nil
	}
	v := &releasesView{Images: map[string]releaseView{}, ByPort: map[string][]shippedIn{}}
	pages["releases.djot"] = pageSource("Releases", "releases", nil)
	for _, r := range releases {
		view := releaseView{Tag: r.Tag, URL: r.URL, Commit: r.Commit}
		for _, img := range r.Images {
			slug := strings.ReplaceAll(strings.TrimSuffix(img.Name, path.Ext(img.Name)), "+", "-")
			key := path.Join(r.Tag, slug)
			iv := imageView{Image: img, Page: path.Join("/releases", key, "index.html")}
			for _, p := range img.Packages {
				if p.Installed {
					iv.Installed++
				}
				v.ByPort[p.Port] = append(v.ByPort[p.Port], shippedIn{r.Tag, img.Name, iv.Page, p})
			}
			view.Images = append(view.Images, iv)
			one := releaseView{Tag: r.Tag, URL: r.URL, Commit: r.Commit, Images: []imageView{iv}}
			v.Images[key] = one
			pages[path.Join("releases", key+".djot")] = pageSource(img.Name, "image", map[string]string{"image": key})
		}
		v.List = append(v.List, view)
	}
	return v
}
