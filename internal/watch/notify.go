package watch

import (
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
)

// FILE_NOTIFY_INFORMATION actions.
const (
	actionAdded      = 1
	actionRemoved    = 2
	actionModified   = 3
	actionRenamedOld = 4
	actionRenamedNew = 5
)

// Win32 errors from ReadDirectoryChangesW.
const (
	errAccessDenied     = syscall.Errno(5)
	errOperationAborted = syscall.Errno(995)
	errNotifyEnumDir    = syscall.Errno(1022)
)

// errOverflow means the change buffer overflowed and events were lost.
var errOverflow = errors.New("watch: change buffer overflowed")

// recHeader is NextEntryOffset, Action and FileNameLength.
const recHeader = 12

// decode walks the FILE_NOTIFY_INFORMATION records in buf[:n].
func decode(dir string, buf []byte, n uint32) ([]fsEvent, error) {
	if int64(n) > int64(len(buf)) {
		return nil, fmt.Errorf("watch: %d bytes returned for a %d byte buffer", n, len(buf))
	}
	var evs []fsEvent
	size := uint64(n)
	var off uint64
	for off < size {
		if off+recHeader > size {
			return nil, errors.New("watch: truncated change record header")
		}
		rec := buf[off:]
		next := uint64(binary.LittleEndian.Uint32(rec[0:4]))
		action := binary.LittleEndian.Uint32(rec[4:8])
		nameLen := uint64(binary.LittleEndian.Uint32(rec[8:12]))
		if off+recHeader+nameLen > size {
			return nil, errors.New("watch: truncated change record name")
		}
		if next != 0 && off+next > size {
			return nil, errors.New("watch: change record offset past the buffer")
		}
		if o, ok := actionOp(action); ok {
			raw := rec[recHeader : recHeader+nameLen]
			u := make([]uint16, len(raw)/2)
			for i := range u {
				u[i] = binary.LittleEndian.Uint16(raw[2*i:])
			}
			name := strings.ReplaceAll(string(utf16.Decode(u)), `\`, string(filepath.Separator))
			evs = append(evs, fsEvent{name: filepath.Join(dir, name), op: o})
		}
		if next == 0 {
			break
		}
		off += next
	}
	return evs, nil
}

func actionOp(a uint32) (op, bool) {
	switch a {
	case actionAdded, actionRenamedNew:
		return opCreate, true
	case actionRemoved:
		return opRemove, true
	case actionModified:
		return opWrite, true
	case actionRenamedOld:
		return opRename, true
	}
	return 0, false
}

// readResult classifies the outcome of one directory read.
// With no error and n > 0 it returns zero values: the caller decodes.
func readResult(dir string, n uint32, err error) (evs []fsEvent, sendErr error, stop bool) {
	switch {
	case errors.Is(err, errOperationAborted):
		return nil, nil, true
	case errors.Is(err, errAccessDenied):
		return []fsEvent{{name: dir, op: opRemove}}, nil, true
	case errors.Is(err, errNotifyEnumDir), err == nil && n == 0:
		return nil, errOverflow, false
	case err != nil:
		return nil, err, true
	}
	return nil, nil, false
}
