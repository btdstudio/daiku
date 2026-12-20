package terminal

import (
	"encoding/binary"
	"errors"
	"time"
)

// Flow control and buffer sizes, ported from terminal.rs.
const (
	Coalesce  = 4 * time.Millisecond // least gap between sends
	MaxChunk  = 262_144              // most bytes in one frame payload
	HighWater = 1_000_000            // reader waits at or above this much unacked output
	LowWater  = 250_000              // reader resumes at or below this
	HiddenCap = 8 << 20              // most output queued while hidden
	ReplayCap = 1_500_000            // replay tail kept after trimming
	readBuf   = 64 << 10             // PTY read size
)

// ErrNotOpen is returned for a root that is not an open workspace.
var ErrNotOpen = errors.New("not an open workspace")

// ErrClosed is returned by StartOrAttach once EndAll has begun. The app is
// quitting, so no session starts or re-attaches.
var ErrClosed = errors.New("the app is quitting")

// Sink receives encoded frames. It must be comparable (a pointer), because
// Detach matches sinks by identity. A Sink may keep the slice it is given.
type Sink interface{ Send(frame []byte) error }

// Frame encodes [u32 LE sid][chunk] into a new slice.
func Frame(sid uint32, chunk []byte) []byte {
	f := make([]byte, 4+len(chunk))
	binary.LittleEndian.PutUint32(f, sid)
	copy(f[4:], chunk)
	return f
}

// Hello is the first frame of a stream: sid 0 and the stream id, both LE.
func Hello(stream uint32) []byte {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], stream)
	return Frame(0, b[:])
}

// Clamp maps 0 to def and caps anything larger than 1000.
func Clamp(v, def uint16) uint16 {
	if v == 0 {
		return def
	}
	return min(v, 1000)
}
