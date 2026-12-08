// Package keys finds, creates and checks the project's age keys.
package keys

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"filippo.io/age"

	"github.com/behaviorengineering/scrambler/internal/config"
)

// Environment variables the lookup reads.
const (
	EnvKeyFile = "SCRAMBLER_KEY_FILE"
	EnvKey     = "SCRAMBLER_KEY"
)

// Failures a caller can match on.
var (
	ErrNoKey    = errors.New("no private key found")
	ErrMismatch = errors.New("the private key found does not match a public key in " + config.FileName)
)

// Lookup says where to search for a private key.
type Lookup struct {
	KeyFile string
	Getenv  func(string) string
	Home    string
}

// Found is the private identities that matched a committed public key, and where they came from.
type Found struct {
	Identities []age.Identity
	Source     string
	// Warnings are advisories, such as a key file other users can read.
	Warnings []string
}

// DefaultPath is where a key is stored when nothing overrides it.
//
// An empty home gives a path relative to the working folder, so callers must check it first.
func DefaultPath(home, name string) string {
	return filepath.Join(home, ".config", "scrambler", "keys", name+".txt")
}

// Generate makes a new post-quantum hybrid key pair and returns its private and public halves.
func Generate() (private, public string, err error) {
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		return "", "", fmt.Errorf("generate key: %w", err)
	}

	return id.String(), id.Recipient().String(), nil
}

// Find looks for the private key in this order: the key file argument, the
// SCRAMBLER_KEY_FILE variable, the SCRAMBLER_KEY variable, then the default
// path of each key named in the config. The first source found wins.
func Find(l Lookup, cfg config.Config) (Found, error) {
	text, source, warnings, err := readFirst(l, cfg)
	if err != nil {
		return Found{}, err
	}

	ids, err := age.ParseIdentities(strings.NewReader(text))
	if err != nil {
		return Found{}, fmt.Errorf("read the key from %s: %w", source, err)
	}

	want := make(map[string]bool, len(cfg.Keys))
	for _, k := range cfg.Keys {
		want[k.Recipient] = true
	}

	var matched []age.Identity

	for _, id := range ids {
		if h, ok := id.(*age.HybridIdentity); ok && want[h.Recipient().String()] {
			matched = append(matched, id)
		}
	}

	if len(matched) == 0 {
		return Found{}, fmt.Errorf("%w (read from %s; expected key %q)", ErrMismatch, source, cfg.Newest().Name)
	}

	return Found{Identities: matched, Source: source, Warnings: warnings}, nil
}

func readFirst(l Lookup, cfg config.Config) (text, source string, warnings []string, err error) {
	getenv := l.Getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}

	if l.KeyFile != "" {
		return readFile(l.KeyFile, "--key-file "+l.KeyFile)
	}

	if p := getenv(EnvKeyFile); p != "" {
		return readFile(p, EnvKeyFile+" "+p)
	}

	if v := getenv(EnvKey); v != "" {
		return v, EnvKey, nil, nil
	}

	return readDefaults(l, cfg)
}

// readDefaults reads the default path of every key named in the config.
func readDefaults(l Lookup, cfg config.Config) (text, source string, warnings []string, err error) {
	var parts, paths []string

	if l.Home != "" {
		for _, k := range cfg.Keys {
			p := DefaultPath(l.Home, k.Name)

			data, rerr := os.ReadFile(p) //nolint:gosec // the default key path is built from the user's own home folder.
			if errors.Is(rerr, fs.ErrNotExist) {
				continue
			}

			if rerr != nil {
				return "", "", nil, fmt.Errorf("read key file %s: %w", p, rerr)
			}

			parts = append(parts, string(data))
			paths = append(paths, p)

			warnings = append(warnings, permissionWarning(p)...)
		}
	}

	if len(parts) == 0 {
		where := "the default key folder (no home folder was found)"
		if l.Home != "" {
			where = DefaultPath(l.Home, cfg.Newest().Name)
		}

		return "", "", nil, fmt.Errorf("%w; looked at --key-file, %s, %s and %s", ErrNoKey, EnvKeyFile, EnvKey, where)
	}

	return strings.Join(parts, "\n"), "default path " + strings.Join(paths, ", "), warnings, nil
}

func readFile(path, source string) (text, src string, warnings []string, err error) {
	data, err := os.ReadFile(path) //nolint:gosec // the user names this key file on purpose.
	if err != nil {
		return "", "", nil, fmt.Errorf("read key file %s: %w", path, err)
	}

	return string(data), source, permissionWarning(path), nil
}

// permissionWarning says so when other users can read the key file. Windows permission bits mean nothing, so it stays quiet there.
func permissionWarning(path string) []string {
	if runtime.GOOS == "windows" {
		return nil
	}

	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0o077 == 0 {
		return nil
	}

	return []string{fmt.Sprintf("the key file %s can be read by other users; run: chmod 600 %s", path, path)}
}

// Write stores a private key at path, creating its folder, and refuses to overwrite a file.
func Write(path, private string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create key folder: %w", err)
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the key path is built from the user's home folder.
	if err != nil {
		return fmt.Errorf("write key file %s: %w", path, err)
	}

	if _, err := f.WriteString(private + "\n"); err != nil {
		_ = f.Close()
		_ = os.Remove(path)

		return fmt.Errorf("write key file %s: %w", path, err)
	}

	if err := f.Close(); err != nil {
		_ = os.Remove(path)

		return fmt.Errorf("write key file %s: %w", path, err)
	}

	return nil
}
