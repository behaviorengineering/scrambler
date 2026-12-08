// Package scrambler is the public API: keep a project's sensitive files out of git as
// plaintext by encrypting them into a committed mirror. The command line is a thin layer over it.
//
// Every function returns an [*Error] on failure. Match its Code with errors.As.
package scrambler

import (
	"context"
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
	// MaxSize is the largest file in bytes that will be mirrored. Zero means 50 MiB.
	MaxSize int64
}

// EncryptOptions tune Encrypt.
type EncryptOptions struct {
	DryRun bool
	// Prune deletes the mirror file when its plaintext was removed.
	Prune bool
	// Force settles a conflict by keeping the plaintext.
	Force bool
	// Rekey re-encrypts every file under the newest key.
	Rekey bool
}

// DecryptOptions tune Decrypt.
type DecryptOptions struct {
	DryRun bool
	// Prune deletes the plaintext when its mirror file was removed.
	Prune bool
	// Force settles a conflict by keeping the mirror version. The old plaintext is saved as NAME.local.
	Force bool
}

// SyncOptions tune Sync.
type SyncOptions struct {
	DryRun bool
	// Prune deletes the matching file on the other side of a removed file.
	Prune bool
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
	// OutOfSync counts the files still out of sync after the command ran. On a dry run
	// nothing changes, so it counts every file the run would have acted on too.
	OutOfSync int `json:"out_of_sync"`
	// Unsafe counts the files a commit could leak or lose: plaintext that is new, edited
	// or removed and not yet in the mirror, and conflicts. Files that only arrived in a pull do not count.
	Unsafe    int `json:"unsafe"`
	Conflicts int `json:"conflicts"`
	// Warnings are advisories, such as a key file other users can read.
	Warnings []string `json:"warnings,omitempty"`
}

// Status reports how every file stands without changing anything.
func Status(ctx context.Context, p Project) (Report, error) {
	const op = "Status"

	s, err := open(ctx, op, p, false)
	if err != nil {
		return Report{}, err
	}

	return s.report(plainOutcomes(s.items), false), nil
}

// Encrypt writes new and changed plaintext files into the mirror.
func Encrypt(ctx context.Context, p Project, o EncryptOptions) (Report, error) {
	return run(ctx, "Encrypt", p, mirror.Options{
		Direction: mirror.ToMirror, DryRun: o.DryRun, Prune: o.Prune, Force: o.Force, Rekey: o.Rekey,
	})
}

// Decrypt writes new and changed mirror files back into the plaintext folder.
func Decrypt(ctx context.Context, p Project, o DecryptOptions) (Report, error) {
	return run(ctx, "Decrypt", p, mirror.Options{
		Direction: mirror.FromMirror, DryRun: o.DryRun, Prune: o.Prune, Force: o.Force,
	})
}

// Sync does the safe direction for each file and stops on a file that changed on both sides.
func Sync(ctx context.Context, p Project, o SyncOptions) (Report, error) {
	return run(ctx, "Sync", p, mirror.Options{Direction: mirror.Both, DryRun: o.DryRun, Prune: o.Prune})
}

// session is a project that has been read and planned, ready to report or apply.
type session struct {
	tree     mirror.Tree
	crypto   mirror.Crypto
	plain    map[string]string
	enc      map[string]string
	state    mirror.State
	items    []mirror.Item
	warnings *[]string
}

// open reads the config, scans both sides and plans. A mutating run first removes stale temp files.
func open(ctx context.Context, op string, p Project, mutating bool) (*session, error) {
	if ctx == nil {
		return nil, invalid(op, "a context is required")
	}

	if p.Root == "" {
		return nil, invalid(op, "the project root is required")
	}

	cfg, err := config.Load(p.Root)
	if err != nil {
		return nil, wrap(op, err)
	}

	recipient, err := age.ParseHybridRecipient(cfg.Newest().Recipient)
	if err != nil {
		return nil, wrap(op, fmt.Errorf("the newest public key in %s is not valid: %w", config.FileName, err))
	}

	warnings := new([]string)
	tree := mirror.Tree{Root: p.Root, MaxSize: p.MaxSize}
	cr := mirror.Crypto{Recipient: recipient, Identities: lazyIdentities(p.Keys, cfg, warnings)}

	if mutating {
		if err := tree.CleanTemp(); err != nil {
			return nil, wrap(op, err)
		}
	}

	plain, enc, err := tree.Scan()
	if err != nil {
		return nil, wrap(op, err)
	}

	st, err := tree.LoadState()
	if err != nil {
		return nil, wrap(op, err)
	}

	return &session{
		tree: tree, crypto: cr, plain: plain, enc: enc, state: st, warnings: warnings,
		items: mirror.Plan(plain, enc, st, tree.Hasher(cr)),
	}, nil
}

func run(ctx context.Context, op string, p Project, o mirror.Options) (Report, error) {
	s, err := open(ctx, op, p, !o.DryRun)
	if err != nil {
		return Report{}, err
	}

	outcomes, runErr := mirror.Job{
		Tree: s.tree, Items: s.items, State: s.state, Crypto: s.crypto, Options: o, Plain: s.plain, Enc: s.enc,
	}.Run(ctx)

	// Keep what was done even when the run failed, so the next run does not redo it.
	if !o.DryRun {
		if saveErr := s.tree.SaveState(s.state); saveErr != nil && runErr == nil {
			runErr = saveErr
		}
	}

	return s.report(outcomes, o.DryRun), wrap(op, runErr)
}

func lazyIdentities(src KeySource, cfg config.Config, warnings *[]string) func() ([]age.Identity, error) {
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
			*warnings = append(*warnings, found.Warnings...)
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

// unsafeKinds are the states in which a commit could leak plaintext or lose an edit.
func unsafeKind(k mirror.Kind) bool {
	switch k {
	case mirror.NewLocal, mirror.LocalEdit, mirror.RemovedHere, mirror.Conflict:
		return true
	case mirror.Unchanged, mirror.NewPulled, mirror.PulledChange, mirror.RemovedThere:
		return false
	}

	return false
}

func (s *session) report(outcomes []mirror.Outcome, dryRun bool) Report {
	r := Report{Entries: []Entry{}, Files: len(outcomes), Warnings: *s.warnings}

	for _, o := range outcomes {
		if o.Kind == mirror.Unchanged {
			continue
		}

		r.Entries = append(r.Entries, Entry{Path: o.Path, State: string(o.Kind), Applied: o.Applied, Detail: o.Detail})

		if o.Applied && !dryRun {
			continue
		}

		r.OutOfSync++

		if unsafeKind(o.Kind) {
			r.Unsafe++
		}

		if o.Kind == mirror.Conflict && !o.Applied {
			r.Conflicts++
		}
	}

	return r
}
