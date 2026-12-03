# Status (last updated 2026-12-03)

## Roadmap (in the user's order)

1. **Extra mounts, declared MCP servers, persisted agent config** (accepted 2026-12-03, building on
   `main`): `docs/proposals/mounts.md`, 10 tasks in `docs/tasks/mounts/` (`discipline tasks list`);
   decision docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md.
   The user's words: "take your recommendations." (2026-12-03).

## Branches in flight

Not kept here: each branch's work file says who works on it, its roadmap item and what it owns, and
`discipline work --list` gathers them from git. (A table here would conflict on every merge.)

## State of the default branch

- **Built and verified:** 2026-12-03, in a rig container: fmt, vet, lint (0 issues), `go mod verify`, unit tests with `-race` (5 packages ok), govulncheck (0 reachable), `discipline check` (0 problems) pass; integration tests pass (2), also inside rig containers.
- **Review:** existing code baselined 2026-12-03; `discipline review status` / `open`.

## Open questions for the user

None.

## Follow-ups and known issues

- Commit 68e8fff ("add mounts proposal") predates the method and has no `Task:`/`Proposal:` trailers (a `discipline check` warning; nothing to do).

## How to resume

1. Read `.agents/README.md` and the files it lists.
2. Check out your branch; `discipline work` prints (or creates) its work file. Continue from its
   continuation point.
3. Install the tools (see `ENVIRONMENT.md`), run the gate to confirm the tree is green, and check the
   review state.
