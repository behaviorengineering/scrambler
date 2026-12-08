// Package mirror plans and applies the sync between the plaintext folder and its encrypted mirror.
package mirror

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Folder and file names of the default layout.
const (
	PIIDir    = "pii"
	EncDir    = "enc"
	EncExt    = ".age"
	StateFile = ".scrambler-state.json"
	LocalExt  = ".local"
)

// Tree locates the two sides of a project.
type Tree struct{ Root string }

func (t Tree) piiPath(rel string) string {
	return filepath.Join(t.Root, PIIDir, filepath.FromSlash(rel))
}

func (t Tree) encPath(rel string) string {
	return filepath.Join(t.Root, EncDir, filepath.FromSlash(rel)+EncExt)
}

// Scan hashes every regular file on both sides, keyed by the slash-separated path inside pii/.
// A symlink or special file stops the scan with an error naming it.
func (t Tree) Scan() (plain, enc map[string]string, err error) {
	plain, err = scanDir(filepath.Join(t.Root, PIIDir), func(rel string) (string, bool) {
		if rel == StateFile || strings.HasSuffix(rel, LocalExt) {
			return "", false
		}

		return rel, true
	})
	if err != nil {
		return nil, nil, err
	}

	enc, err = scanDir(filepath.Join(t.Root, EncDir), func(rel string) (string, bool) {
		if !strings.HasSuffix(rel, EncExt) {
			return "", false
		}

		return strings.TrimSuffix(rel, EncExt), true
	})
	if err != nil {
		return nil, nil, err
	}

	return plain, enc, nil
}

func scanDir(dir string, key func(rel string) (string, bool)) (map[string]string, error) {
	out := map[string]string{}

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}

		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return relErr
		}

		if !d.Type().IsRegular() {
			return fmt.Errorf("%s is a symlink or special file; only regular files are mirrored", path)
		}

		k, ok := key(filepath.ToSlash(rel))
		if !ok {
			return nil
		}

		data, readErr := os.ReadFile(path) //nolint:gosec // path comes from walking the project's own folders.
		if readErr != nil {
			return readErr
		}

		out[k] = hash(data)

		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("scan %s: %w", dir, err)
	}

	return out, nil
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}
