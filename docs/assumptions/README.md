# Assumptions: questions for you, already built on

When the spec doesn't settle something while a proposal is built (or the review loop finds such a
gap), the agents don't stop and wait. They build the option they recommend and list the question here,
one checklist per proposal: `<proposal>.md` (questions no proposal owns go in `general.md`). Read them
whenever it suits you and answer by ticking. Nothing has to wait for you, except the rare **blocking**
ones.

```markdown
- [ ] **A3. Do credit notes keep the invoice's number?** — built (task invoicing/02 · src/billing/credit.py)
  Spec 4.2 says every document is numbered, not whether a credit note is a document of its own.
  - [x] Keep the invoice's number _(recommended, built)_
  - [ ] Their own sequence
  - [ ] Other:
```

**To answer, tick the question** (`- [x] **A3. …**`):

- keep the ticked option, and you confirm what was built;
- or untick it and tick another option, and the agents change it;
- or tick "Other:" and add a few words, a link to a longer description, or "discuss in chat" (the next
  session raises it with you).

Commit your ticks: who answered is read from git. The agents then record the decision in
`docs/decisions/`, update the spec, turn a change into a task in `docs/tasks/`, and move the question to
"Settled" with a link to the decision.

**Blocking** questions (marked so, nothing ticked) are the only ones that hold work back: their wrong
answer would take the product, or a large piece of work, in a different direction, or destroy something
that can't be recovered. Agents keep these very rare.

`discipline assumptions` lists what is open, answered and waiting to be processed, or unclear.
