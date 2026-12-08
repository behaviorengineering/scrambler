package mirror

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"filippo.io/age"
)

type fixture struct {
	t    *testing.T
	tree Tree
	id   *age.HybridIdentity
	cr   Crypto
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}

	return &fixture{
		t:    t,
		tree: Tree{Root: t.TempDir()},
		id:   id,
		cr: Crypto{
			Recipient:  id.Recipient(),
			Identities: func() ([]age.Identity, error) { return []age.Identity{id}, nil },
		},
	}
}

func (f *fixture) write(rel, body string) {
	f.t.Helper()

	p := filepath.Join(f.tree.Root, PIIDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		f.t.Fatal(err)
	}

	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) read(rel string) string {
	f.t.Helper()

	data, err := os.ReadFile(filepath.Join(f.tree.Root, PIIDir, filepath.FromSlash(rel)))
	if err != nil {
		f.t.Fatal(err)
	}

	return string(data)
}

func (f *fixture) run(o Options) []Outcome {
	f.t.Helper()

	plain, enc, err := f.tree.Scan()
	if err != nil {
		f.t.Fatal(err)
	}

	st, err := f.tree.LoadState()
	if err != nil {
		f.t.Fatal(err)
	}

	items := Plan(plain, enc, st, f.tree.Hasher(f.cr))

	out, err := Apply(context.Background(), f.tree, items, plain, enc, st, f.cr, o)
	if err != nil {
		f.t.Fatal(err)
	}

	if !o.DryRun {
		if err := f.tree.SaveState(st); err != nil {
			f.t.Fatal(err)
		}
	}

	return out
}

func TestRoundTrip(t *testing.T) {
	f := newFixture(t)
	f.write("notes/a.md", "secret one")
	f.write("b.txt", "secret two")
	f.run(Options{Direction: Both})

	if _, err := os.Stat(filepath.Join(f.tree.Root, EncDir, "notes", "a.md.age")); err != nil {
		t.Fatalf("encrypted file missing: %v", err)
	}

	enc, err := os.ReadFile(filepath.Join(f.tree.Root, EncDir, "b.txt.age"))
	if err != nil || string(enc) == "secret two" {
		t.Fatalf("enc is plaintext or unreadable: %v", err)
	}

	if err := os.RemoveAll(filepath.Join(f.tree.Root, PIIDir)); err != nil {
		t.Fatal(err)
	}

	f.run(Options{Direction: Both})

	if f.read("notes/a.md") != "secret one" || f.read("b.txt") != "secret two" {
		t.Error("decrypted contents differ from the originals")
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	f := newFixture(t)
	f.write("a.md", "x")

	out := f.run(Options{Direction: Both, DryRun: true})
	if len(out) != 1 || !out[0].Applied {
		t.Fatalf("outcome = %+v, want one planned action", out)
	}

	if _, err := os.Stat(filepath.Join(f.tree.Root, EncDir)); !os.IsNotExist(err) {
		t.Errorf("dry run created enc/: %v", err)
	}
}

func TestSecondSyncChangesNothing(t *testing.T) {
	f := newFixture(t)
	f.write("a.md", "x")
	f.run(Options{Direction: Both})

	for _, o := range f.run(Options{Direction: Both}) {
		if o.Applied || o.Kind != Unchanged {
			t.Errorf("second sync touched %+v", o)
		}
	}
}

func TestConflictStopsThenForceResolves(t *testing.T) {
	f := newFixture(t)
	f.write("a.md", "v1")
	f.run(Options{Direction: Both})

	f.write("a.md", "mine")
	// A pull replaces the encrypted file with another version.
	other := newFixture(t)
	other.cr = f.cr
	other.write("a.md", "theirs")
	other.run(Options{Direction: ToMirror})

	theirs, err := os.ReadFile(filepath.Join(other.tree.Root, EncDir, "a.md.age"))
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(f.tree.Root, EncDir, "a.md.age"), theirs, 0o644); err != nil {
		t.Fatal(err)
	}

	if out := f.run(Options{Direction: Both}); out[0].Kind != Conflict || out[0].Applied {
		t.Fatalf("outcome = %+v, want an unapplied conflict", out[0])
	}

	if f.read("a.md") != "mine" {
		t.Error("a conflict changed the plaintext")
	}

	f.run(Options{Direction: FromMirror, Force: true})

	if f.read("a.md") != "theirs" || f.read("a.md.local") != "mine" {
		t.Errorf("force decrypt: plaintext %q, backup %q", f.read("a.md"), f.read("a.md.local"))
	}
}

func TestRemovedNeedsPrune(t *testing.T) {
	f := newFixture(t)
	f.write("a.md", "x")
	f.run(Options{Direction: Both})

	if err := os.Remove(filepath.Join(f.tree.Root, PIIDir, "a.md")); err != nil {
		t.Fatal(err)
	}

	if out := f.run(Options{Direction: Both}); out[0].Kind != RemovedHere || out[0].Applied {
		t.Fatalf("outcome = %+v, want reported and left alone", out[0])
	}

	f.run(Options{Direction: Both, Prune: true})

	if _, err := os.Stat(filepath.Join(f.tree.Root, EncDir, "a.md.age")); !os.IsNotExist(err) {
		t.Errorf("prune left the encrypted file: %v", err)
	}
}

func TestRekeyReencryptsEverything(t *testing.T) {
	f := newFixture(t)
	f.write("a.md", "x")
	f.run(Options{Direction: Both})

	next, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}

	f.cr = Crypto{Recipient: next.Recipient(), Identities: func() ([]age.Identity, error) { return []age.Identity{next, f.id}, nil }}
	f.run(Options{Direction: ToMirror, Rekey: true})

	sealed, err := os.ReadFile(filepath.Join(f.tree.Root, EncDir, "a.md.age"))
	if err != nil {
		t.Fatal(err)
	}

	if _, err := age.Decrypt(bytesReader(sealed), f.id); err == nil {
		t.Error("the old key still opens a rekeyed file")
	}

	if _, err := age.Decrypt(bytesReader(sealed), next); err != nil {
		t.Errorf("the new key cannot open the rekeyed file: %v", err)
	}
}

func TestSymlinkStopsTheScan(t *testing.T) {
	f := newFixture(t)
	f.write("a.md", "x")

	if err := os.Symlink(filepath.Join(f.tree.Root, PIIDir, "a.md"), filepath.Join(f.tree.Root, PIIDir, "link")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}

	if _, _, err := f.tree.Scan(); err == nil {
		t.Error("scan accepted a symlink")
	}
}

func TestScanSkipsStateAndBackups(t *testing.T) {
	f := newFixture(t)
	f.write("a.md", "x")
	f.write("a.md.local", "old")
	f.write(StateFile, "{}")

	plain, _, err := f.tree.Scan()
	if err != nil {
		t.Fatal(err)
	}

	if len(plain) != 1 {
		t.Errorf("scan saw %v, want only a.md", plain)
	}
}
