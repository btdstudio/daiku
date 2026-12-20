package native

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/settings"
	"github.com/btdstudio/daiku/internal/text"
)

// User-installed terminal fonts. WKWebView hides fonts in ~/Library/Fonts from
// web content, so the app finds the family's files through the system lookup and
// the page registers their bytes. Only paths the lookup returns for a validated
// family are read, and the page never sends a path.

const (
	fileMax  = 16 * 1024 * 1024 // the largest font file read
	totalMax = 64 * 1024 * 1024 // the most bytes read for one family
	nameMax  = 80               // runes of a family shown in a refusal
)

// found is one match from the system lookup, in lookup order.
type found struct {
	path         string
	bold, italic bool
}

// Face is one face of a family: a file and how the page should register it.
type Face struct {
	Path   string
	Weight int    // 400 or 700
	Style  string // "normal" or "italic"
}

// FaceInfo is what the page needs to register a face. It asks for the bytes
// by Index.
type FaceInfo struct {
	Index  int    `json:"index"`
	Weight int    `json:"weight"` // 400 or 700
	Style  string `json:"style"`  // "normal" or "italic"
}

// lister returns the system's font files for an exact family name, in lookup
// order. It is set per platform. A nil lister finds nothing.
var lister func(family string) []found

func listFaces(family string) []found {
	if lister == nil {
		return nil
	}
	return lister(family)
}

func fontFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ttf", ".otf", ".ttc":
		return true
	}
	return false
}

// selectFaces keeps the first face per (bold, italic) pair. With no upright
// non-bold face, the first face found stands in as regular. Regular comes first.
func selectFaces(all []found) []Face {
	var picked []found
	for _, f := range all {
		if !fontFile(f.path) {
			continue
		}
		if !slices.ContainsFunc(picked, func(p found) bool { return p.bold == f.bold && p.italic == f.italic }) {
			picked = append(picked, f)
		}
	}
	if len(picked) > 0 && !slices.ContainsFunc(picked, func(p found) bool { return !p.bold && !p.italic }) {
		picked[0].bold, picked[0].italic = false, false
	}
	slices.SortStableFunc(picked, func(a, b found) int {
		if a.bold != b.bold {
			if !a.bold {
				return -1
			}
			return 1
		}
		if a.italic != b.italic {
			if !a.italic {
				return -1
			}
			return 1
		}
		return 0
	})
	faces := make([]Face, 0, len(picked))
	for _, f := range picked {
		face := Face{Path: f.path, Weight: 400, Style: "normal"}
		if f.bold {
			face.Weight = 700
		}
		if f.italic {
			face.Style = "italic"
		}
		faces = append(faces, face)
	}
	return faces
}

// sized is a face file and its size.
type sized struct {
	path string
	size int64
}

// checkCaps says whether the files are within the caps, or why not.
func checkCaps(files []sized) error {
	for _, f := range files {
		if f.size > fileMax {
			return fmt.Errorf("%s is over %d MiB", text.Display(filepath.Base(f.path), text.Document), fileMax/(1024*1024))
		}
	}
	var total int64
	for _, f := range files {
		total += f.size
	}
	if total > totalMax {
		return fmt.Errorf("its files total over %d MiB", totalMax/(1024*1024))
	}
	return nil
}

// cut80 takes the first 80 runes, with no ellipsis.
func cut80(s string) string {
	r := []rune(s)
	if len(r) > nameMax {
		return string(r[:nameMax])
	}
	return s
}

// refused is a font error whose text is shown to the person as it is.
type refused string

func (e refused) Error() string { return string(e) }

func refusal(family, why string) error {
	return refused("Terminal font " + text.Display(family, text.Document) + " " + why + ". Using the bundled font.")
}

// tooBig is the refusal for a face whose file turned out over the cap while it
// was read.
func tooBig(family, path string) error {
	err := checkCaps([]sized{{path, fileMax + 1}})
	return refusal(family, fmt.Sprintf("can't be loaded (%s)", err))
}

// resolve checks the family with the settings rule, then returns its faces
// within the caps.
func resolve(family string) ([]Face, error) {
	name, err := settings.FontFamily(family)
	if err != nil {
		return nil, refusal(cut80(family), err.Error())
	}
	faces := selectFaces(listFaces(name))
	var files []sized
	for _, f := range faces {
		if fi, err := os.Stat(f.Path); err == nil {
			files = append(files, sized{f.Path, fi.Size()})
		}
	}
	if err := checkCaps(files); err != nil {
		return nil, refusal(name, fmt.Sprintf("can't be loaded (%s)", err))
	}
	return faces, nil
}

// FontFaces returns the faces to register for family: an empty list when the
// system has none. A refused family is an error.
func FontFaces(family string) ([]FaceInfo, error) {
	faces, err := resolve(family)
	if err != nil {
		return nil, err
	}
	out := make([]FaceInfo, 0, len(faces))
	for i, f := range faces {
		out = append(out, FaceInfo{Index: i, Weight: f.Weight, Style: f.Style})
	}
	return out, nil
}

// FontFace returns one face's bytes. It looks the family up again and reads
// only the path at index.
func FontFace(family string, index int) ([]byte, error) {
	faces, err := resolve(family)
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= len(faces) {
		return nil, refusal(family, "has no such face")
	}
	return readFace(family, faces[index].Path)
}

// readFace reads a font file through a 16 MiB + 1 bound.
func readFace(family, path string) ([]byte, error) {
	b, ok, err := settings.ReadCapped(path, fileMax)
	if err != nil {
		return nil, refusal(family, "can't be read")
	}
	if !ok {
		return nil, tooBig(family, path)
	}
	return b, nil
}
