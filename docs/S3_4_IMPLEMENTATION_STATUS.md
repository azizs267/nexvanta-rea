# S3.4 implementation ledger — s3-lab.4

Status: partial lab implementation. Source of Truth v1.0-rc1 byte-identical; no approval or phase exit implied. This slice supports performance data for diagnostic evidence, not hardware failure detection.

## Implemented
- Same Go executable; Windows read-only APIs `GetSystemTimes` (one-second delta, kernel includes idle), `GlobalMemoryStatusEx` (physical RAM), `GetDiskFreeSpaceExW` (caller-visible capacity and available bytes for drive containing Windows system directory). CPU basis points can reflect only the primary processor group on machines with >64 processors; disk quotas can affect reported capacity. No drive letter, file path, process details or raw logs transmitted by this collector.
- Explicit `collect-performance AGENT` command: all three measurements must succeed; failures are errors, not healthy zero values. Persist bounded local history prior to network request. Maximum 60 samples over last 30 minutes relative to latest collection, prune on next collection, strict time ordering, bounded file read, temporary file + sync + rename. Single writer only, no locking against concurrent commands, no native service/scheduler or guarantee of crash/power-loss durability, no encryption or Windows ACL validation. Local history is not an independently acknowledged delivery queue. No automatic expiry when agent stopped. Fixture imports do not modify native history.
- POST `/lab/agent/performance`: 32 KiB JSON cap, device mTLS + registered fingerprint, strict required envelope/nested fields, 0–10000 basis points, ordered sample times, max 60, 30-minute lookback, freshness -10/+2 minutes; newer snapshots only, same source per device. Latest snapshot replaces previous; temporary JSON store. Source client-reported, not attested. Admin-only JSON `/lab/performance/{id}` and HTML `/lab/performance-report/{id}` with dashboard link. Stale if collection >15 min old or latest sample >2 min old; future collection not eligible for association.
- Report associates samples strictly before an eligible unexpected boot candidate (up to 30 minutes earlier) when same-device, compatible source, fresh nontruncated System snapshot exists. Candidate boot time is NOT failure time. Samples may come from another boot/session, lack continuity, or miss failure entirely; no causal conclusions or full coverage claims. Root cause remains unknown. No alert generation or LLM.
- No full hardware inventory, GPU, thermal, SMART/NVMe, disk I/O, driver inventory or predictive scoring implemented.

## Test evidence
49 named Go tests passed (43 previous + 6 new), race detector and vet passed, Windows amd64 cross-build passed (not executed). Linux synthetic CLI smoke passed all prior three reports and new performance report, including unauthenticated rejection and persistence across server restart. New tests cover counter math/reset, strict nested JSON, invalid samples, local history bounds and file roundtrip, prior-boot association/source/quality, mTLS identity/disabled/replay/source switching and persistence. Native Windows API collection, native Windows file replacement, service lifecycle, ACLs and actual reboot behavior untested. No real employee data or systems touched. No PostgreSQL, continuous collection, production RBAC, scalability or AI validation.

## References
- https://learn.microsoft.com/en-us/windows/win32/api/processthreadsapi/nf-processthreadsapi-getsystemtimes
- https://learn.microsoft.com/en-us/windows/win32/api/sysinfoapi/nf-sysinfoapi-globalmemorystatusex
- https://learn.microsoft.com/en-us/windows/win32/api/fileapi/nf-fileapi-getdiskfreespaceexw

## Next gate
Authorized disposable Windows VM runtime validation, native service and durable bounded recorder with explicit scheduling/retention, boot identity, coverage gaps, local ACL/encryption and failure recovery. Then storage/hardware inventory and forecast implementation with calibrated accuracy. Do not deploy to production.
