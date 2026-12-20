package app

// Config is what main hands to the app package.
type Config struct {
	// Themes is the embedded themes.json, kept for the settings story.
	Themes []byte
}
