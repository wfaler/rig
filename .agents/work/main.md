---
branch: main
started: 2026-12-03
who: Wille Faler
roadmap: "discipline setup"
owns: []
---

# Work on `main`

## Continuation point (start here)

Nothing in progress. `docs/proposals/mounts.md` was rewritten into a buildable proposal (2026-12-03):
10 build steps, 5 questions (§Q) for the user. Next: the user answers §Q and sets `status: accepted`;
then create the tasks from §6 (`discipline tasks new --proposal mounts ...` with the owns/depends
columns) and run `/discipline:build-loop`.

## In progress

- nothing

## Goal of this branch

The discipline setup (decision of 2026-12-03).

## State

- **Done on this branch:** discipline 0.6.0 set up (see docs/decisions/2026-12-03-working-method-set-up-with-discipline-0-6-0.md); 36 lint issues fixed; otel bumped to 1.47.0; integration tests pass inside rig containers; Python in `.rig.yml`; `rig init` template examples moved to Go 1.27 / Python 3.15 (latest mainline, user request 2026-12-03).
- **Uncommitted:** nothing.
- **Open questions (this branch only):** none.

## Assumptions to confirm

None.
