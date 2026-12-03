# Assumptions: Rig: extra mounts, declared MCP servers, persisted agent config

Proposal: [docs/proposals/mounts.md](../proposals/mounts.md) · its tasks: `discipline tasks list --proposal mounts`

<!-- Questions the spec didn't settle while the proposal was built. Each was built on the recommended option
(ticked), unless it is marked blocking. To answer, tick the question: with the ticked option unchanged it
confirms what was built; tick another option instead (and untick the built one), or "Other:" with a few
words, to have it changed. Agents process answered questions into decisions and move them to Settled.
Reference: /discipline:working, "Deciding, assuming, asking". -->

## Open

- [ ] **A1. How should the hash drop mounts/mcp/persist/persist_credentials so that adding or removing them leaves the hash unchanged, and a config without them still hashes byte-identically to today?** — built (task mounts/01 · /workspace/internal/project/imagehash.go (imageAffectingContent, cutTopLevelBlocks))
  The brief's 'parse, drop, re-encode' conflicts with the proposal's acceptance rule that adding, editing or removing only those keys leaves the hash unchanged. Recorded as a technical decision.
  - [x] Cut each such key's lines out of the raw bytes, using the parser's key line numbers. Check that the result parses to the stripped document, and re-encode the stripped node only when that check fails (flow mappings, unusual layout) _(recommended, built)_
  - [ ] Always re-encode the stripped node when any of the keys is present, as the brief literally says. Adding mounts: the first time would then rebuild once, and comments or formatting would stop counting while the keys exist
  - [ ] Other:

- [ ] **A2. Which lines belong to a removed key's block?** — built (task mounts/01 · /workspace/internal/project/imagehash.go (blockEnd, documentEnd); docs/SPEC.md 3.1 Mounts)
  This decides which hand-written 'config without the keys' hashes the same. The second option was tried and dropped: a quoted scalar can continue on an unindented line after a Unicode line break.
  - [x] From the key's line up to the next top-level key, or a document marker (---/...) if it is the last key. Blank lines and first-column comments just before the next key are kept, since they belong to what follows _(recommended, built)_
  - [ ] End the block at the first unindented line
  - [ ] Other:

- [ ] **A3. What do an empty file, or a document that is not a mapping, hash to?** — built (task mounts/01 · /workspace/internal/project/imagehash.go (imageAffectingContent))
  The brief only covers invalid YAML. A file containing only the removed keys hashes like an empty file.
  - [x] Their raw bytes, as today _(recommended, built)_
  - [ ] Some normalised form
  - [ ] Other:

## Settled
