# S8.4.2b — Bounded tenant security exposure review (candidate)

Parent S8.4.2a 10939ba6a9cf17df88d3d773846aab9626ed8f39 passed cumulative CI 47637244628. PostgreSQL verified two immutable revisions, concurrent CAS, stale rejection, digest and tenant/source/role separation. Restore 19 tables, 187734 bytes, 157ms dump, 3697ms drill. Main fast-forwarded. Source of Truth v1.0-rc1 unchanged. Production NO-GO.

## Cohort read

Stop disposable lab services and migrate 0013 from schema 12. No new tables or endpoint agent. Trusted diagnostics role alone can execute advisory_cohort_evidence(tenant, class); publisher, tenant-facing roles and other services have no new grant. Explicit tenant/source filter, endpoint primary-key ordered limit 257 before joining software projection. If >256 registered endpoints return only overflow marker (lower bound 257), not a partial fleet assessment. Empty/unknown scope deliberately indistinguishable. Disabled endpoints have no evidence joined. One latest validated software projection per enabled endpoint for selected source; exact receipt linkage, processed outcome and timestamps checked, invalid projection explicitly classified. Native and synthetic independently evaluated against matching catalog source. Source labels are assertions.

    eop v2-advisory-fleet TENANT native
    eop v2-advisory-fleet TENANT synthetic

Existing protected disposable loopback DSN and diagnostic login required. Read-only repeatable-read transaction loads latest bundle and bounded cohort with one SQL query for inventory. Revalidate exact bytes and source/coverage using common contract; classify invalid/missing/stale/incomplete/eligible and disabled coverage using S5 rules, including old collection-to-receipt delay rejection. Existing indexed grouping engine counts distinct endpoints per CVE and reviewed product ID, overlapping groups cannot be added. No per-device identifiers, software tuples or raw payloads in aggregate output; includes tenant/source, as-of, bundle revision and digest. No catalog is explicitly unassessed; empty rules not assessed, no match not safe. Separate source reports each use same registered-device denominator; a device can appear in both, never sum across source classes. Reported exploitation/severity priority from existing S5 deterministic policy, not verified exposure or risk. No asset business impact, patch recommendation, remediation or live advisory feed.

## Test and limits

Real PostgreSQL test: eight registered endpoints, seven enabled, one disabled; three eligible/assessed, two missing, one incomplete, one invalid delayed receipt. Two distinct matching endpoints, one no exact rule match; overlapping CVE and product groups deduplicated, urgent/elevated ordering. Native independent scope with two eligible endpoints but missing catalog, another tenant with same device UUID and no bundle, 257 endpoint overflow (no totals), unknown scope, denied publisher. Restore compares unchanged 19 tables and cohort function grants, now three stored bundles across fixtures. CI pending. Cap 256 is deliberate lab resource bound, not a fleet capacity claim; larger tenants require paged durable assessment with watermark/fencing, no ad hoc extrapolation. No persistent cohort report, manager web UI, automatic security incident, notification, live deployment, approved retention or production gate clearance.

Next: durable security evaluation and incident fencing with catalog revision plus inventory receipt, scoped manager review and maintenance lifecycle; design paging/scale before claiming enterprise fleet assessment.
