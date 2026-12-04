# v1.0-rc1 validation — 4 December 2026

PASS: all 38 requirement IDs and 78 counted test IDs preserved; sections 01–20 text unchanged. 70 baseline tests and 8 reference tests distinct. Additional 10 DB/API gate IDs listed separately; other section-specific gates remain authoritative.
PASS: archived v0.9 ZIP intact, all 30 files byte-equal to mounted source. 43 CREATE TABLE statements and 31 OpenAPI operations confirmed by static parsing, not conformance testing.
PASS: 8 offline reference tests re-run in current environment (Python 3.13.5). Actual output:

```text
test_Q_T01 (test_reference.ReferenceTests.test_Q_T01) ... ok
test_Q_T02 (test_reference.ReferenceTests.test_Q_T02) ... ok
test_Q_T03 (test_reference.ReferenceTests.test_Q_T03) ... ok
test_Q_T04 (test_reference.ReferenceTests.test_Q_T04) ... ok
test_Q_T05 (test_reference.ReferenceTests.test_Q_T05) ... ok
test_Q_T06 (test_reference.ReferenceTests.test_Q_T06) ... ok
test_Q_T07 (test_reference.ReferenceTests.test_Q_T07) ... ok
test_Q_T08 (test_reference.ReferenceTests.test_Q_T08) ... ok

----------------------------------------------------------------------
Ran 8 tests in 0.067s

OK
```

OPEN: all 17 audit findings and 10 approval decisions. All 70 full acceptance tests and DB/API gate runtime tests remain pending. No current OS collector execution, database migration, full OpenAPI validation, real model, production deployment, live security test, scale benchmark or Git change. No PostgreSQL/Docker executables found in PATH; no installation attempted. No external version verification or fresh product website research in this consolidation; historical references are not revalidated. Word is a review snapshot rather than a full 200+ KB canonical conversion.

PASS: Word review snapshot rendered to 7 pages; all seven page images visually reviewed; no overflow or clipping observed.
