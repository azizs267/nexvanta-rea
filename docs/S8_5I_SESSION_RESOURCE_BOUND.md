# S8.5i — Broker-wide outstanding lease admission (candidate)

Base: S8.5h exact code checkpoint 6fc0c49, cumulative validation recorded on main at aebf2ec. Revoking or expiring a session removes its record but does not cancel already-admitted reads. The previous record cap therefore did not bound outstanding database leases across session churn.

Add a provisional per-broker limit of 32 outstanding acquisitions (pending provider/identity verification plus admitted leases). Reserve capacity under the same mutex as per-session admission; deny before provider invocation when saturated. Release both counters once after pool cleanup, including failed acquisition and pending revocation. Revocation and pruning must not free outstanding slots before cleanup. Existing per-session limit of four remains unchanged.

Tests exercise mixed revoked/expired leases, denial before provider call, idempotent release, and provider failure recovery. Existing pending-revocation test remains applicable. This is a per-process admission limit, not a database connection limit, global multi-replica limit, cancellation guarantee or issuance rate limiter. The provider and release callback must cooperate; a stuck cleanup retains capacity rather than allowing oversubscription. 32 is a lab default, not measured production sizing. No changes to schema 18 or production deployment authorization.

Validation: candidate only; require exact PR regression, race, native Windows and PostgreSQL restore before merge. Production NO-GO. Schema 19 PR #1 remains independently blocked.
