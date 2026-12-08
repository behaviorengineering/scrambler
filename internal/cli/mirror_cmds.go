package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/behaviorengineering/scrambler/pkg/scrambler"
)

type operation func(ctx context.Context, p scrambler.Project, o scrambler.Options) (scrambler.Report, error)

// newMirrorCmd builds a command that changes files. Each takes --dry-run and the flags in extra.
func newMirrorCmd(cfg Config, use, short, long string, op operation, extra func(*cobra.Command, *scrambler.Options)) *cobra.Command {
	var opts scrambler.Options

	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Long:  long,
		Args:  cobra.NoArgs,
		RunE: runE(func(cmd *cobra.Command, _ []string) error {
			p, err := project(cmd, cfg)
			if err != nil {
				return err
			}

			report, err := op(cmd.Context(), p, opts)
			if err != nil {
				// A report with nothing in it would only mislead next to the failure.
				if len(report.Entries) > 0 {
					if werr := writeReport(cmd.OutOrStdout(), report, opts.DryRun); werr != nil {
						return errors.Join(err, werr)
					}
				}

				return err
			}

			if werr := writeReport(cmd.OutOrStdout(), report, opts.DryRun); werr != nil {
				return werr
			}

			if report.Conflicts > 0 {
				return fmt.Errorf("%d conflict(s) need a decision; resolve each with --force in the direction you want", report.Conflicts)
			}

			return nil
		}),
	}

	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, "report what would change and write nothing")

	if extra != nil {
		extra(cmd, &opts)
	}

	return cmd
}

func newEncryptCmd(cfg Config) *cobra.Command {
	return newMirrorCmd(cfg, "encrypt", "Write new and changed files from pii/ into enc/",
		"Writes plaintext into the encrypted mirror. It only ever writes enc/ and needs no private key.",
		scrambler.Encrypt, func(cmd *cobra.Command, o *scrambler.Options) {
			cmd.Flags().BoolVar(&o.Prune, "prune", false, "delete the mirror file when its plaintext was removed")
			cmd.Flags().BoolVar(&o.Force, "force", false, "settle a conflict by keeping the plaintext")
			cmd.Flags().BoolVar(&o.Rekey, "rekey", false, "re-encrypt every file under the newest key (use after a key leak)")
		})
}

func newDecryptCmd(cfg Config) *cobra.Command {
	return newMirrorCmd(cfg, "decrypt", "Write new and changed files from enc/ back into pii/",
		"Writes the encrypted mirror back into plaintext. It only ever writes pii/ and needs the private key.",
		scrambler.Decrypt, func(cmd *cobra.Command, o *scrambler.Options) {
			cmd.Flags().BoolVar(&o.Prune, "prune", false, "delete the plaintext when its mirror file was removed")
			cmd.Flags().BoolVar(&o.Force, "force", false, "settle a conflict by keeping the mirror version (the plaintext is saved as NAME.local)")
		})
}

func newSyncCmd(cfg Config) *cobra.Command {
	return newMirrorCmd(cfg, "sync", "Bring pii/ and enc/ up to date (the daily command)",
		"Does the safe direction for each file and stops on a file that changed on both sides.",
		scrambler.Sync, func(cmd *cobra.Command, o *scrambler.Options) {
			cmd.Flags().BoolVar(&o.Prune, "prune", false, "delete the matching file on the other side of a removed file")
		})
}

func newStatusCmd(cfg Config) *cobra.Command {
	var check, asJSON bool

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show which files are out of sync",
		Long:  "Lists the files out of sync, one per line. It exits 0 unless --check is set.",
		Args:  cobra.NoArgs,
		RunE: runE(func(cmd *cobra.Command, _ []string) error {
			p, err := project(cmd, cfg)
			if err != nil {
				return err
			}

			report, err := scrambler.Status(cmd.Context(), p)
			if err != nil {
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

			if check && report.OutOfSync > 0 {
				return fmt.Errorf("%d file(s) out of sync", report.OutOfSync)
			}

			return nil
		}),
	}

	cmd.Flags().BoolVar(&check, "check", false, "exit 1 when anything is out of sync")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the report as JSON")

	return cmd
}
