package terminal

import (
	"bytes"
	"fmt"
	"testing"
)

func fed(s string) *ModeTracker {
	t := &ModeTracker{}
	t.Feed([]byte(s))
	return t
}

func wantRestore(tb testing.TB, t *ModeTracker, want string) {
	tb.Helper()
	if got := t.Restore(); !bytes.Equal(got, []byte(want)) {
		tb.Fatalf("Restore = %q, want %q", got, want)
	}
}

func TestEachTrackedModeSetsAndClears(t *testing.T) {
	for _, mode := range tracked {
		if mode == cursor {
			continue
		}
		var tr ModeTracker
		seq := fmt.Sprintf("\x1b[?%dh", mode)
		tr.Feed([]byte(seq))
		wantRestore(t, &tr, seq)
		tr.Feed([]byte(fmt.Sprintf("\x1b[?%dl", mode)))
		if len(tr.Restore()) != 0 {
			t.Fatalf("mode %d: Restore not empty after clear", mode)
		}
	}
}

func TestAHiddenCursorRestoresAndAVisibleOneDoesNot(t *testing.T) {
	tr := fed("\x1b[?25l")
	wantRestore(t, tr, "\x1b[?25l")
	tr.Feed([]byte("\x1b[?25h"))
	if len(tr.Restore()) != 0 {
		t.Fatalf("Restore not empty: %q", tr.Restore())
	}
	var fresh ModeTracker
	if len(fresh.Restore()) != 0 {
		t.Fatalf("fresh Restore not empty: %q", fresh.Restore())
	}
}

func TestAMultiParameterSequenceSetsEachTrackedMode(t *testing.T) {
	tr := fed("\x1b[?1049;2004;7;1006h")
	wantRestore(t, tr, "\x1b[?1049h\x1b[?1006h\x1b[?2004h")
	tr.Feed([]byte("\x1b[?2004;1049l"))
	wantRestore(t, tr, "\x1b[?1006h")
}

func TestUntrackedModesAndOtherSequencesAreIgnored(t *testing.T) {
	tr := fed("\x1b[?7h\x1b[?12l\x1b[1;2H\x1b[31m\x1b[2J text \x1b[h")
	if len(tr.Restore()) != 0 {
		t.Fatalf("Restore not empty: %q", tr.Restore())
	}
}

func TestSettingOneMemberOfAGroupClearsTheOthers(t *testing.T) {
	tr := fed("\x1b[?1002h\x1b[?1000h")
	wantRestore(t, tr, "\x1b[?1000h")
	tr.Feed([]byte("\x1b[?1000l"))
	if len(tr.Restore()) != 0 {
		t.Fatalf("Restore not empty: %q", tr.Restore())
	}
	wantRestore(t, fed("\x1b[?1006h\x1b[?1015h"), "\x1b[?1015h")
	wantRestore(t, fed("\x1b[?1049h\x1b[?47h"), "\x1b[?47h")
	// Clearing one member leaves the others alone.
	wantRestore(t, fed("\x1b[?1002h\x1b[?1006h\x1b[?1000l"), "\x1b[?1002h\x1b[?1006h")
}

func TestRISClearsEverything(t *testing.T) {
	tr := fed("\x1b[?1049h\x1b[?25l\x1b[?2004h")
	if len(tr.Restore()) == 0 {
		t.Fatal("Restore empty before RIS")
	}
	tr.Feed([]byte("\x1bc"))
	if len(tr.Restore()) != 0 {
		t.Fatalf("Restore not empty: %q", tr.Restore())
	}
}

func TestASequenceSplitAnywhereGivesTheSameResult(t *testing.T) {
	seq := []byte("\x1b[?1049;2004h")
	whole := fed(string(seq)).Restore()
	if string(whole) != "\x1b[?1049h\x1b[?2004h" {
		t.Fatalf("whole = %q", whole)
	}
	for at := 0; at <= len(seq); at++ {
		var tr ModeTracker
		tr.Feed(seq[:at])
		tr.Feed(seq[at:])
		if got := tr.Restore(); !bytes.Equal(got, whole) {
			t.Fatalf("split at %d: %q, want %q", at, got, whole)
		}
	}
}

func TestAnOverlongParameterListIsDroppedAndTheTrackerRecovers(t *testing.T) {
	seq := []byte("\x1b[?1049")
	for i := 0; i < 40; i++ {
		seq = append(seq, ";7"...)
	}
	seq = append(seq, 'h')
	var tr ModeTracker
	for _, b := range seq {
		tr.Feed([]byte{b})
		if len(tr.params) > paramCap {
			t.Fatalf("params grew to %d", len(tr.params))
		}
	}
	if len(tr.Restore()) != 0 {
		t.Fatalf("Restore not empty: %q", tr.Restore())
	}
	tr.Feed([]byte("\x1b[?2004h"))
	wantRestore(t, &tr, "\x1b[?2004h")
}

func TestRestoreOrderIsFixedWithTheAlternateScreenFirst(t *testing.T) {
	tr := fed("\x1b[?25l\x1b[?1h\x1b[?2004h\x1b[?1004h\x1b[?1006h\x1b[?1000h\x1b[?1049h")
	wantRestore(t, tr, "\x1b[?1049h\x1b[?1000h\x1b[?1006h\x1b[?1004h\x1b[?2004h\x1b[?1h\x1b[?25l")
}

func TestAParameterAbove65535IsSkipped(t *testing.T) {
	wantRestore(t, fed("\x1b[?99999;2004h"), "\x1b[?2004h")
	wantRestore(t, fed("\x1b[?65536;2004h"), "\x1b[?2004h")
	wantRestore(t, fed("\x1b[?;2004h"), "\x1b[?2004h")
}

func TestAnEscInsideASequenceRestarts(t *testing.T) {
	// ESC inside CSI, then a full sequence.
	tr := fed("\x1b[?1049h\x1b[\x1b[?2004h")
	wantRestore(t, tr, "\x1b[?1049h\x1b[?2004h")
	// ESC inside a private CSI drops its params and restarts.
	tr = fed("\x1b[?1049h\x1b[?2004\x1b[?1006h")
	wantRestore(t, tr, "\x1b[?1049h\x1b[?1006h")
	// ESC inside a private CSI then c is RIS.
	tr = fed("\x1b[?1049h\x1b[?2004\x1bc")
	if len(tr.Restore()) != 0 {
		t.Fatalf("Restore not empty: %q", tr.Restore())
	}
}
