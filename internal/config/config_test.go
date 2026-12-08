package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	root := t.TempDir()
	want := Config{Keys: []Key{{Name: "demo", Recipient: "age1abc"}, {Name: "old", Recipient: "age1def"}}}

	if err := want.Save(root); err != nil {
		t.Fatal(err)
	}

	got, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Keys) != 2 || got.Newest().Name != "demo" {
		t.Errorf("got %+v, want newest key demo and two keys", got)
	}
}

func TestLoadMissing(t *testing.T) {
	if _, err := Load(t.TempDir()); !errors.Is(err, ErrNotInitialised) {
		t.Errorf("err = %v, want ErrNotInitialised", err)
	}
}

func TestLoadRejectsEmptyAndBroken(t *testing.T) {
	for name, body := range map[string]string{"empty": `{"keys":[]}`, "broken": `{`} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, FileName), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}

		if _, err := Load(root); err == nil || errors.Is(err, ErrNotInitialised) {
			t.Errorf("%s: err = %v, want a read error", name, err)
		}
	}
}
