---
title: Commands on the library
type: task
milestone: We have a working encrypt, decrypt and status flow
status: closed
claimed_by: maintainer
blocked_by: []
---

## Question

Wire the agreed commands onto the library, with dry runs and a non-interactive escape on every command that changes files.

## Answer

Wired `init`, `encrypt`, `decrypt`, `sync` and `status` onto the library, with `--dry-run` on every command that changes files. `status` takes `--check` and `--json`. `encrypt` takes `--rekey`, `--prune` and `--force`; `decrypt` takes `--prune` and `--force`; `sync` takes `--prune`. A conflict that is left unresolved exits 1 after the other files have synced.

One change to [Command surface](01-command-surface.md): there is no `--yes` flag, because no command prompts. The rule it came from was to avoid hanging on a terminal prompt, and a command that never prompts cannot hang. If a prompt is ever added, `--yes` and the no-terminal refusal come with it.
