---
title: 'persist: links in the entrypoint, RIG_PERSIST, recreate reason'
proposal: docs/proposals/mounts.md
status: ready                # draft | ready | building | built | blocked | dropped
owns: [internal/dockerfile/, internal/docker/, cmd/session.go] # the paths this task changes; nobody else edits them meanwhile
depends-on: [mounts/05, mounts/06, mounts/07] # task ids (<proposal>/<NN>) that must be done first
exclusive: no                # yes: runs alone (renames across the code, dependency upgrades)
spec: [3.3 Persisted agent state] # the docs/SPEC.md section(s)
acceptance: [internal/dockerfile/generator_test.go, internal/docker/state_test.go] # the tests or spec rules that show it works
tracker:                     # the issue in the team's tracker, if any (e.g. LIN-412)
---

## Brief

Proposal `docs/proposals/mounts.md` (accepted 2026-12-03); decision `docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md`.

Build step 8, design §3.4. Container env `RIG_PERSIST` (JSON array of the paths) at create; `RecreateReasons` gets a `persisted paths` field on it (old containers without it and no `persist:` are not recreated). The entrypoint, for each path: on first start move an existing file or folder from the image to `/workspace/.rig/home/<path>` (as the template does for `~/.claude/projects`), then link the home path to it. First verify whether Claude Code and Gemini CLI rewrite their config files by rename (which replaces a symlink with a regular file); if so, for single files choose a mechanism that survives (persist the agent's own directory where possible; for `~/.claude.json`, copy back on exit and on `rig down`) and record the choice under "Built". The default `~/.claude/projects` handling stays unchanged.

## Tests

`internal/dockerfile/generator_test.go`: the entrypoint contains the persist handling for `RIG_PERSIST`. `internal/docker/state_test.go`: recreation on change. Integration (real engine, image built): a listed file edited **by the agent itself** (for `.claude.json`, run a `claude` command that rewrites it) survives `rig destroy` + `rig up`.

## Built

<!-- Filled in while building: conventions taken without asking, and each assumption made where the
spec was silent (its item in docs/assumptions/), so they can be confirmed or changed. -->
