---
title: Command surface
type: discuss
milestone: We have the design the code needs
status: closed
claimed_by: maintainer
blocked_by: []
---

## Question

Which commands and flags does the tool have, and which of them change files and so need a dry run?

## Answer

The tool has these commands. Folder layout is the default `pii/` to `enc/`, with overrides left for later.

| Command | What it does | Changes files |
| --- | --- | --- |
| `init` | One-time setup: creates `pii/` and `enc/`, adds `pii/` to `.gitignore`, sets up the key and installs the pre-commit hook. A flag skips the hook offer in scripts. | Yes |
| `encrypt` | Writes `pii/` into `enc/`. Only ever writes the mirror. `--rekey` re-encrypts everything under the newest key (added by [Key handling](03-key-handling.md)). | Yes |
| `decrypt` | Writes `enc/` into `pii/`. Only ever writes the plaintext side. | Yes |
| `sync` | The single daily command. Does the safe direction for each file and stops on a file that changed on both sides. | Yes |
| `status` | Lists which files are out of sync, one labelled line each. Always exits 0. `--check` exits 1 when anything is out of sync, for CI. `--check-commit` exits 1 only when a commit could leak or lose a file, for the hook (added after review). `--json` is the machine form. | No |
| `version`, `help` | Already built. | No |

Rules for every command:

- Every command that changes files takes `--dry-run`, which reports and writes nothing.
- No command prompts, so there is no `--yes` flag (changed when the commands were built; see [Commands on the library](05-commands.md)).
- Exit codes stay 0 success, 1 a command failed, 2 the command was called wrongly.

Open points handed on:

- How `sync` treats a file changed on both sides, and what a changed, renamed or deleted file does: [Mirror rules](02-mirror-rules.md).
- How `init` finds or creates the shared key, and what happens when it is missing: [Key handling](03-key-handling.md).
