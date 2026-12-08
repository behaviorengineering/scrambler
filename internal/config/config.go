// Package config reads and writes the project's committed .scrambler.json.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// FileName is the config file at the project root. It holds public keys only.
const FileName = ".scrambler.json"

// ErrNotInitialised means the project has no config file yet.
var ErrNotInitialised = errors.New("this project is not set up; run 'scrambler init'")

// Key is one public key and the name its private half is stored under.
type Key struct {
	Name      string `json:"name"`
	Recipient string `json:"recipient"`
}

// Config lists the project's public keys, newest first.
type Config struct {
	Keys []Key `json:"keys"`
}

// Load reads the config from the project root.
func Load(root string) (Config, error) {
	data, err := os.ReadFile(filepath.Join(root, FileName)) //nolint:gosec // the project root is the caller's own folder.
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, ErrNotInitialised
	}

	if err != nil {
		return Config{}, fmt.Errorf("read %s: %w", FileName, err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", FileName, err)
	}

	if len(cfg.Keys) == 0 {
		return Config{}, fmt.Errorf("%s lists no keys", FileName)
	}

	return cfg, nil
}

// Save writes the config to the project root.
func (c Config) Save(root string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", FileName, err)
	}

	// The config holds public keys only and is committed, so it uses ordinary file permissions.
	if err := os.WriteFile(filepath.Join(root, FileName), append(data, '\n'), 0o644); err != nil { //nolint:gosec // public keys, meant to be shared.
		return fmt.Errorf("write %s: %w", FileName, err)
	}

	return nil
}

// Newest returns the key that new and changed files are encrypted to.
func (c Config) Newest() Key { return c.Keys[0] }
