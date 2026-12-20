//go:build !darwin

package native

import "testing"

func TestFontFacesIsEmptyOffMacOS(t *testing.T) {
	got, err := FontFaces("Menlo")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("want an empty non-nil list, got %#v", got)
	}
}
