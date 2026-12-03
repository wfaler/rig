# Rig: product and technical specification

The source of truth for behaviour. Read the relevant section before changing behaviour; update it in
the same change. `docs/decisions/` records why each rule exists.

## 0. Purpose

Why the product exists, above the level of features. It guides the judgement calls no rule settles, and
every proposal is checked against it. Keep it to a few lines; change it only with the user, and record
the change in `docs/decisions/`.

- **Problem:** setting up a development environment that AI coding agents can work in reliably is slow and differs from machine to machine; dev containers are IDE-locked and config-heavy. Rig gives a reproducible, fully equipped container from one `.rig.yml` and one command.
- **Users:** AI-assisted, terminal-first developers (Claude Code, Gemini CLI and similar) and teams who want the same environment on every machine. Open source; no paying customer.
- **Success looks like:**
  - a developer with Docker or Podman goes from zero to a working AI-assisted environment in under 3 minutes, first image build included;
  - only configuration changes trigger a rebuild: switching branches never does;
  - agents can run tests, builds and testcontainers inside the container with no manual environment setup.
- **Non-goals:**
  - not IDE-locked like devcontainers: terminal-native, the IDE optional (code-server only as an extra);
  - not a general package manager like Nix or Devbox: opinionated defaults, configurable only where preferences genuinely vary;
  - no privileged containers: Docker-in-Docker goes through the engine socket, never elevated kernel capabilities.

Existing product documents, which this spec links rather than repeats (rules are written into the
sections below as areas are worked on):

- [Rig PRD](prd/rig-product-requirements.md): vision, users, design principles, core and planned capabilities, success criteria.
- [Project scaffolding PRD](prd/project-scaffolding.md): `rig init` / `rig scaffold`.
- Architecture decisions before discipline: [`docs/adr/`](adr/) (searched by `discipline decisions search`); new decisions in [`docs/decisions/`](decisions/).

## 1. Glossary

<!-- Every domain term, defined once. Code, UI and docs use these words. -->

## 2. Roles and permissions

<!-- A table: action × role. -->

## 3. Domain rules

<!-- One numbered subsection per area (e.g. 3.1 Money, 3.2 Currency, 3.3 Time units, …). For each:
the rules, the validation (with error codes), the API endpoints, the edge cases, and the tests that pin
them. Mark country- or customer-specific behaviour as configuration or a module, never a branch.
Write each rule so that a reviewer can check the code against it: the condition, the result, the
boundaries, and a worked example with numbers where there is arithmetic. When `specRules` is on in
.agents/profile.json, start each rule with its ID in bold (R-<section>.<number>, e.g. the second rule
of 3.2 gets the ID R- followed by 3.2.2), never reuse an ID, and name the ID in every test that pins
the rule; the gate fails on a rule no test names. -->

### 3.1 Mounts

#### Rebuild vs recreate

*(Until the mounts proposal's consolidation step rewrites 3.1–3.3.)*

- The image tag is `rig-<project>:<hash>`, where `<hash>` is the first 12 hex characters of the SHA-256
  of `.rig.yml` with the top-level keys `mounts`, `mcp`, `persist` and `persist_credentials` left out
  (`project.ComputeConfigHash`). Editing, adding or removing only those keys never rebuilds the image;
  editing any other key does.
- A config that has none of those keys hashes its raw bytes, byte for byte as before this rule, so no
  existing project is rebuilt by it. Invalid YAML, an empty file and a document that is not a mapping
  also hash their raw bytes (`config.Load` reports parse errors, not the hash).
- When any of the keys is present, the lines of each such key's block are cut from the raw bytes: from
  the key's line up to the next top-level key, keeping the blank lines and first-column comments just
  before that key. The result hashes the same as the file written without those blocks. Example:
  `shell: zsh` + newline + `mounts:` + newline + `  - source: a` + newline hashes like `shell: zsh` +
  newline.
- If the cut cannot be shown to leave exactly the other keys (a flow-style `{...}` mapping, unusual
  layout, an alias into a left-out value), the data of the document without those keys is re-encoded
  and hashed instead, with aliases and merge keys expanded; the left-out keys still never affect the
  hash, except for a value another key reaches through a YAML anchor, which counts as that key's value.
- Tests: `internal/project/project_test.go` (`TestComputeConfigHash_*`).

#### Parsing and validation

```yaml
mounts:
  - source: ~/Vaults/Work   # host path
    target: /vault          # absolute path in the container
    mode: ro                # rw (default) | ro
```

- `mounts:` is a list of entries with `source`, `target` and `mode` (the long form only; a
  `src:dst:mode` string entry is a parse error). `Config.Mounts`, parsed by `config.Parse`.
- `mode` is `rw` when omitted; any value other than `rw` or `ro` (case-sensitive) is an error.
- `source` is required (not empty or blank).
- Every error names the entry as `mounts[<index>] (source "<source>", target "<target>")`, followed by
  the reason. `Config.Validate` checks mode, source presence and targets; it does not touch the host.
- **Target rules**, checked on the `filepath.Clean`ed target, each with its own message:
  - empty: "target is required";
  - not absolute: "target must be an absolute path";
  - `/`: "target cannot be / (the container's root)";
  - the engine socket path `/var/run/docker.sock` (or under it): "target cannot be the engine socket
    path";
  - the herdr socket path `/run/herdr/herdr.sock` (or under it): "target cannot be the herdr socket
    path";
  - `/workspace/.rig` or under it: "target cannot be /workspace/.rig or under it (rig's own state)";
  - `/workspace` or under it: "target cannot be /workspace or under it (the project is mounted there)";
  - `/proc`, `/sys`, `/dev` or under them: "target cannot be /proc or under it" (and so on);
  - the same cleaned target as an earlier entry: "target /vault is already used by mounts[0]".
  "Under" means the path continues with `/`: `/workspaces` and `/devtools` are allowed. Any other
  absolute target, such as `/usr/local/bin/sometool`, is allowed. Example: `/tmp/../workspace/x`
  cleans to `/workspace/x` and is refused.
- **Source expansion** (`Config.ResolveMounts(projectDir)`, on the host, after the rules above), in this
  order:
  1. `${VAR}` and `$VAR` are replaced from the host environment. A variable that is unset or set to
     the empty string is an error naming every such variable: "environment variable ${NOPE} is not
     set or empty" (unlike `env:`, where a missing variable becomes "").
  2. A leading `~` alone or followed by `/` becomes the user's home directory; `~user` is an error. A
     `~` produced by step 1 is expanded too.
  3. A relative path is joined to the project directory, which the caller passes in and which must be
     absolute (the process working directory is never used).
  4. The result is `filepath.Clean`ed.
  Example, project `/proj/app`, `SUB=notes`: `${SUB}/today` → `/proj/app/notes/today`;
  `../shared/./lib/` → `/proj/shared/lib`; `~/Vaults/Work` → `$HOME/Vaults/Work`.
- `ResolveMounts` returns the expanded list with cleaned targets and the mode filled in; the config is
  not changed. It does not check that sources exist (that happens at `rig up`).
- Tests: `internal/config/config_test.go` (`TestParseWithMounts`, `TestParseRejectsShortFormMounts`,
  `TestMountValidation`, `TestResolveMounts*`, `TestParseMountsNeverPanics`); the reserved paths are
  pinned to the ones the container setup uses by `internal/config/reserved_paths_test.go`.

#### In the container

- **Source check** (`rig up`, before the image is built or any container is made): every resolved
  source must exist on the host, as a file or a folder (symlinks followed). A missing one fails with
  `mounts[<index>] (source "<expanded source>", target "<target>"): source <path> does not exist on the
  host (rig does not create it)`; rig never creates a source. A source or target containing `:` is
  refused here too ("source cannot contain ':'"), since the engine's bind syntax cannot carry it.
- **Binds:** each mount is bound after the built-in ones (project, engine socket, herdr socket), in
  order, as `source:target`, with `:ro` appended for `ro`. The user mapping is the one `/workspace`
  gets (keep-id under rootless Podman), so a file the container writes in an `rw` mount is owned by the
  host user.
- **`RIG_MOUNTS`:** container env set at create, a compact JSON array (HTML characters not escaped)
  of `{"source","target","mode"}` objects: `/workspace` first, then the mounts in order. Example:
  `[{"source":"/home/me/proj","target":"/workspace","mode":"rw"},{"source":"/home/me/Vaults/Work","target":"/vault","mode":"ro"}]`.
- **Recreation:** mounts are fixed at create time. `RecreateReasons` compares the `RIG_MOUNTS` read back
  from the existing container with the desired value; any difference (a mount added, removed,
  reordered, or its source or mode changed) recreates the container, with the reason
  `mounts: <old> -> <new>`, each side as `source:target[:ro]` entries joined by `, `. A container
  without `RIG_MOUNTS` (made by an older rig) counts as having only `/workspace` from the project
  directory, so it is not recreated when there are no mounts.
- **macOS note:** on `darwin`, `rig up` prints one line per `rw` mount, before building:
  `note: <target>: file locks and change notifications across the VM file share aren't guaranteed`.
- On a native Linux engine a `flock` taken on the host blocks the same `flock` in the container and
  the reverse, and an inotify watch on the host sees the container's writes.
- Tests: `internal/docker/mounts_test.go`, `internal/docker/state_test.go`
  (`TestRecreateReasonsMounts`), `internal/docker/container_integration_test.go` (`TestMount*`, real
  engine).

### 3.2 MCP servers

#### Parsing and validation

```yaml
mcp:
  notes:                              # server name
    command: sometool                 # required
    args: [mcp, --dir, /vault]
    env:
      SOMETOOL_LOG: info              # literal value
      API_TOKEN: ${HOST_API_TOKEN}    # resolved from the host environment at rig up
    agents: [claude, gemini]          # optional; default: every installed agent
```

- `mcp:` maps a server name to `command`, `args`, `env` and `agents` (`Config.MCP`, parsed by
  `config.Parse`). Any other key in a server entry is a parse error naming the line and the key:
  `line 4: mcp server has unknown key "evn" (expected command, args, env, agents)`; keys brought in by
  a YAML merge are checked too. (assumed 2026-12-03, not confirmed; docs/assumptions/mounts.md)
- `Config.Validate` checks every server, in name order, and reports the first error as
  `mcp server "<name>": <reason>`:
  - the name must match `^[a-zA-Z0-9_-]+$`: "name must contain only letters, digits, _ and -";
  - `command` must not be empty or blank: "command is required";
  - each of `agents` must be `claude` or `gemini` (the agents the image installs; case-sensitive):
    `unsupported agent "codex" (supported: claude, gemini)`; an agent listed twice is an error; an
    explicit empty list (`agents: []`) is an error (assumed 2026-12-03, not confirmed; docs/assumptions/mounts.md). When `agents` is left out the server is set up in
    `claude` and `gemini`.
  Validation never looks at `env` values.

#### Resolution

- `Config.ResolveMCP()` (called at `rig up`, separately from parsing) validates the servers (a failure
  is returned as an error and nothing is resolved), then resolves each server's `env` values:
  - every `${NAME}`, where NAME matches `[A-Za-z_][A-Za-z0-9_]*`, is replaced by the host variable's
    value; a variable set to the empty string becomes "" (assumed 2026-12-03, not confirmed; docs/assumptions/mounts.md);
  - every other character is kept as written, a bare `$NAME` included (`pa$word` stays `pa$word`) (assumed 2026-12-03, not confirmed; docs/assumptions/mounts.md);
    expansion is a single pass, so a host value is never expanded again;
  - a `${` with no closing `}`, or whose contents are not a variable name (`${}`, `${a-b}`), is an
    error naming the env key: `env TOKEN: malformed variable reference (...)`, and skips the server like an
    unset variable (assumed 2026-12-03, not confirmed; docs/assumptions/mounts.md).
- A server whose env names an unset variable, or has a malformed reference, is **skipped**: it is left
  out of the resolved set and an error is returned for it, naming the server and every unset variable
  (sorted): `mcp server "search": environment variable ${ALSO_MISSING}, ${MISSING_KEY} is not set; the
  server is skipped`. The other servers are resolved as usual, so `rig up` prints the error as a
  warning and continues. Skipped-server errors are sorted by server name.
- A resolved server has `agents` filled in (default `claude`, `gemini`); the config is not changed.
- Env values (literal or resolved) never appear in an error message or a log.
- Example: host `HOST_TOKEN=s3cret`, `EMPTY=` (set, empty); `Bearer ${HOST_TOKEN}/${EMPTY}!` →
  `Bearer s3cret/!`; `${MISSING}` with `MISSING` unset → that server skipped.
- Tests: `internal/config/config_test.go` (`TestParseWithMCP`, `TestParseRejectsUnknownMCPKeys`,
  `TestMCPValidation`, `TestResolveMCP*`, `TestParseMCPNeverPanics`).

#### Sync in the container

- `rig-mcp-sync` (`internal/dockerfile/scripts/rig-mcp-sync.js`, embedded with `go:embed`) is installed
  in every image as `/usr/local/bin/rig-mcp-sync`, whatever `mcp:` holds, and run with mise's node from
  the home directory. It reads `RIG_MCP`, the resolved servers as JSON (name → `command`, `args`, `env`,
  `agents`); unset or empty means no servers.
- **When it runs:** by the entrypoint at each container start, before the command, when `RIG_MCP` is set
  or `~/.rig/mcp-managed.json` exists (otherwise there is nothing to do) (assumed 2026-12-03, not confirmed; docs/assumptions/mounts.md); a failure prints
  `warning: rig-mcp-sync failed; MCP servers may not match .rig.yml (rerun: rig-update mcp)` on stderr
  and the container starts anyway. And by the `mcp` step of `rig-update`, listed last, after the agents
  are updated (assumed 2026-12-03, not confirmed; docs/assumptions/mounts.md).
- **Per agent** (`claude`, `gemini`; a server goes to the agents in its `agents`):
  - a declared server is added; one rig manages that differs (command, args or env) is replaced; one
    that already matches is left as it is (assumed 2026-12-03, not confirmed; docs/assumptions/mounts.md);
  - a server rig manages that is no longer declared for the agent is removed;
  - an existing entry with a declared name that rig does not manage is the user's: it is left alone
    and not adopted, and stderr gets `rig-mcp-sync: <agent>: keeping your own MCP server "<name>"; the
    one in .rig.yml is not set up` (a warning: the exit status stays 0);
  - each change prints `rig-mcp-sync: <agent>: added|updated|removed MCP server "<name>"` on stdout;
    nothing is printed when nothing changes.
- **Claude Code** is changed through its CLI: `claude mcp add-json --scope user -- <name> <json>` and
  `claude mcp remove --scope user -- <name>` (a replace is a remove then an add, as adding an existing
  name fails). What exists is read from `~/.claude.json` (`$CLAUDE_CONFIG_DIR/.claude.json` when set),
  `mcpServers`; without the CLI that file is edited directly. Entry: `{"type":"stdio","command",
  "args","env"}`.
- **Gemini CLI**: `~/.gemini/settings.json` `mcpServers` is edited directly, keeping every other key,
  because `gemini mcp add -e KEY=value` truncates values that contain `=` (assumed 2026-12-03, not confirmed; docs/assumptions/mounts.md). Entry:
  `{"command","args","env"}`.
- **Record:** `~/.rig/mcp-managed.json` holds the names rig manages per agent (`{"claude":["notes"],
  "gemini":["notes"]}`, sorted; an agent with none is left out), never a marker in the agent's config.
  It is written only once there is something to record. A server whose add fails is not recorded; one
  whose removal fails stays recorded, so the next run retries.
- **Lost record:** the image puts no MCP server in any agent, so an entry the record doesn't name is
  the user's. When the record is lost but the agent's file was persisted, rig's earlier entries are
  kept with the warning above; persisting `.rig/mcp-managed.json` with the agent's file avoids this
  (assumed 2026-12-03, not confirmed; docs/assumptions/mounts.md). An unreadable record counts as empty, with a warning.
- **Errors** (exit status 1; the other agent is still synced): `RIG_MCP` that is not a JSON object
  (`RIG_MCP is not valid JSON; no MCP servers changed`, nothing changed); an agent config that is not
  plain JSON (comments included), left unchanged (assumed 2026-12-03, not confirmed; docs/assumptions/mounts.md); a CLI call that fails, reported with the CLI's
  output.
- Files are replaced atomically through a symlink's target, so persisted files stay links.
- Env values are never printed: messages name servers and agents only, and a CLI's output has every
  declared env value replaced by `***`. They never reach an image layer.
- Tests: `internal/dockerfile/mcp_test.go` (generated Dockerfile and entrypoint, the `rig-update` step,
  and the script run with node against temporary homes and a stub `claude`).

## 4. Architecture

See the layout in `CLAUDE.md` and the [Rig PRD](prd/rig-product-requirements.md) "Core Capabilities".
<!-- Layers and what each may import; written down as areas are worked on. -->

## 5. Conventions

<!-- UI patterns, formats, localisation, error shapes. -->

## 6. Quality workflow

The gate, the slow suites and the review loop (see CLAUDE.md and /discipline:working).

## 7. Phases

<!-- What is built, what is next, what is deliberately out of scope. -->
