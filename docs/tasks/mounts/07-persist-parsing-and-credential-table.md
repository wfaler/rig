---
title: 'persist: parsing and credential table'
proposal: docs/proposals/mounts.md
status: ready                # draft | ready | building | built | blocked | dropped
owns: [internal/config/]     # the paths this task changes; nobody else edits them meanwhile
depends-on: [mounts/04]      # task ids (<proposal>/<NN>) that must be done first
exclusive: no                # yes: runs alone (renames across the code, dependency upgrades)
spec: [3.3 Persisted agent state] # the docs/SPEC.md section(s)
acceptance: [internal/config/config_test.go] # the tests or spec rules that show it works
tracker:                     # the issue in the team's tracker, if any (e.g. LIN-412)
---

## Brief

Proposal `docs/proposals/mounts.md` (accepted 2026-12-03); decision `docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md`.

Build step 7, design §3.4. Add `Persist []string` and `PersistCredentials bool` (`persist_credentials`) to `config.Config`. Each path: relative to the container user's home, no `..` after cleaning, not absolute, not empty, no duplicates. Refuse known credential paths unless `persist_credentials: true`, from one table: `.claude/.credentials.json`, `.config/gh/hosts.yml`, `.aws/credentials`, `.config/gcloud/`, `.azure/`, `.docker/config.json`, `.ssh/`, `.netrc`, `.gemini/oauth_creds.json` (verify the agent paths); match by cleaned path prefix in both directions (persisting `.config` would include `.config/gh/hosts.yml`). The error says why: `.rig/` sits in the project folder, which is synced, backed up and shared more widely than a home directory. Spec: `docs/SPEC.md` §3.3 Persisted agent state rules.

## Tests

`internal/config/config_test.go`: valid paths; `..`, absolute, empty, duplicate refused; each credential path refused without the flag and accepted with it; a parent of a credential path refused; rapid: any accepted path is relative, clean and inside home.

## Built

<!-- Filled in while building: conventions taken without asking, and each assumption made where the
spec was silent (its item in docs/assumptions/), so they can be confirmed or changed. -->
