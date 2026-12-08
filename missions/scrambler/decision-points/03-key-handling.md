---
title: Key handling
type: discuss
milestone: We have the design the code needs
status: closed
claimed_by: maintainer
blocked_by: []
---

## Question

Where does the tool find the shared key, what does it do when the key is missing, and how is the key rotated?

## Answer

Each project has its own shared age key, so a leaked key exposes only that project. The key is shared by the team, not held per person, so nobody is rekeyed when people join or leave.

| Rule | Decision |
| --- | --- |
| What is committed | A small config file holds the project's public keys, newest first, each with a key name (for example the repo name). Public keys are safe to commit, so `encrypt` works for anyone. Only `decrypt` needs a private key. |
| Finding the private key | In order: `--key-file PATH`, the `SCRAMBLER_KEY_FILE` variable, the `SCRAMBLER_KEY` variable holding the key text (for CI and password manager command lines), then `~/.config/scrambler/keys/<key-name>.txt`. The first one found wins and the tool says which. |
| Wrong key | Before decrypting, the tool checks that the private key it found matches a committed public key. A mismatch stops with a message naming the key it expected. |
| Creating a key | Only `init` creates one. If no key exists under that name, it generates a pair, writes the private half to the default per-key path with owner-only permissions, commits the public half in the config, and tells the user to copy the private key into the team password manager now. |
| Missing key | Every other command that cannot find a matching key stops and names the lookup order it tried. It never creates a key. |
| Rotation | `encrypt` uses only the newest listed key, so rotation affects new and changed files only. `decrypt` tries each listed key whose private half it can find, so older files still open. `encrypt --rekey` re-encrypts everything under the newest key for the case where a key leaks, and the large commit is accepted knowingly. There is no separate rotate command. |

Effects on other decisions:

- [Command surface](01-command-surface.md) gains one flag: `encrypt --rekey`, which takes `--dry-run` like every command that changes files.
- Strategy changed: "One shared age key" became "One shared age key per project" (logged as a branch).
