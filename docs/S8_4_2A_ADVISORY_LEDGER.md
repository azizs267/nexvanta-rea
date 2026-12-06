# S8.4.2a — Persistent reviewed advisory ledger (candidate)

Parent S8.4.1 a7b05b22542c7016eed00c81629b7a9f40e9d7d0 passed cumulative CI 47636642445. PostgreSQL verified exact match, risk priority, source/tenant isolation, stale catalog, incomplete and disabled inventory. Restore 18 tables, 179339 bytes, 114ms dump, 1981ms drill. Main fast-forwarded. Source of Truth v1.0-rc1 unchanged. Production NO-GO.

## Persistent publication

Stop disposable lab services and apply schema 12 migration 0012. Immutable advisory_bundle_revision table stores exact bounded UTF-8 reviewed bundle bytes, generated SHA-256, database publication time and session publisher name, tenant/source/revision primary key. RLS executor only, no update/delete grant to executor. Up to 32 revisions per tenant/source, 128 KiB per bundle; reject new publication at cap, no eviction or retention policy. Trusted dedicated advisory publisher login cannot read diagnostic evidence or directly read/write table; diagnostic reader cannot publish. Both internal roles have explicit cross-tenant scope through fixed functions, not customer roles.

Existing eop local commands:
    eop v2-advisory-publish TENANT EXPECTED_REVISION BUNDLE_JSON
    eop v2-advisory-stored-review TENANT DEVICE native|synthetic

Use separate protected loopback lab DSNs for publisher and diagnostic reader. Initial expected revision zero, catalog/mapping/risk component revisions start at one. Each update requires a newer catalog as-of and consecutive catalog/mapping revisions, current reviewed mapping and optional risk binding. If previous risk review exists, advance its revision; explicit empty records withdraw risk assertions, not implicit deletion. Catalog known-record modification checks reuse existing S5 logic against immediate prior revision; no lifetime CVE history anti-rollback guarantee after omissions. No independent signing, upstream authenticity or real operator identity proof. SQL checks exact prior revision/digest and unique insertion for concurrent CAS; semantic validation is trusted application responsibility, not independently enforced by SQL. Direct function caller with publisher credentials is trusted; do not expose this login to customers. No live feed or automated approval. Older bytes retained; no rollback command.

Stored review selects latest immutable bundle and software evidence in one read-only repeatable-read transaction. Revalidates digest and exact structure, uses existing S8.4.1 matching and priority logic, exposes ledger revision, publication time, bundle digest and receipt provenance. Native maps only to operator_curated, synthetic only to synthetic_fixture; missing bundle explicitly unavailable. Empty mapping unassessed, stale catalog or incomplete inventory not safety. No real vulnerability confirmation or patch actions. Existing explicit file review stays available as lab-only ad hoc review; it is not the authoritative ledger.

## Validation

Unit and cumulative runtime gates continue. Real PostgreSQL test provisions two isolated tenants, validates restricted roles, first publication, stale/old component rejection, concurrent CAS exactly one accepted, old immutable digest, current review and empty mapping, tenant/source isolation. Cross-cluster restore compares 19 tables, checks revision ledger and grants. Exact candidate CI pending. No production deployment or gate clearance. Existing load benchmark precedes schema 12 and does not measure publication or security review throughput. Next: bounded tenant inventory cohort assessment and persistent security incidents with revision/evidence fencing. Automated scheduling, external feeds, production RBAC/SSO, retention and independent security assurance remain open.
