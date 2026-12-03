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

- [ ] **A4. Is a variable that is set but empty treated like a missing one in a mount source?** — built (task mounts/02 · internal/config/mounts.go expandRequiredVars)
  The proposal's reason for the error is that a source expanding to "" would quietly mount the project root, and an empty value does exactly that.
  - [x] Error, same message as unset ("environment variable ${X} is not set or empty") _(recommended, built)_
  - [ ] Only unset is an error; empty expands to ""
  - [ ] Other:

- [ ] **A5. Is the bare $VAR form expanded as well as ${VAR}?** — built (task mounts/02 · internal/config/mounts.go expandRequiredVars)
  The brief only names ${VAR}. env: already uses os.Expand, which handles both.
  - [x] Yes, both (os.Expand, as env: already does) _(recommended, built)_
  - [ ] Only ${VAR}; a bare $ is left as is
  - [ ] Other:

- [ ] **A6. How is a leading ~user (e.g. ~root/x) handled?** — built (task mounts/02 · internal/config/mounts.go expandHome)
  The brief says "a leading ~". Treating ~user literally would surprise people, and looking it up adds host-specific behaviour.
  - [x] Error: only ~ and ~/ are supported _(recommended, built)_
  - [ ] Treat it as a relative path under the project dir
  - [ ] Look up that user's home directory
  - [ ] Other:

- [ ] **A7. Is a ~ that comes from a variable's value expanded too?** — built (task mounts/02 · internal/config/mounts.go expandMountSource)
  This follows from the expansion order in the brief (variables, then ~).
  - [x] Yes: ~ expansion runs after variable expansion, as the brief orders _(recommended, built)_
  - [ ] No: only a ~ written literally
  - [ ] Other:

- [ ] **A8. Where are the reserved container paths defined?** — built (task mounts/02 · internal/config/mounts.go; internal/config/reserved_paths_test.go)
  The brief allows either defining them in config or passing them in. Recorded as a technical decision.
  - [x] Constants in internal/config, with a test pinning them to the docker, herdr and dockerfile values _(recommended, built)_
  - [ ] Passed in by the caller
  - [ ] Import internal/herdr for its constant
  - [ ] Other:

- [ ] **A9. Should targets or sources containing ':' or ',' be refused, since they break the legacy Binds string format?** — built (task mounts/02 · internal/config/mounts.go validateMountTarget)
  Not in the brief's list of rules, and task 3 may use the Mounts API, where these characters are fine.
  - [x] Not refused here; left to task 3, which builds the binds _(recommended, built)_
  - [ ] Refuse them in validation now
  - [ ] Other:

- [ ] **A10. Report only the first invalid mount entry, or all of them?** — built (task mounts/02 · internal/config/mounts.go validateMounts)
  Validate already returns on the first error for every other key.
  - [x] The first, like the rest of Validate _(recommended, built)_
  - [ ] Collect every error
  - [ ] Other:

- [ ] **A11. A misspelt key in a mount entry is silently ignored, so a mount meant to be read-only becomes rw** — built (internal/config/mounts.go:14)
  Review (behaviour): Parse uses plain yaml.Unmarshal (config.go Parse), so unknown keys are dropped. An entry such as `- {source: ~/Vaults/Work, target: /vault, mdoe: ro}`, or one written docker-compose style as `read_only: true` / `readonly: true`, passes Validate and ResolveMounts with Mode "" -> rw. The agent in the container can then write to a folder the user meant to protect, and nothing warns them. The spec (3.1 Mounts) lists the keys `source`, `target` and `mode` but does not say what happens to any other key, and no decision covers it. The rest of the config also ignores unknown keys, so the question is whether mount entries, where a typo widens access, should be stricter.
  - [x] Refuse unknown keys in mount entries only: add a Mount.UnmarshalYAML that rejects any key other than source/target/mode with `mounts[i]: unknown key "mdoe" (expected source, target, mode)`, and add a row to TestMountValidation/TestParseWithMounts. This is the more restrictive option, it touches access, and it can be loosened later. _(recommended, built)_
  - [ ] Current: unknown keys in a mount entry are ignored (a typo in `mode` gives rw)
  - [ ] Refuse unknown keys in mount entries only (custom UnmarshalYAML on Mount that decodes with KnownFields, or checks the node's keys), with an error naming the entry and the key
  - [ ] Decode the whole .rig.yml strictly (KnownFields) and refuse unknown keys everywhere
  - [ ] Other:
  <!-- review: {"file": "internal/config/mounts.go", "lens": "behaviour", "title": "A misspelt key in a mount entry is silently ignored, so a mount meant to be read-only becomes rw", "unit": "config"} -->

## Settled
