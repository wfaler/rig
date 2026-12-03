# How we work in this project

The generic way of working (the request loop, verification, delegation, parallel sessions, the review
loop, keeping the handover files small, reporting) comes from the discipline plugin:
/discipline:working in Claude Code, or `discipline doc working`. This file holds what is specific to
this project.

## Git

- **Never commit broken code, whoever commits.** A commit is made only when it compiles, its lint is
  clean and its tests pass: the gate, run on exactly what is being committed. Not even "work in
  progress" commits. This rule is not one of the choices below and doesn't change.

- **Every commit names what it covers,** in git trailers at the end of its message: `Task: <proposal>/<NN>`
  (one per task) and `Proposal: <name>`, so `discipline trace` can link the code to the request, the
  decisions and the review. `discipline build commit` writes them; a commit outside any task has none.

- **Commit granularity: per task** (since 2026-12-03): one commit per task, on `main`.

- **Agents commit as the user; the user pushes.** The main session commits each piece of work once it
  is gated (and reviewed, when the review loop runs for it), with the repository's configured git
  identity: the user's name and email, no `Co-Authored-By` trailer or other agent attribution. One
  commit per task or coherent change, its message saying what and why. Subagents never commit; the
  session that delegated commits their work after checking it. Agents never push.
  Chosen by the user on 2026-12-03.

## Lessons learned in this project

None yet.
