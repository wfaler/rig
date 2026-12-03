---
title: <feature>
status: proposal             # proposal | accepted | building | built | dropped
date: <YYYY-MM-DD>
area: [<one or two of the spec's areas>]
decisions: []                # the docs/decisions/ files this proposal led to
---

> Points marked *(convention)* are settled here without asking. The
> questions in §Q are the user's call. Statements about laws, standards or third-party behaviour cite a
> source; those marked **(verify)** must be checked against the primary source before the step that
> implements them. The spec and `docs/decisions/` are updated in the build steps, not here.

## Request (verbatim)

"<the user's words>" (user, <date>)

## Summary

<!-- Five to ten bullets: what will be built, the main design choices, the effort, the order. -->

## Assumptions

<!-- Every point this proposal assumes where the request, the spec and the decisions are silent, each
with the question it stands for and the options. Different from conventions (technical, reversible,
invisible to users, settled here): assumptions go to the user. Check first that none is already
decided (`discipline decisions search <words>`). -->

## Purpose fit

<!-- How this serves the purpose in docs/SPEC.md section 0: which problem or success measure it moves.
If it touches a non-goal, say so here and make it the first open question. -->

## 1. Current state

<!-- What exists today, with file references (path:line), and what is missing. -->

## 2. Requirements and sources

<!-- Laws, standards, formats, user expectations. Each with its source and a (verify) mark until checked. -->

## 3. Design

<!-- Data model (migrations, constraints, isolation), domain logic (pure, tested with properties),
API, UI, emails/documents, localisation, configuration and switches (on by default only where
required), versioning of anything that feeds calculations over time. -->

## 4. Options considered

<!-- Each option with its trade-offs and why it was or wasn't chosen. Check first what was turned down
before (`discipline decisions list --area <area>`, `discipline decisions search <words>`): an option an
earlier decision rejected is listed only with why that reason no longer holds. When the proposal is
answered, the choice and the options turned down go into a decision (`--kind technical` or `product`),
so the reasons outlive the proposal. A proposal that is dropped keeps `status: dropped` and says why
here. -->

## 5. Tests and verification

<!-- Unit, property/fuzz, real-service, cross-tenant, browser journeys, smoke steps, golden cases from
the sources, conformance evidence. -->

## 6. Build steps

<!-- Numbered, each small enough to gate on its own, with an estimate. When the proposal is accepted,
each step becomes a task in docs/tasks/<this proposal>/ (`discipline tasks new`), with the paths it
owns and the steps it depends on; accepting the proposal is the approval to build them all. -->
| # | Step | Estimate |
|---|---|---|
| 1 | | |

## Q. Questions for the user

<!-- Numbered; each with options and a recommended answer first. -->
1. **<question>** Options: (a) … *(recommended)*, (b) …

## Q-a. Answers

<!-- Filled in when the user answers, with their words and the date. -->

## Built

<!-- Conventions taken during the build, so they can be revisited. Questions the spec didn't settle while
building are not listed here: they are in docs/assumptions/<this proposal's file name>, a checklist the
user answers by ticking (`discipline assumptions --proposal <name>`). -->
