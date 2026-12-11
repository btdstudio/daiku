package fixtures

import "testing"

func TestGitFilesRoundTrip(t *testing.T) {
	for _, c := range []struct{ got, want string }{
		{storedPath(".gitignore"), ".gitignore.fixture"},
		{storedPath("a/.gitattributes"), "a/.gitattributes.fixture"},
		{storedPath("a/b.txt"), "a/b.txt"},
		{realName(".gitignore.fixture"), ".gitignore"},
		{realName(".gitattributes.fixture"), ".gitattributes"},
		{realName("x.fixture"), "x.fixture"},
		{realName(".gitignore"), ".gitignore"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}
