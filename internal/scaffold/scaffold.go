// Package scaffold embeds the workspace scaffold so the daiku binary is
// self-contained: no source checkout is needed at runtime. `daiku init` copies
// the root tree out, a room's tree is copied the first time the room is used,
// and `daiku update` refreshes managed files against them.
//
// The files live in files/, which the Rust CLI also embeds (include_dir!).
//
// `all:` includes dot-files (.gitignore, .gitkeep), which a plain go:embed
// pattern would silently ignore.
package scaffold

import (
	"embed"
	"io/fs"
)

//go:embed all:files
var files embed.FS

// FS is the whole embedded scaffold: root/, plan/, build/, estimates/ and agents/.
var FS = mustSub(files, "files")

// RootFS is the tree `daiku init` writes at the workspace root.
var RootFS = mustSub(FS, "root")

// PlanFS is the plan room's tree, written under plan/ the first time it's used.
var PlanFS = mustSub(FS, "plan")

// BuildFS is the build room's tree, written under build/ the first time it's used.
var BuildFS = mustSub(FS, "build")

// EstimatesFS is the estimates room's tree, written under estimates/ the first
// time it's used.
var EstimatesFS = mustSub(FS, "estimates")

// AgentsFS holds the AGENTS.md fragments: root.md, and one <room>.md per room.
// They're assembled, never copied out as they are.
var AgentsFS = mustSub(FS, "agents")

func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
