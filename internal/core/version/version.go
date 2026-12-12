// Package version reports the running binary's version.
package version

import "runtime/debug"

// Version is set by goreleaser ldflags (with a leading "v"); empty in local builds.
var Version string

// String returns the version with a leading "v" (e.g. "v0.2.0"). A stamped
// release returns Version. A binary installed via `go install pkg@version`
// reports the main module's version from build info (the git tag). Local
// `go build`/`go run` builds report "dev".
func String() string {
	if Version != "" {
		return Version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	return fromBuildInfo(info)
}

// fromBuildInfo extracts the version from module build info, returning "dev"
// for non-module or devel builds.
func fromBuildInfo(info *debug.BuildInfo) string {
	if info == nil {
		return "dev"
	}
	v := info.Main.Version
	if v == "" || v == "(devel)" {
		return "dev"
	}
	return v
}
