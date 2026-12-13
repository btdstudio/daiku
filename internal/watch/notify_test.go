package watch

import (
	"encoding/binary"
	"errors"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"unicode/utf16"
)

type rec struct {
	action uint32
	name   string
}

// build lays out records; the last has NextEntryOffset 0.
func build(recs ...rec) []byte {
	var out []byte
	for i, r := range recs {
		u := utf16.Encode([]rune(r.name))
		size := recHeader + 2*len(u)
		pad := (4 - size%4) % 4
		b := make([]byte, size+pad)
		if i < len(recs)-1 {
			binary.LittleEndian.PutUint32(b[0:], uint32(len(b)))
		}
		binary.LittleEndian.PutUint32(b[4:], r.action)
		binary.LittleEndian.PutUint32(b[8:], uint32(2*len(u)))
		for j, c := range u {
			binary.LittleEndian.PutUint16(b[recHeader+2*j:], c)
		}
		out = append(out, b...)
	}
	return out
}

func TestDecode(t *testing.T) {
	dir := filepath.Join("root", "x")
	t.Run("two records", func(t *testing.T) {
		buf := build(rec{actionAdded, `plan\specs\1-x`}, rec{actionRenamedOld, "a.md"}, rec{actionRenamedNew, "b.md"})
		got, err := decode(dir, buf, uint32(len(buf)))
		if err != nil {
			t.Fatal(err)
		}
		want := []fsEvent{
			{filepath.Join(dir, "plan", "specs", "1-x"), opCreate},
			{filepath.Join(dir, "a.md"), opRename},
			{filepath.Join(dir, "b.md"), opCreate},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
	t.Run("single record", func(t *testing.T) {
		buf := build(rec{actionModified, "f"})
		got, err := decode(dir, buf, uint32(len(buf)))
		if err != nil || len(got) != 1 || got[0].op != opWrite || got[0].name != filepath.Join(dir, "f") {
			t.Fatalf("got %v, %v", got, err)
		}
	})
	t.Run("removed", func(t *testing.T) {
		buf := build(rec{actionRemoved, "f"})
		got, _ := decode(dir, buf, uint32(len(buf)))
		if len(got) != 1 || got[0].op != opRemove {
			t.Fatalf("got %v", got)
		}
	})
	t.Run("unknown action skipped", func(t *testing.T) {
		buf := build(rec{99, "skip"}, rec{actionAdded, "keep"})
		got, err := decode(dir, buf, uint32(len(buf)))
		if err != nil || len(got) != 1 || got[0].name != filepath.Join(dir, "keep") {
			t.Fatalf("got %v, %v", got, err)
		}
	})
	t.Run("errors", func(t *testing.T) {
		buf := build(rec{actionAdded, "abcd"})
		two := build(rec{actionAdded, "a"}, rec{actionAdded, "b"})
		past := build(rec{actionAdded, "a"})
		binary.LittleEndian.PutUint32(past[0:], uint32(len(past))+4)
		cases := map[string]struct {
			buf []byte
			n   uint32
		}{
			"truncated header":  {buf, 8},
			"truncated name":    {buf, uint32(recHeader + 4)},
			"second header cut": {two, uint32(len(two)) - 8},
			"offset past n":     {past, uint32(len(past))},
			"n past buf":        {buf, uint32(len(buf)) + 1},
		}
		for name, c := range cases {
			if _, err := decode(dir, c.buf, c.n); err == nil {
				t.Errorf("%s: no error", name)
			}
		}
	})
}

func TestReadResult(t *testing.T) {
	dir := "d"
	evs, err, stop := readResult(dir, 0, syscall.Errno(995))
	if evs != nil || err != nil || !stop {
		t.Errorf("aborted: %v %v %v", evs, err, stop)
	}
	evs, err, stop = readResult(dir, 0, syscall.Errno(5))
	if !reflect.DeepEqual(evs, []fsEvent{{dir, opRemove}}) || err != nil || !stop {
		t.Errorf("denied: %v %v %v", evs, err, stop)
	}
	for _, c := range []struct {
		n   uint32
		err error
	}{{0, syscall.Errno(1022)}, {5, syscall.Errno(1022)}, {0, nil}} {
		evs, err, stop = readResult(dir, c.n, c.err)
		if evs != nil || !errors.Is(err, errOverflow) || stop {
			t.Errorf("overflow %v: %v %v %v", c, evs, err, stop)
		}
	}
	other := errors.New("boom")
	evs, err, stop = readResult(dir, 0, other)
	if evs != nil || err != other || !stop {
		t.Errorf("other: %v %v %v", evs, err, stop)
	}
	evs, err, stop = readResult(dir, 10, nil)
	if evs != nil || err != nil || stop {
		t.Errorf("ok: %v %v %v", evs, err, stop)
	}
}
