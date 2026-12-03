---
title: 'README, rig init template, worked example'
proposal: docs/proposals/mounts.md
status: ready                # draft | ready | building | built | blocked | dropped
owns: [README.md, cmd/init.go] # the paths this task changes; nobody else edits them meanwhile
depends-on: [mounts/03, mounts/06, mounts/08] # task ids (<proposal>/<NN>) that must be done first
exclusive: no                # yes: runs alone (renames across the code, dependency upgrades)
spec: []                     # the docs/SPEC.md section(s)
acceptance: [cmd/init_test.go] # the tests or spec rules that show it works
tracker:                     # the issue in the team's tracker, if any (e.g. LIN-412)
---

## Brief

Proposal `docs/proposals/mounts.md` (accepted 2026-12-03); decision `docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md`.

Build step 9, design §3.5. README: sections for `mounts:`, `mcp:` and `persist:` with the macOS VM file-sharing note, the rule that these keys recreate rather than rebuild, and the worked example "a coding agent in this repository with a notes folder mounted beside it and its MCP server set up" using a generic placeholder tool. `rig init` template (`cmd/init.go`): commented examples of the three sections. Claims match the code: document only what tasks 1–8 built.

## Tests

`cmd/init_test.go` (new): the template parses with `config.Parse` and validates; with its examples uncommented it still parses and validates.

## Built

<!-- Filled in while building: conventions taken without asking, and each assumption made where the
spec was silent (its item in docs/assumptions/), so they can be confirmed or changed. -->
