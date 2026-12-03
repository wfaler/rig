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

## 4. Architecture

See the layout in `CLAUDE.md` and the [Rig PRD](prd/rig-product-requirements.md) "Core Capabilities".
<!-- Layers and what each may import; written down as areas are worked on. -->

## 5. Conventions

<!-- UI patterns, formats, localisation, error shapes. -->

## 6. Quality workflow

The gate, the slow suites and the review loop (see CLAUDE.md and /discipline:working).

## 7. Phases

<!-- What is built, what is next, what is deliberately out of scope. -->
