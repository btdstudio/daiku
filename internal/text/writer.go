package text

import "io"

// Writer applies Display (Document mode) to everything written through it. It
// holds back a final \r or an incomplete UTF-8 prefix until it knows more, so a
// character or CRLF split across writes is judged whole.
type Writer struct {
	w    io.Writer
	tail []byte
}

// NewWriter returns a Writer over w.
func NewWriter(w io.Writer) *Writer { return &Writer{w: w} }

func (w *Writer) emit(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	_, err := io.WriteString(w.w, Display(string(data), Document))
	return err
}

// held is how many trailing bytes of data to hold back.
func held(data []byte) int {
	if len(data) > 0 && data[len(data)-1] == '\r' {
		return 1
	}
	for k := 1; k <= 3 && k <= len(data); k++ {
		lead := data[len(data)-k]
		var need int
		switch {
		case lead >= 0xC2 && lead <= 0xDF:
			need = 2
		case lead >= 0xE0 && lead <= 0xEF:
			need = 3
		case lead >= 0xF0 && lead <= 0xF4:
			need = 4
		case lead >= 0x80 && lead <= 0xBF:
			continue
		default:
			return 0
		}
		for _, b := range data[len(data)-k+1:] {
			if b < 0x80 || b > 0xBF {
				return 0
			}
		}
		if need > k {
			return k
		}
		return 0
	}
	return 0
}

// Write implements io.Writer. It returns len(p) on success.
func (w *Writer) Write(p []byte) (int, error) {
	data := append(w.tail, p...)
	split := len(data) - held(data)
	w.tail = append([]byte(nil), data[split:]...)
	if err := w.emit(data[:split]); err != nil {
		return 0, err
	}
	return len(p), nil
}

// Flush writes any held tail as final.
func (w *Writer) Flush() error {
	tail := w.tail
	w.tail = nil
	return w.emit(tail)
}
