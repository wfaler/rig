---
title: Mount target reserved paths live in internal/config; expansion returns a new list
date: 2026-12-03
kind: technical              # product | technical
decided-by: agent            # agent | together | people
people: []                   # who decided (names or roles); empty when an agent decided alone
area: [config, docker]       # one or two of the spec's areas, e.g. invoicing
spec: ["3.1 Mounts"]         # the docs/SPEC.md section(s)
tests: [internal/config/config_test.go, internal/config/reserved_paths_test.go]  # the tests that pin it
superseded-by:               # set later: the file of the decision that replaced it
from: mounts/02              # where it came from: docs/proposals/<name>.md, a task <proposal>/<NN>, an assumption <name>#aN; empty otherwise
---

## Trigger

Task mounts/02 validates mount targets against container paths that `internal/docker` and
`internal/herdr` own (the engine socket `/var/run/docker.sock`, the herdr socket
`/run/herdr/herdr.sock`), and the brief asks not to import `internal/docker` from `internal/config`.
It also has to expand sources on the host without mutating the config in surprising ways.

## Decision

- `internal/config` defines the reserved container paths as exported constants
  (`ContainerWorkspace`, `ContainerRigStateDir`, `ContainerEngineSocket`, `ContainerHerdrSocket`) and
  validates targets against them. `internal/docker` (and `internal/herdr`) can reuse them; until they do,
  the values are duplicated, and `internal/config/reserved_paths_test.go` (an external test package)
  fails if they drift apart.
- `Config.Validate` checks the host-independent rules (mode, source present, target rules, duplicates).
  `Config.ResolveMounts(projectDir)` runs the same checks, then expands sources and returns a new
  `[]Mount` with cleaned targets and modes filled in; `Config.Mounts` stays as written. The environment
  and home lookups are injected in an unexported `resolveMounts` for tests.

## Alternatives turned down

- Passing the reserved paths into `Validate` from the caller: every caller (`rig up`, `rig rebuild`,
  future `rig init` checks) would have to assemble the same list, and `Validate` would change signature.
- Importing `internal/herdr` for its socket constant: no cycle today, but it ties config parsing to the
  herdr package for one string, and the engine socket would still need a local copy.
- Expanding sources in place (like `ExpandEnvVars` does for `env:`): a second call would re-expand, and
  the written form would be lost for error messages and for the recreate comparison.
