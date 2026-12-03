---
title: 'mounts: parsing, expansion and validation'
proposal: docs/proposals/mounts.md
status: built                # draft | ready | building | built | blocked | dropped
owns: [internal/config/]     # the paths this task changes; nobody else edits them meanwhile
depends-on: []               # task ids (<proposal>/<NN>) that must be done first
exclusive: no                # yes: runs alone (renames across the code, dependency upgrades)
spec: [3.1 Mounts]           # the docs/SPEC.md section(s)
acceptance: [internal/config/config_test.go] # the tests or spec rules that show it works
tracker:                     # the issue in the team's tracker, if any (e.g. LIN-412)
started: '2026-12-03T11:21:05.719Z'
base: b7222f4041f04780f10219e0a8f4c4a796281af6
built: '2026-12-03T11:24:52.982Z'
units: [config]
blocked-by:
---

## Brief

Proposal `docs/proposals/mounts.md` (accepted 2026-12-03); decision `docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md`.

Build step 2, design §3.2 "Parsing" and "Validation". Add `Mounts []Mount` (`source`, `target`, `mode`) to `config.Config`, long form only (decision Q4). Expansion, on the host: `${VAR}` (a missing variable is an error naming it and the entry), then a leading `~`, then relative → relative to the project dir (pass it in; don't use the process cwd implicitly), then `filepath.Clean`. `mode` defaults to `rw`; anything other than `rw`/`ro` is an error. Validation errors, each its own message naming the entry: target not absolute; target `/workspace` or under it; target is the engine socket path (`/var/run/docker.sock`), the herdr socket path, or under `/workspace/.rig`; target `/` or under `/proc`, `/sys`, `/dev`; duplicate target after Clean. Do **not** check that the source exists here (task 3 does, at `rig up`). Avoid importing `internal/docker` from `internal/config` (pass the reserved paths in, or define them here and reuse them in docker). Spec: write `docs/SPEC.md` §3.1 Mounts rules.

## Tests

`internal/config/config_test.go`: a table with one row per invalid case and its message; expansion cases (`~`, `${VAR}`, missing var, relative, `..` cleaning); rapid: any accepted target is absolute, cleaned, outside `/workspace`, not reserved, and unique; parsing never panics on arbitrary `mounts:` YAML.

## Built

<!-- Filled in while building: conventions taken without asking, and each assumption made where the
spec was silent (its item in docs/assumptions/), so they can be confirmed or changed. -->

- `Config.Mounts []Mount`; `Config.Validate` checks mode, source present, targets and duplicates;
  `Config.ResolveMounts(projectDir)` validates, expands sources and returns a new list (config unchanged).
  Code in `internal/config/mounts.go`.
- Reserved container paths are constants in `internal/config`, pinned to docker/herdr/dockerfile's own
  by `internal/config/reserved_paths_test.go` (decision
  `docs/decisions/2026-12-03-mount-target-reserved-paths-live-in-internal-config-expansio.md`).
- Assumptions (reported to the workflow): a variable set to "" is an error like an unset one; `$VAR`
  is expanded as well as `${VAR}`; `~user` is an error; a `~` produced by a variable is expanded;
  targets containing `:` or `,` are not refused here; the first failing entry is reported, not all.
