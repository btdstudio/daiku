// Package cleanenv hides the developer's own daiku and git settings from a test
// binary and the processes it starts. Test code imports it for that effect.
package cleanenv

import (
	"os"
	"path/filepath"
)

func init() {
	for name, value := range map[string]string{
		// No settings are ever written here. The path is fixed, because a random one
		// could leave a folder behind on each run.
		"XDG_CONFIG_HOME":     filepath.Join(os.TempDir(), "daiku-tests-no-settings"),
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_NOSYSTEM": "1",
	} {
		if err := os.Setenv(name, value); err != nil {
			panic(err)
		}
	}
}
