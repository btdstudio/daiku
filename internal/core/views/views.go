// Package views holds the data each read form returns: types that mirror
// docs/json-schema/, and one builder per form. The --json envelope and the text
// form are two renderings of the same value. Builders print nothing.
package views

import (
	"bytes"
	"encoding/json"

	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/state"
)

// noEscape marshals v without HTML escaping, as the envelope writer does.
func noEscape(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// Messages are the texts of warnings, in order.
func Messages(ws []outcome.Warning) []string {
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.Message)
	}
	return out
}

// Change is one change's progress through its loop. Gates, reasons, sources and
// repos are never null.
type Change struct {
	Name      string            `json:"name"`
	Loop      string            `json:"loop"`
	Phase     string            `json:"phase"`
	Status    string            `json:"status"`
	Gates     map[string]string `json:"gates"`
	Reasons   map[string]string `json:"reasons"`
	Sources   []string          `json:"sources"`
	Repos     []string          `json:"repos"`
	UpdatedAt string            `json:"updatedAt"`
}

// NewChange copies c into its view.
func NewChange(c state.State) Change {
	return Change{
		Name: c.Name, Loop: c.Loop, Phase: c.Phase, Status: c.Status,
		Gates:     strMap(c.Gates),
		Reasons:   strMap(c.Reasons),
		Sources:   strs(c.Sources),
		Repos:     strs(c.Repos),
		UpdatedAt: c.UpdatedAt,
	}
}

func strMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func strs(s []string) []string {
	out := make([]string, len(s))
	copy(out, s)
	return out
}

// Artifact is one existing file a change produced, and the phase it belongs to.
type Artifact struct {
	Phase string `json:"phase"`
	// Path is workspace-relative and slash-separated.
	Path string `json:"path"`
}

// ArtifactList is a change's files in phase order, with the phases of its
// machine, and then the files no phase lists.
type ArtifactList struct {
	Change    Change     `json:"change"`
	Phases    []string   `json:"phases"`
	Artifacts []Artifact `json:"artifacts"`
	Other     []string   `json:"other"`
}
