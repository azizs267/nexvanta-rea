# S8.6.3 — Restart recurrence timeline (candidate)

Base: S8.6.2 merged PR #29, main c009655d988b00b578774ecf8279957a5932c162.

Adds adjacent same-code boot observation intervals to the existing authorized diagnostic JSON and HTML. Sorts a copy of boot dossiers; excludes incomplete reports, unassigned markers, conflicting codes, intervening unrelated/ambiguous boot candidates, tied timestamps and invalid anchors. Intervals are observation spacing, not uptime, causal evidence or prediction. No new telemetry, privileges, endpoint actions or schema changes.

Regression tests added for ordering, evidence IDs, HTML, different codes, ambiguity, tied timestamps and unavailable evidence. Exact CI pending; no local full-repository test run. Schema 18 unchanged; schema 19 independently blocked; production NO-GO.
