# scrambler

Keep a project's sensitive files out of git as plaintext, by encrypting them into a committed mirror.

**Status:** early scaffold. The command line builds and runs, and only `version` and `help` do anything yet.

## Develop

This repo pins its own tools, so Go is the only thing you need installed.

```bash
go tool task --list   # the available tasks
go tool task ci       # vet, lint, test and build
go run ./cmd/scrambler
```

## Releases (for agents)

Every merge to `main` that changes the product cuts a patch tag (`vX.Y.Z`) and publishes binaries with GoReleaser.

- A merge whose commits are all `docs:`, `chore:` or `ci:`, or whose subject says `[skip release]`, gets no tag.
- A merge that only touches agent files (`AGENTS.md`, `CLAUDE.md`, `.claude/`) gets no tag.
- Cut a minor or major release by running the **Auto patch release** workflow by hand and choosing the bump.
- Install a tagged build with `go install github.com/behaviorengineering/scrambler/cmd/scrambler@vX.Y.Z`, or download an archive and `checksums.txt` from the release page. `scrambler version` prints the tag either way.
- Pin a consumer to a tag only after the release workflow has finished green.

## Licence

MIT. See [LICENSE](LICENSE).
