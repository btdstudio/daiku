//go:build darwin

package native

import (
	"os"
	"strings"
	"testing"
)

func TestMenloResolvesThroughCoreText(t *testing.T) {
	infos, err := FontFaces("Menlo")
	if err != nil || len(infos) == 0 {
		t.Fatalf("%v %v", infos, err)
	}
	faces, err := resolve("Menlo")
	if err != nil {
		t.Fatal(err)
	}
	var regular *Face
	for i, f := range faces {
		if f.Weight == 400 && f.Style == "normal" {
			regular = &faces[i]
			break
		}
	}
	if regular == nil {
		t.Fatalf("no regular face in %+v", faces)
	}
	if p := strings.ToLower(regular.Path); !strings.HasSuffix(p, ".ttc") && !strings.HasSuffix(p, ".ttf") {
		t.Fatalf("%s", regular.Path)
	}
}

func TestAnUnknownFamilyHasNoFaces(t *testing.T) {
	got, err := FontFaces("No Such Font Family 12345")
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("%#v %v", got, err)
	}
	if n := len(coreTextFaces("No Such Font Family 12345")); n != 0 {
		t.Fatalf("%d matches", n)
	}
}

func TestFontFaceReadsMenlo(t *testing.T) {
	faces, err := resolve("Menlo")
	if err != nil || len(faces) == 0 {
		t.Fatalf("%v %v", faces, err)
	}
	b, err := FontFace("Menlo", 0)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(faces[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 || string(b) != string(want) {
		t.Fatalf("got %d bytes, file has %d", len(b), len(want))
	}
}

// A lone sanity check that a lookup repeated many times stays stable (every
// Create and Copy result is released).
func TestRepeatedLookupsAreStable(t *testing.T) {
	for i := 0; i < 200; i++ {
		if len(coreTextFaces("Menlo")) == 0 {
			t.Fatal("no faces")
		}
	}
}
