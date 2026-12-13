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
	// Strip is one step per phase, in phases order. It is never nil.
	Strip []PhaseStep `json:"strip"`
}

// PhaseStep is one phase of a change as a strip shows it: its gate and the kind
// and icon the gate reads as, whether it was skipped and why, whether it is the
// current phase, and its files. Reason is "" when none; Files is never nil.
type PhaseStep struct {
	Phase   string   `json:"phase"`
	Gate    string   `json:"gate"`
	Kind    string   `json:"kind"`
	Icon    string   `json:"icon"`
	Skipped bool     `json:"skipped"`
	Reason  string   `json:"reason"`
	Current bool     `json:"current"`
	Files   []string `json:"files"`
}

// NextItem is one thing waiting on the person. It marshals as the tagged object
// in docs/json-schema/NextList.json: kind "approve" and "start" carry change,
// loop, phase, active and since; "build" carries ticket, title, repo, change and
// since.
type NextItem struct {
	Kind   string
	Change string
	Loop   string
	Phase  string
	Active bool
	Ticket string
	Title  string
	Repo   string
	// Since is the stamp the item has waited since, nil when unknown.
	Since *string
}

// MarshalJSON writes "kind" first, then the kind's fields in schema order.
func (n NextItem) MarshalJSON() ([]byte, error) {
	if n.Kind == "build" {
		return noEscape(struct {
			Kind   string  `json:"kind"`
			Ticket string  `json:"ticket"`
			Title  string  `json:"title"`
			Repo   string  `json:"repo"`
			Change string  `json:"change"`
			Since  *string `json:"since"`
		}{n.Kind, n.Ticket, n.Title, n.Repo, n.Change, n.Since})
	}
	return noEscape(struct {
		Kind   string  `json:"kind"`
		Change string  `json:"change"`
		Loop   string  `json:"loop"`
		Phase  string  `json:"phase"`
		Active bool    `json:"active"`
		Since  *string `json:"since"`
	}{n.Kind, n.Change, n.Loop, n.Phase, n.Active, n.Since})
}

// NextList is what is waiting, first to last.
type NextList struct {
	Items []NextItem `json:"items"`
}

// RelID drops the root prefix from a problem id that is a path under it.
func RelID(root, id string) string { return relID(root, id) }
