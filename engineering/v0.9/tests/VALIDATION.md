# v0.9 offline validation

PASS: 38 requirement IDs, 70 baseline acceptance IDs preserved; 8 new Q gates; 38 traceability rows with nonempty core mappings. Prior v0.8 tree copied byte-for-byte.

Python 3.13.5; jsonschema 4.26.0 (observed environment, not approved lock).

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
Ran 8 tests in 0.061s

OK
```

PASS: JSON Schema structural validation and synthetic positive/negative fixtures; offline schedule arithmetic, zero network requests.

NOT RUN: production collectors, actual model, network load, DB migration, full OpenAPI integration, CI runner, security, OS compatibility, live deployment or recovery. All 70 baseline acceptance tests pending full runtime validation. Q tests pass only at reference level.
