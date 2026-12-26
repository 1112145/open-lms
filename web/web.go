// Package web holds the built frontend.
package web

import "io/fs"

// Files is nil unless the program was built with the embedweb tag. Without the tag, the
// backend compiles without a frontend build.
var Files fs.FS
