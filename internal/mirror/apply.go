package mirror

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"filippo.io/age"
)

// Direction limits which way an operation writes.
type Direction int

// The three directions: both for sync, one each for encrypt and decrypt.
const (
	Both Direction = iota
	ToMirror
	FromMirror
)

// Options tune a job.
type Options struct {
	Direction Direction
	DryRun    bool
	Prune     bool
	Force     bool
	Rekey     bool
}

// Crypto holds what encrypting and decrypting need. Identities is read only when a decrypt happens.
type Crypto struct {
	Recipient  age.Recipient
	Identities func() ([]age.Identity, error)
}

// Outcome is an item and whether the job acted on it.
type Outcome struct {
	Item
	Applied bool
}

// Job carries out a plan for the chosen direction, updating State as it goes.
// With Options.DryRun it changes nothing and reports what it would do.
type Job struct {
	Tree    Tree
	Items   []Item
	State   State
	Crypto  Crypto
	Options Options
	// Plain and Enc are the hashes the plan was made from. They are read only.
	Plain map[string]string
	Enc   map[string]string
}

// Run applies every item and returns what happened to each.
func (j Job) Run(ctx context.Context) ([]Outcome, error) {
	out := make([]Outcome, 0, len(j.Items))

	for _, it := range j.Items {
		if err := ctx.Err(); err != nil {
			return out, err
		}

		applied, err := j.applyOne(it)
		if err != nil {
			return out, fmt.Errorf("%s: %w", it.Path, err)
		}

		out = append(out, Outcome{Item: it, Applied: applied})
	}

	return out, nil
}

func (j Job) applyOne(it Item) (bool, error) {
	toMirror := j.Options.Direction != FromMirror
	fromMirror := j.Options.Direction != ToMirror
	prune := j.Options.Prune

	switch it.Kind {
	case Unchanged:
		return j.unchanged(it, toMirror)
	case NewLocal, LocalEdit:
		return j.do(toMirror, func() error { return j.Tree.encrypt(it.Path, j.Crypto, j.State) })
	case NewPulled, PulledChange:
		return j.do(fromMirror, func() error { return j.Tree.decrypt(it.Path, j.Crypto, j.State, false) })
	case Conflict:
		return j.conflict(it)
	case RemovedHere:
		return j.do(prune && toMirror, func() error { return remove(j.Tree.encPath(it.Path), it.Path, j.State) })
	case RemovedThere:
		return j.do(prune && fromMirror, func() error { return remove(j.Tree.piiPath(it.Path), it.Path, j.State) })
	}

	return false, nil
}

// unchanged records the matching hashes, or re-encrypts the file when rekeying.
func (j Job) unchanged(it Item, toMirror bool) (bool, error) {
	if j.Options.Rekey && toMirror {
		return j.do(true, func() error { return j.Tree.encrypt(it.Path, j.Crypto, j.State) })
	}

	if !j.Options.DryRun {
		j.State[it.Path] = Entry{Plain: j.Plain[it.Path], Enc: j.Enc[it.Path]}
	}

	return false, nil
}

// conflict settles a conflict only when --force names a direction.
func (j Job) conflict(it Item) (bool, error) {
	if !j.Options.Force {
		return false, nil
	}

	switch j.Options.Direction {
	case ToMirror:
		return j.do(true, func() error { return j.Tree.encrypt(it.Path, j.Crypto, j.State) })
	case FromMirror:
		return j.do(true, func() error { return j.Tree.decrypt(it.Path, j.Crypto, j.State, true) })
	case Both:
		return false, nil
	}

	return false, nil
}

func (j Job) do(allowed bool, fn func() error) (bool, error) {
	if !allowed {
		return false, nil
	}

	if j.Options.DryRun {
		return true, nil
	}

	return true, fn()
}

func remove(path, rel string, st State) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	delete(st, rel)

	return nil
}

func (t Tree) encrypt(rel string, cr Crypto, st State) error {
	data, err := os.ReadFile(t.piiPath(rel))
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("the plaintext file is missing; use decrypt --force to keep the mirror version, or --prune to remove the mirror file")
	}

	if err != nil {
		return err
	}

	var buf bytes.Buffer

	w, err := age.Encrypt(&buf, cr.Recipient)
	if err != nil {
		return fmt.Errorf("encrypt: %w", err)
	}

	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("encrypt: %w", err)
	}

	if err := w.Close(); err != nil {
		return fmt.Errorf("encrypt: %w", err)
	}

	if err := writeAtomic(t.encPath(rel), buf.Bytes(), 0o644); err != nil {
		return err
	}

	st[rel] = Entry{Plain: hash(data), Enc: hash(buf.Bytes())}

	return nil
}

func (t Tree) decryptBytes(rel string, cr Crypto) (plain, sealed []byte, err error) {
	sealed, err = os.ReadFile(t.encPath(rel))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, errors.New("the mirror file is missing; use encrypt --force to keep the plaintext, or --prune to remove it")
	}

	if err != nil {
		return nil, nil, err
	}

	ids, err := cr.Identities()
	if err != nil {
		return nil, nil, err
	}

	r, err := age.Decrypt(bytes.NewReader(sealed), ids...)
	if err != nil {
		return nil, nil, fmt.Errorf("decrypt: %w", err)
	}

	limit := t.limit()

	plain, err = io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, nil, fmt.Errorf("decrypt: %w", err)
	}

	if int64(len(plain)) > limit {
		return nil, nil, fmt.Errorf("%w: %s decrypts to more than %d bytes; raise the limit with --max-size", ErrTooLarge, rel, limit)
	}

	return plain, sealed, nil
}

func (t Tree) decrypt(rel string, cr Crypto, st State, backup bool) error {
	plain, sealed, err := t.decryptBytes(rel, cr)
	if err != nil {
		return err
	}

	if backup {
		if old, rerr := os.ReadFile(t.piiPath(rel)); rerr == nil {
			if err := writeAtomic(t.piiPath(rel)+LocalExt, old, 0o600); err != nil {
				return err
			}
		}
	}

	if err := writeAtomic(t.piiPath(rel), plain, 0o600); err != nil {
		return err
	}

	st[rel] = Entry{Plain: hash(plain), Enc: hash(sealed)}

	return nil
}

// Hasher returns a PlainHasher that decrypts with cr.
func (t Tree) Hasher(cr Crypto) PlainHasher {
	return func(rel string) (string, error) {
		plain, _, err := t.decryptBytes(rel, cr)
		if err != nil {
			return "", err
		}

		return hash(plain), nil
	}
}
