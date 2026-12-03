---
title: "Rig: extra mounts, declared MCP servers, persisted agent config"
status: building             # proposal | accepted | building | built | dropped
date: 2026-12-03
area: [config, docker]
decisions: [docs/decisions/2026-12-03-mounts-mcp-servers-and-persisted-agent-state-design-choices.md]
---

> Points marked *(convention)* are settled here without asking. The
> questions in §Q are the user's call. Statements about third-party behaviour marked **(verify)** must
> be checked against the primary source before the step that implements them. The spec and
> `docs/decisions/` are updated in the build steps, not here.

## Request (verbatim)

"The @docs/proposals/mounts.md - can we rewrite this into a proposal that the build and review loop
can take over?" (user, 2026-12-03)

The draft it rewrites (commit 68e8fff, by the user) asked for four things, in its own words:

- "Extra bind mounts (mounts:)": "Agents often need a second folder (a notes or docs folder, a shared
  dataset, a sibling repository) or a single host binary, without making it the project."
- "Tell tools inside the container what is mounted (RIG_MOUNTS)".
- "MCP servers declared once, set up in every agent (mcp:)": "Today every rig rebuild loses them, and
  each agent has to be set up separately."
- "Choose which agent state survives recreation (persist:)".

plus documentation, and the order "Task 1 first; it unblocks the most. Then Task 3, or Task 4 if you
want something smaller first." Every behaviour and acceptance point of the draft is kept below unless
§1 shows the code already does it, or §Q asks about changing it.

## Summary

- **`mounts:`** in `.rig.yml`: extra host folders or single files bind-mounted into the container,
  `rw` (default) or `ro`, with `~`, `${VAR}` and project-relative sources expanded on the host and
  strict target validation. Create-time: a change recreates the container.
- **`RIG_MOUNTS`**: a JSON array of every mount (`/workspace` included) in the container's environment,
  as `RIG_HOST_WORKDIR` already is for `/workspace`.
- **`mcp:`**: MCP servers declared once and written into each chosen agent's user-level config inside
  the container, merged (never overwriting the user's own entries) and re-applied by `rig-update`.
  Secrets only from `${HOST_VAR}`, resolved at `rig up`, never in an image layer or a log.
- **`persist:`**: extra paths under the container user's home kept in `.rig/home/` in the project, so
  they survive recreation as `~/.claude/projects` does today; known credential files refused unless
  `persist_credentials: true`.
- **Key change to today's behaviour:** today any edit to `.rig.yml` rebuilds the image (the image tag
  hashes the whole file). The three new sections are left out of that hash, so changing them only
  recreates the container (seconds) instead of rebuilding the image (minutes). See §3.1 and Q1.
- **Out of scope:** the Allmend-side "Rig" option in Connect (another product; it only needs the
  `mounts:`/`mcp:` snippets this proposal documents). Installing Codex (Q2).
- **Effort:** about 4–5 days in 10 steps; order: hash change, mounts, `RIG_MOUNTS`, `mcp:`, `persist:`,
  docs. Each step is gated and reviewed on its own.

## Assumptions

Points the request is silent on; each is a §Q question, built as recommended unless answered otherwise.

- Q1: editing `mounts:`, `mcp:` or `persist:` should not rebuild the image.
- Q2: `mcp:` targets the agents the image actually installs (Claude Code, Gemini CLI); Codex is not
  installed today.
- Q3: MCP specs reach the container at create time, so a change to `mcp:` recreates the container
  rather than applying on a plain restart.
- Q4: only the long form of `mounts:` entries is built; the `src:dst:mode` short form is left out.
- Q5: mount sources get no special treatment for sensitive host folders (`~/.ssh`, `~/.aws`):
  `.rig.yml` is trusted like a Makefile.

## Purpose fit

Moves two success measures in `docs/SPEC.md` §0: "agents can run tests, builds and testcontainers
inside the container with no manual environment setup" (MCP servers and agent state no longer need
setting up again after each rebuild), and "only configuration changes trigger a rebuild" (the new
sections recreate instead of rebuild). Touches no non-goal: mounts and MCP config stay declarative in
one `.rig.yml`, and nothing needs a privileged container.

## 1. Current state

- **Mounts:** the container gets `/workspace` (the project), the engine socket and, under herdr, the
  herdr socket, as `Binds` in `internal/docker/container.go:76-90`. Nothing else can be mounted.
- **Recreation:** `docker.RecreateReasons` (`internal/docker/state.go:21`) compares image, herdr socket,
  herdr bridge port, engine socket and user-namespace mode; the existing values are read back from the
  container's binds and env (`cmd/session.go:170-215`). New create-time settings plug in here.
- **Rebuild trigger:** `project.ComputeConfigHash` (`internal/project/project.go:36`) hashes the whole
  `.rig.yml`, and the hash is the image tag (`project.ImageRef`). Any edit, even a comment, rebuilds.
- **Env:** `env:` values are expanded on the host (`config.ExpandEnvVars`, `config.go:312`) with
  `os.Expand`: a missing variable silently becomes "". They are passed as container env at create
  time, never into the image.
- **Host paths:** `RIG_HOST_WORKDIR` is set at create (`container.go:50`) and at attach
  (`cmd/session.go:146`).
- **Agent state:** Claude's `~/.claude/projects` is linked to `/workspace/.rig/claude/projects` by the
  entrypoint (`internal/dockerfile/template.go:98-108`, `claude.persist_state`, default on).
  `/workspace/.rig/` already contains a self-ignoring `.gitignore` (`*`, `template.go:101`), so nothing
  under `.rig/` is committed; the draft's Task 4 point 3 (add `.rig/home/` to `.gitignore`) is already
  covered and is dropped *(convention)*.
- **Agents in the image:** Claude Code (`template.go:159`), and the npm packages
  `@google/gemini-cli openai` (`internal/dockerfile/update.go:18`). `openai` is the OpenAI SDK and its
  CLI, not Codex (`@openai/codex`), so Codex is not installed (Q2).
- **Earlier decisions:** ADR-0001 (status Proposed) suggests `rig init` generating a project-scoped
  `.mcp.json` for rig's own docs search server; §4 weighs it against this proposal's user-scope sync.
- **Missing:** extra mounts, `RIG_MOUNTS`, MCP declarations, configurable persistence.

## 2. Requirements and sources

- Bind mounts of folders and single files; `ro` binds; engines resolve bind sources on the host
  and refuse missing sources with the Mounts API, but auto-create them with legacy `Binds` (Docker
  docs, "Bind mounts") **(verify)**: rig must check sources itself before creating (draft point 2).
- Rootless Podman `--userns=keep-id` maps the host user to the container user; Docker runs as the host
  uid when the image user matches **(verify)** (draft point 5; rig already relies on this for
  `/workspace`).
- macOS: Docker Desktop and Podman machine share files through a VM; flock and inotify across the VM
  share are not guaranteed **(verify)** (draft point 6).
- Claude Code user-scope MCP servers: `claude mcp add-json --scope user <name> <json>`, `claude mcp
  remove --scope user`, stored in `~/.claude.json` `mcpServers` **(verify)**.
- Gemini CLI: `~/.gemini/settings.json` `mcpServers`; whether `gemini mcp add/remove` exist
  **(verify)**.
- Codex (only if Q2 adds it): `~/.codex/config.toml` `[mcp_servers.<name>]`, `codex mcp add`
  **(verify)**.
- Whether Claude Code and Gemini CLI rewrite their config files by rename (which replaces a symlink with
  a regular file) **(verify)**: decides how `persist:` keeps single files (§3.4).

## 3. Design

### 3.1 Rebuild vs recreate (all three sections)

*(Q1)* `ComputeConfigHash` hashes the config with the `mounts`, `mcp`, `persist` and
`persist_credentials` keys removed: parse to a YAML node, drop those top-level keys, re-encode, hash.
Comments and key order stop mattering only for those keys; everything else hashes as today, so existing
users see no new rebuilds or skipped ones *(convention: byte-identical behaviour for configs without the
new keys, pinned by a test)*. Changes to the new sections are detected by `RecreateReasons` instead.

### 3.2 `mounts:` and `RIG_MOUNTS`

```yaml
mounts:
  - source: ~/Vaults/Work          # ~ and ${VAR} expanded on the host; relative = relative to the project
    target: /vault                 # absolute path in the container
    mode: rw                       # rw (default) | ro
```

- **Parsing** (`internal/config`): a `Mount{Source, Target, Mode}` list. Source expansion: `${VAR}`
  with an error naming a missing variable *(convention: unlike `env:`, a mount source that expands to ""
  would silently mount the project's root)*, then `~`, then relative → project dir, then
  `filepath.Clean`. Mode defaults to `rw`; anything else is an error.
- **Validation**, each with its own message naming the entry (draft point 3):
  - target not absolute;
  - target is `/workspace` or under it;
  - target is the engine socket path, the herdr socket path, or under `/workspace/.rig`;
  - target is `/`, or under `/proc`, `/sys` or `/dev` *(convention: these break the container
    outright; anything else, such as `/usr/local/bin/sometool`, is allowed as the draft's example needs)*;
  - duplicate target (after `Clean`);
  - source missing on the host (checked at `rig up`, not at parse, so `rig init`-style validation works
    without the folders) (draft point 2).
- **Container:** each mount becomes a bind `source:target[:ro]`, same user mapping as `/workspace`
  (draft point 5). `RecreateReasons` gains a `mounts` field: the canonical JSON of the expanded list,
  read back from the container's `RIG_MOUNTS` env (draft point 4).
- **`RIG_MOUNTS`** (draft Task 2): container env at create, the expanded list as compact JSON with
  `/workspace` first: `[{"source":"/home/me/proj","target":"/workspace","mode":"rw"}, …]`. It doubles as
  the recorded state for recreation *(convention)*.
- **macOS note** (draft point 6): on `darwin`, `rig up` prints one line per `rw` mount: "note: <target>:
  file locks and change notifications across the VM file share aren't guaranteed".

### 3.3 `mcp:`

```yaml
mcp:
  notes:
    command: sometool
    args: [mcp, --dir, /vault]
    env:
      SOMETOOL_LOG: info              # literal value
      API_TOKEN: ${HOST_API_TOKEN}    # resolved from the host environment at rig up
    agents: [claude, gemini]          # optional; default: every installed agent
```

- **Parsing:** name → `{command, args, env, agents}`. Names match `^[a-zA-Z0-9_-]+$`; `command`
  required; `agents` ⊆ the installed agents (Q2). `${VAR}` in `env` values resolved at `rig up`; a
  missing variable is an error naming the server and variable, and **that server is skipped** while the
  others are applied (draft acceptance) *(convention: rig up continues with a warning, it doesn't fail)*.
- **Delivery** *(Q3)*: the resolved spec goes into the container env as `RIG_MCP` (JSON) at create
  time. `RecreateReasons` gains `mcp servers`, compared on a SHA-256 of the resolved JSON stored as
  `RIG_MCP_HASH`; the reason printed is "mcp servers changed", never the values (draft point 4).
  Secrets are in the container's env like `env:` values today, and so visible to `docker inspect` (which
  needs engine access, already host-root); never in an image layer, a log or rig's output.
- **Sync** (`rig-mcp-sync`, a script embedded with `go:embed` like `rig-md-server.js`): run by the
  entrypoint at each container start and by a new `rig-update` step (draft point 5). For each server and
  agent: add or replace it through the agent's own CLI where one exists **(verify)**, else edit the JSON
  file *(convention: the agent's CLI first, as it knows its own format)*.
  - Rig tracks what it manages in `~/.rig/mcp-managed.json` (agent → names), never by a marker inside
    the agent's config (draft point 2).
  - A server rig manages that leaves `.rig.yml` is removed from each agent (draft point 3).
  - A user's own entry with the same name as a declared server is left alone, with a warning on stderr
    (draft point 3), and is not adopted.
  - Never prints env values (draft point 4).
- `~/.rig/` lives in the container, so the record is lost on recreation; the sync then treats existing
  same-named entries as the user's *unless* the agent's config is itself fresh from the image
  *(convention; the build step pins it with a test, and lists an assumption if the agents' files make
  this ambiguous)*. With `persist: [.rig/mcp-managed.json]` and the agent's file persisted, the record
  survives too.

### 3.4 `persist:`

```yaml
persist:
  - .claude.json            # relative to the container user's home
  - .gemini/settings.json
persist_credentials: false   # default
```

- Each path: relative, no `..`, cleaned; kept at `/workspace/.rig/home/<path>`. On first start, an
  existing file or folder from the image is moved there (as `template.go:103-104` does for
  `~/.claude/projects`); then the home path links to it (draft Task 4 point 1). The default
  (`~/.claude/projects` in `.rig/claude`) is unchanged.
- **Single files:** if the agent rewrites its file by rename (§2, verify), a symlink is replaced by a
  regular file and persistence silently stops. Then the step persists the file's directory where that
  is the agent's own (`.gemini/`), and for `~/.claude.json` copies back on exit and on each `rig down`
  *(convention, chosen in the build step from the verified behaviour; the acceptance test below decides)*.
- **Credentials** (draft Task 4 point 2): refused unless `persist_credentials: true`, listed in one
  table in `internal/config`: `.claude/.credentials.json`, `.config/gh/hosts.yml`, `.aws/credentials`,
  `.config/gcloud/`, `.azure/`, `.docker/config.json`, `.ssh/`, `.netrc`, `.gemini/oauth_creds.json`
  **(verify the agent paths)**. Matching is by path prefix after cleaning. The reason in the error is
  that `.rig/` sits in the project folder, which is synced, backed up and shared more widely than a home
  directory (it is never committed: §1).
- `persist:` is create-time (the entrypoint reads `RIG_PERSIST`), so it is in `RecreateReasons`.

### 3.5 Documentation and template

README sections for `mounts:`, `mcp:` and `persist:` (with the macOS note), commented examples in the
`rig init` template (`cmd/init.go`), and the draft's worked example: "a coding agent in this repository
with a notes folder mounted beside it and its MCP server set up", with a generic placeholder tool.
`docs/SPEC.md` §3 gains 3.1 Mounts, 3.2 MCP servers, 3.3 Persisted agent state, written by the steps
that build them.

## 4. Options considered

- **Rebuild trigger:** (a) leave the new keys out of the image hash *(chosen, Q1)*; (b) hash only the
  image-affecting keys, so `env:` and `ports:` also stop rebuilding: better, but `env:` and `ports:`
  would then need recreation detection too, which widens this proposal; worth its own proposal;
  (c) keep the whole-file hash: simplest, but each mount or MCP edit costs a full image build.
- **MCP config location:** (a) user scope inside the container, synced from `.rig.yml` *(chosen)*:
  one declaration for every agent, secrets never written into the project; (b) project scope (`.mcp.json`
  for Claude, `.gemini/settings.json` in the project), as ADR-0001 suggests for rig's own server:
  survives recreation with no sync, but writes into the user's repository (it can be committed, secrets
  included), uses one format per agent, and overwrites what the team keeps there. ADR-0001's own
  `.mcp.json` for rig's docs server is unaffected and can still be built.
- **MCP delivery:** (a) env at create time *(chosen, Q3)*; (b) env passed on each `rig up` attach and
  applied without recreation: no recreation, but `rig-update` and plain restarts wouldn't know the
  spec; (c) a file written by `rig up` into `/workspace/.rig/`: secrets on the host disk in the project
  folder.
- **Persistence mechanism:** symlink into `.rig/home/` *(chosen, matches today)*; bind mount of each
  path: breaks the same way on rename and needs recreation for every change.

## 5. Tests and verification

Table-driven unit tests with testify; rapid properties; integration tests (`-tags integration`)
against a real engine, using the host-side bind sources helper (`hostBindSources`) so they also pass
inside rig containers. Acceptance, by step:

- **Hash:** a config without the new keys hashes byte-identically to today (golden values); adding,
  editing or removing only `mounts`/`mcp`/`persist` leaves the hash unchanged (rapid: arbitrary values
  for those keys); changing any other key changes it.
- **Mount parsing:** each invalid case gives its own error (table); rapid: any accepted target is
  absolute, cleaned, outside `/workspace`, unique; expansion of `~`, `${VAR}`, relative.
- **Mounts (integration, Linux, native engine):** ownership: a file created in an `rw` mount from the
  container is owned by the host user (Docker and rootless Podman); `ro`: a write fails; flock on the host
  blocks the same flock in the container and the reverse; an inotify watch on the host sees a write made
  in the container; a missing source fails with the entry named and nothing is created on the host.
- **Recreation:** changing `mounts:`, `mcp:` or `persist:` recreates (reason printed, no values); an
  unchanged `.rig.yml` doesn't; `RIG_MOUNTS` matches the expanded config after recreation.
- **MCP (integration, image built with the sync script):** after `rig rebuild`, `claude mcp list` and
  the Gemini equivalent list the declared servers; a server added by hand in Claude survives a restart;
  removing a server from `.rig.yml` removes it from every agent on the next start; a same-named user
  entry is untouched and a warning printed; `${HOST_VAR}` appears in no image layer (`docker history`),
  no rig output and no log; a missing `${HOST_VAR}` names the variable and skips only that server.
- **Persist:** a listed file edited in the container (by the agent itself, for `~/.claude.json`)
  survives `rig destroy` + `rig up`; a credential path is refused without `persist_credentials`;
  `..` and absolute paths are refused.
- **Docs:** the `rig init` template parses, and with its examples uncommented validates.

## 6. Build steps

| # | Step | Owns | Depends on | Estimate |
|---|---|---|---|---|
| 1 | Image hash leaves out `mounts`, `mcp`, `persist`, `persist_credentials` (§3.1) | `internal/project/` | — | 2 h |
| 2 | `mounts:` parsing, expansion and validation (§3.2) | `internal/config/` | — | 4 h |
| 3 | Mounts in the container: binds, source check, `RIG_MOUNTS`, recreate reason, macOS note (§3.2) | `internal/docker/`, `cmd/session.go` | 1, 2 | 1 d |
| 4 | `mcp:` parsing and `${HOST_VAR}` resolution (§3.3) | `internal/config/` | 2 | 3 h |
| 5 | `rig-mcp-sync` script, entrypoint hook and `rig-update` step (§3.3) | `internal/dockerfile/` | 4 | 1 d |
| 6 | `RIG_MCP` / `RIG_MCP_HASH` at create, recreate reason (§3.3) | `internal/docker/`, `cmd/session.go` | 3, 4 | 3 h |
| 7 | `persist:` parsing, credential table (§3.4) | `internal/config/` | 4 | 3 h |
| 8 | `persist:` links in the entrypoint, `RIG_PERSIST`, recreate reason (§3.4) | `internal/dockerfile/`, `internal/docker/`, `cmd/session.go` | 5, 6, 7 | 5 h |
| 9 | README, `rig init` template, worked example (§3.5) | `README.md`, `cmd/init.go` | 3, 6, 8 | 3 h |
| 10 | Spec sections 3.1–3.3 consolidated and checked against what was built | `docs/SPEC.md` | 9 | 1 h |

Each step writes its spec section and its tests in the same change. If Q2 adds Codex, a step 0
(install `@openai/codex` in the image and `rig-update`, owns `internal/dockerfile/`, 2 h) comes before
step 5, and Codex's TOML config joins step 5.

## Q. Questions for the user

1. **Should editing `mounts:`, `mcp:` or `persist:` rebuild the image?** Today any `.rig.yml` edit
   rebuilds. Options: (a) no: they're left out of the image hash and only recreate the container
   *(recommended: seconds instead of minutes; behaviour for all other keys unchanged)*; (b) no, and also
   stop `env:` and `ports:` from rebuilding (a larger change, better as its own proposal); (c) yes, keep
   rebuilding on every edit.
2. **Which agents does `mcp:` set up?** The image installs Claude Code and Gemini CLI; the "OpenAI CLI"
   it installs (npm `openai`) is the SDK's CLI, not Codex. Options: (a) Claude Code and Gemini CLI only,
   Codex later *(recommended: no new image contents)*; (b) also install Codex (`@openai/codex`) and set it
   up (step 0); (c) replace the `openai` package with Codex.
3. **When does a change to `mcp:` take effect?** Options: (a) on the next `rig up`, which recreates the
   container (seconds; agent state in `.rig/` is kept) *(recommended: one mechanism for all three
   sections, and `rig-update` can re-apply it)*; (b) on the next `rig up` without recreation, passed on
   attach (the draft's "start-time"); `rig-update` and plain restarts couldn't re-apply it.
4. **The `mounts:` short form** (`~/Vaults/Work:/vault:rw`)? Options: (a) leave it out; long form only
   *(recommended: one syntax to validate and document)*; (b) build it too.
5. **Sensitive mount sources** (`~/.ssh`, `~/.aws`, `~`)? Options: (a) no special handling: `.rig.yml`
   is trusted like a Makefile, and it already reaches the engine socket and host env *(recommended)*;
   (b) print a warning for known credential folders; (c) refuse them unless a flag is set, as for
   `persist:`.

## Q-a. Answers

"take your recommendations." (user, 2026-12-03). So: Q1 (a) the new sections are left out of the
image hash and only recreate the container; Q2 (a) Claude Code and Gemini CLI only, Codex later;
Q3 (a) `mcp:` changes apply on the next `rig up` by recreating the container; Q4 (a) long form only;
Q5 (a) no special handling of sensitive mount sources.

## Built
