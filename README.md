# portsMaster

Reads a port tree and writes a static site.

`portsMaster` turns ports, git history, CI data and package files into a content
tree of `.djot` files and JSON data files. It then hands that tree to the `ssg`
package in [`dejot`](https://github.com/nein-ar/dejot).

The split keeps each side small. The site generator only sees pages and data.
The port collector only sees ports and git.

## Use

The engine is the module `github.com/nein-ar/portsMaster/core`. It knows no
distribution. A site is a repository of its own that holds this one as the
submodule `portsMaster`, the reader of its recipe format, its themes and its
`config.toml`:

- [ports.derivelinux.nein.ar](https://github.com/nein-ar/ports.derivelinux.nein.ar)
- [ports.mice.nein.ar](https://github.com/nein-ar/ports.mice.nein.ar)

A distribution gives `core` a `Distro`: a `scan.Reader` for its recipe format,
and optionally a decoder of its build status, a lister of its packages, a reader
of its releases and its themes. `core.Main(distro)` is then the whole command.

The files of a port have icons of picon+ by their names. `Distro.Icons` names
the glyph of a file only the distribution knows, such as its recipe.

```go
func main() {
	core.Main(&core.Distro{Reader: myRecipes{}})
}
```

In its `go.mod`:

```text
replace github.com/nein-ar/portsMaster/core => ./portsMaster/core
```

## Build a site

In the repository of the site:

```sh
git submodule update --init
go run . --config config.toml
```

Flags:

```sh
go run . --config config.toml --theme NAME
go run . --config config.toml --serve --watch
```

## Themes

The config names the theme, `themes_dir` holds it, and `--theme NAME` overrides
it and stores the choice in `.cache/theme`.

The shared markup lives in `core/theme/base/`, which the program carries. A
theme of a site extends `base`, or another theme of the site that does. It
changes a part of the base by having a partial of the same name: `styles`,
`scripts`, `top-bar`, `site-mark`, `footer-note` or `stats-overview`.

## Sources and outputs

| Path | Meaning |
| --- | --- |
| `content/` | generated Djot sources |
| `data/` | generated JSON data |
| `public/` | generated site |
| `.cache/` | parse, git, CI, log and build caches |

Git ignores all four paths. Deleting any of them is safe. The next run rebuilds
them from the port tree.

## Caching

Each stage has a content key:

- the cache hashes port directories, and unchanged ports come from a parsed copy
- the cache keys git history by commit id and port set
- remote CI status uses `ETag` and `Last-Modified`, and a `304` reuses the body
- the cache keys build logs by build timestamp
- the generator writes Djot and JSON files only when their bytes change
- the site generator compares a fingerprint of its inputs before it parses Djot
- the build removes stale cache entries, sources and output files

A second run on an unchanged tree prints `site: up to date` and does no site
work.

## Releases

A distribution with a `Releases` reader and a `releases_path` in its config gets
a page for every release, one for every image of it, and on each port page the
images that carry the port, with the recipe files as they were at the commit of
the release. Without them the site has no trace of releases.

## Port formats

A tree is `<category>/<name>/` directories. Every regular file of a recipe
directory gets a page in the file viewer. What the files of a recipe mean is the
reader of the site. Build status, packages and git history are optional. A
missing source is warned about and does not fail the build. The theme renders
what it has. The tree may be a repository or a directory of one; in that case
only the commits that touch it count.

## Templates

Templates are Go `html/template` files. The context contains:

- `.Site`: title, description, params, data, pages
- `.Page`: the current page, URL, path, params and dates
- `.Content`: the page's rendered Djot
- `.Body`: a layout's rendered body, used by the base template
- `.Data`: the data files, also available as `.Site.Data`

See the `dejot` README for the template contract.
