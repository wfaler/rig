---
title: 'Image hash leaves out mounts, mcp, persist'
proposal: docs/proposals/mounts.md
status: built                # draft | ready | building | built | blocked | dropped
owns: [internal/project/]    # the paths this task changes; nobody else edits them meanwhile
depends-on: []               # task ids (<proposal>/<NN>) that must be done first
exclusive: no                # yes: runs alone (renames across the code, dependency upgrades)
spec: [3.1 Mounts]           # the docs/SPEC.md section(s)
acceptance: [internal/project/project_test.go] # the tests or spec rules that show it works
tracker:                     # the issue in the team's tracker, if any (e.g. LIN-412)
started: '2026-12-03T11:02:20.056Z'
base: 569d32aabbb15461d521995a727514ee70535a2f
built: '2026-12-03T11:07:36.069Z'
units: [cli]
blocked-by:
---

## Brief

Proposal `docs/proposals/mounts.md` (accepted 2026-12-03); decision `docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md`.

Build step 1, design §3.1. `project.ComputeConfigHash` must hash `.rig.yml` with the top-level keys `mounts`, `mcp`, `persist` and `persist_credentials` removed (parse to a yaml.v3 node, drop those keys, re-encode, hash). A config without any of those keys must hash **byte-identically to today** (hash the raw bytes in that case), so no existing user sees a rebuild. Invalid YAML: hash the raw bytes as today (parsing errors are reported by `config.Load`, not here). Done: the tests below pass and `make check` is green. Write the rule into `docs/SPEC.md` §3 (a short "Rebuild vs recreate" rule under 3.1 Mounts until task 10 consolidates).

## Tests

In `internal/project/project_test.go`: golden hashes of configs without the new keys equal `ComputeHash(raw bytes)`; rapid property: for any values of the four keys, the hash equals that of the config without them; changing any other key changes the hash; invalid YAML hashes its bytes.

## Built

<!-- Filled in while building: conventions taken without asking, and each assumption made where the
spec was silent (its item in docs/assumptions/), so they can be confirmed or changed. -->

- The keys are cut from the raw bytes rather than the document re-encoded, so adding or removing them
  hashes like the file written without them; re-encoding is only the fallback (technical decision
  `docs/decisions/2026-12-03-image-hash-cuts-recreate-only-keys-from-the-raw-bytes-re-enc.md`).
- Assumption (reported to the workflow): an empty file or a document that is not a mapping hashes its
  raw bytes; a removed block's trailing blank lines and first-column comments stay with what follows.
