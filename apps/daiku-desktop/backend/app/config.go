package app

import "github.com/btdstudio/daiku/apps/daiku-desktop/backend/settings"

// Config is what main hands to the app package.
type Config struct {
	// Themes is the embedded themes.json.
	Themes []byte
	// Dir is the app config dir, or "" when it is unknown.
	Dir string
}

// SetConfig stores the config dir and the theme names. It panics when the
// embedded themes do not parse, because that file is ours.
func SetConfig(d *Desktop, c Config) {
	names, err := settings.ParseThemes(c.Themes)
	if err != nil {
		panic("themes.json: " + err.Error())
	}
	d.themes = names
	d.settingsDir = c.Dir
}
