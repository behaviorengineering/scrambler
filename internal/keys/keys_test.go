package keys

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/behaviorengineering/scrambler/internal/config"
)

const keyName = "demo"

func newKey(t *testing.T) (private, public string) {
	t.Helper()

	private, public, err := Generate()
	if err != nil {
		t.Fatal(err)
	}

	return private, public
}

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLookupOrder(t *testing.T) {
	home := t.TempDir()
	priv, pub := newKey(t)
	cfg := config.Config{Keys: []config.Key{{Name: "demo", Recipient: pub}}}

	if err := Write(DefaultPath(home, "demo"), priv); err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(t.TempDir(), "k.txt")
	if err := os.WriteFile(file, []byte(priv+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		lookup Lookup
		want   string
	}{
		{"flag wins", Lookup{KeyFile: file, Home: home, Getenv: env(map[string]string{EnvKey: "junk"})}, "--key-file"},
		{"file variable", Lookup{Home: home, Getenv: env(map[string]string{EnvKeyFile: file})}, EnvKeyFile},
		{"text variable", Lookup{Home: home, Getenv: env(map[string]string{EnvKey: priv})}, EnvKey},
		{"default path", Lookup{Home: home}, "default path"},
	}

	for _, c := range cases {
		got, err := Find(c.lookup, cfg)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}

		if !strings.HasPrefix(got.Source, c.want) || len(got.Identities) != 1 {
			t.Errorf("%s: source %q with %d identities, want prefix %q and one", c.name, got.Source, len(got.Identities), c.want)
		}
	}
}

func TestMissingKey(t *testing.T) {
	_, pub := newKey(t)
	cfg := config.Config{Keys: []config.Key{{Name: "demo", Recipient: pub}}}

	_, err := Find(Lookup{Home: t.TempDir()}, cfg)
	if !errors.Is(err, ErrNoKey) || !strings.Contains(err.Error(), EnvKey) {
		t.Errorf("err = %v, want ErrNoKey naming the lookup order", err)
	}
}

func TestWrongKeyIsRefused(t *testing.T) {
	_, pub := newKey(t)
	otherPriv, _ := newKey(t)
	cfg := config.Config{Keys: []config.Key{{Name: "demo", Recipient: pub}}}

	_, err := Find(Lookup{Getenv: env(map[string]string{EnvKey: otherPriv})}, cfg)
	if !errors.Is(err, ErrMismatch) || !strings.Contains(err.Error(), `"`+keyName+`"`) {
		t.Errorf("err = %v, want ErrMismatch naming the expected key", err)
	}
}

func TestNamedKeyFileMustExist(t *testing.T) {
	_, pub := newKey(t)
	cfg := config.Config{Keys: []config.Key{{Name: "demo", Recipient: pub}}}

	if _, err := Find(Lookup{KeyFile: filepath.Join(t.TempDir(), "nope")}, cfg); err == nil || errors.Is(err, ErrNoKey) {
		t.Errorf("err = %v, want a read error, not a silent fall through", err)
	}
}

func TestWriteIsOwnerOnlyAndNeverOverwrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "k.txt")

	if err := Write(path, "one"); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}

	if err := Write(path, "two"); err == nil {
		t.Error("second write succeeded, want a refusal")
	}
}
