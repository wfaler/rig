---
title: 'RIG_MCP and RIG_MCP_HASH at create, recreate reason'
proposal: docs/proposals/mounts.md
status: ready                # draft | ready | building | built | blocked | dropped
owns: [internal/docker/, cmd/session.go] # the paths this task changes; nobody else edits them meanwhile
depends-on: [mounts/03, mounts/04] # task ids (<proposal>/<NN>) that must be done first
exclusive: no                # yes: runs alone (renames across the code, dependency upgrades)
spec: [3.2 MCP servers]      # the docs/SPEC.md section(s)
acceptance: [internal/docker/state_test.go] # the tests or spec rules that show it works
tracker:                     # the issue in the team's tracker, if any (e.g. LIN-412)
---

## Brief

Proposal `docs/proposals/mounts.md` (accepted 2026-12-03); decision `docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md`.

Build step 6, design §3.3 "Delivery". At `rig up`, the resolved MCP set (task 4) goes into the container env as `RIG_MCP` (compact JSON) and `RIG_MCP_HASH` (hex SHA-256 of that JSON). `RecreateReasons` gets an `mcp servers` field compared on `RIG_MCP_HASH`; the printed reason is "mcp servers: changed", never values (`displayValue` must not show them). A container without `RIG_MCP_HASH` and a config without `mcp:` is not recreated. Decision Q3: changes apply on the next `rig up` by recreation.

## Tests

`internal/docker/state_test.go`: mcp added/changed/removed recreates, unchanged doesn't, old containers without the env and no `mcp:` don't; the reason string never contains a value from the spec (rapid: for arbitrary env values, no value appears in the reasons).

## Built

<!-- Filled in while building: conventions taken without asking, and each assumption made where the
spec was silent (its item in docs/assumptions/), so they can be confirmed or changed. -->
