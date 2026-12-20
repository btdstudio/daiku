package terminal

import (
	"bytes"
	"sync"
	"sync/atomic"
	"time"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/ptyx"
)

// inputDepth bounds the writes queued for the program (D8).
const inputDepth = 256

// nextSID hands out session ids. The first is 1: sid 0 is the hello frame.
var nextSID atomic.Uint32

// Session is one live PTY: a reader, a sender and a writer goroutine, with
// the flow control, hidden queue and replay between them. mu is never held
// across Send, Redraw, Wait, a ptyx end call or onExit.
type Session struct {
	p   ptyx.Pty
	sid uint32

	mu    sync.Mutex
	space *sync.Cond    // wakes the reader: acked, sink dropped, hidden, closed
	kick  chan struct{} // wakes the sender (cap 1, non-blocking sends)

	pending  []byte // read, not yet sent
	unacked  int    // sent, not yet acked
	replay   []byte // recent output, for repainting a view
	trimmed  bool   // replay was cut, so it starts mid-line
	modes    ModeTracker
	sink     Sink
	closed   bool // the reader hit EOF or the session was ended
	hidden   bool // nothing is sent, output queues
	overflow bool // the hidden queue passed its cap and was dropped

	ended     atomic.Bool // the exit was ours: no onExit
	in        chan []byte // input for the writer
	wdone     chan struct{}
	done      chan struct{} // closed once by closeUp
	closeOnce sync.Once
}

// Spawn starts spec on a new PTY. onExit runs once, from the reader's
// goroutine, when the process exits on its own: code is nil when a signal
// ended it or the wait failed. It is never called after End.
func Spawn(spec ptyx.Spec, onExit func(code *int)) (*Session, error) {
	p, err := ptyx.Start(spec)
	if err != nil {
		return nil, err
	}
	s := &Session{
		p:     p,
		sid:   nextSID.Add(1),
		kick:  make(chan struct{}, 1),
		in:    make(chan []byte, inputDepth),
		wdone: make(chan struct{}),
		done:  make(chan struct{}),
	}
	s.space = sync.NewCond(&s.mu)
	go s.writeLoop()
	go s.readLoop(onExit)
	go s.sendLoop()
	return s, nil
}

// SID is the id its frames carry.
func (s *Session) SID() uint32 { return s.sid }

// Pid is the shell's process id.
func (s *Session) Pid() int { return s.p.Pid() }

// Write queues b for the program, in order. It blocks only while the
// program is not reading and 256 writes are pending, and returns once the
// session has ended or the writer has failed.
func (s *Session) Write(b []byte) {
	b = bytes.Clone(b)
	select {
	case s.in <- b:
	case <-s.done:
	case <-s.wdone:
	}
}

// Resize sets the PTY size, clamped.
func (s *Session) Resize(cols, rows uint16) {
	_ = s.p.Resize(Clamp(cols, 80), Clamp(rows, 24))
}

// Ack records that the page parsed n more bytes.
func (s *Session) Ack(n int) {
	if n <= 0 {
		return
	}
	s.mu.Lock()
	s.unacked = max(0, s.unacked-n)
	s.space.Broadcast()
	s.mu.Unlock()
}

// SetHidden hides (true) or shows (false) the page's terminal. A hidden
// session is not sent to and output queues, up to HiddenCap. Showing flushes
// the queue in order, or after an overflow repaints and asks the program to
// redraw.
func (s *Session) SetHidden(hidden bool) {
	s.mu.Lock()
	if s.hidden == hidden {
		s.mu.Unlock()
		return
	}
	s.hidden = hidden
	painted := false
	if !hidden && s.overflow {
		s.overflow = false
		painted = s.repaint()
	}
	s.wake()
	s.mu.Unlock()
	if painted {
		_ = s.p.Redraw()
	}
}

// Closed reports whether the output has ended.
func (s *Session) Closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// End hangs up, gives the tree EndGrace, then kills and reaps it. It never
// calls onExit.
func (s *Session) End() { s.finish(ptyx.EndGrace) }

// repaint replaces pending with a reset, the replay tail and the modes. It
// reports whether anything was queued. The caller holds mu.
func (s *Session) repaint() bool {
	s.pending = s.pending[:0]
	if len(s.replay) == 0 {
		return false
	}
	start := 0
	if s.trimmed {
		if i := bytes.IndexByte(s.replay, '\n'); i >= 0 {
			start = i + 1
		}
	}
	s.pending = append(s.pending, "\x1bc"...)
	s.pending = append(s.pending, s.replay[start:]...)
	s.pending = append(s.pending, s.modes.Restore()...)
	return true
}

// wake tells the sender and the reader that state changed. The caller holds mu.
func (s *Session) wake() {
	s.kicked()
	s.space.Broadcast()
}

// kicked wakes the sender without blocking.
func (s *Session) kicked() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// attach points the output at sink: repaint it (reset, replay, modes), then
// stream. If anything was painted the program is asked to redraw.
func (s *Session) attach(sink Sink) {
	s.mu.Lock()
	s.unacked = 0
	s.hidden = false
	s.overflow = false
	s.sink = sink
	painted := s.repaint()
	s.wake()
	s.mu.Unlock()
	if painted {
		_ = s.p.Redraw()
	}
}

// detach clears the sink if it is sink, and resets the credit.
func (s *Session) detach(sink Sink) {
	s.mu.Lock()
	if s.sink != nil && s.sink == sink {
		s.sink = nil
		s.unacked = 0
		s.wake()
	}
	s.mu.Unlock()
}

// beginEnd marks the exit as ours and returns the PTY, for a caller that
// ends several sessions through one ptyx.EndAll. It then calls closeUp.
func (s *Session) beginEnd() ptyx.Pty {
	s.ended.Store(true)
	// A reader blocked at the high water must drain again: a process cannot
	// exit while its output sits unread in the PTY.
	s.mu.Lock()
	s.wake()
	s.mu.Unlock()
	return s.p
}

// closeUp marks the output closed, drops the sink and stops the writer.
func (s *Session) closeUp() {
	s.mu.Lock()
	s.closed = true
	s.sink = nil
	s.wake()
	s.mu.Unlock()
	s.closeOnce.Do(func() { close(s.done) })
}

// finish ends the process tree with ptyx's sequence, then closes the session.
func (s *Session) finish(grace time.Duration) {
	ptyx.EndAll([]ptyx.Pty{s.beginEnd()}, grace)
	s.closeUp()
}

// writeLoop writes each input slice in full, in order. It stops when the
// session ends or a write fails.
func (s *Session) writeLoop() {
	for {
		select {
		case b := <-s.in:
			if _, err := s.p.Write(b); err != nil {
				close(s.wdone)
				return
			}
		case <-s.done:
			return
		}
	}
}

// readLoop reads the PTY until it ends, queueing output and blocking over the
// high water. It then waits for the process and reports an exit that was not
// ours.
func (s *Session) readLoop(onExit func(code *int)) {
	buf := make([]byte, readBuf)
	for {
		n, err := s.p.Read(buf)
		if n > 0 {
			s.take(buf[:n])
		}
		if err != nil {
			break
		}
	}
	s.mu.Lock()
	s.closed = true
	s.wake()
	s.mu.Unlock()

	ex, err := s.p.Wait()
	if s.ended.Load() || onExit == nil {
		return
	}
	var code *int
	if err == nil && !ex.Signaled {
		c := ex.Code
		code = &c
	}
	onExit(code)
}

// take feeds one read into the tracker, the replay and the queue. It may wait
// at the high water.
func (s *Session) take(b []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.modes.Feed(b)
	s.replay = append(s.replay, b...)
	if len(s.replay) > ReplayCap*2 {
		cut := len(s.replay) - ReplayCap
		s.replay = append(s.replay[:0], s.replay[cut:]...)
		s.trimmed = true
	}
	if s.ended.Load() {
		return // draining only: nothing more is sent
	}
	switch {
	case s.sink != nil && s.hidden:
		// Paused: keep the stream in order up to the cap, then rely on the
		// replay. Never block the program.
		if s.overflow {
			return
		}
		if len(s.pending)+len(b) > HiddenCap {
			s.pending = s.pending[:0]
			s.overflow = true
		} else {
			s.pending = append(s.pending, b...)
		}
	case s.sink != nil:
		s.pending = append(s.pending, b...)
		s.kicked()
		if len(s.pending)+s.unacked >= HighWater {
			// A hidden session never blocks: SetHidden wakes this wait.
			for !s.closed && !s.ended.Load() && s.sink != nil && !s.hidden && len(s.pending)+s.unacked > LowWater {
				s.space.Wait()
			}
		}
	}
}

// sendLoop sends queued output in coalesced frames.
func (s *Session) sendLoop() {
	last := time.Now().Add(-Coalesce)
	s.mu.Lock()
	for {
		for len(s.pending) == 0 || s.sink == nil || s.hidden {
			if s.closed {
				s.mu.Unlock()
				return
			}
			s.mu.Unlock()
			<-s.kick
			s.mu.Lock()
		}
		if since := time.Since(last); since < Coalesce && len(s.pending) < MaxChunk && !s.closed {
			s.mu.Unlock()
			t := time.NewTimer(Coalesce - since)
			select {
			case <-s.kick:
			case <-t.C:
			}
			t.Stop()
			s.mu.Lock()
			continue
		}
		n := min(len(s.pending), MaxChunk)
		frame := Frame(s.sid, s.pending[:n])
		if n == len(s.pending) {
			s.pending = s.pending[:0] // keep the backing array
		} else {
			s.pending = s.pending[n:]
		}
		s.unacked += n
		sink := s.sink
		s.mu.Unlock()
		err := sink.Send(frame)
		last = time.Now()
		s.mu.Lock()
		// Detach only the sink that failed: a reattach may have replaced it.
		if err != nil && s.sink == sink {
			s.sink = nil
			s.unacked = 0
			s.space.Broadcast()
		}
	}
}
