package jsonout

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/btdstudio/daiku/internal/text"
)

// Escape applies text.Display (Document mode) to every string literal in
// encoded JSON, keys included, and leaves everything else as written. A string
// Display doesn't change is copied as it is.
func Escape(encoded []byte) ([]byte, error) {
	if !json.Valid(encoded) {
		return nil, errors.New("jsonout: not valid JSON")
	}
	var out bytes.Buffer
	for i := 0; i < len(encoded); {
		if encoded[i] != '"' {
			out.WriteByte(encoded[i])
			i++
			continue
		}
		j := i + 1
		for encoded[j] != '"' {
			if encoded[j] == '\\' {
				j++
			}
			j++
		}
		lit := encoded[i : j+1]
		i = j + 1
		var s string
		if err := json.Unmarshal(lit, &s); err != nil {
			return nil, err
		}
		shown := text.Display(s, text.Document)
		if shown == s {
			out.Write(lit)
			continue
		}
		var enc bytes.Buffer
		e := json.NewEncoder(&enc)
		e.SetEscapeHTML(false)
		if err := e.Encode(shown); err != nil {
			return nil, err
		}
		out.Write(bytes.TrimSuffix(enc.Bytes(), []byte("\n")))
	}
	return out.Bytes(), nil
}
