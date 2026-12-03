# Rig — Development Guidelines

## Project Overview

Rig creates isolated Docker containers pre-configured with language runtimes, build tools, and AI coding assistants. It is a Go CLI built with Cobra, using the Docker SDK to build images and manage containers.

## Build & Run

```bash
make build          # Build optimised binary
make test           # Run all tests
make test-v         # Verbose tests
make test-race      # Tests with race detector
make coverage       # HTML coverage report
make lint           # Run golangci-lint
make fmt            # Format code
```

## Architecture

```
cmd/                    # CLI commands (Cobra). Entry point: main.go
internal/config/        # YAML config parsing (.rig.yml)
internal/docker/        # Docker SDK wrapper (image build, container lifecycle)
internal/dockerfile/    # Dockerfile generation from config
  scripts/              # Embedded files baked into the image (go:embed): markdown server JS/CSS, rig-update template, Neovim pre-init Lua, herdr status hook for Claude Code
internal/project/       # Project-level utilities (naming, hashing)
```

Key patterns:
- Dockerfile content is generated from Go templates (`BaseTemplate` in `template.go`)
- JS/CSS for the markdown server lives in `internal/dockerfile/scripts/` as standalone files, embedded into the binary via `//go:embed` (see `embed.go`)
- The in-container `rig-update` script is generated per config from `scripts/rig-update.sh.tmpl` (see `update.go`). Install commands used by both the Dockerfile and the script are shared constants/functions in `update.go` and `languages.go`, so a new tool added to the image should get an update step too
- Extra files (like `rig-md-server.js`) are added to the Docker build context via `BuildContext.ExtraFiles` and `COPY`'d into the image
- Config is parsed from `.rig.yml` with sensible defaults (markdown server disabled by default, zsh shell, etc.)

## Testing Strategy

### Unit Tests

Every package must have unit tests. Use table-driven tests with `t.Run()` subtests. Use `testify/assert` for assertions and `testify/require` for preconditions that should halt the test on failure.

```go
func TestFoo(t *testing.T) {
    tests := []struct {
        name     string
        input    string
        expected string
    }{
        {"descriptive name", "input", "expected"},
    }
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            result := Foo(tt.input)
            assert.Equal(t, tt.expected, result)
        })
    }
}
```

### Integration Tests

Use [testcontainers-go](https://github.com/testcontainers/testcontainers-go) for any test that requires Docker, external services (databases, message queues), or end-to-end container lifecycle validation. Tag integration tests with `//go:build integration` so they can be run separately.

### Property-Based Testing

Use [rapid](https://github.com/flyingmutant/rapid) for property-based tests. Apply property-based testing where inputs have broad valid ranges and outputs should satisfy universal invariants. Good candidates in this project:

- **Config parsing**: arbitrary valid/invalid YAML should never panic; parsed configs should always satisfy structural invariants (e.g., port numbers in valid range, no nil maps)
- **Dockerfile generation**: any valid config should produce a Dockerfile that starts with `FROM` and ends with `CMD`; generated output should never contain empty `RUN` statements
- **Project naming/hashing**: name generation should be deterministic (same input → same output); hashes should be stable and never empty
- **Port mapping**: any port spec should either parse successfully or return a clear error; parsed ports should never overlap

Do not force property-based tests where example-based tests are clearer. If the property is just "output equals this specific value", use a regular test.

### Third-Party Dependencies & VCR

When tests interact with external services or APIs, record interactions using [go-vcr](https://github.com/dnaeon/go-vcr) or equivalent HTTP record/replay. This ensures:

- Tests are deterministic and fast (no network calls in CI)
- Tests don't break when third-party services are unavailable
- Recorded cassettes serve as documentation of expected API behaviour

Store cassettes in `testdata/` directories adjacent to the test files.

### Mutation Testing

Run [go-mutesting](https://github.com/zimmski/go-mutesting) or [gremlins](https://github.com/go-gremlins/gremlins) to verify test suite effectiveness. Mutation testing catches tests that pass without actually validating behaviour (e.g., assertions on the wrong variable, missing edge cases).

Target a mutation kill rate above 80%. When a mutant survives, either:
- Add a test that catches the mutation, or
- Document why the mutated code path is unreachable or irrelevant

### Test Quality Checklist

Before considering a change complete:

- [ ] All new public functions have unit tests
- [ ] Edge cases are covered (empty inputs, nil values, boundary conditions)
- [ ] Error paths are tested, not just happy paths
- [ ] Tests are independent — no shared mutable state between tests
- [ ] No test relies on execution order

## Linting & Static Analysis

Use `golangci-lint` with strict configuration. The linter should enforce:

- **errcheck**: all errors must be handled, never silently discarded
- **govet**: catch common mistakes (printf format strings, struct tag issues)
- **staticcheck**: advanced static analysis (deprecated APIs, unreachable code)
- **gosimple**: simplify code where possible
- **unused**: no dead code
- **ineffassign**: no ineffectual assignments
- **misspell**: catch typos in comments and strings
- **gocritic**: opinionated but useful checks (unnecessary type conversions, etc.)
- **revive**: extensible linter replacing golint

Run `make lint` before committing. CI should fail on any lint violation — no `//nolint` directives without an accompanying comment explaining why.

## Code Style

- Follow standard Go conventions (`gofmt`, `go vet`)
- Prefer returning errors over panicking
- Use descriptive variable names; single-letter variables only in short scopes (loop indices, receiver names)
- Keep functions short and focused — if a function needs a comment explaining what a block does, extract it
- No global mutable state outside of `func init()` or package-level constants

---

# Working method (discipline)

Everything above is the project's own guidance and stays as written. This section adds the discipline
plugin's way of working (set up 2026-12-03; see `docs/decisions/`).

**Starting a new session?** Read `.agents/README.md` first (status, your branch's work file via
`discipline work`, preferences, environment). Keep the work file's continuation point current after
every step; before a step that edits files, list it and its files under "In progress".

Rig runs on the developer's host with access to the container engine's socket and passes host env and
credentials into containers, so mistakes in mount, socket, env or template handling are security bugs.

Why it exists (problem, users, success measures, non-goals) is section 0 of `docs/SPEC.md`, which also
links the PRDs in `docs/prd/`. Read the relevant section before changing behaviour, and update it in
the same change. A product decision, or a technical one someone could revisit, gets a decision record
(`discipline decisions new "<title>" --kind product|technical --by agent|together|people`); earlier ones
are the ADRs in `docs/adr/`, searched too (`discipline decisions search <words>`). New features start as
a proposal in `docs/proposals/` (`TEMPLATE.md`); accepting one approves building it, as tasks in
`docs/tasks/` (`discipline tasks new`, `discipline tasks plan`).

## Layout (method files)
- `docs/SPEC.md` (spec), `docs/prd/` (PRDs), `docs/adr/` (decisions before 2026-12-03),
  `docs/decisions/` + `docs/DECISIONS.md` (decisions since), `docs/proposals/`, `docs/tasks/`, `docs/assumptions/`.
- `.agents/`: handover files; `.agents/profile.json` decides which review lenses run.
- `.claude/review/`: review units (`units.json`), workflow settings (`project.json`) and review state.
- `mise.toml`: pinned versions of every tool the gate uses. `.golangci.yml`: the lint config.

## Commands (method)
- `make check`: the full gate (gofmt, `go vet`, golangci-lint, `go mod verify`, `go test -race`,
  integration tests against a real Docker/Podman engine, govulncheck, `discipline check`). It must pass
  before any work is declared done.

## Non-negotiable rules
The reasoning behind these (engineering principles E1–E10) is /discipline:engineering; how we work is
/discipline:working. Cite the E-number when a decision or finding rests on one.
- **Check, then ask; never assume silently.** Look for an existing answer (spec, PRDs, ADRs, decisions,
  proposals, STATUS.md) first. Agents decide only technical, reversible choices invisible to users. The
  user decides anything user-visible (CLI flags, `.rig.yml` keys, defaults, image contents), security
  posture and anything hard to undo. Work doesn't wait: build the recommended option and list it in
  `docs/assumptions/<proposal>.md` (`discipline assumptions add`); `--blocking` only for questions that
  would change the product's direction or destroy what can't be recovered.
- **Never commit broken code.** A commit passes the gate on exactly what is committed. Who commits:
  `.agents/WORKING.md`.
- **Tests for everything** (see "Testing Strategy" above). Engine-dependent code is tested against a
  real engine, never a mocked Docker client (E5). Every bug fix gets a regression test. Fix the code,
  not the tests: an expectation changes only when the spec or a decision says it was wrong, cited.
- **Every failure is ours.** A red gate, flaky test or stray warning is investigated to its root cause
  and fixed, whoever caused it. Re-running until green is not a fix.
- **Quiet, safe output.** Errors are wrapped with context and reported once, at the command boundary.
  Never print secrets or expanded env values from `.rig.yml`. (E9)
- **Host safety.** Nothing user-supplied (`.rig.yml` values, paths, env, ports) reaches a shell command,
  a Dockerfile line or a mount without validation or quoting; containers are never privileged; a mount
  or socket that widens what the container can reach on the host is a decision, not a detail. (E7)
- **Strict lint.** Never weaken `.golangci.yml` to make code pass.
- **Claims match the code.** README, help texts and docs claim only what is built.

## Build loop
`/discipline:build-loop` builds accepted proposals' tasks unattended (plan, build, verify, review,
commit). **Standing permission:** agents run it on accepted proposals without asking, up to
`build.maxTasks` (8) tasks per run. Given by the user on 2026-12-03.

## Review loop
`/discipline:review-loop`, incremental, after **every finished change**: a task, a proposal, or any
other request (user, 2026-12-03: "review loop works on every finished change (task, proposal, request)").
- **Standing permission:** agents run it on their own, up to 8 units per run, no usage stop, then run
  the full gate. Given by the user on 2026-12-03, for everyone.
- **Who answers review questions:** Wille Faler (sole maintainer and product owner).
- **Units and lenses:** `.claude/review/units.json`; lenses follow `.agents/profile.json`. When you add
  a directory, add it to a unit (the gate fails on uncovered files).
- **Baseline:** the code as of 2026-12-03 is accepted as it was (shown as `baseline`, never as
  reviewed); changes from then on are reviewed as diffs. Progress: `discipline review status`.
