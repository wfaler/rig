---
title: Spec sections 3.1-3.3 consolidated against what was built
proposal: docs/proposals/mounts.md
status: ready                # draft | ready | building | built | blocked | dropped
owns: [docs/SPEC.md]         # the paths this task changes; nobody else edits them meanwhile
depends-on: [mounts/09]      # task ids (<proposal>/<NN>) that must be done first
exclusive: no                # yes: runs alone (renames across the code, dependency upgrades)
spec: [3.1 Mounts, 3.2 MCP servers, 3.3 Persisted agent state] # the docs/SPEC.md section(s)
acceptance: [] # the tests or spec rules that show it works
tracker:                     # the issue in the team's tracker, if any (e.g. LIN-412)
---

## Brief

Proposal `docs/proposals/mounts.md` (accepted 2026-12-03); decision `docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md`.

Build step 10. Consolidate `docs/SPEC.md` §3.1 Mounts, §3.2 MCP servers, §3.3 Persisted agent state (plus the rebuild-vs-recreate rule) as written by tasks 1–8: one place per rule, checked against the code and tests that were built, linking the proposal and the decision. No code changes.

## Tests

None: documentation only (`discipline tasks built --no-tests "spec text only"`).

## Built

<!-- Filled in while building: conventions taken without asking, and each assumption made where the
spec was silent (its item in docs/assumptions/), so they can be confirmed or changed. -->
