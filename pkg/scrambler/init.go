package scrambler

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/behaviorengineering/scrambler/internal/config"
	"github.com/behaviorengineering/scrambler/internal/hook"
	"github.com/behaviorengineering/scrambler/internal/keys"
	"github.com/behaviorengineering/scrambler/internal/mirror"
)

// InitOptions tune Init.
type InitOptions struct {
	// KeyName names the new key. It defaults to the project folder's name.
	KeyName string
	// NoHook skips the pre-commit hook.
	NoHook bool
	DryRun bool
}

// InitResult says what Init did, or would do with DryRun.
type InitResult struct {
	KeyName       string   `json:"key_name"`
	KeyPath       string   `json:"key_path,omitempty"`
	KeyCreated    bool     `json:"key_created"`
	HookInstalled bool     `json:"hook_installed"`
	Notes         []string `json:"notes,omitempty"`
}

// Init sets a project up: the folders, the .gitignore entry, the key and the hook.
// It is the only place a key is created, and it never overwrites an existing key file.
func Init(ctx context.Context, p Project, o InitOptions) (InitResult, error) {
	const op = "Init"

	if ctx == nil {
		return InitResult{}, invalid(op, "a context is required")
	}

	if p.Root == "" {
		return InitResult{}, invalid(op, "the project root is required")
	}

	if err := ctx.Err(); err != nil {
		return InitResult{}, wrap(op, err)
	}

	res := InitResult{}

	cfg, err := config.Load(p.Root)

	switch {
	case err == nil:
		res.KeyName = cfg.Newest().Name
		res.Notes = append(res.Notes, "the project already has a key, so none was created")
	case errors.Is(err, config.ErrNotInitialised):
		if res, err = newKey(p, o); err != nil {
			return res, wrap(op, err)
		}
	default:
		return res, wrap(op, err)
	}

	if o.DryRun {
		res.Notes = append(res.Notes, "dry run: nothing was written")

		return res, nil
	}

	if err := scaffold(p.Root); err != nil {
		return res, wrap(op, err)
	}

	if !o.NoHook {
		res.HookInstalled, res.Notes = installHook(ctx, p.Root, res.Notes)
	}

	return res, nil
}

// newKey creates the key pair and the config. With DryRun it only describes them.
func newKey(p Project, o InitOptions) (InitResult, error) {
	name := o.KeyName
	if name == "" {
		abs, err := filepath.Abs(p.Root)
		if err != nil {
			return InitResult{}, err
		}

		name = filepath.Base(abs)
	}

	if p.Keys.Home == "" {
		return InitResult{}, errors.New("cannot work out where to store the private key: no home folder")
	}

	res := InitResult{KeyName: name, KeyPath: keys.DefaultPath(p.Keys.Home, name), KeyCreated: true}

	if _, err := os.Stat(res.KeyPath); err == nil {
		return res, fmt.Errorf("a key file already exists at %s; pick another name with --key-name", res.KeyPath)
	}

	if o.DryRun {
		return res, nil
	}

	private, public, err := keys.Generate()
	if err != nil {
		return res, err
	}

	// The config goes first. If the key file then fails, the config is removed again, so a
	// failed init leaves nothing behind and can simply be run again.
	if err := (config.Config{Keys: []config.Key{{Name: name, Recipient: public}}}).Save(p.Root); err != nil {
		return res, err
	}

	if err := keys.Write(res.KeyPath, private); err != nil {
		if rmErr := os.Remove(filepath.Join(p.Root, config.FileName)); rmErr != nil && !os.IsNotExist(rmErr) {
			err = errors.Join(err, rmErr)
		}

		return res, err
	}

	res.Notes = append(res.Notes, "copy the private key into the team password manager now: it is the only copy")

	return res, nil
}

func scaffold(root string) error {
	for _, d := range []string{mirror.PIIDir, mirror.EncDir} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o700); err != nil {
			return fmt.Errorf("create %s: %w", d, err)
		}
	}

	return ensureIgnored(filepath.Join(root, ".gitignore"), mirror.PIIDir+"/")
}

func ensureIgnored(path, line string) error {
	existing, err := os.ReadFile(path) //nolint:gosec // the project's own .gitignore.
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read .gitignore: %w", err)
	}

	sc := bufio.NewScanner(strings.NewReader(string(existing)))
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == line {
			return nil
		}
	}

	text := string(existing)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}

	if err := os.WriteFile(path, []byte(text+line+"\n"), 0o644); err != nil { //nolint:gosec // .gitignore is meant to be shared.
		return fmt.Errorf("update .gitignore: %w", err)
	}

	return nil
}

// installHook puts the pre-commit hook where git will run it, which is not always .git/hooks:
// a worktree keeps .git as a file, and core.hooksPath moves the folder.
func installHook(ctx context.Context, root string, notes []string) (bool, []string) {
	dir, err := gitOutput(ctx, root, "rev-parse", "--git-path", "hooks")
	if err != nil {
		return false, append(notes, "no git repository here, so no hook was installed")
	}

	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}

	if custom, cerr := gitOutput(ctx, root, "config", "--get", "core.hooksPath"); cerr == nil && custom != "" {
		notes = append(notes, "git runs hooks from core.hooksPath ("+custom+"), so the hook was installed there")
	}

	ok, note, err := hook.Install(dir)

	switch {
	case err != nil:
		return false, append(notes, "the hook was not installed: "+err.Error())
	case note != "":
		return false, append(notes, note)
	}

	return ok, notes
}

// gitOutput runs a read-only git command in dir and returns its trimmed output. Nothing here touches the network.
func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output() //nolint:gosec // fixed git subcommands; dir is the caller's project folder.
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}
