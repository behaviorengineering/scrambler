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

// Options tune an apply.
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

// Outcome is an item and whether the apply acted on it.
type Outcome struct {
	Item
	Applied bool
}

// Apply carries out the plan for the chosen direction, updating st as it goes.
// With DryRun it changes nothing and reports what it would do.
func Apply(ctx context.Context, t Tree, items []Item, plain, enc map[string]string, st State, cr Crypto, o Options) ([]Outcome, error) {
	out := make([]Outcome, 0, len(items))

	for _, it := range items {
		if err := ctx.Err(); err != nil {
			return out, err
		}

		applied, err := applyOne(t, it, plain, enc, st, cr, o)
		if err != nil {
			return out, fmt.Errorf("%s: %w", it.Path, err)
		}

		out = append(out, Outcome{Item: it, Applied: applied})
	}

	return out, nil
}

func applyOne(t Tree, it Item, plain, enc map[string]string, st State, cr Crypto, o Options) (bool, error) {
	toMirror := o.Direction != FromMirror
	fromMirror := o.Direction != ToMirror

	switch it.Kind {
	case Unchanged:
		if o.Rekey && toMirror && !o.DryRun {
			return true, t.encrypt(it.Path, cr, st)
		}

		if o.Rekey && toMirror {
			return true, nil
		}

		if !o.DryRun {
			st[it.Path] = Entry{Plain: plain[it.Path], Enc: enc[it.Path]}
		}

		return false, nil
	case NewLocal, LocalEdit:
		return do(toMirror, o.DryRun, func() error { return t.encrypt(it.Path, cr, st) })
	case NewPulled, PulledChange:
		return do(fromMirror, o.DryRun, func() error { return t.decrypt(it.Path, cr, st, false) })
	case Conflict:
		switch {
		case !o.Force:
			return false, nil
		case o.Direction == ToMirror:
			return do(true, o.DryRun, func() error { return t.encrypt(it.Path, cr, st) })
		case o.Direction == FromMirror:
			return do(true, o.DryRun, func() error { return t.decrypt(it.Path, cr, st, true) })
		default:
			return false, nil
		}
	case RemovedHere:
		return do(o.Prune && toMirror, o.DryRun, func() error { return remove(t.encPath(it.Path), it.Path, st) })
	case RemovedThere:
		return do(o.Prune && fromMirror, o.DryRun, func() error { return remove(t.piiPath(it.Path), it.Path, st) })
	}

	return false, nil
}

func do(allowed, dryRun bool, fn func() error) (bool, error) {
	if !allowed {
		return false, nil
	}

	if dryRun {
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

	plain, err = io.ReadAll(r)
	if err != nil {
		return nil, nil, fmt.Errorf("decrypt: %w", err)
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
