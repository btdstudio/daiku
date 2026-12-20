package terminal

import (
	"bytes"
	"testing"
)

func TestFrame(t *testing.T) {
	chunk := []byte("hi")
	f := Frame(0x01020304, chunk)
	if want := []byte{4, 3, 2, 1, 'h', 'i'}; !bytes.Equal(f, want) {
		t.Fatalf("Frame = %v, want %v", f, want)
	}
	f[4] = 'X'
	if string(chunk) != "hi" {
		t.Fatal("Frame aliased the chunk")
	}
	if got := Frame(7, nil); !bytes.Equal(got, []byte{7, 0, 0, 0}) {
		t.Fatalf("empty frame = %v", got)
	}
	big := Frame(1, make([]byte, MaxChunk))
	if len(big) != MaxChunk+4 {
		t.Fatalf("len = %d, want %d", len(big), MaxChunk+4)
	}
}

func TestHello(t *testing.T) {
	want := []byte{0, 0, 0, 0, 0x78, 0x56, 0x34, 0x12}
	if got := Hello(0x12345678); !bytes.Equal(got, want) {
		t.Fatalf("Hello = %v, want %v", got, want)
	}
}

func TestClamp(t *testing.T) {
	for _, c := range []struct{ v, def, want uint16 }{
		{0, 80, 80}, {0, 24, 24}, {1, 80, 1}, {1000, 80, 1000}, {1001, 80, 1000}, {65535, 24, 1000},
	} {
		if got := Clamp(c.v, c.def); got != c.want {
			t.Errorf("Clamp(%d, %d) = %d, want %d", c.v, c.def, got, c.want)
		}
	}
}
