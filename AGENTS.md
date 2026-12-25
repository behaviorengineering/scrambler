# scrambler

A small Go command-line tool that keeps a project's sensitive files out of git as plaintext, by encrypting them into a committed mirror. The commands are `init`, `encrypt`, `decrypt`, `sync`, `status`, `version` and `help`.

## Rules

- **This repo is public.** Put no client, business or personal information in code, docs, tests, missions or logs. Every example is invented.
- Keys never live in this repository.
- Keys are age post-quantum hybrid keys. Do not switch to classic X25519 keys.
- Every error that leaves `pkg/scrambler` is an `*scrambler.Error` with a `Code`. Add a code rather than returning a bare error.
- Run the checks with the pinned tools: `go tool task --list` shows the verbs, and `go tool task ci` runs what CI runs.
- Go code follows the `octo-go:golang-quality` skill. The command line uses Cobra and follows `octo-go:cli-command-surface`.

## Using the CLI

- `scrambler` with no arguments prints the agent operating guide and exits 0.
- `scrambler sync` is the daily command, `scrambler status --check` exits 1 when the mirror is out of sync, and every command that changes files takes `--dry-run`. Nothing prompts.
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
| `pkg/scrambler/` | The public API (`Init`, `Encrypt`, `Decrypt`, `Sync`, `Status`) so other Go modules can import it. The implementation stays in `internal/`. |
| `internal/config/` | The committed `.scrambler.json`: public keys, newest first. |
| `internal/keys/` | Key creation, the private key lookup order and the wrong-key check. |
| `internal/mirror/` | Scanning both sides, the state file, the planner that classifies each file, and applying the plan. |
| `internal/hook/` | The pre-commit hook text and its installer. |
| `scripts/` | The release decision scripts that the auto patch workflow runs. Copied from the `octo-go:manage-go-releases` skill, so change them there first. |
| `.goreleaser.yaml` | The release build: six platforms, checksums, grouped changelog. |
| `missions/` | Planning records for this tool: the mission, its decision points and its log. |

## SonarCloud

This repository is scanned by SonarCloud. The SonarCloud organization is `behaviorengineering`. The project key is `behaviorengineering_scrambler`.

SonarCloud uses Autoscan (automatic analysis) on `main` and on pull requests. The quality gate requires new-code security rating A.

This repository has no `providers/switchyard` submodule, so the Switchyard `sonar.exclusions` entry does not apply.
