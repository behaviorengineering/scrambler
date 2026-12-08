package hook_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// repo is a throwaway git repository with scrambler installed on PATH and its own home folder.
type repo struct {
	t    *testing.T
	dir  string
	env  []string
	bin  string
	home string
}

func newRepo(t *testing.T) *repo {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("the hook is a POSIX shell script")
	}

	for _, tool := range []string{"git", "sh", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}

	bin := filepath.Join(t.TempDir(), "bin")
	build := exec.Command("go", "build", "-o", filepath.Join(bin, "scrambler"), "../../cmd/scrambler") //nolint:gosec // fixed arguments in a test.

	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build scrambler: %v\n%s", err, out)
	}

	home := t.TempDir()
	r := &repo{
		t: t, dir: filepath.Join(t.TempDir(), "demo"), bin: bin, home: home,
		env: append(os.Environ(), "HOME="+home, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com"),
	}

	if err := os.MkdirAll(r.dir, 0o750); err != nil {
		t.Fatal(err)
	}

	r.must("git", "init", "-q", "-b", "main")
	r.must("scrambler", "init")

	return r
}

func (r *repo) run(name string, args ...string) (string, error) {
	r.t.Helper()

	// exec resolves a bare name from this process's PATH, so name the built binary by its full path.
	if name == "scrambler" {
		name = filepath.Join(r.bin, "scrambler")
	}

	cmd := exec.Command(name, args...) //nolint:gosec // fixed commands in a test.
	cmd.Dir, cmd.Env = r.dir, r.env
	out, err := cmd.CombinedOutput()

	return string(out), err
}

func (r *repo) must(name string, args ...string) string {
	r.t.Helper()

	out, err := r.run(name, args...)
	if err != nil {
		r.t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}

	return out
}

func (r *repo) write(rel, body string) {
	r.t.Helper()

	p := filepath.Join(r.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		r.t.Fatal(err)
	}

	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func TestHookBlocksPlaintextThatIsNotYetEncrypted(t *testing.T) {
	r := newRepo(t)
	r.write("pii/a.md", "secret")
	r.must("git", "add", "-A", ".")

	out, err := r.run("git", "commit", "-q", "-m", "x")
	if err == nil || !strings.Contains(out, "could leak or lose") {
		t.Errorf("commit with unencrypted plaintext: err %v, out %q; want it blocked", err, out)
	}
}

func TestHookBlocksStagedPlaintext(t *testing.T) {
	r := newRepo(t)
	r.write("pii/a.md", "secret")
	r.must("scrambler", "sync")
	r.must("git", "add", "-f", "pii/a.md")

	out, err := r.run("git", "commit", "-q", "-m", "x")
	if err == nil || !strings.Contains(out, "files under pii/ are staged") {
		t.Errorf("commit with staged plaintext: err %v, out %q; want it blocked", err, out)
	}
}

func TestHookBlocksAnUnresolvedConflict(t *testing.T) {
	r := newRepo(t)
	r.write("pii/a.md", "v1")
	r.must("scrambler", "sync")
	r.write("pii/a.md", "mine")

	// Replace the mirror file with a different valid version, as a pull would.
	other := newRepo(t)
	other.write("pii/a.md", "theirs")
	other.must("scrambler", "encrypt")

	data, err := os.ReadFile(filepath.Join(other.dir, "enc", "a.md.age"))
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(r.dir, "enc", "a.md.age"), data, 0o600); err != nil {
		t.Fatal(err)
	}

	r.must("git", "add", "-A", ".")

	if out, err := r.run("git", "commit", "-q", "-m", "x"); err == nil {
		t.Errorf("commit with a conflict went through:\n%s", out)
	}
}

func TestHookPassesWhenInSync(t *testing.T) {
	r := newRepo(t)
	r.write("pii/a.md", "secret")
	r.must("scrambler", "sync")
	r.must("git", "add", "-A", ".")

	if out, err := r.run("git", "commit", "-q", "-m", "x"); err != nil {
		t.Errorf("commit in sync: %v\n%s", err, out)
	}

	tracked := r.must("git", "ls-files")
	if strings.Contains(tracked, "pii/") || !strings.Contains(tracked, "enc/a.md.age") {
		t.Errorf("tracked files = %q, want the mirror and no plaintext", tracked)
	}
}

func TestHookLetsAFreshCloneCommitBeforeDecrypting(t *testing.T) {
	r := newRepo(t)
	r.write("pii/a.md", "secret")
	r.must("scrambler", "sync")
	r.must("git", "add", "-A", ".")
	r.must("git", "commit", "-q", "-m", "one")

	clone := filepath.Join(filepath.Dir(r.dir), "clone")
	r.must("git", "clone", "-q", r.dir, clone)

	c := &repo{t: t, dir: clone, env: r.env, bin: r.bin, home: r.home}
	c.must("scrambler", "init")
	c.write("README.md", "an unrelated change")
	c.must("git", "add", "README.md")

	if out, err := c.run("git", "commit", "-q", "-m", "readme"); err != nil {
		t.Errorf("a fresh clone could not commit before decrypting: %v\n%s", err, out)
	}
}
