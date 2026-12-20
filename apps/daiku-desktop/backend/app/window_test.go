package app

import "testing"

func TestWindowOptions(t *testing.T) {
	o := WindowOptions()
	if o.Title != "daiku" {
		t.Errorf("title = %q", o.Title)
	}
	if o.Width != 1440 || o.Height != 900 {
		t.Errorf("size = %d x %d", o.Width, o.Height)
	}
	if o.MinWidth != 720 || o.MinHeight != 480 {
		t.Errorf("min size = %d x %d", o.MinWidth, o.MinHeight)
	}
	if o.URL != "/" {
		t.Errorf("url = %q", o.URL)
	}
}
