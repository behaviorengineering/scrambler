package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/behaviorengineering/scrambler/pkg/scrambler"
)

// project builds the API project from the shared flags and the caller's environment.
func project(cmd *cobra.Command, cfg Config) (scrambler.Project, error) {
	root, err := cmd.Flags().GetString("root")
	if err != nil {
		return scrambler.Project{}, err
	}

	if root == "" {
		root = cfg.Cwd
	}

	if root == "" {
		return scrambler.Project{}, errors.New("no project folder: pass --root")
	}

	keyFile, err := cmd.Flags().GetString("key-file")
	if err != nil {
		return scrambler.Project{}, err
	}

	return scrambler.Project{
		Root: root,
		Keys: scrambler.KeySource{File: keyFile, Getenv: cfg.Getenv, Home: cfg.Home},
	}, nil
}

// stateLabels gives each state a plain-words label for the text report.
var stateLabels = map[string]string{
	"new-local":     "new here",
	"local-edit":    "edited here",
	"new-pulled":    "new in the mirror",
	"pulled-change": "changed in the mirror",
	"removed-here":  "removed here",
	"removed-there": "removed in the mirror",
	"conflict":      "conflict",
}

func writeln(w io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(w, format+"\n", args...)

	return err
}

// writeReport prints the entries and a summary, one labelled field per line.
func writeReport(w io.Writer, r scrambler.Report, dryRun bool) error {
	heading := "Changes"
	if dryRun {
		heading = "Planned changes (dry run, nothing written)"
	}

	if err := writeln(w, "%s", heading); err != nil {
		return err
	}

	if len(r.Entries) == 0 {
		if err := writeln(w, "  none"); err != nil {
			return err
		}
	}

	for _, e := range r.Entries {
		outcome := "left alone"
		if e.Applied && dryRun {
			outcome = "would act"
		} else if e.Applied {
			outcome = "done"
		}

		line := fmt.Sprintf("  %s  %s  (%s)", e.Path, stateLabels[e.State], outcome)
		if e.Detail != "" {
			line += ": " + e.Detail
		}

		if err := writeln(w, "%s", line); err != nil {
			return err
		}
	}

	if err := writeln(w, ""); err != nil {
		return err
	}

	if err := writeln(w, "Summary"); err != nil {
		return err
	}

	for _, f := range []struct {
		label string
		n     int
	}{{"Files:", r.Files}, {"Out of sync:", r.OutOfSync}, {"Conflicts:", r.Conflicts}} {
		if err := writeln(w, "  %-13s %d", f.label, f.n); err != nil {
			return err
		}
	}

	return nil
}
