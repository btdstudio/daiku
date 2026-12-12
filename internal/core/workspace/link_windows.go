//go:build windows

package workspace

import (
	"io/fs"
	"os"
	"syscall"
)

const (
	reparseTagMountPoint = 0xA0000003
	reparseTagSymlink    = 0xA000000C
)

// isLink reports whether the entry at path is a symlink or a junction. Go
// reports a junction as ModeIrregular, so read the reparse tag. Other reparse
// points, such as OneDrive placeholders, are not links.
func isLink(path string, info fs.FileInfo) bool {
	mode := info.Mode()
	if mode&os.ModeSymlink != 0 {
		return true
	}
	if mode&os.ModeIrregular == 0 {
		return false
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	var fd syscall.Win32finddata
	h, err := syscall.FindFirstFile(p, &fd)
	if err != nil {
		return false
	}
	_ = syscall.FindClose(h)
	return fd.Reserved0 == reparseTagMountPoint || fd.Reserved0 == reparseTagSymlink
}
