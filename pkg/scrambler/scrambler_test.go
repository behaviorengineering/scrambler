package scrambler

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/behaviorengineering/scrambler/internal/config"
	"github.com/behaviorengineering/scrambler/internal/keys"
)

func setup(t *testing.T) (Project, string) {
	t.Helper()

	home := t.TempDir()
	root := filepath.Join(t.TempDir(), "demo")

	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}

	p := Project{Root: root, Keys: KeySource{Home: home}}

	if _, err := Init(context.Background(), p, InitOptions{NoHook: true}); err != nil {
		t.Fatal(err)
	}

	return p, home
}

func put(t *testing.T, root, rel, body string) {
	t.Helper()

	path := filepath.Join(root, "pii", filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestInitCreatesKeyFoldersAndIgnore(t *testing.T) {
	p, home := setup(t)

	cfg, err := config.Load(p.Root)
	if err != nil || cfg.Newest().Name != "demo" {
		t.Fatalf("config = %+v, %v; want key named after the folder", cfg, err)
	}

	info, err := os.Stat(keys.DefaultPath(home, "demo"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v, %v; want owner-only", info, err)
	}

	ignore, err := os.ReadFile(filepath.Join(p.Root, ".gitignore"))
	if err != nil || !strings.Contains(string(ignore), "pii/") {
		t.Errorf(".gitignore = %q, %v; want pii/", ignore, err)
	}

	again, err := Init(context.Background(), p, InitOptions{NoHook: true})
	if err != nil || again.KeyCreated {
		t.Errorf("second init = %+v, %v; want no new key", again, err)
	}
}

func TestInitDryRunWritesNothing(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()

	res, err := Init(context.Background(), Project{Root: root, Keys: KeySource{Home: home}}, InitOptions{DryRun: true})
	if err != nil || !res.KeyCreated {
		t.Fatalf("Init = %+v, %v", res, err)
	}

	for _, p := range []string{filepath.Join(root, config.FileName), filepath.Join(root, "pii"), res.KeyPath} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("dry run created %s", p)
		}
	}
}

func TestInitRefusesToOverwriteAKey(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(t.TempDir(), "demo")

	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := keys.Write(keys.DefaultPath(home, "demo"), "AGE-SECRET-KEY-1"); err != nil {
		t.Fatal(err)
	}

	if _, err := Init(context.Background(), Project{Root: root, Keys: KeySource{Home: home}}, InitOptions{}); err == nil {
		t.Error("init overwrote or ignored an existing key file")
	}
}

func TestInitInstallsHookInGitRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	root := filepath.Join(t.TempDir(), "demo")
	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}

	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil { //nolint:gosec // fixed arguments in a test.
		t.Fatalf("git init: %v\n%s", err, out)
	}

	res, err := Init(context.Background(), Project{Root: root, Keys: KeySource{Home: t.TempDir()}}, InitOptions{})
	if err != nil || !res.HookInstalled {
		t.Fatalf("Init = %+v, %v; want the hook installed", res, err)
	}
}

func TestSyncThenFreshCloneDecrypts(t *testing.T) {
	ctx := context.Background()
	p, home := setup(t)
	put(t, p.Root, "notes/a.md", "secret")

	rep, err := Sync(ctx, p, Options{})
	if err != nil || rep.OutOfSync != 0 || len(rep.Entries) != 1 || !rep.Entries[0].Applied {
		t.Fatalf("Sync = %+v, %v", rep, err)
	}

	// A fresh clone has the encrypted mirror and the config, but no plaintext and no state.
	clone := filepath.Join(t.TempDir(), "demo")
	for _, f := range []string{config.FileName, "enc/notes/a.md.age"} {
		data, rerr := os.ReadFile(filepath.Join(p.Root, f))
		if rerr != nil {
			t.Fatal(rerr)
		}

		if err := os.MkdirAll(filepath.Dir(filepath.Join(clone, f)), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(clone, f), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	priv, err := os.ReadFile(keys.DefaultPath(home, "demo"))
	if err != nil {
		t.Fatal(err)
	}

	env := func(k string) string {
		if k == keys.EnvKey {
			return string(priv)
		}

		return ""
	}

	cp := Project{Root: clone, Keys: KeySource{Getenv: env}}

	if _, err := Decrypt(ctx, cp, Options{}); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(filepath.Join(clone, "pii", "notes", "a.md"))
	if err != nil || string(got) != "secret" {
		t.Errorf("decrypted = %q, %v", got, err)
	}
}

func TestStatusIsReadOnlyAndReportsOutOfSync(t *testing.T) {
	ctx := context.Background()
	p, _ := setup(t)
	put(t, p.Root, "a.md", "x")

	rep, err := Status(ctx, p)
	if err != nil || rep.OutOfSync != 1 || rep.Entries[0].State != "new-local" || rep.Entries[0].Applied {
		t.Fatalf("Status = %+v, %v", rep, err)
	}

	if _, err := os.Stat(filepath.Join(p.Root, "enc", "a.md.age")); !os.IsNotExist(err) {
		t.Error("status wrote to the mirror")
	}
}

func TestConflictsAreCountedAndOthersStillSync(t *testing.T) {
	ctx := context.Background()
	p, _ := setup(t)
	put(t, p.Root, "a.md", "v1")

	if _, err := Sync(ctx, p, Options{}); err != nil {
		t.Fatal(err)
	}

	put(t, p.Root, "a.md", "mine")
	put(t, p.Root, "other.md", "new")

	// Replace a.md.age with a different valid ciphertext by encrypting a second file's content.
	dir := filepath.Join(p.Root, "enc")
	if err := os.Remove(filepath.Join(dir, "a.md.age")); err != nil {
		t.Fatal(err)
	}

	rep, err := Sync(ctx, p, Options{})
	if err != nil {
		t.Fatal(err)
	}

	if rep.Conflicts != 1 || rep.OutOfSync != 1 {
		t.Errorf("Sync = %+v, want one conflict left", rep)
	}

	if _, err := os.Stat(filepath.Join(dir, "other.md.age")); err != nil {
		t.Errorf("the other file did not sync: %v", err)
	}
}

func TestRotationKeepsOldFilesReadable(t *testing.T) {
	ctx := context.Background()
	p, home := setup(t)
	put(t, p.Root, "old.md", "old")

	if _, err := Sync(ctx, p, Options{}); err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}

	priv, pub, err := keys.Generate()
	if err != nil {
		t.Fatal(err)
	}

	if err := keys.Write(keys.DefaultPath(home, "demo-2"), priv); err != nil {
		t.Fatal(err)
	}

	cfg.Keys = append([]config.Key{{Name: "demo-2", Recipient: pub}}, cfg.Keys...)
	if err := cfg.Save(p.Root); err != nil {
		t.Fatal(err)
	}

	put(t, p.Root, "new.md", "new")

	if _, err := Sync(ctx, p, Options{}); err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(filepath.Join(p.Root, "pii")); err != nil {
		t.Fatal(err)
	}

	if _, err := Decrypt(ctx, p, Options{}); err != nil {
		t.Fatalf("decrypt after rotation: %v", err)
	}

	for rel, want := range map[string]string{"old.md": "old", "new.md": "new"} {
		got, err := os.ReadFile(filepath.Join(p.Root, "pii", rel))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", rel, got, err, want)
		}
	}
}

func TestMissingKeyStopsDecrypt(t *testing.T) {
	ctx := context.Background()
	p, _ := setup(t)
	put(t, p.Root, "a.md", "x")

	if _, err := Sync(ctx, p, Options{}); err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(filepath.Join(p.Root, "pii")); err != nil {
		t.Fatal(err)
	}

	p.Keys.Home = t.TempDir()

	if _, err := Decrypt(ctx, p, Options{}); !errors.Is(err, keys.ErrNoKey) {
		t.Errorf("err = %v, want ErrNoKey", err)
	}
}

func TestEncryptNeedsNoPrivateKey(t *testing.T) {
	ctx := context.Background()
	p, _ := setup(t)
	put(t, p.Root, "a.md", "x")

	p.Keys.Home = t.TempDir()

	if _, err := Encrypt(ctx, p, Options{}); err != nil {
		t.Errorf("encrypt without the private key failed: %v", err)
	}
}

func TestGuardsRejectNilContextAndEmptyRoot(t *testing.T) {
	//nolint:staticcheck // a nil context is the case under test.
	if _, err := Status(nil, Project{Root: "x"}); err == nil {
		t.Error("nil context accepted")
	}

	if _, err := Status(context.Background(), Project{}); err == nil {
		t.Error("empty root accepted")
	}
}
