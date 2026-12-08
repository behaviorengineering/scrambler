// Package scrambler is the public API: keep a project's sensitive files out of git as
// plaintext by encrypting them into a committed mirror. The command line is a thin layer over it.
package scrambler

import (
	"context"
	"errors"
	"fmt"

	"filippo.io/age"

	"github.com/behaviorengineering/scrambler/internal/config"
	"github.com/behaviorengineering/scrambler/internal/keys"
	"github.com/behaviorengineering/scrambler/internal/mirror"
)

// KeySource says where to look for the private key. See the README for the lookup order.
type KeySource struct {
	File   string
	Getenv func(string) string
	Home   string
}

// Project is the folder being protected.
type Project struct {
	Root string
	Keys KeySource
}

// Options tune Encrypt, Decrypt and Sync.
type Options struct {
	DryRun bool
	// Prune deletes the matching file on the other side of a removed file.
	Prune bool
	// Force settles a conflict in the direction of the command that was run.
	Force bool
	// Rekey re-encrypts every file under the newest key. Encrypt only.
	Rekey bool
}

// Entry is one path and how it stands.
type Entry struct {
	Path    string `json:"path"`
	State   string `json:"state"`
	Applied bool   `json:"applied"`
	Detail  string `json:"detail,omitempty"`
}

// Report is the result of a command.
type Report struct {
	Entries []Entry `json:"entries"`
	Files   int     `json:"files"`
	// OutOfSync counts the files still out of sync after the command ran.
	OutOfSync int `json:"out_of_sync"`
	Conflicts int `json:"conflicts"`
}

// Status reports how every file stands without changing anything.
func Status(ctx context.Context, p Project) (Report, error) {
	return run(ctx, p, Options{}, mirror.Both, true)
}

// Encrypt writes new and changed plaintext files into the mirror.
func Encrypt(ctx context.Context, p Project, o Options) (Report, error) {
	return run(ctx, p, o, mirror.ToMirror, false)
}

// Decrypt writes new and changed mirror files back into the plaintext folder.
func Decrypt(ctx context.Context, p Project, o Options) (Report, error) {
	o.Rekey = false

	return run(ctx, p, o, mirror.FromMirror, false)
}

// Sync does the safe direction for each file and stops on a file that changed on both sides.
func Sync(ctx context.Context, p Project, o Options) (Report, error) {
	o.Force, o.Rekey = false, false

	return run(ctx, p, o, mirror.Both, false)
}

func run(ctx context.Context, p Project, o Options, dir mirror.Direction, statusOnly bool) (Report, error) {
	if ctx == nil {
		return Report{}, errors.New("a context is required")
	}

	if p.Root == "" {
		return Report{}, errors.New("the project root is required")
	}

	cfg, err := config.Load(p.Root)
	if err != nil {
		return Report{}, err
	}

	recipient, err := age.ParseHybridRecipient(cfg.Newest().Recipient)
	if err != nil {
		return Report{}, fmt.Errorf("the newest public key in %s is not valid: %w", config.FileName, err)
	}

	tree := mirror.Tree{Root: p.Root}
	cr := mirror.Crypto{Recipient: recipient, Identities: lazyIdentities(p.Keys, cfg)}

	plain, enc, err := tree.Scan()
	if err != nil {
		return Report{}, err
	}

	st, err := tree.LoadState()
	if err != nil {
		return Report{}, err
	}

	items := mirror.Plan(plain, enc, st, tree.Hasher(cr))

	if statusOnly {
		return report(plainOutcomes(items)), nil
	}

	outcomes, err := mirror.Apply(ctx, tree, items, plain, enc, st, cr, mirror.Options{
		Direction: dir, DryRun: o.DryRun, Prune: o.Prune, Force: o.Force, Rekey: o.Rekey,
	})
	if err != nil {
		// Keep what was done before the failure, so the next run does not redo it.
		if !o.DryRun {
			if serr := tree.SaveState(st); serr != nil {
				err = errors.Join(err, serr)
			}
		}

		return report(outcomes), err
	}

	if !o.DryRun {
		if err := tree.SaveState(st); err != nil {
			return report(outcomes), err
		}
	}

	return report(outcomes), nil
}

func lazyIdentities(src KeySource, cfg config.Config) func() ([]age.Identity, error) {
	var (
		done bool
		ids  []age.Identity
		err  error
	)

	return func() ([]age.Identity, error) {
		if !done {
			var found keys.Found

			found, err = keys.Find(keys.Lookup{KeyFile: src.File, Getenv: src.Getenv, Home: src.Home}, cfg)
			ids = found.Identities
			done = true
		}

		return ids, err
	}
}

func plainOutcomes(items []mirror.Item) []mirror.Outcome {
	out := make([]mirror.Outcome, len(items))
	for i, it := range items {
		out[i] = mirror.Outcome{Item: it}
	}

	return out
}

func report(outcomes []mirror.Outcome) Report {
	r := Report{Entries: []Entry{}, Files: len(outcomes)}

	for _, o := range outcomes {
		if o.Kind != mirror.Unchanged {
			if !o.Applied {
				r.OutOfSync++
			}

			r.Entries = append(r.Entries, Entry{Path: o.Path, State: string(o.Kind), Applied: o.Applied, Detail: o.Detail})
		}

		if o.Kind == mirror.Conflict && !o.Applied {
			r.Conflicts++
		}
	}

	return r
}
