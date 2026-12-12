package idea

import (
	"testing"

	"github.com/btdstudio/daiku/internal/core/errs"
)

func ideaKind(t *testing.T, err error, want string) {
	t.Helper()
	if k, ok := errs.KindOf(err); !ok || k != want {
		t.Errorf("kind = %q, %v (err %v), want %q", k, ok, err, want)
	}
}

func TestIdeaKinds(t *testing.T) {
	root := t.TempDir()
	_, err := Load(root, 9)
	ideaKind(t, err, "IdeaNotFound")
	write(t, root, "ideas/1-a/summary.md", "no frontmatter\n")
	_, err = Load(root, 1)
	ideaKind(t, err, "IdeaNoFrontmatter")
	write(t, root, "ideas/2-a/x.md", "x")
	_, err = Load(root, 2)
	ideaKind(t, err, "IdeaUnreadable")
	write(t, root, "ideas/3-a/summary.md", "x")
	write(t, root, "ideas/3-b/summary.md", "x")
	_, err = Load(root, 3)
	ideaKind(t, err, "IdeaAmbiguous")
}
