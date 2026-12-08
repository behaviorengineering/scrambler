// Package hook writes the pre-commit hook that keeps plaintext out of commits.
package hook

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Marker identifies a hook this tool wrote, so it can be updated and a foreign hook left alone.
const Marker = "# scrambler:managed-hook"

// Script is the hook text. It is plain POSIX shell so it runs under Git for Windows as well.
const Script = `#!/bin/sh
` + Marker + `
# Blocks a commit that could leak or lose a file: staged plaintext, plaintext not yet encrypted, or a conflict.
# Files that only arrived in a pull do not block, so a fresh clone can commit before it has decrypted anything.
if git diff --cached --name-only | grep -q '^pii/'; then
  echo "scrambler: files under pii/ are staged. Unstage them with: git restore --staged pii" >&2
  exit 1
fi
if ! command -v scrambler >/dev/null 2>&1; then
  echo "scrambler: not installed, so the mirror cannot be checked. Install it, or commit with --no-verify on purpose." >&2
  exit 1
fi
if ! report=$(scrambler status --check-commit 2>&1); then
  echo "$report" >&2
  echo "scrambler: a commit now could leak or lose files. Run 'scrambler sync', then stage enc/." >&2
  exit 1
fi
`

// Install writes the pre-commit hook into hooksDir. It returns false and a note when a hook
// that this tool did not write is already there.
func Install(hooksDir string) (installed bool, note string, err error) {
	path := filepath.Join(hooksDir, "pre-commit")

	existing, rerr := os.ReadFile(path) //nolint:gosec // the hooks folder is inside the caller's own repository.
	if rerr == nil && !strings.Contains(string(existing), Marker) {
		return false, "a pre-commit hook that scrambler did not write was left alone", nil
	}

	if rerr != nil && !os.IsNotExist(rerr) {
		return false, "", fmt.Errorf("read hook: %w", rerr)
	}

	if err := os.MkdirAll(hooksDir, 0o755); err != nil { //nolint:gosec // git creates hooks folders with these permissions.
		return false, "", fmt.Errorf("create hooks folder: %w", err)
	}

	if err := os.WriteFile(path, []byte(Script), 0o755); err != nil { //nolint:gosec // a git hook must be executable.
		return false, "", fmt.Errorf("write hook: %w", err)
	}

	return true, "", nil
}
