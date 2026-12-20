//go:build !darwin

package native

// Other systems show installed fonts to the page by name, so there is nothing
// to load.
func init() {
	lister = func(string) []found { return nil }
}
