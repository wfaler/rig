---
title: 'rig-mcp-sync is a node script; Claude via its CLI, Gemini by editing settings.json'
date: 2026-12-03
kind: technical              # product | technical
decided-by: agent            # agent | together | people
people: []                   # who decided (names or roles); empty when an agent decided alone
area: [dockerfile]           # one or two of the spec's areas, e.g. invoicing
spec: ["3.2 MCP servers"]    # the docs/SPEC.md section(s)
tests: [internal/dockerfile/mcp_test.go] # the tests that pin it
superseded-by:               # set later: the file of the decision that replaced it
from: mounts/05              # where it came from: docs/proposals/<name>.md, a task <proposal>/<NN>, an assumption <name>#aN; empty otherwise
---

## Trigger

Task mounts/05 asks for a `rig-mcp-sync` script that sets up the `mcp:` servers in Claude Code and
Gemini CLI "through the agent's own CLI where one exists (verify ...), else edits
`~/.gemini/settings.json` directly", in node or POSIX shell.

## Decision

- The script is JavaScript (`internal/dockerfile/scripts/rig-mcp-sync.js`), embedded with `go:embed`,
  installed as `/usr/local/bin/rig-mcp-sync` in every image, and run with mise's node:
  `(cd "$HOME" && "$HOME/.local/bin/mise" exec -- node /usr/local/bin/rig-mcp-sync)` (`mcpSyncRun` in
  `update.go`, shared by the entrypoint and the `mcp` step of `rig-update`). Running from `$HOME` keeps
  a project's mise config from choosing the node.
- Claude Code: `claude mcp add-json --scope user -- <name> <json>` and `claude mcp remove --scope user --
  <name>` (verified with Claude Code 2.1.335: user scope lives in `~/.claude.json` `mcpServers`; adding
  an existing name fails, so a replace is remove then add). The JSON goes on the command line, because
  Claude Code refuses JSON on stdin (`-`) inside a Claude Code session, where `rig-update` may run. What
  exists is read from `~/.claude.json` (or `$CLAUDE_CONFIG_DIR/.claude.json`). Without the CLI the file
  is edited directly.
- Gemini CLI: `~/.gemini/settings.json` `mcpServers` is edited directly. `gemini mcp add/remove -s user`
  exist (verified with 0.72.0), but `gemini mcp add -e KEY=a=b` stores `KEY=a`, truncating any env value
  that contains `=` (common in tokens).
- A server whose entry already matches (command, args, env; stdio) is not touched, so a container start
  with nothing changed calls no CLI.

## Alternatives turned down

- POSIX shell + jq (like the herdr hook): no mise startup, but the merge, the record and the per-agent
  plans are much harder to read and test in jq.
- `gemini mcp add` for Gemini: corrupts env values with `=`; also slower (a node CLI start per server).
- `claude mcp add-json ... -` (JSON on stdin, keeping env values out of argv): refused inside a Claude
  Code session. Env values on argv are visible only inside the container, where `RIG_MCP` already holds
  them.
- Editing `~/.claude.json` directly always: the task asks for the agent's CLI first, as it knows its own
  format.
- Always remove-and-add on each start: a CLI call per server per start, and needless churn in the
  agent's config.

## Conventions taken during the build

- Agent config files and the record are written atomically (temp file + rename) through a symlink's
  target, so persisted (symlinked) files stay links.
- CLI failures are reported with the CLI's output, every declared env value replaced by `***`.
