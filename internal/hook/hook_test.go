package hook

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInstallWritesExecutableHook(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "hooks")

	ok, note, err := Install(dir)
	if err != nil || !ok || note != "" {
		t.Fatalf("Install = %v, %q, %v", ok, note, err)
	}

	info, err := os.Stat(filepath.Join(dir, "pre-commit"))
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm()&0o100 == 0 {
		t.Errorf("hook is not executable: %v", info.Mode())
	}
}

func TestInstallUpdatesOwnHookButNotAForeignOne(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pre-commit")

	if err := os.WriteFile(path, []byte("#!/bin/sh\necho mine\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	if ok, note, err := Install(dir); err != nil || ok || note == "" {
		t.Fatalf("foreign hook: Install = %v, %q, %v; want left alone with a note", ok, note, err)
	}

	if err := os.WriteFile(path, []byte(Script+"# old\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	if ok, _, err := Install(dir); err != nil || !ok {
		t.Fatalf("own hook: Install = %v, %v; want updated", ok, err)
	}
}
