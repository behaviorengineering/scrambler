// Command scrambler keeps a project's sensitive files out of git as plaintext.
package main

import (
	"os"

	"github.com/behaviorengineering/scrambler/internal/buildinfo"
	"github.com/behaviorengineering/scrambler/internal/cli"
)

func main() {
	home, _ := os.UserHomeDir()
	cwd, _ := os.Getwd()

	os.Exit(cli.Execute(cli.Config{
		Version: buildinfo.Resolved(),
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Getenv:  os.Getenv,
		Home:    home,
		Cwd:     cwd,
	}, os.Args[1:]))
}
