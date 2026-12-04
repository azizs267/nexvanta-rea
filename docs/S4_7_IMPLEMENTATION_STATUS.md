# S4.7 — Historical incident memory (partial)

Parent GitHub main: `0dc07356dce57dc0378adee9b58f8461f8f335f3`. Candidate `s4-lab.7`; lab only, no deployment approval. Canonical Source of Truth unchanged.

## Implemented

- Read-only administrator-authenticated JSON knowledge report for a diagnostic incident, linked from existing diagnostic HTML.
- Search retained same-device, same-rule, same-source `closed_unverified` episodes with closure no later than target opening. Exclude target, open episodes, missing recorded actions, unmatched signatures and mixed sources. No fleet search.
- Match exact validated application/module/exception tuple (Application Error 1000) or nonzero Kernel-Power 41 bugcheck code (REL-002). Distinct signatures counted once. Generic unexpected restart does not establish a match.
- Return up to ten historical actions, sorted by distinct shared signatures, closure time descending, incident ID. Report total eligible episodes; no confidence or success score. Latest recorded action only, with actor, revision, note, and timestamp.
- Recovery summary must match action revision and time; show selected post-action failure, quiet window recorded, quiet window stale at closure, or observation not established. Historical quiet evidence never proves fix. Every result explicitly `verified: false`. No automated remediation or knowledge write operation. Nothing changes the existing incident state.

## Validation

`go test -count=1 -v ./...`: 95 top-level tests passed (90 prior + 5 new). Tests cover exact-match scope and source separation, complete signatures, nonzero provider-aware bugcheck, observation labeling/action linkage, bounded deterministic sorting, authenticated no-store TLS retrieval and store reload. Historical API integration test seeds synthetic retained episodes through the store; it is not a full real-time Windows remediation exercise. `go test -race -count=1 ./...`, `go vet ./...`, Linux build and Windows amd64 cross-build passed; Windows executable was not run. Existing diagnostic notification loopback smoke passed (503 retry, 204 acceptance, restart persistence and deduplication). Logs under `tests/s47/`.

## Limitations and decisions

Same-device matching and ten results are provisional conservative defaults. Matching bugcheck codes or application signatures may reflect different causes; names/versions/workload are not sufficient proof of equivalence. The latest operator note may describe a failed action, and contains free text; do not treat it as executable instructions, a recommendation or verified knowledge. Older recovery summaries are overwritten by existing lifecycle logic. Storage is bounded by existing 64 episodes/device; search is a linear scan, no cross-device/tenant search or index. Existing shared lab admin is not production RBAC. No verified solution knowledge base, calibration, AI inference, automatic corrective action, external delivery, actual Windows runtime, PostgreSQL, or production scale/security testing. S0 approval pending. No live systems modified.
