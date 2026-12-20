// Package settings reads the app's settings.json from the app config dir (not
// internal/settings, which is the workspace's). The page never reads the file:
// it asks for Loaded, which holds clean values plus warnings. The file is
// untrusted input and is never opened for writing.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/btdstudio/daiku/internal/text"
)

// File is the settings file's name in the config dir.
const File = "settings.json"

// MaxBytes is the largest file read. A bigger one is refused with a warning.
const MaxBytes = 64 * 1024

const (
	defaultTheme = "daiku"
	defaultSize  = 12.0
	sizeMin      = 8.0
	sizeMax      = 32.0
	familyMax    = 128
	shownMax     = 80
)

// Loaded is what the page gets: valid values (defaults where the file said
// nothing usable) and one warning per problem.
type Loaded struct {
	Theme      string   `json:"theme"`
	FontFamily *string  `json:"fontFamily"`
	FontSize   float64  `json:"fontSize"`
	Warnings   []string `json:"warnings"`
}

// Defaults is the result for a missing file: no family, no warnings.
func Defaults() Loaded {
	return Loaded{Theme: defaultTheme, FontSize: defaultSize, Warnings: []string{}}
}

func withWarning(msg string) Loaded {
	l := Defaults()
	l.Warnings = []string{msg}
	return l
}

// ParseThemes reads the theme names from themes.json: a JSON list of strings.
func ParseThemes(b []byte) ([]string, error) {
	var names []string
	if err := json.Unmarshal(b, &names); err != nil {
		return nil, err
	}
	return names, nil
}

// quote shows a file value in a warning: control characters made visible, cut
// to 80 runes with "..." after.
func quote(s string) string {
	s = text.Display(s, text.Document)
	r := []rune(s)
	if len(r) > shownMax {
		return string(r[:shownMax]) + "..."
	}
	return s
}

// quoteValue shows a JSON value as the person wrote it: a string as itself,
// anything else as compact JSON.
func quoteValue(v any) string {
	if s, ok := v.(string); ok {
		return quote(s)
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return quote(fmt.Sprint(v))
	}
	return quote(strings.TrimSuffix(buf.String(), "\n"))
}

// ReadCapped reads the file through a limit of cap+1 bytes, so a file that grew
// after a size check is never read whole. The bool is false when it holds more
// than cap.
func ReadCapped(path string, cap int64) ([]byte, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, cap+1))
	if err != nil {
		return nil, false, err
	}
	return b, int64(len(b)) <= cap, nil
}

func overCap() Loaded {
	return withWarning(fmt.Sprintf("settings.json is over %d KiB. Using defaults.", MaxBytes/1024))
}

func unreadable(err error) Loaded {
	return withWarning(fmt.Sprintf("settings.json can't be read (%s). Using defaults.", quote(err.Error())))
}

// Load reads dir/settings.json and checks it against the theme names. It never
// writes. A missing file, or an empty dir, gives the defaults and no warning.
func Load(dir string, themes []string) Loaded {
	if dir == "" {
		return Defaults()
	}
	path := filepath.Join(dir, File)
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Defaults()
		}
		return unreadable(err)
	}
	if info.Size() > MaxBytes {
		return overCap()
	}
	b, ok, err := ReadCapped(path, MaxBytes)
	if err != nil {
		return unreadable(err)
	}
	if !ok {
		return overCap()
	}
	if !utf8.Valid(b) {
		return withWarning("settings.json is not valid UTF-8. Using defaults.")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var value any
	err = dec.Decode(&value)
	if err == nil {
		if _, terr := dec.Token(); terr != io.EOF {
			err = errors.New("unexpected data after the top-level value")
		}
	}
	if err != nil {
		return withWarning(fmt.Sprintf("settings.json is not valid JSON (%s). Using defaults.", quote(err.Error())))
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return withWarning("settings.json is not a JSON object. Using defaults.")
	}

	out := Defaults()
	if v, has := obj["theme"]; has {
		s, isStr := v.(string)
		if isStr && contains(themes, s) {
			out.Theme = s
		} else {
			out.Warnings = append(out.Warnings, fmt.Sprintf(
				"Unknown theme %s. Using %s. Valid themes: %s.",
				quoteValue(v), defaultTheme, strings.Join(themes, ", ")))
		}
	}
	if v, has := obj["terminal"]; has {
		t, isObj := v.(map[string]any)
		if !isObj {
			out.Warnings = append(out.Warnings, fmt.Sprintf(
				"\"terminal\" must be an object, not %s. Using the default terminal font.", quoteValue(v)))
			return out
		}
		if fv, has := t["fontFamily"]; has {
			name, err := familyOf(fv)
			if err != nil {
				out.Warnings = append(out.Warnings, fmt.Sprintf(
					"Terminal font %s %s. Using the bundled font.", quoteValue(fv), err))
			} else {
				out.FontFamily = &name
			}
		}
		if sv, has := t["fontSize"]; has {
			if n, ok := sizeOf(sv); ok {
				out.FontSize = n
			} else {
				out.Warnings = append(out.Warnings, fmt.Sprintf(
					"Terminal font size %s must be a number from %d to %d. Using %d.",
					quoteValue(sv), int(sizeMin), int(sizeMax), int(defaultSize)))
			}
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// sizeOf accepts only a JSON number that is finite and within 8 to 32.
func sizeOf(v any) (float64, bool) {
	num, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	n, err := num.Float64()
	if err != nil || math.IsInf(n, 0) || math.IsNaN(n) || n < sizeMin || n > sizeMax {
		return 0, false
	}
	return n, true
}

func familyOf(v any) (string, error) {
	s, ok := v.(string)
	if !ok {
		return "", errors.New("must be a string")
	}
	return FontFamily(s)
}

// FontFamily returns a family name that is safe to quote in CSS (trimmed), or
// an error holding the reason it isn't.
func FontFamily(s string) (string, error) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n == 0 || n > familyMax {
		return "", errors.New("must be 1 to 128 characters")
	}
	for _, c := range s {
		if unicode.IsControl(c) || strings.ContainsRune(`"'\;{}<>`, c) {
			return "", errors.New("has a character that isn't allowed in a font name")
		}
	}
	return s, nil
}
