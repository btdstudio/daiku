package native

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// withLister sets a fake lister for one test and restores the real one.
func withLister(t *testing.T, f func(string) []found) {
	t.Helper()
	old := lister
	lister = f
	t.Cleanup(func() { lister = old })
}

func sizes(n int, each int64) []sized {
	var out []sized
	for i := 0; i < n; i++ {
		out = append(out, sized{fmt.Sprintf("/f%d.ttf", i), each})
	}
	return out
}

func TestCapsAllowFilesAtTheLimits(t *testing.T) {
	if err := checkCaps(sizes(4, fileMax)); err != nil {
		t.Fatal(err)
	}
	if err := checkCaps(nil); err != nil {
		t.Fatal(err)
	}
}

func TestCapsRefuseABigFileAndABigTotal(t *testing.T) {
	err := checkCaps([]sized{{"/a/Big.ttf", fileMax + 1}})
	if err == nil || !strings.Contains(err.Error(), "Big.ttf") || !strings.Contains(err.Error(), "16 MiB") {
		t.Fatalf("%v", err)
	}
	err = checkCaps(sizes(5, fileMax))
	if err == nil || !strings.Contains(err.Error(), "64 MiB") {
		t.Fatalf("%v", err)
	}
}

func TestAFaceThatGrewPastTheCapIsRefusedWithTheSameWording(t *testing.T) {
	want := "Terminal font Big can't be loaded (Big.ttf is over 16 MiB). Using the bundled font."
	if got := tooBig("Big", "/a/Big.ttf"); got.Error() != want {
		t.Fatalf("got %q", got)
	}
	// The read path: a file over the cap when it is read.
	f := filepath.Join(t.TempDir(), "Big.ttf")
	if err := os.WriteFile(f, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(f, fileMax+1); err != nil {
		t.Fatal(err)
	}
	if _, err := readFace("Big", f); err == nil || err.Error() != want {
		t.Fatalf("got %v", err)
	}
	if _, err := readFace("Big", filepath.Join(filepath.Dir(f), "missing.ttf")); err == nil ||
		err.Error() != "Terminal font Big can't be read. Using the bundled font." {
		t.Fatalf("got %v", err)
	}
}

func TestARefusedNameGivesAWarningNamingIt(t *testing.T) {
	calls := 0
	withLister(t, func(string) []found { calls++; return nil })
	for _, bad := range []string{"a;b", `a"b`, "", "x\x1b[31m"} {
		_, err := FontFaces(bad)
		if err == nil || !strings.Contains(err.Error(), "Using the bundled font") || strings.ContainsRune(err.Error(), 0x1b) {
			t.Errorf("%q: %v", bad, err)
		}
		if _, err := FontFace(bad, 0); err == nil {
			t.Errorf("%q: FontFace must refuse", bad)
		}
	}
	if _, err := FontFaces("a;b"); err == nil || !strings.Contains(err.Error(), "a;b") {
		t.Errorf("%v", err)
	}
	if calls != 0 {
		t.Fatalf("lister called %d times for a bad name", calls)
	}
}

func paths(faces []Face) []string {
	var out []string
	for _, f := range faces {
		out = append(out, f.Path)
	}
	return out
}

func TestSelectionKeepsTheFirstFacePerStyleAndPutsRegularFirst(t *testing.T) {
	got := selectFaces([]found{
		{"/b.ttf", true, false},
		{"/r.ttf", false, false},
		{"/r2.ttf", false, false},
		{"/i.otf", false, true},
		{"/bi.ttc", true, true},
		{"/x.woff", false, false},
		{"/U.TTF", true, false},
	})
	if want := []string{"/r.ttf", "/i.otf", "/b.ttf", "/bi.ttc"}; !slices.Equal(paths(got), want) {
		t.Fatalf("%v", paths(got))
	}
	if got[0].Weight != 400 || got[1].Style != "italic" || got[2].Weight != 700 || got[2].Style != "normal" {
		t.Fatalf("%+v", got)
	}
	// An upper-case extension counts.
	if got := selectFaces([]found{{"/A.OTF", false, false}}); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestWithNoRegularFaceTheFirstFoundStandsIn(t *testing.T) {
	got := selectFaces([]found{{"/b.ttf", true, false}, {"/i.ttf", false, true}})
	if got[0] != (Face{Path: "/b.ttf", Weight: 400, Style: "normal"}) || len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	if got := selectFaces(nil); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	if got := selectFaces([]found{{"/x.woff2", false, false}, {"/y.woff", true, true}}); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestEmptyListerGivesAnEmptyNonNilList(t *testing.T) {
	withLister(t, func(string) []found { return nil })
	got, err := FontFaces("Nothing")
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("%#v %v", got, err)
	}
	withLister(t, nil)
	got, err = FontFaces("Nothing")
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("nil lister: %#v %v", got, err)
	}
}

func TestFontFacesAndFontFaceReadTheFiles(t *testing.T) {
	d := t.TempDir()
	reg, bold := filepath.Join(d, "R.ttf"), filepath.Join(d, "B.ttf")
	os.WriteFile(reg, []byte("regular"), 0o644)
	os.WriteFile(bold, []byte("bold"), 0o644)
	gone := filepath.Join(d, "gone.ttf")
	var asked string
	withLister(t, func(fam string) []found {
		asked = fam
		return []found{{bold, true, false}, {reg, false, false}, {gone, true, true}}
	})
	got, err := FontFaces("  Fam  ")
	if err != nil {
		t.Fatal(err)
	}
	if asked != "Fam" {
		t.Errorf("lister got %q", asked)
	}
	want := []FaceInfo{{0, 400, "normal"}, {1, 700, "normal"}, {2, 700, "italic"}}
	// The face whose file is missing is selected but skipped by the size check only.
	if !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
	b, err := FontFace("Fam", 1)
	if err != nil || string(b) != "bold" {
		t.Fatalf("%q %v", b, err)
	}
}

func TestNoSuchFace(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "R.ttf")
	os.WriteFile(f, []byte("x"), 0o644)
	withLister(t, func(string) []found { return []found{{f, false, false}} })
	for _, i := range []int{-1, 1, 99} {
		_, err := FontFace("Fam", i)
		if err == nil || err.Error() != "Terminal font Fam has no such face. Using the bundled font." {
			t.Errorf("%d: %v", i, err)
		}
	}
}

func TestAFamilyOverTheCapsIsRefused(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "Big.ttf")
	os.WriteFile(f, nil, 0o644)
	os.Truncate(f, fileMax+1)
	withLister(t, func(string) []found { return []found{{f, false, false}} })
	_, err := FontFaces("Big")
	if err == nil || !strings.Contains(err.Error(), "Big.ttf is over 16 MiB") {
		t.Fatalf("%v", err)
	}
}

func TestALongRefusedNameIsCutTo80Runes(t *testing.T) {
	_, err := FontFaces(strings.Repeat("x", 200) + ";")
	if err == nil || strings.Contains(err.Error(), strings.Repeat("x", 81)) || !strings.Contains(err.Error(), strings.Repeat("x", 80)) {
		t.Fatalf("%v", err)
	}
}
