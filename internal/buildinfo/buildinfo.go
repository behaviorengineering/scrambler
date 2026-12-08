// Package buildinfo holds values stamped into the binary at build time.
package buildinfo

import (
	"runtime/debug"
	"strings"
)

// Version is the release version. `task build` and release builds override it with -ldflags.
// `go install` does not apply those flags, so callers read it through [Resolved].
var Version = "dev"

// Resolved returns the stamped version, or the module version recorded by `go install`, or "dev".
func Resolved() string {
	moduleVersion := ""
	if info, ok := debug.ReadBuildInfo(); ok {
		moduleVersion = info.Main.Version
	}

	return resolve(Version, moduleVersion)
}

func resolve(stamped, moduleVersion string) string {
	if v := strings.TrimSpace(stamped); v != "" && v != "dev" {
		return v
	}

	if v := strings.TrimSpace(moduleVersion); v != "" && v != "(devel)" {
		return v
	}

	return "dev"
}
