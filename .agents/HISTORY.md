# History

The order in which things were built. The reasoning for each item is in `docs/decisions/`
(indexed in `docs/DECISIONS.md`); this file is the timeline that ties them together.

**Sessions read the last three entries;** the older ones are reference. Keep each to a few lines with
pointers, not a retelling. Past the budget (200 lines), move the oldest entries to `docs/history.md`
and leave one line here pointing to it.

<!-- One bullet per phase, feedback round or merged branch, added at the end (the file is merged with
git's union driver, so entries from different branches are both kept): the date range, what was built,
the decisions it produced (pointers into docs/decisions/), and the verification at its end (gate,
end-to-end and smoke numbers). Example:

- **<date>, kickoff.** What the product is; the stack and why; the quality gate and review loop set up.
- **<date>, first build (branch `feature/invoices`).** Features built; suites added.
- **<date>, feedback round.** The user's findings, grouped by area, each with its decision.
-->

- **2026-12-03, discipline adopted.** discipline 0.6.0 set up on the existing code (baselined); the gate
  `make check` extended from the Makefile and run by CI; 36 lint issues fixed; otel 1.39.0 → 1.47.0 for
  GO-2026-6974 / GO-2026-5506; integration tests made to pass inside rig containers; Python added to
  `.rig.yml`. Decision: docs/decisions/2026-12-03-working-method-set-up-with-discipline-0-6-0.md.
  Verification: `make check` green.
