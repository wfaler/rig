# Tasks: the build steps of accepted proposals

Each task is one build step of a proposal in `docs/proposals/`, in a file of its own:
`<proposal>/<NN>-<slug>.md`, with the id `<proposal>/<NN>`. One file each means branches and sessions
never conflict over statuses. Accepting a proposal (`status: accepted`) is the approval to build all of
its tasks.

```sh
discipline tasks new "<title>" --proposal <name> --owns <paths> [--depends-on <id> ...] [--exclusive]
discipline tasks plan              # what can be built next (JSON)
discipline tasks start <id>        # building; snapshots the tree
discipline tasks built <id>        # the gate passed; records the units it changed for the review loop
discipline tasks set <id> blocked --reason "<the question it waits on>"
discipline tasks list [--json]     # every task with its state
```

**Answers become tasks.** When people answer an assumption in `docs/assumptions/` with a change, the
task the question held back carries the answer, or `discipline assumptions settle … --owns <paths>`
creates a task for it here, with `from:` naming the assumption. The same happens whether the question
came up while building or in the review loop.

**Done means reviewed.** A built task is done once the review loop has reviewed every lens of every
unit it changed. A task that depends on another waits until that one is done. `discipline check` keeps
the files consistent: known statuses, existing proposals and dependencies, no cycles, no two building
tasks owning the same paths.

```markdown
---
title: <what this step builds>
proposal: docs/proposals/<name>.md
status: ready                # draft | ready | building | built | blocked | dropped
owns: [<paths this task changes>]
depends-on: [<task ids>]
exclusive: no                # yes: runs alone
spec: [<the docs/SPEC.md sections>]
acceptance: [<the tests or spec rules that show it works>]
tracker:                     # the issue in the team's tracker, if any
from:                        # set when it builds an answered assumption (the answer approves it)
---

## Brief
What to build, precisely enough for an agent that knows nothing else.

## Built
Conventions taken without asking, and each assumption built on (its item in docs/assumptions/).
```

The way of working around tasks (the queue, assumptions, a team tracker) is in `/discipline:working`,
"Tasks and the queue".
