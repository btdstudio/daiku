package app

import (
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/viewstate"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestWindowOptions(t *testing.T) {
	o := WindowOptions(nil)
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
	if !o.Hidden {
		t.Error("window must start hidden")
	}
	if o.Mac.TitleBar != application.MacTitleBarHidden {
		t.Errorf("title bar = %+v", o.Mac.TitleBar)
	}
	if tab := o.Mac.WebviewPreferences.TabFocusesLinks; !tab.IsSet() || !tab.Get() {
		t.Errorf("tabFocusesLinks = %+v", tab)
	}
}

func TestWindowOptionsSaved(t *testing.T) {
	cases := []struct {
		name string
		in   *viewstate.Size
		w, h int
	}{
		{"saved", &viewstate.Size{Width: 1200.4, Height: 800.6}, 1200, 801},
		{"below minimum", &viewstate.Size{Width: 100, Height: 50}, 720, 480},
		{"zero", &viewstate.Size{}, 1440, 900},
		{"negative", &viewstate.Size{Width: -5, Height: 700}, 1440, 900},
	}
	for _, c := range cases {
		o := WindowOptions(c.in)
		if o.Width != c.w || o.Height != c.h {
			t.Errorf("%s: size = %d x %d, want %d x %d", c.name, o.Width, o.Height, c.w, c.h)
		}
	}
}
