# Build the scrambler tool

## Objectives

1. [major] A small standalone tool that keeps a project's sensitive files out of git as plaintext, by encrypting them into a committed mirror. Any project can use it.
2. [minor] A tagged release that a consumer repo can pin and install.

## Strategy

- Default to `pii/` mirrored to `enc/`, with overrides later.
- One shared age key per project, kept outside the repo.
- Daily use is one command, plus a hook that blocks plaintext commits.
- The tool knows nothing about any project's content, and this mission carries no client, business or personal information.
- This mission carries the build, so building is allowed here.

## Plan

1. We have the design the code needs (objective 1), reached
   - Command surface
   - Mirror rules
   - Key handling
2. We have a working encrypt, decrypt and status flow (objective 1), reached
   - Core library
   - Commands on the library
3. We have the guard and a released version (objectives 1, 2), reached
   - Pre-commit guard (done)
   - First release and a pinned consumer (done)

## Unknowns

- Milestone 3: obfuscating values as well as encrypting files, once there is a need.
- Milestone 3: overrides to the default folder layout.

## Off-mission

None yet.

## Notes

Tracker: local markdown
Log: missions/scrambler/log.jsonl
Progress map: not built yet
This mission carries the build. Release rules are in the repo README and `.goreleaser.yaml`. The repo is public, so every example is invented.
