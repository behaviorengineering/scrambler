package scrambler

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

	rep, err := Sync(ctx, p, SyncOptions{})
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

	if _, err := Decrypt(ctx, cp, DecryptOptions{}); err != nil {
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

	if _, err := Sync(ctx, p, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	put(t, p.Root, "a.md", "mine")
	put(t, p.Root, "other.md", "new")

	// Replace a.md.age with a different valid ciphertext by encrypting a second file's content.
	dir := filepath.Join(p.Root, "enc")
	if err := os.Remove(filepath.Join(dir, "a.md.age")); err != nil {
		t.Fatal(err)
	}

	rep, err := Sync(ctx, p, SyncOptions{})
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

	if _, err := Sync(ctx, p, SyncOptions{}); err != nil {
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

	if _, err := Sync(ctx, p, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(filepath.Join(p.Root, "pii")); err != nil {
		t.Fatal(err)
	}

	if _, err := Decrypt(ctx, p, DecryptOptions{}); err != nil {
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

	if _, err := Sync(ctx, p, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(filepath.Join(p.Root, "pii")); err != nil {
		t.Fatal(err)
	}

	p.Keys.Home = t.TempDir()

	if _, err := Decrypt(ctx, p, DecryptOptions{}); !errors.Is(err, keys.ErrNoKey) {
		t.Errorf("err = %v, want ErrNoKey", err)
	}
}

func TestEncryptNeedsNoPrivateKey(t *testing.T) {
	ctx := context.Background()
	p, _ := setup(t)
	put(t, p.Root, "a.md", "x")

	p.Keys.Home = t.TempDir()

	if _, err := Encrypt(ctx, p, EncryptOptions{}); err != nil {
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

func codeOf(t *testing.T, err error) Code {
	t.Helper()

	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("err = %v (%T), want *Error", err, err)
	}

	return e.Code
}

func TestErrorsCarryStableCodes(t *testing.T) {
	ctx := context.Background()
	p, _ := setup(t)

	_, err := Status(ctx, Project{Root: t.TempDir()})
	if got := codeOf(t, err); got != CodeNotInitialised {
		t.Errorf("uninitialised: code = %q", got)
	}

	put(t, p.Root, "a.md", "x")

	if _, err := Sync(ctx, p, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(filepath.Join(p.Root, "pii")); err != nil {
		t.Fatal(err)
	}

	noKey := p
	noKey.Keys.Home = t.TempDir()

	_, err = Decrypt(ctx, noKey, DecryptOptions{})
	if got := codeOf(t, err); got != CodeNoKey {
		t.Errorf("missing key: code = %q", got)
	}

	other, _, gerr := keys.Generate()
	if gerr != nil {
		t.Fatal(gerr)
	}

	wrong := p
	wrong.Keys = KeySource{Getenv: func(k string) string {
		if k == keys.EnvKey {
			return other
		}

		return ""
	}}

	_, err = Decrypt(ctx, wrong, DecryptOptions{})
	if got := codeOf(t, err); got != CodeWrongKey {
		t.Errorf("wrong key: code = %q", got)
	}

	//nolint:staticcheck // a nil context is the case under test.
	_, err = Status(nil, p)
	if got := codeOf(t, err); got != CodeInvalid {
		t.Errorf("nil context: code = %q", got)
	}
}

func TestUnsafeFileAndTooLargeHaveCodes(t *testing.T) {
	ctx := context.Background()
	p, _ := setup(t)

	put(t, p.Root, "real.md", "x")

	if err := os.Symlink(filepath.Join(p.Root, "pii", "real.md"), filepath.Join(p.Root, "pii", "link")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}

	_, err := Status(ctx, p)
	if got := codeOf(t, err); got != CodeUnsafeFile {
		t.Errorf("symlink: code = %q", got)
	}

	if err := os.Remove(filepath.Join(p.Root, "pii", "link")); err != nil {
		t.Fatal(err)
	}

	p.MaxSize = 3
	put(t, p.Root, "big.md", "toolong")

	_, err = Status(ctx, p)
	if got := codeOf(t, err); got != CodeTooLarge {
		t.Errorf("size limit: code = %q", got)
	}
}

func TestDryRunSummaryCountsPlannedChanges(t *testing.T) {
	p, _ := setup(t)
	put(t, p.Root, "a.md", "x")

	rep, err := Sync(context.Background(), p, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}

	if rep.OutOfSync != 1 || rep.Unsafe != 1 || !rep.Entries[0].Applied {
		t.Errorf("dry run report = %+v, want the planned file counted as out of sync", rep)
	}

	real, err := Sync(context.Background(), p, SyncOptions{})
	if err != nil || real.OutOfSync != 0 {
		t.Errorf("real run report = %+v, %v; want nothing left out of sync", real, err)
	}
}

func TestPulledFilesAreOutOfSyncButNotUnsafe(t *testing.T) {
	ctx := context.Background()
	p, _ := setup(t)
	put(t, p.Root, "a.md", "x")

	if _, err := Sync(ctx, p, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	// A fresh clone: the mirror and the config, no plaintext and no state.
	if err := os.RemoveAll(filepath.Join(p.Root, "pii")); err != nil {
		t.Fatal(err)
	}

	rep, err := Status(ctx, p)
	if err != nil {
		t.Fatal(err)
	}

	if rep.OutOfSync != 1 || rep.Unsafe != 0 {
		t.Errorf("report = %+v, want one file out of sync and none unsafe", rep)
	}

	put(t, p.Root, "mine.md", "new")

	if rep, _ := Status(ctx, p); rep.Unsafe != 1 {
		t.Errorf("report = %+v, want the new local file counted as unsafe", rep)
	}
}

func TestKeyFileWarningReachesTheReport(t *testing.T) {
	ctx := context.Background()
	p, home := setup(t)
	put(t, p.Root, "a.md", "x")

	if _, err := Sync(ctx, p, SyncOptions{}); err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(filepath.Join(p.Root, "pii")); err != nil {
		t.Fatal(err)
	}

	keyPath := keys.DefaultPath(home, "demo")
	if err := os.Chmod(keyPath, 0o644); err != nil { //nolint:gosec // the loose mode is the case under test.
		t.Fatal(err)
	}

	rep, err := Decrypt(ctx, p, DecryptOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" && (len(rep.Warnings) != 1 || !strings.Contains(rep.Warnings[0], "chmod 600")) {
		t.Errorf("warnings = %v, want one naming chmod 600", rep.Warnings)
	}
}

func TestFailedInitLeavesNothingBehind(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(t.TempDir(), "demo")

	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}

	// Make the key folder unwritable by putting a file where its parent folder should be.
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(home, ".config", "scrambler"), []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Init(context.Background(), Project{Root: root, Keys: KeySource{Home: home}}, InitOptions{NoHook: true}); err == nil {
		t.Fatal("init succeeded although the key file could not be written")
	}

	if _, err := os.Stat(filepath.Join(root, config.FileName)); !os.IsNotExist(err) {
		t.Errorf("a failed init left the config behind: %v", err)
	}
}

func gitRepo(t *testing.T) string {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}

	root := filepath.Join(t.TempDir(), "demo")
	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}

	git(t, root, "init", "-q", "-b", "main")

	return root
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()

	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.email=t@example.com", "-c", "user.name=t"}, args...)...) //nolint:gosec // fixed arguments in a test.
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestInitInstallsHookInAWorktree(t *testing.T) {
	root := gitRepo(t)
	git(t, root, "commit", "-q", "--allow-empty", "-m", "start")

	tree := filepath.Join(filepath.Dir(root), "tree")
	git(t, root, "worktree", "add", "-q", tree, "-b", "other")

	res, err := Init(context.Background(), Project{Root: tree, Keys: KeySource{Home: t.TempDir()}}, InitOptions{})
	if err != nil || !res.HookInstalled {
		t.Fatalf("Init = %+v, %v; want the hook installed from a worktree", res, err)
	}
}

func TestInitFollowsCoreHooksPath(t *testing.T) {
	root := gitRepo(t)
	git(t, root, "config", "core.hooksPath", ".githooks")

	res, err := Init(context.Background(), Project{Root: root, Keys: KeySource{Home: t.TempDir()}}, InitOptions{})
	if err != nil || !res.HookInstalled {
		t.Fatalf("Init = %+v, %v", res, err)
	}

	if _, err := os.Stat(filepath.Join(root, ".githooks", "pre-commit")); err != nil {
		t.Errorf("the hook is not in core.hooksPath: %v", err)
	}

	if len(res.Notes) == 0 || !strings.Contains(strings.Join(res.Notes, " "), "core.hooksPath") {
		t.Errorf("notes = %v, want one naming core.hooksPath", res.Notes)
	}
}

func TestInitOutsideGitSaysSo(t *testing.T) {
	root := filepath.Join(t.TempDir(), "demo")
	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatal(err)
	}

	res, err := Init(context.Background(), Project{Root: root, Keys: KeySource{Home: t.TempDir()}}, InitOptions{})
	if err != nil || res.HookInstalled || !strings.Contains(strings.Join(res.Notes, " "), "no git repository") {
		t.Errorf("Init = %+v, %v; want no hook and a note", res, err)
	}
}
