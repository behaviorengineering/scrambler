package mirror

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Entry records the hash of a file's plaintext and of its encrypted partner after the last sync.
type Entry struct {
	Plain string `json:"plain"`
	Enc   string `json:"enc"`
}

// State maps a path to what it looked like after the last sync. It is git-ignored with pii/.
type State map[string]Entry

// LoadState reads the state file. A missing file is an empty state, as on a fresh clone.
func (t Tree) LoadState() (State, error) {
	data, err := os.ReadFile(filepath.Join(t.Root, PIIDir, StateFile))
	if errors.Is(err, fs.ErrNotExist) {
		return State{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read state: %w", err)
	}

	st := State{}
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("parse state: %w", err)
	}

	return st, nil
}

// SaveState writes the state file.
func (t Tree) SaveState(st State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}

	return writeAtomic(filepath.Join(t.Root, PIIDir, StateFile), append(data, '\n'), 0o600)
}

// writeAtomic writes through a temporary file in the same folder, so a crash never leaves half a file.
func writeAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".scrambler-tmp-*")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	cleanup := func(cause error) error {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("write %s: %w", path, cause)
	}

	if _, err := tmp.Write(data); err != nil {
		return cleanup(err)
	}

	if err := tmp.Chmod(mode); err != nil {
		return cleanup(err)
	}

	if err := tmp.Close(); err != nil {
		return cleanup(err)
	}

	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}
