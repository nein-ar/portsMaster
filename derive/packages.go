package derive

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/nein-ar/portsMaster/core/model"
)

const packageMark = ".spc."

// packages attaches the .spc packages of root/category/name to their port
func packages(root string, ports []*model.Port) error {
	for _, p := range ports {
		entries, err := os.ReadDir(filepath.Join(root, p.Category, p.Name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.Contains(e.Name(), packageMark) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			p.Packages = append(p.Packages, model.Package{Filename: e.Name(), Size: info.Size()})
		}
	}
	return nil
}
