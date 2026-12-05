# S4.11 — Machine-wide software registration inventory (candidate)

Parent: S4.10 validated commit `e8efa1034e41f3487109f2a18ee722d7699ce97d`. Canonical Source of Truth unchanged.

## Implementation

Read-only fixed local Windows PowerShell/.NET query of HKLM uninstall registration keys, explicitly 32-bit and 64-bit views where applicable. Only selected DisplayName, Publisher and DisplayVersion strings are collected; no per-user hives, registry subkey IDs, paths, uninstall commands, license keys or MSI product queries. Query timeout 30 seconds, bounded output, at most 1001 enumerated rows and 100 unique accepted tuples per snapshot. Non-string, missing, overly long or restricted-format values mark incomplete coverage. Restricted ASCII metadata may still contain personal text, and neither collection nor source assertions are independently attested. No native runtime test performed. No policy enforcement or remediation.

`collect-software AGENT` and existing Windows monitor job (six-hour interval), mTLS POST `/lab/agent/software` and admin GET `/lab/software/{id}`. Strict schema, bounded payload, identity and certificate verification, source immutability, monotonically newer collections, atomic lab store snapshot. Latest two consecutive snapshots retained; compare only same source, complete, fresh, valid observations with collection and receive intervals <=24 hours. Differences mean observed tuples, not confirmed installations, removals, version upgrades, canonical software identity or vulnerability. Missing registrations, per-user/MSIX/portable applications, software without display metadata and Unicode labels are not reliably covered. Snapshot caps may make many actual fleets incomplete; use pagination and policy review before production. No software vulnerability matching.

## Validation

Local available S4.4 + inventory + driver + software baseline: 92 top-level tests (four new), race detector, vet, Windows amd64 cross-build passed. Synthetic TLS ingestion, persistence, auth and replay/source rejection, metadata validation, bounded payload, incomplete and stale comparison tests passed. S4.5–S4.8 absent from this local checkout; exact cumulative GitHub CI required before promotion. Native Windows registry query, production privacy review, RBAC, retention and scalability pending. No live deployment. Provisional limits not production approvals.

## Reference

Microsoft Learn: https://learn.microsoft.com/en-us/windows/win32/msi/uninstall-registry-key ; https://learn.microsoft.com/en-us/windows/win32/sysinfo/32-bit-and-64-bit-application-data-in-the-registry .
