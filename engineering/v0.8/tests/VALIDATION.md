# v0.8 offline validation

PASS: all previous requirement and acceptance identifiers preserved; 18 OPS gates and 18 dependency register entries present.

PASS: PyYAML parse of DB lab template, no published host ports, internal network and no image pull. This is not Docker Compose conformance.

PASS: prior v0.7 files copied byte-for-byte.

PASS: Python unittest, one test method with eight cases (one accepted synthetic shape and seven rejected malformed/insecure cases). Synthetic digest is not real or trusted.

```text
test_config (test_check_lab.LabTest.test_config) ... ok

----------------------------------------------------------------------
Ran 1 test in 0.002s

OK
```

NOT RUN: Docker Compose validation/start, PostgreSQL migration/RLS, image verification, signed package builds, actual installer, backups/restores, security or performance tests. All OPS release gates remain pending full validation.
