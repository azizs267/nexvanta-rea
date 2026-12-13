# S8.6.3 — Restart recurrence timeline (candidate)

Base: S8.6.2 merged PR #29, main c009655d988b00b578774ecf8279957a5932c162.

Adds adjacent same-code boot observation intervals to the existing authorized diagnostic JSON and HTML. Sorts a copy of boot dossiers; excludes incomplete reports, unassigned markers, conflicting codes, intervening unrelated/ambiguous boot candidates, tied timestamps and invalid anchors. Intervals are observation spacing, not uptime, causal evidence or prediction. No new telemetry, privileges, endpoint actions or schema changes.

Regression tests added for ordering, evidence IDs, HTML, different codes, ambiguity, tied timestamps and unavailable evidence. Exact CI pending; no local full-repository test run. Schema 18 unchanged; schema 19 independently blocked; production NO-GO.

## 2026-12-14 — evidence integrity hardening

PR #79 initial head 6a315b63d254757a19330ae19bb667d283f5ae9c: Actions 49175264611 failed across all three jobs with empty recorded steps; logs returned HTTP 404. Root cause unverified. Independent code review found a recurrence evidence-integrity gap. Require nonzero globally unique anchors and signature records, linked bugcheck records, and copy evidence lists into the output. Expose numeric code and both signature record lists in HTML/JSON. Updated prior fixture and added evidence-integrity and system-event integration tests. Isolated Go 1.23.2 Linux harness using the same recurrence logic and minimal matching types: focused race-enabled evidence integrity test and six negative subtests passed. Local vet invocation timed out; complete repository, native Windows and PostgreSQL checks not run locally. Full CI and merge remain pending; do not infer the code correction fixes the earlier CI failure.
