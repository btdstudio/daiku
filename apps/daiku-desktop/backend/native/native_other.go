//go:build !darwin

package native

import (
	"net/url"
	"unsafe"
)

// InstallNavGuard is a no-op off macOS. It returns nil.
func InstallNavGuard(win unsafe.Pointer, allow func(*url.URL) bool, refused func(string)) error {
	return nil
}

// InsetTrafficLights is a no-op off macOS.
func InsetTrafficLights(win unsafe.Pointer, x, y float64) {}

// KeepTrafficLights is a no-op off macOS.
func KeepTrafficLights(win unsafe.Pointer, x, y float64) {}
