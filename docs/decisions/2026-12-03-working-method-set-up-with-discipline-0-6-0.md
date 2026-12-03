---
title: Working method set up with discipline 0.6.0
date: 2026-12-03
kind: technical              # product | technical
decided-by: together         # agent | together | people
people: [Wille Faler]        # who decided (names or roles); empty when an agent decided alone
area: [quality-workflow]
spec: ["0. Purpose", "6. Quality workflow"]
tests: []                    # the tests that pin it
superseded-by:               # set later: the file of the decision that replaced it
from:                        # where it came from: docs/proposals/<name>.md, a task <proposal>/<NN>, an assumption <name>#aN; empty otherwise
---

## Trigger

The user asked to install the discipline plugin and "initialize it on our existing repo"; set up with
`/discipline:bootstrap` on 2026-12-03, all questions answered by Wille Faler.

## Decision

**Existing material (batch 0).** `CLAUDE.md` kept word for word, the method added below it as
"Working method (discipline)". The PRDs in `docs/prd/` stay and are linked from `docs/SPEC.md`
section 0. The ADRs stay in `docs/adr/` (`decisionsElsewhere`); new decisions go in `docs/decisions/`.
The existing code is **baselined** (accepted as of today; every change from now on is reviewed as a
diff). The existing gate is extended: `make check`.

**Profile.** kinds `cli`; languages `en`; interfaces none; performance `minor`; data: host credentials
and env secrets passed into containers, persisted AI tool auth state, engine socket access (host-root
equivalent); specRules off; ai none; no overrides, no lenses of its own.

**Lenses.** On: security, behaviour, tests, architecture, duplication, simplicity, supply-chain.
Off: performance (performance minor), contracts (no separately released part depends on rig),
ai (calls no models), localisation (no user interface). Units: docker, dockerfile, config, herdr, cli
(cmd, main, project), dependencies (go.mod/sum, CI, Makefile, mise.toml, lint config, .rig.yml).

**Stack** (existing; confirmed, gaps filled):
- Go 1.27 + Cobra + Docker SDK + yaml.v3: existing code and team knowledge (S1); one static binary, few
  moving parts (S2, E1); strict static types (S3).
- Tests: testify, rapid, `testing.F`; integration against a real Docker/Podman engine through
  testcontainers-go, never a mocked client (E5).
- Gate `make check`: gofmt, `go vet`, golangci-lint v2 (the linters CLAUDE.md lists, plus nolintlint
  requiring explanations), `go mod verify`, `go test -race`, integration tests (in the gate everywhere,
  by the user's choice), govulncheck, `discipline check` pinned to v0.6.0 via uvx (S4, S7, E6).
- Tool versions in `mise.toml`, used locally and by CI through jdx/mise-action (S5).
- CI: GitHub Actions runs `make check` on every push and pull request; every action pinned by commit SHA;
  workflow token read-only by default, write only for the release job (E6, E7).
- Shipping: tags and GitHub releases from `main` (unchanged). No telemetry: a local CLI (E9 applied as
  quiet, safe CLI output instead).

**How we work (batch 3).** Agents commit as the user (no agent attribution), the user pushes; one commit
per task on `main` (`commits` in `.claude/review/project.json`, since 2026-12-03). Standing permission
for everyone: the review loop (8 units per run, no usage stop) and the build loop on accepted proposals
(8 tasks per run). Wille Faler is the sole maintainer and answers product and review questions.

**Existing code against the new gate (step 12).** Nothing ratcheted. Fixed during setup: 36
golangci-lint issues (errcheck 17, revive 15, staticcheck 2, gocritic 1, gofmt 1) and 2 reachable
vulnerabilities (GO-2026-6974, GO-2026-5506: go.opentelemetry.io/otel and otel/trace 1.39.0 → 1.47.0,
which also raised testify to 1.12.1). `TestCreateContainerMountsResolvedSocket` failed inside a rig container
(it bind-mounted the in-container socket path, which the engine resolves on the host). Planned as a
task, then fixed during setup at the user's request: inside a rig container the integration tests use
the socket the container was created with and `$RIG_HOST_WORKDIR` as bind sources. Lint also covers
the `integration`-tagged tests. Python 3.12 added to `.rig.yml` so the plugin survives a rebuild.

## Alternatives turned down

- Merging CLAUDE.md into one text, or moving the PRD into SPEC.md / migrating the ADRs: the team's
  documents stay as they are.
- Reviewing the existing code now (riskiest first, or a full audit): baseline instead; review grows
  with change.
- Ratcheting lint (new-from-rev): the user chose to fix the 36 issues now.
- Integration tests in CI only: the user chose them in the gate everywhere.
- Version pinning in the Makefile only: `mise.toml` is one file for local and CI, and mise is already in
  the rig image.
- Leaving CI actions on tags: a moved tag on the release actions, which get write access, would run
  unreviewed code.

## Conventions taken during the build

- The Docker client interface was renamed `docker.DockerClient` → `docker.Engine` (lint: stutter;
  the concrete type is already `docker.Client`).
- `cmd` commands join the client's `Close` error into their returned error; the exec attach's second
  stream result is drained without being reported (`//nolint:errcheck` with the reason).
- `docs/proposals/mounts.md` got front matter (status `proposal`); its text is unchanged.
