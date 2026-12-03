---
title: 'mounts: parsing, expansion and validation'
proposal: docs/proposals/mounts.md
status: ready                # draft | ready | building | built | blocked | dropped
owns: [internal/config/]     # the paths this task changes; nobody else edits them meanwhile
depends-on: []               # task ids (<proposal>/<NN>) that must be done first
exclusive: no                # yes: runs alone (renames across the code, dependency upgrades)
spec: [3.1 Mounts]           # the docs/SPEC.md section(s)
acceptance: [internal/config/config_test.go] # the tests or spec rules that show it works
tracker:                     # the issue in the team's tracker, if any (e.g. LIN-412)
---

## Brief

Proposal `docs/proposals/mounts.md` (accepted 2026-12-03); decision `docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md`.

Build step 2, design §3.2 "Parsing" and "Validation". Add `Mounts []Mount` (`source`, `target`, `mode`) to `config.Config`, long form only (decision Q4). Expansion, on the host: `${VAR}` (a missing variable is an error naming it and the entry), then a leading `~`, then relative → relative to the project dir (pass it in; don't use the process cwd implicitly), then `filepath.Clean`. `mode` defaults to `rw`; anything other than `rw`/`ro` is an error. Validation errors, each its own message naming the entry: target not absolute; target `/workspace` or under it; target is the engine socket path (`/var/run/docker.sock`), the herdr socket path, or under `/workspace/.rig`; target `/` or under `/proc`, `/sys`, `/dev`; duplicate target after Clean. Do **not** check that the source exists here (task 3 does, at `rig up`). Avoid importing `internal/docker` from `internal/config` (pass the reserved paths in, or define them here and reuse them in docker). Spec: write `docs/SPEC.md` §3.1 Mounts rules.

## Tests

`internal/config/config_test.go`: a table with one row per invalid case and its message; expansion cases (`~`, `${VAR}`, missing var, relative, `..` cleaning); rapid: any accepted target is absolute, cleaned, outside `/workspace`, not reserved, and unique; parsing never panics on arbitrary `mounts:` YAML.

## Built

<!-- Filled in while building: conventions taken without asking, and each assumption made where the
spec was silent (its item in docs/assumptions/), so they can be confirmed or changed. -->
