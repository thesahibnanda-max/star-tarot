package images

import (
	"embed"
	"io/fs"
	"sort"

	"github.com/samber/lo"
)

//go:embed internal/static
var embedded embed.FS

var staticFS = lo.Must(fs.Sub(embedded, "internal/static"))

func FS() fs.FS {
	return staticFS
}

func Exists(name string) bool {
	if !fs.ValidPath(name) || name == "." {
		return false
	}
	info, err := fs.Stat(staticFS, name)
	return err == nil && !info.IsDir()
}

func Names() []string {
	entries := lo.Must(fs.ReadDir(staticFS, "."))
	names := lo.FilterMap(entries, func(entry fs.DirEntry, _ int) (string, bool) {
		return entry.Name(), !entry.IsDir()
	})
	sort.Strings(names)
	return names
}
