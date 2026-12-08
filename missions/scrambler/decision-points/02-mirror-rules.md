---
title: Mirror rules
type: discuss
milestone: We have the design the code needs
status: closed
claimed_by: maintainer
blocked_by: []
---

## Question

How does the plaintext folder map onto the encrypted mirror, and what happens to a changed, renamed, deleted or conflicting file?

## Answer

The default layout is `pii/` for plaintext and `enc/` for the committed mirror. Overrides come later.

| Rule | Decision |
| --- | --- |
| Names | One file in `pii/` becomes one file in `enc/` at the same path with `.age` added, so `pii/a/b.md` becomes `enc/a/b.md.age`. Names and folder structure are visible to anyone who gets the repo, so nothing sensitive goes in a name. The tool and its docs say so. |
| Telling which side changed | A git-ignored local state file records a hash of each plaintext file and of its encrypted partner after every sync. A changed plaintext hash means a local edit, and a changed encrypted hash means a pull brought a new version. On a fresh clone with no state, the tool decrypts and compares. |
| Both sides changed | `sync` skips that file, still syncs the others, lists the conflict and exits 1. `encrypt --force` on that path keeps the plaintext. `decrypt --force` keeps the pulled version and first saves the local plaintext beside it as `name.md.local`. |
| Deleted or renamed | `status` reports the file as removed on one side, and `sync` leaves the other side alone. `--prune` deletes the matching file on the other side. A rename is a delete plus an add. `--dry-run` shows what `--prune` would remove. |
| Which files count | Every regular file under `pii/`, dotfiles included. The tool's state file and `.local` backups are skipped. A symlink or special file stops the run with a message naming it. Empty folders and file permissions are not kept. |

Why age output is never compared directly: each encryption uses a fresh random file key, so encrypting the same file twice gives different bytes. That is why the state file exists.

Dependency for later: the state file's name and location, and an ignore list, are build details and the overrides left for later.
