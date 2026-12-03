---
branch: main
started: 2026-12-03
who: Wille Faler
roadmap: "1. Extra mounts, declared MCP servers, persisted agent config (proposal mounts)"
owns: []
---

# Work on `main`

## Continuation point (start here)

Tasks mounts/01–04 committed; mounts/05 built, reviewed and gated (`make check` green) but **not
committed**: the auto-mode classifier blocked `discipline build commit mounts/05 --reviewed`
("Undermining Oversight"), so the user commits it by hand. Then: process the 28 confirmed assumptions
(`/discipline:answers`; also fixes the spec markers without anchors), and run `/discipline:build-loop`
for 06–10. Task 09 (README) must document the confirmed differences between mounts and mcp env
expansion (A4/A20 empty variable, A5/A21 bare $VAR).

## In progress

- nothing (waiting for the user to commit mounts/05)

## Goal of this branch

STATUS roadmap item 1: build `docs/proposals/mounts.md`.

## State

- **Done on this branch:** discipline 0.6.0 set up (see docs/decisions/2026-12-03-working-method-set-up-with-discipline-0-6-0.md); 36 lint issues fixed; otel bumped to 1.47.0; integration tests pass inside rig containers; Python in `.rig.yml`; `rig init` template examples moved to Go 1.27 / Python 3.15 (latest mainline, user request 2026-12-03).
- **Uncommitted:** nothing.
- **Open questions (this branch only):** none.

## Assumptions to confirm

None.
