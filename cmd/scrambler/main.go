// Command scrambler keeps a project's sensitive files out of git as plaintext.
package main

import (
	"os"

	"github.com/behaviorengineering/scrambler/internal/buildinfo"
	"github.com/behaviorengineering/scrambler/internal/cli"
)

func main() {
	// A missing home or working folder is not fatal: version and help do not need either.
	// The commands that do need one say so when they run.
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}

	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}

	os.Exit(cli.Execute(cli.Config{
		Version: buildinfo.Resolved(),
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Getenv:  os.Getenv,
		Home:    home,
		Cwd:     cwd,
	}, os.Args[1:]))
}
