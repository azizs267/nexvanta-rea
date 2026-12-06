# S8.5i — Management session admission hardening (candidate)

Base: validated S8.5h 6fc0c49fb1b2bbb50fd01933c5db4d14593ab527, cumulative CI 47681153220 all three jobs passed; enabled/disabled real PostgreSQL identity binding, wrong-tenant and revoked-cookie tests passed. Restore: 29 tables, 302837 bytes, 174ms dump, 2544ms disposable lab drill. Main fast-forwarded without force. Schema 18 retained. Independent schema 19 PR #1 remains blocked.

## Capacity gap and correction

The earlier per-cookie limit of four outstanding acquisitions could be multiplied by issuing several valid cookies. Expired or revoked cookies could also retain outstanding resources after their records were removed. This is a bounded admission design gap, not evidence of a production incident. The broker now reserves a slot before calling the trusted pool provider, with three simultaneous caps: four per session, four per database principal OID across sessions, and 32 across this broker instance. Pending acquisitions and admitted leases are included. Revoking or expiring a session does not release its outstanding slots: only idempotent lease release or acquisition failure decrements the counters. Zero-count principal entries are removed. All counters share the broker mutex. Limits are provisional lab defaults for one broker instance, not distributed quotas or limits on underlying database connections. Multiple instances, a misconfigured provider, missing release or a provider ignoring cancellation require separate controls. No changes to session issuance, cookie flags, identity checks, or downstream tenant authorization.

## Regression tests

New tests cover multiple cookies for one principal, revocation/expiry with retained leases, process-wide saturation across distinct principals, release and readmission, idempotent release, concurrent pending acquisitions and cleanup after pool errors. Tests use an in-process simulated database driver and are committed but not yet executed. Existing real PostgreSQL identity/session checks and restore must still pass in exact cumulative CI. No migration or workflow modification.

## Remaining gates

Real upstream authentication/SSO, trusted principal mapping and pool provisioning, stable binding for the entire lease, persistent and distributed revocation, global connection capacity, session audit and issuance rate limits remain pending. No login route, public listener, new agent, AI provider call or deployment. Source of Truth v1.0-rc1 unchanged. Production NO-GO.
