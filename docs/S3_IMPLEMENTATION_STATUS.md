# S3 candidate diagnostic slice — s3-lab.1

Baseline: Source of Truth v1.0-rc1, preserved byte-for-byte. S0 approval, S1/S2/S3 exit gates remain open. No production deployment authorized.

## Implemented
- Existing S2 authenticated snapshot pipeline is unchanged; report adds `boot_correlation` to the lab JSON and HTML outputs.
- Correlator version `boot-correlation-lab.1`: sort selected events by UTC, group adjacent Event 12 anchors within two minutes as ambiguous; associate Event 41/6008/1001 within -5/+10 minutes of an anchor and Event 1074 within preceding 30 minutes. Multiple matching anchors, future markers and clustered anchors stay unassigned. This is a provisional temporal heuristic, not verified Windows boot identity.
- Each uniquely associated boot candidate is classified as bugcheck-associated, unclean-associated, restart intent observed, conflicting evidence, or unknown. Close anchor clusters remain ambiguous. Record IDs are preserved as evidence references local to the snapshot.
- Count qualifying candidates during 24 hours ending at collection time. Repeated pattern flag requires at least two qualifying candidates, recent snapshot (15 minutes), not truncated, no unassigned restart markers. This is a candidate pattern, not an alert delivery or confirmed restart count. Client source remains unverified.
- Evidence-linked failure-mode hypotheses only: bugcheck marker or unclean shutdown. Root cause stays unknown; no invented driver, power, hardware, or update attribution. Intent does not establish a completed planned restart.

## Validation
27 Go tests (20 existing + 7 new); race, vet, Windows amd64 cross-compilation and Linux loopback smoke. See actual logs in tests/. Smoke initially failed because the Python assertion used `candidates` instead of contract field `boot_candidates`; corrected test and reran. No real Windows events or production assets were used.

## Limits / required next gates
Windows execution and authoritative boot identity, clock discontinuity and Event Log reset handling, duplicate/lost event continuity across snapshots, historical durable ingestion, native service, protected keys, PostgreSQL/RLS, certificate lifecycle, WER and driver evidence, black-box metrics, calibrated RCA, incident notifications, LLM and predictive engine all pending. Time association can miss delayed markers or rapidly repeated boots or associate unrelated events; even untruncated snapshots are not guaranteed complete. No root cause confirmation, incident lifecycle or production acceptance claimed. Source of Truth requirement REL-002 / FR-12/13 coverage is partial. Retain original deployment restrictions (localhost, disposable data, explicit one-shot collection).
