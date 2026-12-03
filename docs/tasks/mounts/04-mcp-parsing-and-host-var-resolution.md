---
title: 'mcp: parsing and HOST_VAR resolution'
proposal: docs/proposals/mounts.md
status: built                # draft | ready | building | built | blocked | dropped
owns: [internal/config/]     # the paths this task changes; nobody else edits them meanwhile
depends-on: [mounts/02]      # task ids (<proposal>/<NN>) that must be done first
exclusive: no                # yes: runs alone (renames across the code, dependency upgrades)
spec: [3.2 MCP servers]      # the docs/SPEC.md section(s)
acceptance: [internal/config/config_test.go] # the tests or spec rules that show it works
tracker:                     # the issue in the team's tracker, if any (e.g. LIN-412)
started: '2026-12-03T11:46:34.275Z'
base: 2880844bad0466fdffe2c1edda7d77dcde5161f0
built: '2026-12-03T11:54:05.982Z'
units: [config]
blocked-by:
---

## Brief

Proposal `docs/proposals/mounts.md` (accepted 2026-12-03); decision `docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md`.

Build step 4, design §3.3 "Parsing". Add `MCP map[string]MCPServer` (`command`, `args`, `env`, `agents`) to `config.Config`. Names must match `^[a-zA-Z0-9_-]+$`; `command` required; `agents` optional, each one of `claude`, `gemini` (decision Q2: only the installed agents; default both). Resolution at `rig up` (a function separate from parsing, so tests can pass a getenv): `${VAR}` in env values resolved from the host; a missing variable produces a per-server error naming the server and the variable, and that server is dropped from the resolved set while the others stay (rig up prints a warning and continues). Literal values are kept. Never put env values into error messages or logs. Spec: `docs/SPEC.md` §3.2 MCP servers rules.

## Tests

`internal/config/config_test.go`: valid and invalid servers (bad name, no command, unknown agent); resolution with present and missing variables (only the affected server dropped; the error names the variable, never a value); rapid: parsing never panics, and a resolved server's env never contains an unexpanded `${`.

## Built

<!-- Filled in while building: conventions taken without asking, and each assumption made where the
spec was silent (its item in docs/assumptions/), so they can be confirmed or changed. -->

- `internal/config/mcp.go`: `MCPServer`, `MCPAgents`, validation (in `Config.Validate`), and
  `Config.ResolveMCP()` / `resolveMCP(servers, lookupEnv)` returning `(resolved, skipped []error, err)`.
  The unknown-key check of `mounts.go` is generalised (`checkEntryKeys`) and shared.
- Convention: skipped-server errors are sorted by server name and end in "; the server is skipped";
  the first validation error is reported in server-name order.
- Assumptions (docs/assumptions/mounts.md, listed by the workflow): unknown keys in a server entry are
  refused; a duplicate agent and an explicit `agents: []` are errors; a variable set to "" resolves to
  ""; only `${NAME}` is expanded (a bare `$NAME` is literal); a malformed `${` reference skips the server
  like an unset variable.
