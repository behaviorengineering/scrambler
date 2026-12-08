# scrambler

Keep a project's sensitive files out of git as plaintext, by encrypting them into a committed mirror.

**Status:** working. `init`, `encrypt`, `decrypt`, `sync` and `status` are built.

## Use

Your sensitive files live in `pii/`, which git ignores. Their encrypted copies live in `enc/`, which you commit.

```bash
scrambler init      # once per project: folders, .gitignore, key, pre-commit hook
scrambler sync      # the daily command: bring pii/ and enc/ up to date
scrambler status    # what is out of sync (--json for machines)
```

- `pii/notes/a.md` becomes `enc/notes/a.md.age`. File names are visible to anyone who gets the repo, so keep secrets out of names.
- `sync` does the safe direction for each file and stops on a file that changed on both sides. Resolve it with `encrypt --force` (keep your plaintext) or `decrypt --force` (keep the mirror version; yours is saved as `NAME.local`).
- A deleted file is reported, and only `--prune` removes its partner on the other side.
- Every command that changes files takes `--dry-run`. Nothing prompts.
- `status --check` exits 1 when anything is out of sync, for CI. `status --check-commit` exits 1 only when a commit could leak or lose a file, which is what the hook uses.
- A file over 50 MiB stops the run and names the file. Raise the limit with `--max-size` (in MiB). Git is a poor home for large binaries.
- `encrypt --rekey` re-encrypts everything under the newest key, for after a key leak.

### Keys

- Each project has its own key, shared by the team. `init` creates it, stores the private half under `~/.config/scrambler/keys/<name>.txt` and commits only the public half in `.scrambler.json`.
- Copy the private key into your team password manager straight away. It is the only copy.
- Keys are post-quantum hybrid age keys, which is what age recommends today.
- The private key is found through `--key-file`, then `SCRAMBLER_KEY_FILE`, then `SCRAMBLER_KEY` (the key text, handy in CI), then the default path above.
- `encrypt` needs only the public key. `decrypt` and a first `status` on a fresh clone need the private key.
- If the key file can be read by other users, the tool warns on stderr and carries on. Fix it with `chmod 600`.
- This guards against a breach of the repository. It is not access control: anyone who had the key and a clone of the repo can still read what was in it then.

## Use as a Go library

```go
import "github.com/behaviorengineering/scrambler/pkg/scrambler"
```

`Init`, `Encrypt`, `Decrypt`, `Sync` and `Status` take a context and a `Project`, and return a `Report`. Each verb has its own options type. Every error is an `*scrambler.Error`; match its `Code` with `errors.As` (`CodeNotInitialised`, `CodeNoKey`, `CodeWrongKey`, `CodeUnsafeFile`, `CodeTooLarge`, `CodeInvalid`, `CodeFailed`).

### The pre-commit hook

`init` installs it where git will run it (it follows worktrees and `core.hooksPath`). It blocks a commit when plaintext from `pii/` is staged, when plaintext is not yet encrypted, or when a file is in conflict. Files that only arrived in a pull do not block, so a fresh clone can commit before it has decrypted anything.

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
