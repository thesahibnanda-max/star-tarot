package frontend

import (
	"embed"
	"io/fs"

	"github.com/samber/lo"
)

//go:generate go run ../cmd/exportsite -out web/src/generated
//go:generate npm --prefix web ci --no-audit --no-fund
//go:generate npm --prefix web run build

//go:embed all:dist
var embeddedDist embed.FS

func Dist() fs.FS {
	return lo.Must(fs.Sub(embeddedDist, "dist"))
}
