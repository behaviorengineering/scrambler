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

`init` installs a pre-commit hook, and `--no-hook` skips it. The hook blocks a commit when any file under `pii/` is staged, when `scrambler` is not installed, or when `scrambler status --check` reports anything out of sync. It prints the report only when it blocks. An existing pre-commit hook that scrambler did not write is left alone, with a note.

Checked by hand in a throwaway repository: a commit before `sync` was blocked, a forced `git add` of a plaintext file was blocked, and the commit went through after `sync`.
