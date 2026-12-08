package cli

import (
	"io"
	"text/template"
)

const guideTemplate = `scrambler {{.Version}}
{{.Purpose}}, by encrypting them into a committed mirror.

Role and boundaries
  Works on pii/ (plaintext, ignored by git) and enc/ (encrypted, committed) in one project.
  Keys never live in the repository. Never commit anything from pii/.

Documentation for agents
{{- range .Docs}}
  {{.}}
{{- end}}

Commands
  Inspect (read-only)
    status    Show which files are out of sync (--json for machines; --check exits 1 if any, --check-commit only if a commit could leak or lose a file)
    version   Print the build version
    help      Show the full command list
  Change files (all take --dry-run, which reports and writes nothing)
    sync      The daily command: bring both sides up to date, stop on a conflict
    encrypt   Write pii/ into enc/ (--rekey after a key leak, --prune, --force)
    decrypt   Write enc/ into pii/ (--prune, --force keeps the mirror version and saves yours as NAME.local)
  Set up
    init      Create the folders, the .gitignore entry, the project key and the pre-commit hook

Automation rules
  No command waits for a terminal prompt. Use --dry-run first, then run the command for real.
  Exit codes: 0 success, 1 a command failed or a conflict needs a decision, 2 called wrongly.
  Files over 50 MiB stop the run; raise the limit with --max-size (in MiB).
  The private key is found through --key-file, SCRAMBLER_KEY_FILE, SCRAMBLER_KEY, then the default key path.

Full command list: scrambler help
`

var guideTmpl = template.Must(template.New("guide").Parse(guideTemplate))

type guideData struct {
	Version string
	Purpose string
	Docs    []string
}

// writeGuide prints the agent operating guide shown on a bare invoke.
func writeGuide(w io.Writer, version string) error {
	return guideTmpl.Execute(w, guideData{
		Version: version,
		Purpose: purpose,
		Docs:    []string{"AGENTS.md"},
	})
}
