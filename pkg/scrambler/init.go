package scrambler

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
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
	if ctx == nil {
		return InitResult{}, errors.New("a context is required")
	}

	if p.Root == "" {
		return InitResult{}, errors.New("the project root is required")
	}

	if err := ctx.Err(); err != nil {
		return InitResult{}, err
	}

	res := InitResult{}

	cfg, err := config.Load(p.Root)

	switch {
	case err == nil:
		res.KeyName = cfg.Newest().Name
		res.Notes = append(res.Notes, "the project already has a key, so none was created")
	case errors.Is(err, config.ErrNotInitialised):
		if res, err = newKey(p, o); err != nil {
			return res, err
		}
	default:
		return res, err
	}

	if o.DryRun {
		res.Notes = append(res.Notes, "dry run: nothing was written")

		return res, nil
	}

	if err := scaffold(p.Root); err != nil {
		return res, err
	}

	if !o.NoHook {
		res.HookInstalled, res.Notes = installHook(p.Root, res.Notes)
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

	if err := keys.Write(res.KeyPath, private); err != nil {
		return res, err
	}

	if err := (config.Config{Keys: []config.Key{{Name: name, Recipient: public}}}).Save(p.Root); err != nil {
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

func installHook(root string, notes []string) (bool, []string) {
	gitDir := filepath.Join(root, ".git")
	if info, err := os.Stat(gitDir); err != nil || !info.IsDir() {
		return false, append(notes, "no git repository here, so no hook was installed")
	}

	ok, note, err := hook.Install(filepath.Join(gitDir, "hooks"))

	switch {
	case err != nil:
		return false, append(notes, "the hook was not installed: "+err.Error())
	case note != "":
		return false, append(notes, note)
	}

	return ok, notes
}
