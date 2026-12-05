# S4.9 — Read-only endpoint capacity inventory (candidate)

Parent `cee5b4a6b3d44f04063e645fae576f98f14853ea` passed full GitHub CI run 47450472695 and was fast-forwarded to main. Source of Truth v1.0-rc1 unchanged. No production deployment.

## Scope

One agent collects process-visible logical CPU count (`runtime.NumCPU`), OS-visible physical RAM bytes (`GlobalMemoryStatusEx`), and caller-visible OS volume total bytes (`GetDiskFreeSpaceExW`). CPU count is not socket/core inventory; RAM is not installed DIMM capacity; OS volume size can reflect quota, not physical drive capacity. No serial numbers, hardware identifiers, GPU, driver, OS version, or SMART/NVMe health collected. No command shell, new dependencies, or remote command execution. Unsupported OS returns an error. CLI `collect-inventory AGENT`; existing native Windows monitor schedules inventory immediately and every six hours on success with existing retry policy. No independent proof of collection provenance.

`POST /lab/agent/inventory` uses the existing strict flat JSON decoder, mTLS identity and registered certificate fingerprint, disabled-device rejection, bounded collection time (-10/+2 minutes), positive counters, and strictly newer same-source snapshots. Atomic existing JSON store keeps only the latest snapshot per device. Admin-only `GET /lab/inventory/{id}` reports missing, disabled, invalid, stale/future, or available status. Collection and receipt freshness both limited to 24 hours at report time. Synthetic input remains distinctly labeled and cannot replace native inventory (or vice versa). No alerts, history, volume resize detection or cohort join in this slice.

## Validation

Local execution used the extracted S4.4 archive with the three new inventory tests (84 top-level tests passed). Race detector, vet and Windows amd64 cross-build passed on that local baseline. The S4.8 integration is a narrow addition to the current remote main.go and monitor.go, without removing existing lifecycle/recovery/knowledge/fleet routes. Full integrated candidate CI is required before main promotion. Actual Windows collection has not run. Thresholds, six-hour interval, 24-hour freshness and 65536 CPU upper bound are provisional. Existing shared lab admin and JSON storage are not production RBAC or scalable persistence. No confirmed hardware health or physical device identity.
