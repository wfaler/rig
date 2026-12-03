---
title: 'Image hash cuts recreate-only keys from the raw bytes, re-encoding only as a fallback'
date: 2026-12-03
kind: technical              # product | technical
decided-by: agent            # agent | together | people
people: []                   # who decided (names or roles); empty when an agent decided alone
area: [project, config]      # one or two of the spec's areas, e.g. invoicing
spec: ["3.1 Mounts"]         # the docs/SPEC.md section(s)
tests: [internal/project/project_test.go] # the tests that pin it
superseded-by:               # set later: the file of the decision that replaced it
from: mounts/01              # where it came from: docs/proposals/<name>.md, a task <proposal>/<NN>, an assumption <name>#aN; empty otherwise
---

## Trigger

Task mounts/01: the image hash must leave out `mounts`, `mcp`, `persist`, `persist_credentials`, hash a
config without them byte-identically to today, and (proposal acceptance) "adding, editing or removing
only `mounts`/`mcp`/`persist` leaves the hash unchanged". The brief's method, "parse to a yaml.v3 node,
drop those keys, re-encode, hash", meets the first rule but not the second: a re-encoded file differs
from the raw bytes of the same file written without those keys, so adding `mounts:` would rebuild once.

## Decision

`project.ComputeConfigHash` parses `.rig.yml` into a yaml.v3 node only to find the top-level key lines.
If none of the four keys is present (or the YAML is invalid, or not a mapping) it hashes the raw bytes.
Otherwise it cuts each such key's lines from the raw bytes (from the key's line up to the next top-level
key, keeping the blank and first-column comment lines just before that key; lines counted the way the
YAML parser counts line breaks, including NEL/LS/PS), then checks the cut parses to the same data as the
document with the keys removed. Only if that check fails (flow mappings, odd layout, an alias in a kept
key whose anchor sits in a removed value) is the stripped node re-encoded and hashed, with every alias
(including one under a merge key) replaced by a copy of its target, so a value reached through an anchor
still counts. Scalars keep their source text rather than being decoded, so `3.10` and `3.1` (which the
config reads as different version strings) hash differently; an expansion past 100,000 nodes hashes the
raw bytes instead. Code: `internal/project/imagehash.go`.

## Alternatives turned down

- Always re-encode once any of the keys is present (the brief's literal method): one extra rebuild the
  first time a user adds `mounts:`/`mcp:`/`persist:`, and comments or formatting elsewhere stop
  affecting the hash only while those keys exist; breaks "adding leaves the hash unchanged".
- Always re-encode, even without the keys: every existing user rebuilds once; breaks the
  byte-identical rule.
- Hash a canonical form of the decoded config (`map[string]any`): same problems as re-encoding, and
  would also make comment edits stop rebuilding, a behaviour change outside this task.

## Tried and abandoned

- Ending a cut block at the first line that starts in the first column: quoted scalars may continue on
  unindented lines after a Unicode line break, so the cut left half a value; replaced by bounding the
  block with the next key's line from the parser.
