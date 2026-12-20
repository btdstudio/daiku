// Package terminal holds the terminal logic that needs no PTY or Wails.
package terminal

import "strconv"

// tracked lists the modes in the order Restore emits them, alternate screen
// first. Mode 25 is last: for it, "on" in the tracker means the cursor is hidden.
var tracked = [14]uint16{47, 1047, 1049, 9, 1000, 1002, 1003, 1005, 1006, 1015, 1004, 2004, 1, 25}

const cursor uint16 = 25

// groups are modes that are one setting each: setting a member clears the others.
var groups = [3][]uint16{
	{9, 1000, 1002, 1003},
	{1005, 1006, 1015},
	{47, 1047, 1049},
}

// paramCap is the longest parameter list kept. A longer one is dropped.
const paramCap = 32

type state uint8

const (
	ground state = iota
	esc
	csi
	csiPrivate
)

// ModeTracker tracks the DEC private modes a repaint must restore.
//
// Feed every chunk of output through Feed. After a reset and replay, Restore
// sets the modes again. State is kept across calls, so a sequence split between
// two reads is seen. The zero value is ready to use.
type ModeTracker struct {
	state  state
	params []byte
	// tooLong is set when the parameter list passed paramCap: ignore the sequence.
	tooLong bool
	on      [len(tracked)]bool
}

// Feed runs bytes through the tracker.
func (t *ModeTracker) Feed(b []byte) {
	for _, c := range b {
		t.step(c)
	}
}

func (t *ModeTracker) reset() {
	t.params = t.params[:0]
	t.tooLong = false
}

func (t *ModeTracker) step(b byte) {
	switch t.state {
	case ground:
		if b == 0x1b {
			t.state = esc
		}
	case esc:
		switch b {
		case '[':
			t.state = csi
		case 'c':
			t.on = [len(tracked)]bool{}
			t.state = ground
		case 0x1b:
		default:
			t.state = ground
		}
	case csi:
		switch b {
		case '?':
			t.reset()
			t.state = csiPrivate
		case 0x1b:
			t.state = esc
		default:
			t.state = ground
		}
	case csiPrivate:
		switch {
		case (b >= '0' && b <= '9') || b == ';':
			if len(t.params) < paramCap {
				t.params = append(t.params, b)
			} else {
				t.tooLong = true
			}
		case b == 'h' || b == 'l':
			if !t.tooLong {
				t.apply(b == 'h')
			}
			t.reset()
			t.state = ground
		case b == 0x1b:
			t.reset()
			t.state = esc
		default:
			t.reset()
			t.state = ground
		}
	}
}

func (t *ModeTracker) apply(set bool) {
	start := 0
	for i := 0; i <= len(t.params); i++ {
		if i < len(t.params) && t.params[i] != ';' {
			continue
		}
		part := t.params[start:i]
		start = i + 1
		n, ok := parse(part)
		if !ok {
			continue
		}
		idx := -1
		for j, m := range tracked {
			if m == n {
				idx = j
				break
			}
		}
		if idx < 0 {
			continue
		}
		// For the cursor, "on" means hidden.
		if n == cursor {
			t.on[idx] = !set
		} else {
			t.on[idx] = set
		}
		if !set {
			continue
		}
		for _, g := range groups {
			if !contains(g, n) {
				continue
			}
			for j, m := range tracked {
				if m != n && contains(g, m) {
					t.on[j] = false
				}
			}
			break
		}
	}
}

func contains(s []uint16, n uint16) bool {
	for _, m := range s {
		if m == n {
			return true
		}
	}
	return false
}

// Restore returns the bytes that set the tracked modes again after a reset.
// It returns nil when no mode is on.
func (t *ModeTracker) Restore() []byte {
	var out []byte
	for i, mode := range tracked {
		if !t.on[i] {
			continue
		}
		end := "h"
		if mode == cursor {
			end = "l"
		}
		out = append(out, "\x1b[?"+strconv.Itoa(int(mode))+end...)
	}
	return out
}

// parse reads a decimal parameter. It reports false when empty or above 65535.
func parse(part []byte) (uint16, bool) {
	if len(part) == 0 {
		return 0, false
	}
	var n uint32
	for _, c := range part {
		n = n*10 + uint32(c-'0')
		if n > 0xffff {
			return 0, false
		}
	}
	return uint16(n), true
}
