//go:build embedweb

package web

import (
	"embed"
	"io/fs"
)

//go:embed all:build
var build embed.FS

func init() {
	files, err := fs.Sub(build, "build")
	if err != nil {
		panic(err)
	}
	Files = files
}
