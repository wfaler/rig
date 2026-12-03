---
title: "Rig: extra mounts, declared MCP servers, persisted agent config"
status: proposal
date: 2026-12-03
area: [config, docker]
decisions: []
---

Rig: extra mounts, declared MCP servers, persisted agent config

Task 1: Extra bind mounts (mounts:)

Why: today the only host folder in the container is the project, at /workspace. Agents often need a second folder (a notes or docs folder, a shared dataset, a sibling repository) or a single host binary, without making it the project.

Config:
mounts:
  - source: ~/Vaults/Work          # host path: ~ and ${VAR} expanded; relative = relative to the project
    target: /vault                 # absolute path in the container
    mode: rw                       # rw (default) | ro
  - source: ~/.local/share/sometool/bin/sometool
    target: /usr/local/bin/sometool
    mode: ro
A short form - ~/Vaults/Work:/vault:rw is optional.

Behaviour:
1. Folders and single files can both be mounted.
2. A missing source is an error naming the entry. Rig never creates it, because a folder created by the engine is owned by root.
3. Invalid target values are refused with a clear message:
   - not absolute;
   - /workspace or anything under it;
   - the engine socket's path, or Rig's own mount points;
   - a duplicate of another entry's target.
4. Mounts are create-time settings: adding, removing or changing one recreates the container on the next rig up, like the image or the user namespace mode today. Editing only the source folder's contents does not.
5. The user mapping is the same as for /workspace: with rootless Podman keep-id and with Docker, files written through a mount belong to the host user.
6. Mounts work with every engine Rig supports. On macOS, where files are shared through a VM, rig up prints a one-line note for each read-write mount: file locks and change notifications across VM file sharing aren't guaranteed. It's a note, not an error.

Acceptance:
- Ownership: a file created in a read-write mount from inside the container is owned by the host user (Linux, Docker and rootless Podman).
- Read-only: writing to a read-only mount fails inside the container.
- Locks: an flock taken on the host blocks the same flock inside the container, and the reverse (Linux, native engine).
- Change events: an inotify watch on the host sees a write made inside the container (Linux, native engine).
- Recreation: changing mounts: recreates the container; leaving .rig.yml unchanged doesn't.
- Errors: each invalid case above gives its own error message.

Task 2: Tell tools inside the container what is mounted (RIG_MOUNTS)

Why: a tool inside the container sometimes has to tell the user or a host-side app which host folder a path corresponds to. RIG_HOST_WORKDIR already does this for /workspace.

Behaviour: the container gets RIG_MOUNTS, a JSON array with one object per mount, /workspace included:
[{"source":"/home/me/Vaults/Work","target":"/vault","mode":"rw"}]
source is the fully expanded host path.

Acceptance: RIG_MOUNTS matches .rig.yml after expansion, and is updated when the container is recreated.

Task 3: MCP servers declared once, set up in every agent (mcp:)

Why: each agent keeps MCP servers in its own config file, and on recreation Rig keeps only ~/.claude/projects. Today every rig rebuild loses them, and each agent has to be set up separately.

Config:
mcp:
  notes:
    command: sometool
    args: [mcp, --dir, /vault]
    env:
      SOMETOOL_LOG: info              # literal value
      API_TOKEN: ${HOST_API_TOKEN}    # passed from the host environment at `rig up`, never written into the image
    agents: [claude, gemini, codex]   # optional; default: every installed agent

Behaviour:
1. At each container start, Rig writes each server into each chosen agent's own user-level config:
   - Claude Code: user scope, ~/.claude.json mcpServers or claude mcp add-json --scope user (verify);
   - Gemini CLI: ~/.gemini/settings.json mcpServers (verify);
   - Codex: ~/.codex/config.toml [mcp_servers.<name>] (verify).
2. Rig merges and never overwrites. It changes only the entries it manages, which it tracks in its own record in the container (for example ~/.rig/mcp-managed.json), not by a marker inside the agent's config. Servers the user added by hand stay as they are.
3. A server removed from .rig.yml is removed from each agent's config at the next start. A user's own entry with the same name is left alone, with a warning.
4. Secrets come only from ${HOST_VAR}. A literal value that looks like a secret is still written, but Rig never logs or prints env values.
5. Changing mcp: takes effect at the next container start without rebuilding the image: it is start-time, not image-time. rig-update reapplies it too.

Acceptance:
- After rig rebuild, each agent lists the declared servers (claude mcp list and the Gemini and Codex equivalents).
- A server added by hand in Claude survives a restart.
- Removing a server from .rig.yml removes it from all three agents on the next start.
- ${HOST_VAR} is resolved at rig up and appears in no image layer or log.
- A missing ${HOST_VAR} gives an error naming it, and that server is not written.

Task 4: Choose which agent state survives recreation (persist:)

Why: a simpler, agent-agnostic complement to Task 3, for state that isn't MCP. Today only ~/.claude/projects survives.

Config:
persist:
  - .claude.json        # paths relative to the container user's home
  - .gemini/settings.json

Behaviour:
1. Each listed path is linked into .rig/home/<path> in the project, the same way ~/.claude/projects is today. The default stays as it is.
2. Rig refuses known credential files (Claude's credentials, .config/gh/hosts.yml, cloud CLI credentials) unless a second key, persist_credentials: true, is set, because .rig/ lives in the project and can end up in a repository.
3. rig init adds .rig/home/ to .gitignore when the project is a git repository.

Acceptance:
- A listed file edited in the container is still there after rig destroy and rig up.
- A credential path is refused without persist_credentials.
- .gitignore gets the line once, on rig init.

Task 5: Documentation and template

1. Document mounts, mcp and persist in the README, with the macOS VM file-sharing note (Task 1, point 6).
2. Add commented examples to the .rig.yml template.
3. A worked example: "a coding agent in this repository with a notes folder mounted beside it and its MCP server set up", using a generic placeholder tool.

---

Order: Task 1 first; it unblocks the most. Then Task 3, or Task 4 if you want something smaller first. Task 2 is an hour's work and makes host↔container paths easy for any tool.

On the Allmend side, once Tasks 1 and 3 exist: a "Rig" option in Connect's sandbox choices that shows the mounts: and mcp: snippet with your vault path and agent name filled in. Check connection uses /vault, as it does today. This is data only, no Rig-specific code.
