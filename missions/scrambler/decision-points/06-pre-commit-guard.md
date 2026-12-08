---
title: Pre-commit guard
type: task
milestone: We have the guard and a released version
status: closed
claimed_by: maintainer
blocked_by: []
---

## Question

Add a hook that blocks a commit containing plaintext from the protected folder, and a command that installs it.

## Answer

`init` installs a pre-commit hook, and `--no-hook` skips it. The hook blocks a commit when any file under `pii/` is staged, when `scrambler` is not installed, or when `scrambler status --check-commit` finds plaintext that is new, edited or removed and not yet in the mirror, or a conflict. Files that only arrived in a pull do not block, so a fresh clone can commit before it decrypts. (A review found the first version used the strict `--check` and blocked fresh clones; it was fixed and now has a test that runs the real script.) It prints the report only when it blocks. An existing pre-commit hook that scrambler did not write is left alone, with a note.

Tested by running the real script in throwaway repositories: staged plaintext, unencrypted plaintext and a conflict are blocked; an in-sync commit and a fresh clone's commit go through.
