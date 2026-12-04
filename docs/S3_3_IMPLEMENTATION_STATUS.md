# S3.3 change-context lab implementation ledger

Version `s3-lab.3`; extends `s3-lab.2` without altering canonical Source of Truth v1.0-rc1 or baseline OpenAPI. S0 approval remains open. This is an isolated synthetic lab, not production acceptance.

## Implemented
- `cmd/eop/change.go`: administrator-only derived JSON and HTML report, linked from presence dashboard. No new endpoint service, collector, ingestion stream, or privileged action. Uses latest already-authenticated System and Application snapshots for one registered device. No new persisted report; reconstructed from existing JSON state on read.
- Successful installation markers are selected only from System WindowsUpdateClient/19; no update identity, title, KB or driver package extracted. No raw messages, paths, account names, or dumps added.
- Nearest strictly prior installation marker(s) within a provisional 24-hour window for unexpected boot candidate observations and application crash/hang records. Retain all nearest ties and total number of eligible candidate markers. Boot observation timestamp is not crash onset. System links include associated boot and failure record IDs; Application links use channel-scoped event IDs. WER markers do not count as distinct application crashes.
- For complete application fault signatures, show earlier matching Application Error records before the selected nearest marker within common observation window. Absence of earlier matches does not demonstrate new failure or regression. No causal ranking, probability, or confirmed root cause; report explicitly remains unknown.
- For System links, require non-truncated snapshot, age at most 15 minutes, no future collection time, unambiguous boot candidates, no unassigned failure records; conflicting boot candidates excluded. Cross-channel links require fresh non-truncated snapshots, same device, matching source category (both synthetic or both Windows), collection times within 5 minutes, and observation/update timestamps in overlapping 48-hour query windows. Cross-channel application links may remain useful when boot correlation is ineligible. Source labels are client-reported, not attestation.
- 24-hour temporal window, 5-minute alignment and 15-minute freshness are lab engineering defaults, not validated causal thresholds. No automatic remediation or notification.

## Validation executed
43 named Go tests passed (36 previous + 7 new). Race detector, go vet and Windows amd64 cross-compilation passed. Actual Linux loopback CLI smoke tested enrollment, heartbeat, synthetic System/Application snapshots, change JSON and HTML, and report reconstruction after process restart. Prior tests/logs retained in tests/prior-s32. See current logs. Windows collector did not run on Windows.

## Open gates
Actual Windows OS validation, native background service, authoritative boot identity, continuous collection and buffering, secure credential storage, certificate renewal, PostgreSQL migration/RLS, durable ingestion, driver and update identity inventory, hardware and storage health, black box telemetry, fleet comparison, predictive intelligence, notifications, AI, privacy approval and performance testing are not completed. No production deployment. No live employee system changes.

Reference: https://learn.microsoft.com/en-us/troubleshoot/windows-server/performance/troubleshoot-unexpected-reboots-system-event-logs (successful update marker and restart event interpretation). Canonical requirement acceptance remains pending; partial lab contribution to reliability and change intelligence only.
