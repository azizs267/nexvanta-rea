# S8.5j — Session security audit signals (candidate)

Base: S8.5i PR #10, candidate df42f60a6a098e6e35114e74eda48a3795744515, CI 47684556693 all three jobs and isolated restore passed. Merge 2489944b2ad9d23409a4ba305453373056217d3c.

Introduce a fixed-size process-local aggregate for session issuance, revocation, successful admission, request rejection, unknown session, pressure, provider failure, verification failure and lifecycle denial. Five-minute UTC tumbling windows; no raw events, tokens, identifiers, tenant names, login names, IP addresses or raw error strings. Counter increments saturate; synchronized access. Clock rollback retains the existing window and sets an anomaly flag until the next forward window. Snapshot is for trusted platform operators only. It is NOT a tenant-manager endpoint; cross-tenant process-wide totals must not be exposed to tenant dashboards.

Provisional review flags: 10 combined request/unknown-session denials, 3 pressure denials, 3 provider failures, any verification failure. Verification failure includes DB availability, authorization or identity mismatch and is not proof of attack. No automated blocking, notifications, incident persistence, historical retention or AI classification. Counts reset each window and process restart; bursts spanning windows can be missed. Alerts are lab thresholds, not calibrated SLAs. Provider capacity and authentication behavior unchanged.

Tests cover counts, warning flags, clock rollback, reset, concurrent observations, counter saturation. Require exact candidate regression, race detector, native Windows, PostgreSQL restore before merge. No schema change, endpoint agent, new public route or production deployment. Schema 19 remains independently blocked. Production NO-GO.
