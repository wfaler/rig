# Environment

## Where the agent runs

- **The container or VM:** a rig container (this project dogfoods itself). The repo is mounted at `/workspace`; the host path is in `$RIG_HOST_WORKDIR`. herdr is available when `HERDR_ENV=1`.
- **Docker:** the host engine's socket is mounted at `/var/run/docker.sock` (on the maintainer's machine it is rootless Podman, answering the Docker API). Bind mounts resolve against host paths, not container paths, and published ports may be unreachable from the agent.
- **Command sandbox:** none seen so far.
- **Tool versions:** pinned in `mise.toml` (Go, golangci-lint, govulncheck, Python, uv); `mise install` after a fresh container. Go's language version is also in `go.mod`. The image's own languages come from `.rig.yml`.
- **What survives a restart:** only the repo (including `.claude/` and `.agents/`). The agent's memory
  directory and temporary files may not.

## Long-lived containers

None. Integration tests start their own containers through testcontainers-go.

## Test infrastructure

`make test` (unit), `make test-integration` (`-tags integration`, needs a reachable Docker/Podman engine). One package: `go test ./internal/config/...`.

## Deployment

A CLI on users' machines. CI (GitHub Actions, `.github/workflows/ci.yml`) runs the gate on every push and pull request; on `main` it tags a version and creates a GitHub release. Secrets: `GITHUB_TOKEN` only.

## Gotchas

- **`discipline` or its hooks fail with "needs Python 3.10":** Python comes from `.rig.yml` (`languages.python`, since 2026-12-03); after a rebuild without it, `mise install`.
- **Agents can't commit ("Please tell me who you are"):** the container has no global git identity; the repo's `.git/config` sets Wille Faler's (2026-12-03). A fresh clone needs `git config user.name` / `user.email` again.
- **Bind sources are host paths:** inside a rig container, a path to bind-mount must exist on the host. The integration tests use the socket this container was created with and `$RIG_HOST_WORKDIR` (`hostBindSources` in `internal/docker/container_integration_test.go`).
