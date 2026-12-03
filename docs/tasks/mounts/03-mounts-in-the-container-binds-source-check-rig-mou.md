---
title: 'Mounts in the container: binds, source check, RIG_MOUNTS, recreate reason, macOS note'
proposal: docs/proposals/mounts.md
status: built                # draft | ready | building | built | blocked | dropped
owns: [internal/docker/, cmd/session.go] # the paths this task changes; nobody else edits them meanwhile
depends-on: [mounts/01, mounts/02] # task ids (<proposal>/<NN>) that must be done first
exclusive: no                # yes: runs alone (renames across the code, dependency upgrades)
spec: [3.1 Mounts]           # the docs/SPEC.md section(s)
acceptance: [internal/docker/container_integration_test.go, internal/docker/state_test.go] # the tests or spec rules that show it works
tracker:                     # the issue in the team's tracker, if any (e.g. LIN-412)
started: '2026-12-03T11:30:29.572Z'
base: 1ecf0c7684750d43357ce1443c48a555d612caa7
built: '2026-12-03T11:40:04.449Z'
units: [cli, docker]
blocked-by:
---

## Brief

Proposal `docs/proposals/mounts.md` (accepted 2026-12-03); decision `docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md`.

Build step 3, design §3.2 "Container", "RIG_MOUNTS", "macOS note". In `cmd/session.go` and `internal/docker`: (1) at `rig up`, check every mount source exists on the host (file or folder) and fail naming the entry otherwise; rig never creates it. (2) Each mount becomes a bind `source:target` (`:ro` for ro) after the existing ones. (3) Container env `RIG_MOUNTS`: compact JSON array, `/workspace` first (`{"source":<project host path>,"target":"/workspace","mode":"rw"}`), then the mounts in order. (4) `RecreateReasons` gets a `mounts` field compared on the `RIG_MOUNTS` value read back from the container env (containers without it count as just `/workspace`, so existing containers without mounts are **not** recreated). (5) On `darwin`, print one note per rw mount: "note: <target>: file locks and change notifications across the VM file share aren't guaranteed". User mapping is unchanged (same as /workspace).

## Tests

`internal/docker/state_test.go`: recreate reasons for mounts added/changed/removed and none for an old container without `RIG_MOUNTS` and no mounts. `internal/docker/container_integration_test.go` (real engine; use `hostBindSources`-style host paths so it passes in a rig container): rw mount — a file created in the container is owned by the host user; ro mount — a write fails; flock on the host blocks the same flock in the container and the reverse; an inotify watch on the host sees a write from the container (Linux native engine only; skip elsewhere with the reason); a missing source fails naming the entry and creates nothing.

## Built

<!-- Filled in while building: conventions taken without asking, and each assumption made where the
spec was silent (its item in docs/assumptions/), so they can be confirmed or changed. -->

- The engine side has its own `docker.Mount` type (config's tests import `internal/docker`, so docker
  cannot import config); `cmd/session.go` converts the resolved list.
- Assumptions (reported to the workflow): a source or target containing `:` is refused at the source
  check; any existing path counts as a source (symlinks followed, sockets not refused); the recreate
  reason shows each side as `source:target[:ro]` entries; an unreadable `RIG_MOUNTS` value recreates;
  the integration tests run as the host uid when the engine has no keep-id mapping.
