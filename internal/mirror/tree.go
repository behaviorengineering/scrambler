// Package mirror plans and applies the sync between the plaintext folder and its encrypted mirror.
package mirror

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Folder and file names of the default layout.
const (
	PIIDir    = "pii"
	EncDir    = "enc"
	EncExt    = ".age"
	StateFile = ".scrambler-state.json"
	LocalExt  = ".local"
)

// Limits and markers that keep the scan safe.
const (
	// DefaultMaxSize is the largest plaintext file mirrored unless the caller raises it.
	DefaultMaxSize = 50 << 20
	// encSlack is how much larger than the plaintext limit an encrypted file may be (age's header and tag).
	encSlack = 64 << 10
	// TempPrefix starts the name of a file that is being written. Scans skip these.
	TempPrefix = ".scrambler-tmp-"
	staleTemp  = 10 * time.Minute
)

// Failures a caller can match on.
var (
	ErrUnsafeFile = errors.New("only regular files are mirrored")
	ErrTooLarge   = errors.New("file is over the size limit")
)

// Tree locates the two sides of a project.
type Tree struct {
	Root string
	// MaxSize is the largest plaintext file in bytes. Zero means DefaultMaxSize.
	MaxSize int64
}

func (t Tree) limit() int64 {
	if t.MaxSize > 0 {
		return t.MaxSize
	}

	return DefaultMaxSize
}

func (t Tree) piiPath(rel string) string {
	return filepath.Join(t.Root, PIIDir, filepath.FromSlash(rel))
}

func (t Tree) encPath(rel string) string {
	return filepath.Join(t.Root, EncDir, filepath.FromSlash(rel)+EncExt)
}

// Scan hashes every regular file on both sides, keyed by the slash-separated path inside pii/.
// A symlink or special file stops the scan with an error naming it.
func (t Tree) Scan() (plain, enc map[string]string, err error) {
	plain, err = scanDir(filepath.Join(t.Root, PIIDir), t.limit(), func(rel string) (string, bool) {
		if rel == StateFile || strings.HasSuffix(rel, LocalExt) {
			return "", false
		}

		return rel, true
	})
	if err != nil {
		return nil, nil, err
	}

	enc, err = scanDir(filepath.Join(t.Root, EncDir), t.limit()+encSlack, func(rel string) (string, bool) {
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

func scanDir(dir string, limit int64, key func(rel string) (string, bool)) (map[string]string, error) {
	out := map[string]string{}

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || strings.HasPrefix(d.Name(), TempPrefix) {
			return nil
		}

		rel, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			return relErr
		}

		if !d.Type().IsRegular() {
			return fmt.Errorf("%w: %s is a symlink or special file", ErrUnsafeFile, path)
		}

		k, ok := key(filepath.ToSlash(rel))
		if !ok {
			return nil
		}

		info, infoErr := d.Info()
		if infoErr != nil {
			return infoErr
		}

		if info.Size() > limit {
			return fmt.Errorf("%w: %s is %d bytes and the limit is %d; raise it with --max-size", ErrTooLarge, path, info.Size(), limit)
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

// CleanTemp removes temporary files that an interrupted write left behind. Recent ones are kept,
// because another run may still be writing them. It works through os.Root, so a symlink swapped in
// mid-walk cannot make it delete anything outside the project.
func (t Tree) CleanTemp() (err error) {
	root, err := os.OpenRoot(t.Root)
	if err != nil {
		return fmt.Errorf("clean temporary files: %w", err)
	}

	defer func() {
		if cerr := root.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("clean temporary files: %w", cerr)
		}
	}()

	for _, dir := range []string{PIIDir, EncDir} {
		walkErr := fs.WalkDir(root.FS(), dir, func(rel string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasPrefix(d.Name(), TempPrefix) {
				return err
			}

			info, infoErr := d.Info()
			if infoErr != nil || time.Since(info.ModTime()) < staleTemp {
				return infoErr
			}

			return root.Remove(rel)
		})
		if walkErr != nil && !errors.Is(walkErr, fs.ErrNotExist) {
			return fmt.Errorf("clean temporary files in %s: %w", dir, walkErr)
		}
	}

	return nil
}
