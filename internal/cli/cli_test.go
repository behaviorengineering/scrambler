package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const testVersion = "v0.0.0-test"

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
	code, stdout, _ := run(t, "version")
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

	if !strings.Contains(stdout, "version") {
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
