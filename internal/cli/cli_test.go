package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const (
	testVersion = "v0.0.0-test"
	cmdVersion  = "version"
	keyName     = "demo"
)

var errDiskFull = errors.New("disk full")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errDiskFull }

func run(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()

	var out, errOut bytes.Buffer

	code = Execute(Config{Version: testVersion, Stdout: &out, Stderr: &errOut}, args)

	return code, out.String(), errOut.String()
}

func TestBareInvokePrintsGuide(t *testing.T) {
	code, stdout, _ := run(t)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	if !strings.HasPrefix(stdout, "scrambler "+testVersion+"\n") {
		t.Errorf("guide does not open with the name and version:\n%s", stdout)
	}

	if !strings.Contains(stdout, purpose) {
		t.Errorf("guide does not carry the shared purpose line:\n%s", stdout)
	}

	if lines := strings.Count(stdout, "\n"); lines < 10 {
		t.Errorf("guide has %d lines, want at least 10", lines)
	}
}

func TestGuideDocPathsExist(t *testing.T) {
	_, stdout, _ := run(t)

	var inDocs bool

	for line := range strings.SplitSeq(stdout, "\n") {
		switch {
		case line == "Documentation for agents":
			inDocs = true
		case inDocs && strings.TrimSpace(line) == "":
			return
		case inDocs:
			path := filepath.Join("..", "..", strings.TrimSpace(line))
			if _, err := os.Stat(path); err != nil {
				t.Errorf("guide names %q, which does not exist: %v", line, err)
			}
		}
	}

	t.Fatal("guide has no documentation section")
}

func TestVersion(t *testing.T) {
	code, stdout, _ := run(t, cmdVersion)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	if want := "scrambler " + testVersion + "\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestHelpListsCommands(t *testing.T) {
	code, stdout, _ := run(t, "help")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	if !strings.Contains(stdout, cmdVersion) {
		t.Errorf("help does not list the version command:\n%s", stdout)
	}
}

func TestUnknownCommandIsAUsageError(t *testing.T) {
	code, _, stderr := run(t, "not-a-command")
	if code != exitUsage {
		t.Fatalf("exit code = %d, want %d", code, exitUsage)
	}

	if !strings.Contains(stderr, "scrambler help") {
		t.Errorf("stderr does not point to help:\n%s", stderr)
	}
}

func TestCommandFailureIsARuntimeError(t *testing.T) {
	var errOut bytes.Buffer

	cfg := Config{Version: testVersion, Stdout: &bytes.Buffer{}, Stderr: &errOut}
	root := newRootCmd(cfg)
	root.AddCommand(&cobra.Command{
		Use: "boom",
		RunE: runE(func(*cobra.Command, []string) error {
			return errDiskFull
		}),
	})

	code := execute(root, &errOut, []string{"boom"})
	if code != exitFailure {
		t.Fatalf("exit code = %d, want %d", code, exitFailure)
	}

	if !strings.Contains(errOut.String(), "disk full") {
		t.Errorf("stderr does not carry the failure:\n%s", errOut.String())
	}

	if strings.Contains(errOut.String(), "scrambler help") {
		t.Errorf("a runtime failure must not point to help:\n%s", errOut.String())
	}
}

func TestFailedWriteIsARuntimeError(t *testing.T) {
	var errOut bytes.Buffer

	code := Execute(Config{Version: testVersion, Stdout: failingWriter{}, Stderr: &errOut}, []string{"version"})
	if code != exitFailure {
		t.Fatalf("exit code = %d, want %d", code, exitFailure)
	}

	if strings.Contains(errOut.String(), "scrambler help") {
		t.Errorf("a failed write must not point to help:\n%s", errOut.String())
	}
}

func TestNilWritersFailClosed(t *testing.T) {
	var out bytes.Buffer

	cases := map[string]Config{
		"nil stderr": {Version: testVersion, Stdout: &out},
		"nil stdout": {Version: testVersion, Stderr: &out},
	}

	for name, cfg := range cases {
		if code := Execute(cfg, []string{"version"}); code != exitFailure {
			t.Errorf("%s: exit code = %d, want %d", name, code, exitFailure)
		}
	}
}

// project helpers for the command tests.

type env struct {
	home, root string
}

func newEnv(t *testing.T) env {
	t.Helper()

	return env{home: t.TempDir(), root: filepath.Join(t.TempDir(), "demo")}
}

func (e env) run(t *testing.T, extra map[string]string, args ...string) (code int, stdout, stderr string) {
	t.Helper()

	var out, errOut bytes.Buffer

	getenv := func(k string) string { return extra[k] }
	code = Execute(Config{
		Version: testVersion, Stdout: &out, Stderr: &errOut,
		Getenv: getenv, Home: e.home, Cwd: e.root,
	}, args)

	return code, out.String(), errOut.String()
}

func (e env) put(t *testing.T, rel, body string) {
	t.Helper()

	p := filepath.Join(e.root, "pii", filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (e env) initialised(t *testing.T) {
	t.Helper()

	if err := os.MkdirAll(e.root, 0o755); err != nil {
		t.Fatal(err)
	}

	if code, _, stderr := e.run(t, nil, "init", "--no-hook"); code != 0 {
		t.Fatalf("init exit %d: %s", code, stderr)
	}
}

func TestInitThenSyncThenStatusIsClean(t *testing.T) {
	e := newEnv(t)
	e.initialised(t)
	e.put(t, "a.md", "secret")

	code, stdout, stderr := e.run(t, nil, "status", "--check")
	if code != exitFailure || !strings.Contains(stdout, "new here") {
		t.Fatalf("status --check before sync: exit %d, out %q, err %q; want exit 1 naming the file", code, stdout, stderr)
	}

	if code, _, stderr := e.run(t, nil, "sync"); code != 0 {
		t.Fatalf("sync exit %d: %s", code, stderr)
	}

	if code, stdout, _ := e.run(t, nil, "status", "--check"); code != 0 {
		t.Errorf("status --check after sync: exit %d, out %q; want 0", code, stdout)
	}
}

func TestStatusWithoutCheckExitsZero(t *testing.T) {
	e := newEnv(t)
	e.initialised(t)
	e.put(t, "a.md", "x")

	if code, stdout, _ := e.run(t, nil, "status"); code != 0 || !strings.Contains(stdout, "Out of sync:") {
		t.Errorf("status: exit %d, out %q; want 0 with a summary", code, stdout)
	}
}

func TestStatusJSON(t *testing.T) {
	e := newEnv(t)
	e.initialised(t)
	e.put(t, "a.md", "x")

	code, stdout, _ := e.run(t, nil, "status", "--json")

	var got struct {
		Entries   []struct{ Path, State string } `json:"entries"`
		OutOfSync int                            `json:"out_of_sync"`
	}

	if err := json.Unmarshal([]byte(stdout), &got); err != nil || code != 0 {
		t.Fatalf("exit %d, parse error %v, out %q", code, err, stdout)
	}

	if got.OutOfSync != 1 || got.Entries[0].Path != "a.md" || got.Entries[0].State != "new-local" {
		t.Errorf("json = %+v", got)
	}
}

func TestDryRunWritesNothingAndSaysSo(t *testing.T) {
	e := newEnv(t)
	e.initialised(t)
	e.put(t, "a.md", "x")

	code, stdout, _ := e.run(t, nil, "sync", "--dry-run")
	if code != 0 || !strings.Contains(stdout, "dry run") || !strings.Contains(stdout, "would act") {
		t.Fatalf("exit %d, out %q", code, stdout)
	}

	if _, err := os.Stat(filepath.Join(e.root, "enc", "a.md.age")); !os.IsNotExist(err) {
		t.Errorf("dry run wrote the mirror: %v", err)
	}
}

func TestConflictExitsOneAndOtherFilesSync(t *testing.T) {
	e := newEnv(t)
	e.initialised(t)
	e.put(t, "a.md", "v1")

	if code, _, stderr := e.run(t, nil, "sync"); code != 0 {
		t.Fatalf("sync exit %d: %s", code, stderr)
	}

	e.put(t, "a.md", "mine")
	e.put(t, "other.md", "new")

	if err := os.Remove(filepath.Join(e.root, "enc", "a.md.age")); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := e.run(t, nil, "sync")
	if code != exitFailure || !strings.Contains(stdout, "conflict") || !strings.Contains(stderr, "--force") {
		t.Fatalf("exit %d, out %q, err %q; want exit 1 naming the conflict and --force", code, stdout, stderr)
	}

	if _, err := os.Stat(filepath.Join(e.root, "enc", "other.md.age")); err != nil {
		t.Errorf("the other file did not sync: %v", err)
	}

	if code, _, _ := e.run(t, nil, "encrypt", "--force"); code != 0 {
		t.Errorf("encrypt --force exit %d, want 0", code)
	}
}

func TestMissingKeyStopsDecryptWithTheLookupOrder(t *testing.T) {
	e := newEnv(t)
	e.initialised(t)
	e.put(t, "a.md", "x")

	if code, _, _ := e.run(t, nil, "sync"); code != 0 {
		t.Fatal("sync failed")
	}

	if err := os.RemoveAll(filepath.Join(e.root, "pii")); err != nil {
		t.Fatal(err)
	}

	e.home = t.TempDir()

	code, stdout, stderr := e.run(t, nil, "decrypt")
	if strings.Contains(stdout, "Files:") {
		t.Errorf("a failed decrypt printed a summary:\n%s", stdout)
	}

	if code != exitFailure || !strings.Contains(stderr, "SCRAMBLER_KEY") || strings.Contains(stderr, "scrambler help") {
		t.Errorf("exit %d, err %q; want exit 1 naming the lookup order and no help hint", code, stderr)
	}
}

func TestKeyFromEnvironmentDecrypts(t *testing.T) {
	e := newEnv(t)
	e.initialised(t)
	e.put(t, "a.md", "x")

	if code, _, _ := e.run(t, nil, "sync"); code != 0 {
		t.Fatal("sync failed")
	}

	priv, err := os.ReadFile(filepath.Join(e.home, ".config", "scrambler", "keys", keyName+".txt"))
	if err != nil {
		t.Fatal(err)
	}

	if err := os.RemoveAll(filepath.Join(e.root, "pii")); err != nil {
		t.Fatal(err)
	}

	e.home = t.TempDir()

	if code, _, stderr := e.run(t, map[string]string{"SCRAMBLER_KEY": string(priv)}, "decrypt"); code != 0 {
		t.Fatalf("decrypt exit %d: %s", code, stderr)
	}

	if got, err := os.ReadFile(filepath.Join(e.root, "pii", "a.md")); err != nil || string(got) != "x" {
		t.Errorf("decrypted = %q, %v", got, err)
	}
}

func TestCommandsBeforeInitPointToInit(t *testing.T) {
	e := newEnv(t)
	if err := os.MkdirAll(e.root, 0o755); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := e.run(t, nil, "status")
	if code != exitFailure || !strings.Contains(stderr, "scrambler init") {
		t.Errorf("exit %d, err %q; want exit 1 pointing to init", code, stderr)
	}
}

func TestInitDryRunAndNoOverwrite(t *testing.T) {
	e := newEnv(t)
	if err := os.MkdirAll(e.root, 0o755); err != nil {
		t.Fatal(err)
	}

	if code, stdout, _ := e.run(t, nil, "init", "--dry-run"); code != 0 || !strings.Contains(stdout, "nothing was written") {
		t.Fatalf("init --dry-run: exit %d, out %q", code, stdout)
	}

	if _, err := os.Stat(filepath.Join(e.root, ".scrambler.json")); !os.IsNotExist(err) {
		t.Errorf("dry run wrote the config: %v", err)
	}
}

func TestHelpListsEveryCommand(t *testing.T) {
	_, stdout, _ := run(t, "help")

	for _, c := range []string{"init", "encrypt", "decrypt", "sync", "status", "version"} {
		if !strings.Contains(stdout, c) {
			t.Errorf("help does not list %q:\n%s", c, stdout)
		}
	}
}

func TestEncryptHasRekeyAndDecryptDoesNot(t *testing.T) {
	_, enc, _ := run(t, "encrypt", "--help")
	_, dec, _ := run(t, "decrypt", "--help")

	if !strings.Contains(enc, "--rekey") || strings.Contains(dec, "--rekey") {
		t.Errorf("--rekey belongs on encrypt only.\nencrypt:\n%s\ndecrypt:\n%s", enc, dec)
	}
}

func TestCheckCommitIgnoresPulledFilesButBlocksLocalOnes(t *testing.T) {
	e := newEnv(t)
	e.initialised(t)
	e.put(t, "a.md", "x")

	if code, _, stderr := e.run(t, nil, "sync"); code != 0 {
		t.Fatalf("sync exit %d: %s", code, stderr)
	}

	// A fresh clone: only the mirror and the config.
	if err := os.RemoveAll(filepath.Join(e.root, "pii")); err != nil {
		t.Fatal(err)
	}

	if code, stdout, _ := e.run(t, nil, "status", "--check-commit"); code != 0 {
		t.Errorf("--check-commit on pulled files: exit %d, out %q; want 0", code, stdout)
	}

	if code, _, _ := e.run(t, nil, "status", "--check"); code != exitFailure {
		t.Errorf("--check on pulled files: exit %d; want 1, because CI wants a full match", code)
	}

	e.put(t, "mine.md", "new")

	if code, stdout, _ := e.run(t, nil, "status", "--check-commit"); code != exitFailure || !strings.Contains(stdout, "mine.md") {
		t.Errorf("--check-commit on a new local file: exit %d, out %q; want 1 naming it", code, stdout)
	}
}

func TestDryRunSummaryShowsPlannedChanges(t *testing.T) {
	e := newEnv(t)
	e.initialised(t)
	e.put(t, "a.md", "x")

	_, stdout, _ := e.run(t, nil, "sync", "--dry-run")
	if !strings.Contains(stdout, "Out of sync:  1") {
		t.Errorf("dry run summary:\n%s\nwant Out of sync: 1", stdout)
	}
}

func TestMaxSizeStopsAndCanBeRaised(t *testing.T) {
	e := newEnv(t)
	e.initialised(t)
	e.put(t, "big.bin", strings.Repeat("x", 2*mebibyte))

	code, _, stderr := e.run(t, nil, "sync", "--max-size", "1")
	if code != exitFailure || !strings.Contains(stderr, "big.bin") || !strings.Contains(stderr, "--max-size") {
		t.Fatalf("exit %d, err %q; want exit 1 naming the file and the flag", code, stderr)
	}

	if code, _, stderr := e.run(t, nil, "sync", "--max-size", "3"); code != 0 {
		t.Errorf("sync with a raised limit: exit %d, err %q", code, stderr)
	}

	if code, _, _ := e.run(t, nil, "sync", "--max-size", "-1"); code != exitFailure {
		t.Errorf("negative --max-size: exit %d, want 1", code)
	}
}

func TestKeyWarningGoesToStderrOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits mean nothing on Windows")
	}

	e := newEnv(t)
	e.initialised(t)
	e.put(t, "a.md", "x")

	if code, _, _ := e.run(t, nil, "sync"); code != 0 {
		t.Fatal("sync failed")
	}

	if err := os.RemoveAll(filepath.Join(e.root, "pii")); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(filepath.Join(e.home, ".config", "scrambler", "keys", keyName+".txt"), 0o644); err != nil { //nolint:gosec // the loose mode is the case under test.
		t.Fatal(err)
	}

	code, stdout, stderr := e.run(t, nil, "decrypt")
	if code != 0 || !strings.Contains(stderr, "warning") || strings.Contains(stdout, "warning") {
		t.Errorf("exit %d, out %q, err %q; want the warning on stderr only", code, stdout, stderr)
	}
}

func TestProjectFlagsAppearOnlyWhereTheyApply(t *testing.T) {
	_, version, _ := run(t, "version", "--help")
	_, status, _ := run(t, "status", "--help")
	_, init, _ := run(t, "init", "--help")

	if strings.Contains(version, "--root") {
		t.Errorf("version lists --root:\n%s", version)
	}

	for _, f := range []string{"--root", "--key-file", "--max-size", "--check-commit"} {
		if !strings.Contains(status, f) {
			t.Errorf("status does not list %s:\n%s", f, status)
		}
	}

	if !strings.Contains(init, "--root") || strings.Contains(init, "--key-file") {
		t.Errorf("init flags are wrong:\n%s", init)
	}
}
