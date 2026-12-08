package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/behaviorengineering/scrambler/pkg/scrambler"
)

func newInitCmd(cfg Config) *cobra.Command {
	var opts scrambler.InitOptions

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Set a project up: folders, .gitignore, key and pre-commit hook",
		Long: "Creates pii/ and enc/, ignores pii/ in git, creates the project's key and installs the pre-commit hook.\n" +
			"It is the only command that creates a key, and it never overwrites a key file.",
		Args: cobra.NoArgs,
		RunE: runE(func(cmd *cobra.Command, _ []string) error {
			p, err := project(cmd, cfg)
			if err != nil {
				return err
			}

			res, err := scrambler.Init(cmd.Context(), p, opts)
			if err != nil {
				return err
			}

			return writeInit(cmd, res)
		}),
	}

	addProjectFlags(cmd, false, false)
	cmd.Flags().StringVar(&opts.KeyName, "key-name", "", "name for the new key (default: the project folder's name)")
	cmd.Flags().BoolVar(&opts.NoHook, "no-hook", false, "do not install the pre-commit hook")
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "report what would be created and write nothing")

	return cmd
}

func writeInit(cmd *cobra.Command, res scrambler.InitResult) error {
	w := cmd.OutOrStdout()

	if err := writeln(w, "Setup"); err != nil {
		return err
	}

	lines := []string{fmt.Sprintf("  Key name:     %s", res.KeyName)}

	if res.KeyCreated {
		lines = append(lines, fmt.Sprintf("  Private key:  %s", res.KeyPath))
	}

	lines = append(lines, fmt.Sprintf("  Hook:         %s", hookWord(res.HookInstalled)))

	for _, l := range lines {
		if err := writeln(w, "%s", l); err != nil {
			return err
		}
	}

	for _, n := range res.Notes {
		if err := writeln(w, "  Note:         %s", n); err != nil {
			return err
		}
	}

	return nil
}

func hookWord(installed bool) string {
	if installed {
		return "installed"
	}

	return "not installed"
}
