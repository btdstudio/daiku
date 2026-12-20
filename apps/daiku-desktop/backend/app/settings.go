package app

import (
	"log"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/native"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/settings"
)

// SettingsLoad reads settings.json from the config dir. It never writes.
func (d *Desktop) SettingsLoad() settings.Loaded {
	return settings.Load(d.settingsDir, d.themes)
}

// FontFaces lists the faces of a font family, or says why it is refused.
func (d *Desktop) FontFaces(family string) ([]native.FaceInfo, error) {
	return native.FontFaces(family)
}

// FontFace is the bytes of one face of a font family.
func (d *Desktop) FontFace(family string, index int) ([]byte, error) {
	return native.FontFace(family, index)
}

// WatchSettings watches settings.json and emits "settings-changed". With no
// config dir it does nothing. A start failure is logged and the app goes on.
func WatchSettings(d *Desktop) {
	if d.settingsDir == "" {
		return
	}
	w, err := settings.Watch(d.settingsDir, func() {
		if d.emit != nil {
			d.emit("settings-changed")
		}
	})
	if err != nil {
		log.Printf("daiku: settings watcher not started: %v", err)
		return
	}
	d.settingsWatch = w
}
