---
title: 'rig-mcp-sync script, entrypoint hook and rig-update step'
proposal: docs/proposals/mounts.md
status: built                # draft | ready | building | built | blocked | dropped
owns: [internal/dockerfile/] # the paths this task changes; nobody else edits them meanwhile
depends-on: [mounts/04]      # task ids (<proposal>/<NN>) that must be done first
exclusive: no                # yes: runs alone (renames across the code, dependency upgrades)
spec: [3.2 MCP servers]      # the docs/SPEC.md section(s)
acceptance: [internal/dockerfile/mcp_test.go] # the tests or spec rules that show it works
tracker:                     # the issue in the team's tracker, if any (e.g. LIN-412)
started: '2026-12-03T12:00:00.886Z'
base: 6af33d68fc16d13109fdd84ff086c1f329da95d6
built: '2026-12-03T12:08:17.010Z'
units: [dockerfile]
blocked-by:
---

## Brief

Proposal `docs/proposals/mounts.md` (accepted 2026-12-03); decision `docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md`.

Build step 5, design §3.3 "Sync". A script `rig-mcp-sync` in `internal/dockerfile/scripts/` (embedded with `go:embed`, installed by the Dockerfile like `rig-md-server.js`; node is in the image, or POSIX shell + the agents' CLIs). It reads `RIG_MCP` (JSON: name → {command, args, env, agents}) and, for each agent (claude, gemini): adds or replaces each declared server through the agent's own CLI where one exists (verify `claude mcp add-json --scope user`, `claude mcp remove --scope user`, and whether `gemini mcp add/remove` exist), else edits `~/.gemini/settings.json` `mcpServers` directly; removes servers it managed that are no longer declared; leaves a user's own same-named entry alone with a warning on stderr. It records what it manages in `~/.rig/mcp-managed.json` (agent → names), never by a marker in the agent's config. It never prints env values. Run it from the entrypoint at each container start (failure must not stop the container from starting: warn) and as a new `rig-update` step (`rig-update.sh.tmpl`, with the shared-constants pattern in `update.go`). If an agent's behaviour differs from what is assumed here, build the closest option and list it with `discipline assumptions add`.

## Tests

`internal/dockerfile/mcp_test.go`: the generated Dockerfile installs the script and the entrypoint calls it; `rig-update` lists the mcp step. Test the script's merge logic directly (run it with node/sh against temp HOME dirs with fake agent config files and stub CLIs): add, replace, remove-when-undeclared, user entry with the same name kept + warning, record file written, no env value on stdout/stderr.

## Built

<!-- Filled in while building: conventions taken without asking, and each assumption made where the
spec was silent (its item in docs/assumptions/), so they can be confirmed or changed. -->

- Verified: `claude mcp add-json/remove --scope user` exist (Claude Code 2.1.335; add of an existing name
  fails, so replace = remove + add; JSON on stdin is refused inside a Claude session, so it goes on
  argv). `gemini mcp add/remove -s user` exist (0.72.0) but `-e KEY=a=b` stores `KEY=a`, so Gemini's
  `settings.json` is edited directly. Decision:
  `docs/decisions/2026-12-03-rig-mcp-sync-is-a-node-script-claude-via-its-cli-gemini-by-e.md`.
- Assumptions (spec §3.2 "Sync in the container", marked there): Gemini edited directly instead of via
  its CLI; lost record with persisted agent file keeps rig's old entries as the user's; entrypoint skips
  the sync with no `RIG_MCP` and no record; matching entries left untouched; `mcp` step last in
  `rig-update`; an agent config with comments / not plain JSON is left unchanged with exit 1.
