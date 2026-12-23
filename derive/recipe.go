// Package derive is what sets the Derive Linux ports tree apart
package derive

import (
	"errors"
	"regexp"
	"strings"

	"github.com/nein-ar/portsMaster/core/model"
	"github.com/nein-ar/portsMaster/core/scan"
)

const (
	infoFile   = "info"
	depsFile   = "deps"
	recipeFile = "ndmake.sh"
	brokenFile = "BROKEN"
)

// spc reads the recipes of the spc package manager
type spc struct{}

func (spc) Skip(rel string) bool { return rel == "bundles" }

func (spc) Lists(string) bool { return false }

func (spc) Read(p *model.Port) error {
	info := scan.Content(p, infoFile)
	if info == nil {
		return errors.New("no info file")
	}
	readInfo(p, string(info))
	p.Deps = readDeps(string(scan.Content(p, depsFile)))
	p.Homepage = expand(p.Homepage, map[string]string{
		"VERSION":     p.Version,
		"NAME":        p.Name,
		"COMMIT":      p.Version,
		"RELEASE":     p.Release,
		"RELEASE_TAG": p.Release,
	})
	p.RecipeLines = scan.Lines(p, recipeFile)
	p.Broken = scan.Content(p, brokenFile) != nil
	return nil
}

// lines are those that say something, trimmed
func lines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

var markdownLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)

func readInfo(p *model.Port, text string) {
	for _, line := range lines(text) {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "name":
			p.Title = value
		case "version":
			p.Version = value
		case "release":
			p.Release = value
		case "description":
			p.Summary = value
		case "license":
			p.License = value
		case "upstream":
			p.Homepage = value
		case "maintainer":
			if value == "-" {
				p.Unmaintained = true
				p.Maintainer = ""
			} else {
				p.Maintainer = markdownLink.ReplaceAllString(value, "$1")
			}
		case "provides":
			for _, v := range strings.Split(value, ",") {
				p.Provides = append(p.Provides, strings.TrimSpace(v))
			}
		}
	}
}

// depMarks name the kind of a dependency by the first character of its line,
// a line without one is linked against
var depMarks = map[byte]model.DepKind{'.': model.DepBuild, '>': model.DepRun, '/': model.DepLink}

func readDeps(text string) []model.Dependency {
	var out []model.Dependency
	for _, line := range lines(text) {
		kind, marked := depMarks[line[0]]
		if marked {
			line = line[1:]
		} else {
			kind = model.DepLink
		}
		out = append(out, model.Dependency{Name: strings.TrimSpace(line), Kind: kind})
	}
	return out
}

func expand(text string, vars map[string]string) string {
	for k, v := range vars {
		text = strings.ReplaceAll(text, "${"+k+"}", v)
	}
	return text
}
