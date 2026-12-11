package fixtures

import "testing"

func TestFilePathsStayInside(t *testing.T) {
	for _, ok := range []string{"a", "a/b.json", "config/daiku/settings.json", ".daiku/x"} {
		if err := relativePath(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "/etc/x", "../x", "a/../../x", "a//b", "./a", `a\b`, "C:/x"} {
		if relativePath(bad) == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}
