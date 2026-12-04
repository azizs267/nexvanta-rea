# S3.2 implementation ledger — s3-lab.2

Baseline unchanged: Source of Truth v1.0-rc1 (byte comparison passed). Local disposable lab only. No live devices contacted or modified. No approval inferred.

| Scope | Evidence / implementation | State |
|---|---|---|
| S1 secure enrollment/heartbeat | Existing tests rerun | Partial lab tested |
| S2 System events | Existing parser/ingestion, shared cap hardening | Partial lab tested |
| S3 boot candidates | Existing correlation tests and CLI smoke rerun | Partial lab tested |
| REL-003 application instability | application.go, collector_windows.go, application_test.go | Synthetic lab tested, Windows pending |
| Privacy | Synthetic raw path and unrelated fields omitted, names restricted; names can still be sensitive | Partial; production policy pending |
| Application reports | JSON and escaped HTML, admin auth, persisted snapshots | Lab tested |
| True RCA / prediction | No causal inference or LLM; module and exception only | Pending |

## Decisions and limitations
- Scoped the next iteration to Application log crash/hang/WER markers rather than implementing all collectors or service deployment simultaneously.
- Separate Application snapshot/record IDs avoid collisions with System channel. Shared parser gained optional signature fields; System validation rejects nonempty application fields. Same local JSON storage remains; one latest snapshot per channel, no continuous collection, immutable history, reboot correlation across channels, reliable spool or notification delivery.
- Two same-signature Event 1000 records within 24 hours are a provisional repeated-marker pattern. Names/version ambiguity, log resets, delayed and duplicate reports, and sparse coverage prevent counting distinct real crashes or establishing a specific root cause. WER/Hang not added to Event 1000 counts. Missing or malformed metadata reduces diagnostic specificity. Stale/future/truncated snapshots suppress repeated-pattern flag; untruncated does not guarantee completeness.
- Raw paths and messages excluded from submitted schema; normalized application/module names are intentionally collected when complete and valid. Production scope, retention and redaction policy approval remains required. A malicious client can still supply fabricated metadata; client source is not attestation.
- Corrected potential cap bypass from embedded bytes.Buffer exposing ReadFrom; new private buffer has an explicit size-checked Write only. Linux io.Copy test passed. Windows subprocess path remains untested.
- No native Windows service, WMI Reliability Records, WER dump parsing, driver history, OS boot identity, black-box recorder, vulnerability engine, prediction, local LLM, PostgreSQL/RLS, OIDC, certificate renewal, production credential protection, installer or scalability validation in this slice. S0–S3 exit gates still open.

## Verification
- 36 Go tests passed including 9 additions. Linux race detector, vet, cross-build and CLI smoke passed; logs in tests/. CLI smoke exercises both channels in one enrolled agent and persists both across restart. Windows binary is compilation evidence only, not included in ZIP. Prior logs preserved under tests/prior-s3 and tests/prior-s2. No full acceptance requirement closed.
- Next recommended slice: approved Windows disposable-VM collector validation (real event schema and permissions); then change/driver history and pre-incident metrics, before stronger causal hypotheses. Native service, durable PostgreSQL and secure enrollment lifecycle remain blocking production gates.
