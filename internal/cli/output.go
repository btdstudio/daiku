package cli

import (
	"os"

	"github.com/btdstudio/daiku/internal/jsonout"
	"github.com/btdstudio/daiku/internal/state"
	"github.com/btdstudio/daiku/internal/text"
)

// stdFile writes to the file f points at when it writes, so tests that swap
// os.Stdout or os.Stderr still capture output.
type stdFile struct{ f **os.File }

func (s stdFile) Write(p []byte) (int, error) { return (*s.f).Write(p) }

// Stdout and Stderr are where all CLI text goes. They show control characters
// as visible escapes (ADR-0008).
var (
	Stdout = text.NewWriter(stdFile{&os.Stdout})
	Stderr = text.NewWriter(stdFile{&os.Stderr})
)

// Flush writes any bytes the writers hold back.
func Flush() {
	_ = Stdout.Flush()
	_ = Stderr.Flush()
}

func init() {
	state.SetWarn(Stderr)
}

// writeEnvelope writes to the raw stdout file: the envelope escapes control
// characters itself, so it bypasses the ADR-0008 writer.
func writeEnvelope(v any, code int) int {
	if escapeOut {
		v = jsonout.Escaped(v)
	}
	_ = jsonout.Write(os.Stdout, v)
	return code
}

// terminal is the person's terminal, for programs that run attached to it.
func terminal() (in, out, errOut *os.File) { return os.Stdin, os.Stdout, os.Stderr }

// writeLine writes v as one JSON line to the raw stdout file, like writeEnvelope.
func writeLine(v any) error { return jsonout.WriteLine(os.Stdout, v) }
