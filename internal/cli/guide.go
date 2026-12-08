package cli

import (
	"io"
	"text/template"
)

const guideTemplate = `scrambler {{.Version}}
{{.Purpose}}, by encrypting them into a committed mirror.
Status: early scaffold. Only version and help work so far.

Role and boundaries
  Works on files in the project folder. Keys never live in the repository.

Documentation for agents
{{- range .Docs}}
  {{.}}
{{- end}}

Commands
  Inspect
    version   Print the build version
    help      Show the full command list

Automation rules
  Commands that change files will offer --dry-run and --yes, and will not wait for a terminal prompt.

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
