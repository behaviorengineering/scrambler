package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/behaviorengineering/scrambler/pkg/scrambler"
)

type operation func(ctx context.Context, p scrambler.Project) (scrambler.Report, error)

// runMirror runs a command that changes files and prints what happened. A failure prints
// the report only when it holds something, because an empty summary next to an error misleads.
func runMirror(cmd *cobra.Command, cfg Config, dryRun bool, op operation) error {
	p, err := project(cmd, cfg)
	if err != nil {
		return err
	}

	report, err := op(cmd.Context(), p)
	if werr := writeWarnings(cmd.ErrOrStderr(), report.Warnings); werr != nil {
		return errors.Join(err, werr)
	}

	if err != nil {
		if len(report.Entries) > 0 {
			if werr := writeReport(cmd.OutOrStdout(), report, dryRun); werr != nil {
				return errors.Join(err, werr)
			}
		}

		return err
	}

	if werr := writeReport(cmd.OutOrStdout(), report, dryRun); werr != nil {
		return werr
	}

	if report.Conflicts > 0 {
		return fmt.Errorf("%d conflict(s) need a decision; resolve each with --force in the direction you want", report.Conflicts)
	}

	return nil
}

func newEncryptCmd(cfg Config) *cobra.Command {
	var o scrambler.EncryptOptions

	cmd := &cobra.Command{
		Use:   "encrypt",
		Short: "Write new and changed files from pii/ into enc/",
		Long:  "Writes plaintext into the encrypted mirror. It only ever writes enc/ and needs no private key.",
		Args:  cobra.NoArgs,
		RunE: runE(func(cmd *cobra.Command, _ []string) error {
			return runMirror(cmd, cfg, o.DryRun, func(ctx context.Context, p scrambler.Project) (scrambler.Report, error) {
				return scrambler.Encrypt(ctx, p, o)
			})
		}),
	}

	addProjectFlags(cmd, true, true)
	cmd.Flags().BoolVar(&o.DryRun, "dry-run", false, "report what would change and write nothing")
	cmd.Flags().BoolVar(&o.Prune, "prune", false, "delete the mirror file when its plaintext was removed")
	cmd.Flags().BoolVar(&o.Force, "force", false, "settle a conflict by keeping the plaintext")
	cmd.Flags().BoolVar(&o.Rekey, "rekey", false, "re-encrypt every file under the newest key (use after a key leak)")

	return cmd
}

func newDecryptCmd(cfg Config) *cobra.Command {
	var o scrambler.DecryptOptions

	cmd := &cobra.Command{
		Use:   "decrypt",
		Short: "Write new and changed files from enc/ back into pii/",
		Long:  "Writes the encrypted mirror back into plaintext. It only ever writes pii/ and needs the private key.",
		Args:  cobra.NoArgs,
		RunE: runE(func(cmd *cobra.Command, _ []string) error {
			return runMirror(cmd, cfg, o.DryRun, func(ctx context.Context, p scrambler.Project) (scrambler.Report, error) {
				return scrambler.Decrypt(ctx, p, o)
			})
		}),
	}

	addProjectFlags(cmd, true, true)
	cmd.Flags().BoolVar(&o.DryRun, "dry-run", false, "report what would change and write nothing")
	cmd.Flags().BoolVar(&o.Prune, "prune", false, "delete the plaintext when its mirror file was removed")
	cmd.Flags().BoolVar(&o.Force, "force", false, "settle a conflict by keeping the mirror version (the plaintext is saved as NAME.local)")

	return cmd
}

func newSyncCmd(cfg Config) *cobra.Command {
	var o scrambler.SyncOptions

	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Bring pii/ and enc/ up to date (the daily command)",
		Long:  "Does the safe direction for each file and stops on a file that changed on both sides.",
		Args:  cobra.NoArgs,
		RunE: runE(func(cmd *cobra.Command, _ []string) error {
			return runMirror(cmd, cfg, o.DryRun, func(ctx context.Context, p scrambler.Project) (scrambler.Report, error) {
				return scrambler.Sync(ctx, p, o)
			})
		}),
	}

	addProjectFlags(cmd, true, true)
	cmd.Flags().BoolVar(&o.DryRun, "dry-run", false, "report what would change and write nothing")
	cmd.Flags().BoolVar(&o.Prune, "prune", false, "delete the matching file on the other side of a removed file")

	return cmd
}

func newStatusCmd(cfg Config) *cobra.Command {
	var check, checkCommit, asJSON bool

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show which files are out of sync",
		Long: "Lists the files out of sync, one per line. It exits 0 unless a check flag is set.\n" +
			"--check exits 1 when anything is out of sync (for CI).\n" +
			"--check-commit exits 1 only when a commit could leak or lose a file (for the pre-commit hook).",
		Args: cobra.NoArgs,
		RunE: runE(func(cmd *cobra.Command, _ []string) error {
			p, err := project(cmd, cfg)
			if err != nil {
				return err
			}

			report, err := scrambler.Status(cmd.Context(), p)
			if err != nil {
				return err
			}

			if err := writeWarnings(cmd.ErrOrStderr(), report.Warnings); err != nil {
				return err
			}

			if asJSON {
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")

				if err := enc.Encode(report); err != nil {
					return err
				}
			} else if err := writeReport(cmd.OutOrStdout(), report, false); err != nil {
				return err
			}

			switch {
			case check && report.OutOfSync > 0:
				return fmt.Errorf("%d file(s) out of sync", report.OutOfSync)
			case checkCommit && report.Unsafe > 0:
				return fmt.Errorf("%d file(s) could be leaked or lost by a commit", report.Unsafe)
			}

			return nil
		}),
	}

	addProjectFlags(cmd, true, true)
	cmd.Flags().BoolVar(&check, "check", false, "exit 1 when anything is out of sync")
	cmd.Flags().BoolVar(&checkCommit, "check-commit", false, "exit 1 only when a commit could leak or lose a file")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the report as JSON")

	return cmd
}
