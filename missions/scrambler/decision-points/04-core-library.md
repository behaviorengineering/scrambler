---
title: Core library
type: task
milestone: We have a working encrypt, decrypt and status flow
status: closed
claimed_by: maintainer
blocked_by: []
---

## Question

Build the public package that encrypts, decrypts and reports status, with tests, so other Go modules can import it.

## Answer

Built the public package `pkg/scrambler` with `Init`, `Encrypt`, `Decrypt`, `Sync` and `Status`, over four internal packages: `config`, `keys`, `mirror` and `hook`. Tests cover each layer, including a round trip, a fresh clone, rotation and a wrong key.

Facts later work needs:

- Keys are age post-quantum hybrid keys, not classic X25519. age v1.4 deprecates X25519 and recommends hybrid, and the two cannot be mixed in one file, so the choice was made once at the start. Do not switch back.
- The config is JSON (`.scrambler.json`), so the tool has no TOML or YAML dependency.
- The planner is pure and separate from applying, which is how `--dry-run` and `status` share it.
- A fresh clone has no state file, so a file present on both sides is decrypted and compared before it is called a conflict.
