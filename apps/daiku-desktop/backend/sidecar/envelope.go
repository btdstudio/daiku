package sidecar

import (
	"bytes"
	"encoding/json"

	"github.com/btdstudio/daiku/internal/jsonout"
)

type envelope struct {
	Schema int          `json:"schema"`
	Error  envelopeFail `json:"error"`
}

type envelopeFail struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

// Internal is a Failure envelope of kind Internal, for what isn't a core error.
func Internal(message string) json.RawMessage {
	return failure("Internal", message)
}

// NotOpen is a Failure envelope of kind NotOpen: a read asked for a root the
// person hasn't opened.
func NotOpen(root string) json.RawMessage {
	return failure("NotOpen", "daiku-desktop: won't read "+root+": it isn't an open workspace")
}

// failure escapes every string (ADR-0008) and marshals without HTML escaping.
func failure(kind, message string) json.RawMessage {
	e := jsonout.Escaped(envelope{Schema: 1, Error: envelopeFail{Kind: kind, Message: message}})
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(e); err != nil {
		// Unreachable: the struct holds an int and two strings.
		return json.RawMessage(`{"schema":1,"error":{"kind":"Internal","message":"daiku-desktop: could not encode a failure"}}`)
	}
	return json.RawMessage(bytes.TrimRight(buf.Bytes(), "\n"))
}
