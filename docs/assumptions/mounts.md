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

- [ ] **A12. Should a mount source or target containing ':' be refused?** — built (task mounts/03 · internal/docker/mounts.go checkMountSources; docs/decisions/2026-12-03-extra-mounts-use-the-binds-string-syntax-and-their-own-docke.md)
  Task mounts/02 left this to this task (A9). Commas are fine in Binds and are not refused.
  - [x] Refuse it at the rig up source check with an error naming the entry, since the Binds syntax splits on ':' (built) _(recommended, built)_
  - [ ] Switch to the typed HostConfig.Mounts API, which allows ':'
  - [ ] Don't refuse it and let the engine fail or misread the bind
  - [ ] Other:

- [ ] **A13. What counts as an existing source: only a regular file or folder, or any path that exists?** — built (task mounts/03 · internal/docker/mounts.go checkMountSources)
  The brief says "(file or folder)". Refusing sockets would block mounts such as an agent socket, which can be useful on Linux.
  - [x] Any existing path, with symlinks followed (a dangling symlink counts as missing) (built) _(recommended, built)_
  - [ ] Only regular files and folders; refuse sockets, devices and fifos
  - [ ] Other:

- [ ] **A14. How is the mounts recreate reason shown?** — built (task mounts/03 · internal/docker/mounts.go describeMounts; internal/docker/state.go)
  The raw JSON is long and hard to read. This form shows source, target and mode changes.
  - [x] mounts: <old> -> <new>, each side as source:target[:ro] entries joined by ', ', /workspace included (built) _(recommended, built)_
  - [ ] The raw RIG_MOUNTS JSON on each side
  - [ ] Only the targets that were added or removed
  - [ ] Other:

- [ ] **A15. What happens to a container whose RIG_MOUNTS value can't be parsed?** — built (task mounts/03 · internal/docker/mounts.go RecordedMounts)
  Only rig writes this value, so a bad value means something unexpected; recreating is the safe choice.
  - [x] It is recreated (the value is compared as it is, so it never matches) (built) _(recommended, built)_
  - [ ] Treat it like a missing value, as if only /workspace were mounted
  - [ ] Other:

- [ ] **A16. In the integration test, which user creates the file whose owner is checked on engines without keep-id (rootful Docker)?** — built (task mounts/03 · internal/docker/container_integration_test.go startMountsContainer)
  The test also checks that the mount maps users the same way /workspace does.
  - [x] Run the in-container command as the host uid:gid, the way the rig image's developer user matches the host uid by convention; under keep-id use the container's default user (built) _(recommended, built)_
  - [ ] Always use the container's default user (root in debian-slim, so the test fails on rootful Docker)
  - [ ] Other:

- [ ] **A17. What counts as a native Linux engine for the flock and inotify tests?** — built (task mounts/03 · internal/docker/mounts_host_linux_integration_test.go requireNativeLinuxEngine)
  The brief makes only inotify Linux-native, but flock across a VM file share isn't guaranteed either, which is what the macOS note says.
  - [x] The engine reports the same kernel release as /proc/sys/kernel/osrelease; flock is skipped too when it doesn't (built) _(recommended, built)_
  - [ ] Check only GOOS == linux
  - [ ] Other:

- [ ] **A18. Is an unknown key in an mcp server entry (e.g. a misspelt `evn` or `agent`) refused?** — built (task mounts/04 · /workspace/internal/config/mcp.go (MCPServer.UnmarshalYAML); docs/SPEC.md 3.2 line 167)
  The spec doesn't say. If it were ignored, a misspelt env would be dropped and a misspelt agents would quietly default to both agents.
  - [x] Refused at parse time, naming the line and key, like mounts entries _(recommended, built)_
  - [ ] Ignored, as yaml.v3 does by default
  - [ ] Other:

- [ ] **A19. Are a duplicate agent and an explicit empty `agents: []` errors?** — built (task mounts/04 · /workspace/internal/config/mcp.go validateMCPServer; docs/SPEC.md 3.2 line 174)
  The brief only says agents is optional and each entry must be claude or gemini.
  - [x] Both are validation errors; leave `agents` out to get every agent _(recommended, built)_
  - [ ] Duplicates are merged and an empty list means the default (both agents)
  - [ ] An empty list means no agents (the server is declared but not set up)
  - [ ] Other:

- [ ] **A20. Is a host variable that is set but empty treated as missing in mcp env values?** — built (task mounts/04 · /workspace/internal/config/mcp.go expandBracedVars; docs/SPEC.md 3.2 line 183)
  The brief says 'missing'. An empty env value can be legitimate, unlike an empty mount source.
  - [x] No: it resolves to "" and the server is kept _(recommended, built)_
  - [ ] Yes: the server is skipped, as mounts do for an empty variable (A4)
  - [ ] Other:

- [ ] **A21. Is a bare `$NAME` in an mcp env value expanded, or only `${NAME}`?** — built (task mounts/04 · /workspace/internal/config/mcp.go expandBracedVars; docs/SPEC.md 3.2 line 184)
  The brief says `${VAR}` and 'literal values are kept'. Env values are often secrets that contain `$`. This differs from mounts (A5).
  - [x] Only `${NAME}`; a bare `$` is kept as written (`pa$word` stays) _(recommended, built)_
  - [ ] Both forms, using os.Expand as `env:` and mounts (A5) do
  - [ ] Other:

- [ ] **A22. What happens to a malformed reference (`${` with no `}`, `${}`, `${a-b}`) in an mcp env value?** — built (task mounts/04 · /workspace/internal/config/mcp.go expandBracedVars/resolveMCPEnv; docs/SPEC.md 3.2 line 188)
  The brief requires that a resolved env never contains an unexpanded `${`. Skipping matches how missing variables are handled.
  - [x] An error naming the server and env key; the server is skipped like an unset variable _(recommended, built)_
  - [ ] Kept as literal text
  - [ ] The whole config fails validation
  - [ ] Other:

## Settled
