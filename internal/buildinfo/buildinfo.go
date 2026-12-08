// Package buildinfo holds values stamped into the binary at build time.
package buildinfo

// Version is the release version. `task build` and release builds override it with -ldflags.
var Version = "dev"
