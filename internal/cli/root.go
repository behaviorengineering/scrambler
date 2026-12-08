// Package cli wires the scrambler command tree.
package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

const (
	exitFailure = 1
	exitUsage   = 2
)

// purpose is the one-line description shared by the help text and the guide.
const purpose = "Keeps a project's sensitive files out of git as plaintext"

// Config holds what the command tree needs from its caller.
type Config struct {
	Version string
	Stdout  io.Writer
	Stderr  io.Writer
	// Getenv reads an environment variable. It may be nil, which reads nothing.
	Getenv func(string) string
	// Home is the user's home folder, where keys are stored by default.
	Home string
	// Cwd is the folder commands work in unless --root says otherwise.
	Cwd string
}

// runError marks a failure inside a command, as opposed to a mistake in how the command was called.
type runError struct{ err error }

func (e runError) Error() string { return e.err.Error() }

func (e runError) Unwrap() error { return e.err }

// runE wraps a command body so its failures count as runtime errors.
func runE(fn func(cmd *cobra.Command, args []string) error) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		if err := fn(cmd, args); err != nil {
			return runError{err: err}
		}

		return nil
	}
}

// Execute runs the command tree and returns the process exit code: 0 on
// success, 1 when a command failed and 2 when it was called wrongly.
func Execute(cfg Config, args []string) int {
	if cfg.Stdout == nil || cfg.Stderr == nil {
		return exitFailure
	}

	return execute(newRootCmd(cfg), cfg.Stderr, args)
}

func execute(root *cobra.Command, stderr io.Writer, args []string) int {
	root.SetArgs(args)

	err := root.Execute()
	if err == nil {
		return 0
	}

	var failed runError

	isRuntime := errors.As(err, &failed)

	if werr := writeFailure(stderr, err, !isRuntime); werr != nil {
		return exitFailure
	}

	if isRuntime {
		return exitFailure
	}

	return exitUsage
}

func newRootCmd(cfg Config) *cobra.Command {
	root := &cobra.Command{
		Use:           "scrambler",
		Short:         purpose,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: runE(func(cmd *cobra.Command, _ []string) error {
			return writeGuide(cmd.OutOrStdout(), cfg.Version)
		}),
	}

	root.SetOut(cfg.Stdout)
	root.SetErr(cfg.Stderr)
	root.CompletionOptions.DisableDefaultCmd = true
	root.PersistentFlags().String("root", "", "project folder (default: the current folder)")
	root.PersistentFlags().String("key-file", "", "private key file (default: see the key lookup order in the README)")
	root.AddCommand(
		newVersionCmd(cfg.Version),
		newInitCmd(cfg),
		newEncryptCmd(cfg),
		newDecryptCmd(cfg),
		newSyncCmd(cfg),
		newStatusCmd(cfg),
	)

	return root
}

func writeFailure(w io.Writer, err error, withHint bool) error {
	if _, werr := fmt.Fprintf(w, "scrambler: %v\n", err); werr != nil {
		return werr
	}

	if !withHint {
		return nil
	}

	_, werr := fmt.Fprintln(w, "Run 'scrambler help' for the command list.")

	return werr
}
