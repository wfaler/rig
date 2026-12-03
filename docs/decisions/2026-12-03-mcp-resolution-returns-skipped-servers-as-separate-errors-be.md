---
title: MCP resolution returns skipped servers as separate errors beside the resolved set
date: 2026-12-03
kind: technical              # product | technical
decided-by: agent            # agent | together | people
people: []                   # who decided (names or roles); empty when an agent decided alone
area: [config]               # one or two of the spec's areas, e.g. invoicing
spec: ["3.2 MCP servers"]    # the docs/SPEC.md section(s)
tests: [internal/config/config_test.go]  # the tests that pin it
superseded-by:               # set later: the file of the decision that replaced it
from: mounts/04              # where it came from: docs/proposals/<name>.md, a task <proposal>/<NN>, an assumption <name>#aN; empty otherwise
---

## Trigger

Task mounts/04: a server with a missing host variable is dropped while the others are kept, and
`rig up` warns and continues; an invalid `mcp:` (bad name, no command, unknown agent) still fails.

## Decision

`Config.ResolveMCP() (resolved map[string]MCPServer, skipped []error, err error)`, wrapping
`resolveMCP(servers, lookupEnv)` so tests pass the environment in. `err` is only a validation failure
(nothing is resolved); `skipped` holds one error per dropped server, sorted by server name, naming the
server and variables and never a value. The unknown-key check for YAML entries is shared between
`mounts:` and `mcp:` (`checkEntryKeys` in `internal/config/mounts.go`).

## Alternatives turned down

- One `error` built with `errors.Join` beside the resolved set: callers would have to tell a fatal
  validation error from per-server warnings by inspecting it.
- A result struct (`Servers`, `Skipped`): more API for the same two values.
- Dropping invalid servers too: a typo in `command` or `agents` would turn into a warning rather than
  the config error every other key gives.
- A second, MCP-specific copy of the unknown-key checker: duplicated code.
