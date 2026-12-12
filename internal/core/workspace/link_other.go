//go:build !windows

package workspace

import (
	"io/fs"
	"os"
)

// isLink reports whether the entry at path is a symlink.
func isLink(_ string, info fs.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0
}
