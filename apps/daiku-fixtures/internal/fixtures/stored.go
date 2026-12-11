package fixtures

import "strings"

// Names of files as fixture data stores them.
//
// Fixture trees (a case's starting folders and expect/, a workspace's tree/ and
// config/) live inside this repo. A .gitignore or .gitattributes among them would
// apply to the repo itself. Fixture data stores them as .gitignore.fixture and
// .gitattributes.fixture, and the runner renames them on the way in and out.

// StoredSuffix is the suffix a git file gets in fixture data.
const StoredSuffix = ".fixture"

// isGitFile reports whether name is a git file that fixture data must not hold under
// its own name.
func isGitFile(name string) bool {
	return name == ".gitignore" || name == ".gitattributes"
}

// realName is the real name of a stored file: .gitignore.fixture is .gitignore.
func realName(stored string) string {
	if real, ok := strings.CutSuffix(stored, StoredSuffix); ok && isGitFile(real) {
		return real
	}
	return stored
}

// storedPath is the stored form of a slash-separated relative path.
func storedPath(rel string) string {
	parts := strings.Split(rel, "/")
	for i, p := range parts {
		if isGitFile(p) {
			parts[i] = p + StoredSuffix
		}
	}
	return strings.Join(parts, "/")
}
