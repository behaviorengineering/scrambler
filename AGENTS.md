# scrambler

A small Go command-line tool that keeps a project's sensitive files out of git as plaintext, by encrypting them into a committed mirror. Early scaffold: only `version` and `help` exist so far.

## Rules

- **This repo is public.** Put no client, business or personal information in code, docs, tests, missions or logs. Every example is invented.
- Keys never live in this repository.
- Run the checks with the pinned tools: `go tool task --list` shows the verbs, and `go tool task ci` runs what CI runs.
- Go code follows the `octo-go:golang-quality` skill. The command line uses Cobra and follows `octo-go:cli-command-surface`.

## Using the CLI

- `scrambler` with no arguments prints the agent operating guide and exits 0.
- `scrambler version` prints the build version. `task build` stamps it from `git describe`, and a build outside a git checkout prints `dev`.
- `scrambler help` lists every command.
- Exit codes: 0 success, 1 a command failed, 2 the command was called wrongly.

## Releases

A merge to `main` tags a patch release and GoReleaser publishes it. Commits that are only `docs:`, `chore:` or `ci:` get no tag. See the README for the full rules. Never force-push a tag.

## Layout

| Path | What it holds |
| --- | --- |
| `cmd/scrambler/` | The entrypoint. Wiring only. It passes the build version into `cli.Execute`. |
| `internal/cli/` | The Cobra command tree. |
| `internal/buildinfo/` | The version variable that `task build` stamps. |
| `pkg/scrambler/` | Planned, not written yet. The public API (encrypt, decrypt, status) goes here so other Go modules can import it. The implementation stays in `internal/`. |
| `scripts/` | The release decision scripts that the auto patch workflow runs. Copied from the `octo-go:manage-go-releases` skill, so change them there first. |
| `.goreleaser.yaml` | The release build: six platforms, checksums, grouped changelog. |
| `missions/` | Planning records for this tool: the mission, its decision points and its log. |
