# Review context

This project's specifics for each review lens. The checklists (the discipline plugin's reviewer agents) are generic; each
reviewer reads its lens's section here first. Fill in the sections of the lenses that are on
(`discipline lenses show`) and delete the others. Keep each section short: facts a
reviewer needs (paths, commands, sizes, rules), not explanations.

**Project:** a Go CLI (Cobra + Docker SDK) that generates Dockerfiles from `.rig.yml`, builds images and runs long-lived dev containers on the user's Docker or rootless Podman engine.


## security

- Threat model: rig runs on the developer's host with access to the engine socket (host-root equivalent). Inputs: `.rig.yml` (may come from a cloned, untrusted repo), env vars, host paths. See PRD "Design Principles" 6 and `docs/adr/`.
- Hot spots: `.rig.yml` values reaching Dockerfile lines and shell (`internal/dockerfile/template.go`, `languages.go`, `update.go`, `scripts/rig-update.sh.tmpl`); `${VAR}` env expansion (`internal/config`); bind mounts and socket mounting (`internal/docker/container.go`, `socket.go`, `userns.go`); the herdr socket proxy (`internal/herdr/proxy.go`); the markdown server JS (`scripts/rig-md-server.js`: path traversal, what it binds to).
- Never: privileged containers, added capabilities, secrets printed or baked into image layers, unpinned `curl | sh` without a reason recorded.

## behaviour

- Rebuild triggers: only config changes rebuild the image (config hash); branch switches never do.
- Container lifecycle (`up`, `down`, `destroy`, `rebuild`, `session`) and naming/hashing in `internal/project`.
- Docker vs rootless Podman parity: socket discovery, user-namespace mapping, attach.
- Specs: `docs/SPEC.md`, `docs/prd/`, `docs/adr/`.

## tests

- `go test -race -cover ./...`; `go tool cover -func=coverage.out`.
- testify (assert/require), table-driven `t.Run`; rapid (`pgregory.net/rapid`) and `testing.F` for property/fuzz tests.
- Integration: `-tags integration`, testcontainers-go or the real engine (`internal/docker/container_integration_test.go`). Never a mocked Docker client for behaviour that depends on the engine.

## architecture

- **Layers and what each may import:** `cmd/` (Cobra commands, thin: parse flags, call packages, print) → `internal/config` (parsing, defaults, validation; no IO besides reading the file), `internal/dockerfile` (pure generation from config plus embedded `scripts/`), `internal/docker` (the only package talking to the engine, behind `interfaces.go`), `internal/herdr` (herdr integration), `internal/project` (naming, hashing; pure). Internal packages never import `cmd/`.
- **Invariants:** a new tool in the image gets an update step in `rig-update` (shared constants in `update.go` / `languages.go`); generated Dockerfiles start with `FROM` and end with `CMD`, with no empty `RUN`.

## duplication

- Shared install commands live in `internal/dockerfile/update.go` and `languages.go`; Dockerfile and `rig-update` must reuse them.
- Paths: `internal/`, `cmd/`.

## simplicity

- **Seams kept on purpose:** the Docker client interfaces in `internal/docker/interfaces.go` (Docker vs Podman, and tests).
- **Shared machinery to use instead of re-building:** Cobra for flags and help; `text/template` + `go:embed` for generated files; the Docker SDK (no shelling out to `docker`).

## supply-chain

- `govulncheck ./...`; `go mod verify`.
- Go modules: `go.mod`, `go.sum`. Tools pinned in `mise.toml`.
- CI actions pinned by commit SHA (`.github/workflows/ci.yml`); the release job has `contents: write`.
- What the generated image downloads (mise, AI CLIs, herdr, code-server) is supply chain too: pinned versions or checksums where the upstream offers them.
- Licence: MIT-compatible dependencies only; flag GPL/AGPL/SSPL.
