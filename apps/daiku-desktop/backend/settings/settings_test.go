package settings

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// themeNames reads the page's themes.json, the list the app embeds.
func themeNames(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile("../../src/theme/themes/themes.json")
	if err != nil {
		t.Fatal(err)
	}
	names, err := ParseThemes(b)
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func write(t *testing.T, dir, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, File), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func loaded(t *testing.T, text string) Loaded {
	t.Helper()
	d := t.TempDir()
	write(t, d, text)
	return Load(d, themeNames(t))
}

func family(l Loaded) string {
	if l.FontFamily == nil {
		return "<nil>"
	}
	return *l.FontFamily
}

func TestReadCappedAllowsTheCapAndRefusesMore(t *testing.T) {
	f := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(f, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, ok, err := ReadCapped(f, 10); err != nil || !ok || len(b) != 10 {
		t.Fatalf("cap 10: %d %v %v", len(b), ok, err)
	}
	if _, ok, err := ReadCapped(f, 9); err != nil || ok {
		t.Fatalf("cap 9: %v %v", ok, err)
	}
	if _, ok, err := ReadCapped(f, 0); err != nil || ok {
		t.Fatalf("cap 0: %v %v", ok, err)
	}
	if err := os.WriteFile(f, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if b, ok, err := ReadCapped(f, 0); err != nil || !ok || len(b) != 0 {
		t.Fatalf("empty: %d %v %v", len(b), ok, err)
	}
	if _, _, err := ReadCapped(filepath.Join(filepath.Dir(f), "missing"), 10); err == nil {
		t.Fatal("a missing file must error")
	}
}

func TestAMissingFileGivesDefaults(t *testing.T) {
	d := t.TempDir()
	l := Load(d, themeNames(t))
	if l.Theme != "daiku" || l.FontFamily != nil || l.FontSize != 12 || l.Warnings == nil || len(l.Warnings) != 0 {
		t.Fatalf("%+v", l)
	}
	if got := Load("", themeNames(t)); got.Theme != "daiku" || got.Warnings == nil || len(got.Warnings) != 0 {
		t.Fatalf("empty dir: %+v", got)
	}
}

func TestAGoodFileAppliesEveryKey(t *testing.T) {
	l := loaded(t, `{"theme":"tokyo-night","extra":1,"terminal":{"fontFamily":"  MesloLGL Nerd Font Mono ","fontSize":13,"x":1}}`)
	if l.Theme != "tokyo-night" || family(l) != "MesloLGL Nerd Font Mono" || l.FontSize != 13 || len(l.Warnings) != 0 {
		t.Fatalf("%+v", l)
	}
}

func TestEveryShippedThemeIsAccepted(t *testing.T) {
	for _, name := range themeNames(t) {
		l := loaded(t, `{"theme":"`+name+`"}`)
		if l.Theme != name || len(l.Warnings) != 0 {
			t.Errorf("%s: %+v", name, l)
		}
	}
}

func TestAnUnknownThemeListsTheValidOnes(t *testing.T) {
	l := loaded(t, `{"theme":"nope"}`)
	if l.Theme != "daiku" || len(l.Warnings) != 1 || !strings.Contains(l.Warnings[0], "nope") {
		t.Fatalf("%+v", l)
	}
	for _, name := range themeNames(t) {
		if !strings.Contains(l.Warnings[0], name) {
			t.Errorf("%q missing from %q", name, l.Warnings[0])
		}
	}
	want := "Unknown theme nope. Using daiku. Valid themes: " + strings.Join(themeNames(t), ", ") + "."
	if l.Warnings[0] != want {
		t.Errorf("got %q", l.Warnings[0])
	}
	l = loaded(t, `{"theme":3}`)
	if l.Theme != "daiku" || len(l.Warnings) != 1 || !strings.Contains(l.Warnings[0], "Unknown theme 3.") {
		t.Fatalf("%+v", l)
	}
}

func TestABadThemeKeepsAGoodFontFamily(t *testing.T) {
	l := loaded(t, `{"theme":"nope","terminal":{"fontFamily":"Menlo","fontSize":14}}`)
	if l.Theme != "daiku" || family(l) != "Menlo" || l.FontSize != 14 || len(l.Warnings) != 1 {
		t.Fatalf("%+v", l)
	}
}

func TestABadFontFamilyKeepsTheTheme(t *testing.T) {
	l := loaded(t, `{"theme":"tokyo-night","terminal":{"fontFamily":"a;b"}}`)
	if l.Theme != "tokyo-night" || l.FontFamily != nil || len(l.Warnings) != 1 {
		t.Fatalf("%+v", l)
	}
	want := "Terminal font a;b has a character that isn't allowed in a font name. Using the bundled font."
	if l.Warnings[0] != want {
		t.Errorf("got %q", l.Warnings[0])
	}
}

func TestUnsafeFontFamiliesAreRefused(t *testing.T) {
	for _, bad := range []string{`a\"b`, `a'b`, `a\\b`, `a;b`, `a{b`, `a}b`, `a<b`, `a>b`, `a\u0000b`, `a\nb`, ``, `   `} {
		l := loaded(t, `{"terminal":{"fontFamily":"`+bad+`"}}`)
		if l.FontFamily != nil || len(l.Warnings) != 1 {
			t.Errorf("%q: %+v", bad, l)
		}
	}
	l := loaded(t, `{"terminal":{"fontFamily":"`+strings.Repeat("a", 129)+`"}}`)
	if l.FontFamily != nil || len(l.Warnings) != 1 || !strings.Contains(l.Warnings[0], "must be 1 to 128 characters") {
		t.Errorf("129: %+v", l)
	}
	ok := strings.Repeat("a", 128)
	if l := loaded(t, `{"terminal":{"fontFamily":"`+ok+`"}}`); family(l) != ok || len(l.Warnings) != 0 {
		t.Errorf("128: %+v", l)
	}
	// The count is in runes, not bytes.
	wide := strings.Repeat("é", 128)
	if l := loaded(t, `{"terminal":{"fontFamily":"`+wide+`"}}`); family(l) != wide || len(l.Warnings) != 0 {
		t.Errorf("128 runes: %+v", l)
	}
	l = loaded(t, `{"terminal":{"fontFamily":7}}`)
	if l.FontFamily != nil || len(l.Warnings) != 1 || !strings.Contains(l.Warnings[0], "must be a string") {
		t.Errorf("7: %+v", l)
	}
}

func TestFontSizeAccepts8To32AndNamesABadValue(t *testing.T) {
	for text, want := range map[string]float64{"8": 8, "13": 13, "32": 32, "13.5": 13.5} {
		l := loaded(t, `{"terminal":{"fontSize":`+text+`}}`)
		if l.FontSize != want || len(l.Warnings) != 0 {
			t.Errorf("%s: %+v", text, l)
		}
	}
	for _, text := range []string{"7", "33", `"13"`, "null", "true", "[]", "1e999", "-1"} {
		l := loaded(t, `{"terminal":{"fontSize":`+text+`}}`)
		if l.FontSize != 12 || len(l.Warnings) != 1 {
			t.Errorf("%s: %+v", text, l)
		}
	}
	l := loaded(t, `{"terminal":{"fontSize":33}}`)
	want := "Terminal font size 33 must be a number from 8 to 32. Using 12."
	if l.Warnings[0] != want {
		t.Errorf("got %q", l.Warnings[0])
	}
	// An overflowing size fails only the size key (D1).
	l = loaded(t, `{"theme":"tokyo-night","terminal":{"fontSize":1e999}}`)
	if l.Theme != "tokyo-night" || l.FontSize != 12 || len(l.Warnings) != 1 {
		t.Errorf("1e999: %+v", l)
	}
}

func TestTerminalMustBeAnObject(t *testing.T) {
	l := loaded(t, `{"theme":"tokyo-night","terminal":"Menlo"}`)
	if l.Theme != "tokyo-night" || len(l.Warnings) != 1 {
		t.Fatalf("%+v", l)
	}
	want := `"terminal" must be an object, not Menlo. Using the default terminal font.`
	if l.Warnings[0] != want {
		t.Errorf("got %q", l.Warnings[0])
	}
}

func TestBadJSONOrANonObjectGivesDefaultsAndOneWarning(t *testing.T) {
	for _, text := range []string{"{", "", "[1]", `"x"`, "3", "null", `{"theme":"tokyo-night"} {}`, `{}x`} {
		l := loaded(t, text)
		if l.Theme != "daiku" || l.FontFamily != nil || l.FontSize != 12 || len(l.Warnings) != 1 {
			t.Errorf("%q: %+v", text, l)
		}
	}
	l := loaded(t, `{"theme":"tokyo-night"} {}`)
	if !strings.Contains(l.Warnings[0], "not valid JSON") {
		t.Errorf("trailing data: %q", l.Warnings[0])
	}
	if l := loaded(t, "null"); l.Warnings[0] != "settings.json is not a JSON object. Using defaults." {
		t.Errorf("null: %q", l.Warnings[0])
	}
}

func TestAFileThatIsNotUTF8GivesDefaultsAndAWarning(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, File), []byte{0x7b, 0xff, 0xfe, 0x7d}, 0o644); err != nil {
		t.Fatal(err)
	}
	l := Load(d, themeNames(t))
	if l.Theme != "daiku" || len(l.Warnings) != 1 || l.Warnings[0] != "settings.json is not valid UTF-8. Using defaults." {
		t.Fatalf("%+v", l)
	}
}

func TestAFileOverTheCapIsRefused(t *testing.T) {
	d := t.TempDir()
	const body = `{"theme":"tokyo-night"}`
	write(t, d, body+strings.Repeat(" ", MaxBytes))
	l := Load(d, themeNames(t))
	if l.Theme != "daiku" || len(l.Warnings) != 1 || l.Warnings[0] != "settings.json is over 64 KiB. Using defaults." {
		t.Fatalf("%+v", l)
	}
	// At the cap exactly, it is read.
	write(t, d, body+strings.Repeat(" ", MaxBytes-len(body)))
	if l := Load(d, themeNames(t)); l.Theme != "tokyo-night" || len(l.Warnings) != 0 {
		t.Fatalf("exactly 64 KiB: %+v", l)
	}
}

func TestAnUnreadablePathGivesDefaultsAndAWarning(t *testing.T) {
	d := t.TempDir()
	// A folder named settings.json can't be read as a file.
	if err := os.Mkdir(filepath.Join(d, File), 0o755); err != nil {
		t.Fatal(err)
	}
	l := Load(d, themeNames(t))
	if l.Theme != "daiku" || len(l.Warnings) != 1 || !strings.HasPrefix(l.Warnings[0], "settings.json can't be read (") {
		t.Fatalf("%+v", l)
	}
}

func TestWarningsShowControlCharactersAndAreCut(t *testing.T) {
	l := loaded(t, `{"theme":"a\u001b[31mb"}`)
	if strings.ContainsRune(l.Warnings[0], 0x1b) {
		t.Errorf("raw ESC in %q", l.Warnings[0])
	}
	long := strings.Repeat("x", 500)
	for _, text := range []string{
		`{"theme":"` + long + `"}`,
		`{"terminal":{"fontSize":"` + long + `"}}`,
		`{"terminal":{"fontFamily":"a;` + long + `"}}`,
	} {
		l := loaded(t, text)
		if strings.Contains(l.Warnings[0], strings.Repeat("x", 100)) {
			t.Errorf("not cut: %q", l.Warnings[0])
		}
		if !strings.Contains(l.Warnings[0], "...") {
			t.Errorf("no ellipsis: %q", l.Warnings[0])
		}
	}
	// A non-string value is shown as JSON, with no HTML escaping.
	l = loaded(t, `{"theme":{"b":"<x>","a":1}}`)
	if !strings.Contains(l.Warnings[0], `{"a":1,"b":"<x>"}`) {
		t.Errorf("object: %q", l.Warnings[0])
	}
}

func TestLoadNeverWritesTheFile(t *testing.T) {
	d := t.TempDir()
	path := filepath.Join(d, File)
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	for _, text := range []string{"{", `{"theme":"nope"}`, `{"theme":"tokyo-night"}`} {
		write(t, d, text)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
		Load(d, themeNames(t))
		got, err := os.ReadFile(path)
		if err != nil || string(got) != text {
			t.Fatalf("%q changed to %q (%v)", text, got, err)
		}
		if fi, _ := os.Stat(path); !fi.ModTime().Equal(old) {
			t.Fatalf("mtime changed for %q", text)
		}
	}
	empty := t.TempDir()
	Load(empty, themeNames(t))
	if _, err := os.Stat(filepath.Join(empty, File)); !os.IsNotExist(err) {
		t.Fatalf("a missing file was created: %v", err)
	}
}

func TestTheThemeListStartsWithTheDefault(t *testing.T) {
	names := themeNames(t)
	if len(names) == 0 || names[0] != "daiku" {
		t.Fatalf("%v", names)
	}
	if !slices.Contains(names, "tokyo-night") {
		t.Fatalf("%v", names)
	}
	if _, err := ParseThemes([]byte(`{"a":1}`)); err == nil {
		t.Fatal("a non-list must error")
	}
}
