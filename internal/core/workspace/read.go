package workspace

import (
	"errors"
	"io/fs"
	"os"
)

// ErrNotRegular is why a workspace file is refused unopened.
var ErrNotRegular = errors.New("not a regular file; replace it with an ordinary file")

// CheckRegular refuses path when it is, or links to, a named pipe, a socket or
// a device: a pipe can block a read or a write for ever, and a device can be
// endless. Anything else passes, as does a path that can't be looked at, so the
// caller's own open reports why.
func CheckRegular(path string) error {
	info, err := os.Stat(path)
	if err != nil || info.Mode()&(fs.ModeNamedPipe|fs.ModeSocket|fs.ModeDevice) == 0 {
		return nil
	}
	return &fs.PathError{Op: "open", Path: path, Err: ErrNotRegular}
}

// ReadFile is os.ReadFile for a workspace file, after CheckRegular.
func ReadFile(path string) ([]byte, error) {
	if err := CheckRegular(path); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}
