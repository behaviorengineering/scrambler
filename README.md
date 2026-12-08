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
