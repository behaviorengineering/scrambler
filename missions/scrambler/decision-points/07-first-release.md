---
title: First release and a pinned consumer
type: task
milestone: We have the guard and a released version
status: closed
claimed_by: maintainer
blocked_by: [05-commands]
---

## Question

Cut the first minor release through the release workflow, then pin one consumer project to that tag.

## Answer

The Auto patch release workflow was run by hand on `main` with the bump set to minor. It tagged and published `v0.1.0`, and GoReleaser built the release. The consumer project's setup steps now name `v0.1.0`, and the pin merged in that project's repository. Before pinning, the tag was installed into a scratch folder, and the binary reported `v0.1.0`. In the consumer repository, `scrambler status --check` with that build exited 0 with no files out of sync.
