---
title: 'Mounts, MCP servers and persisted agent state: design choices'
date: 2026-12-03
kind: product                # product | technical
decided-by: together         # agent | together | people
people: [Wille Faler]        # who decided (names or roles); empty when an agent decided alone
area: [config, docker]
spec: ["3.1 Mounts", "3.2 MCP servers", "3.3 Persisted agent state"]
tests: []                    # the tests that pin it
superseded-by:               # set later: the file of the decision that replaced it
from: docs/proposals/mounts.md  # where it came from: docs/proposals/<name>.md, a task <proposal>/<NN>, an assumption <name>#aN; empty otherwise
---

## Trigger

The proposal `docs/proposals/mounts.md` (the user's draft of extra mounts, MCP servers and persisted
agent state, rewritten for the build loop) asked five questions; the user answered "take your
recommendations." (2026-12-03).

## Decision

1. Editing `mounts:`, `mcp:`, `persist:` (and `persist_credentials`) never rebuilds the image: they are
   left out of the image hash, and a change recreates the container instead. Every other key hashes as
   before.
2. `mcp:` sets up Claude Code and Gemini CLI, the agents the image installs. Codex is not installed and
   not set up for now.
3. The resolved MCP spec reaches the container as env at create time; a change to `mcp:` applies on the
   next `rig up` by recreating the container, and `rig-update` re-applies it.
4. `mounts:` entries have the long form only (`source`, `target`, `mode`).
5. Mount sources get no special treatment for sensitive host folders: `.rig.yml` is trusted like a
   Makefile (it already reaches the engine socket and the host environment).

## Alternatives turned down

- Also stopping `env:` and `ports:` from rebuilding (Q1 b): needs recreation detection for them too;
  better as its own proposal. Keeping a rebuild on every edit (Q1 c): minutes per mount or MCP change.
- Installing Codex now, or replacing the `openai` package with it (Q2 b, c): new image contents not
  needed for this proposal.
- Applying `mcp:` on attach without recreation (Q3 b): `rig-update` and plain restarts couldn't
  re-apply it.
- A `src:dst:mode` short form for mounts (Q4 b): a second syntax to validate and document.
- Warning about or refusing sensitive mount sources (Q5 b, c).
- A project-scoped `.mcp.json` (ADR-0001's approach) for declared servers: writes into the user's
  repository, secrets included, one format per agent. ADR-0001's own docs server is unaffected.
