package fixtures

import (
	"slices"
	"strings"
	"testing"
)

func tree(entries ...[2]string) ([]string, map[string][]byte) {
	var manifest []string
	files := map[string][]byte{}
	for _, e := range entries {
		manifest = append(manifest, e[0])
		if path, ok := strings.CutPrefix(e[0], "f "); ok {
			files[path] = []byte(e[1])
		}
	}
	return manifest, files
}

func TestChangesCoverAddRemoveEditAndKind(t *testing.T) {
	m, f := tree(
		[2]string{"f same.txt", "s"},
		[2]string{"f edit.txt", "old"},
		[2]string{"f gone.txt", "g"},
		[2]string{"f retype", "was a file"},
		[2]string{"l link -> same.txt", ""},
		[2]string{"d keep", ""},
	)
	start := snapshot{manifest: m, files: f}
	m, f = tree(
		[2]string{"f same.txt", "s"},
		[2]string{"f edit.txt", "new"},
		[2]string{"d retype", ""},
		[2]string{"f retype/x", "x"},
		[2]string{"l link -> edit.txt", ""},
		[2]string{"d keep", ""},
		[2]string{"f added.txt", "a"},
	)
	want := []string{
		"+ f added.txt",
		"~ f edit.txt",
		"- f gone.txt",
		"~ l link -> edit.txt",
		"- f retype",
		"+ d retype",
		"+ f retype/x",
	}
	if got := changes(start, m, f); !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if got := changes(start, start.manifest, start.files); len(got) != 0 {
		t.Errorf("same tree: %q", got)
	}
}
