---
title: Extra mounts use the Binds string syntax and their own docker.Mount type
date: 2026-12-03
kind: technical              # product | technical
decided-by: agent            # agent | together | people
people: []                   # who decided (names or roles); empty when an agent decided alone
area: [docker]               # one or two of the spec's areas, e.g. invoicing
spec: ["3.1 Mounts"]         # the docs/SPEC.md section(s)
tests: [internal/docker/mounts_test.go, internal/docker/container_integration_test.go]
superseded-by:               # set later: the file of the decision that replaced it
from: mounts/03              # where it came from: docs/proposals/<name>.md, a task <proposal>/<NN>, an assumption <name>#aN; empty otherwise
---

## Trigger

Task mounts/03 brief: "Each mount becomes a bind `source:target` (`:ro` for ro) after the existing
ones." Task mounts/02 left the question of `:` in paths to this task (assumption A9).

## Decision

- Extra mounts are added to `HostConfig.Binds` as `source:target[:ro]`, after the built-in binds, like
  the project, engine socket and herdr socket binds already are.
- Because that syntax splits on `:`, the `rig up` source check (`docker.CheckMountSources`) refuses a
  source or target containing `:`, naming the entry. Commas are fine in Binds and are not refused.
- `internal/docker` has its own `Mount{Source, Target, Mode}` type; `cmd/session.go` converts
  `config.ResolveMounts` output into it. `internal/config`'s tests import `internal/docker` to pin the
  reserved paths, so docker importing config would make an import cycle in those tests.

## Alternatives turned down

- `HostConfig.Mounts` (typed mount API): handles `:` in paths and refuses missing sources itself, but
  mixes two mount styles in one container and changes how the existing binds are read back by inspect
  (`GetHerdrSocketHostPath`, `GetDockerSocketHostPath` read `Binds`).
- Importing `config.Mount` into `internal/docker`: import cycle in config's tests.
