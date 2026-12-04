# EOP S3.3 change intelligence lab — s3-lab.3

**Disposable local prototype; not approved for deployment.** Continues S3, preserves Source of Truth v1.0-rc1 unchanged. All S0–S3 exit gates remain open. This is a partial Windows change-correlation slice, not full root cause analysis.

## New in S3.3

- Admin-only `GET /lab/change/{id}` JSON and `GET /lab/change-report/{id}` HTML, with dashboard link. Existing authenticated snapshots are combined at report time; no new collection agent or ingestion endpoints.
- Update Event 19 is linked to later unexpected boot candidate observations and Application Error/Hang records within 24 hours. Report nearest prior marker(s), eligible candidate count and earlier matching application signatures. Boot observation time is not actual failure onset. No causal inference, update identity, driver inventory, hardware assessment, or confirmed root cause.
- Freshness, truncation, boot association ambiguity, device identity, matching source labels and cross-channel snapshot alignment checks. Synthetic and Windows sources are never mixed in cross-channel analysis. Missing evidence is not health. All windows are provisional.
- Run `python3 tools/smoke.py ./eop` for an end-to-end synthetic update fixture and restart persistence verification. See `docs/S3_3_IMPLEMENTATION_STATUS.md` for precise scope and limitations.

## Retained from S3.2

- Same combined Go executable; no extra permanent agent. One-shot `collect-application` uses fixed read-only Windows Application log query via the OS `wevtutil` executable. Selected provider/ID pairs: Application Error/1000, Windows Error Reporting/1001, Application Hang/1002. Query covers 48 hours, maximum 100 records, 15-second timeout, 1 MiB XML output cap. Windows execution is unverified.
- Selected Application log record IDs are separate from System log record IDs; they are not globally unique across channels or log resets. Separate lab endpoints and independent latest snapshots avoid mixing channels. System collector and S3 restart report remain available.
- For Application Error/1000, optional complete signature contains normalized lowercase ASCII `AppName`, `ModuleName` (each 1–80 characters, letters/digits/underscore/dot/hyphen, no `..` or path separators), and eight-digit hexadecimal `ExceptionCode`. Missing, duplicate, or invalid fields suppress the signature while retaining the event marker. No raw event message, path, user/computer name, process arguments, WER details or dump intentionally submitted. **Names themselves may be sensitive**, so production collection requires an approved allowlist/redaction/retention policy. This prototype is for synthetic data only until separately authorized.
- Count crash, hang and WER records separately. Group complete Event 1000 signatures over the 24 hours ending at collection time. Flag groups of two or more distinct record IDs only for fresh, non-truncated snapshots. No causal inference, no distinct crash count, no alert delivery. Missing data does not mean healthy. Signature groups are based on names and exception code, not verified file identity or binary version. A module can be a crash location rather than the cause.
- Added administrator-only JSON/HTML reports and dashboard link. Device mTLS identity/fingerprint checks and monotonic snapshot time checks preserved. Latest snapshots stored in temporary JSON, no historical persistence or guaranteed delivery. Source is client-reported, not attested.
- Hardened shared collector output cap: private buffer instead of embedding bytes.Buffer (which promotes ReadFrom); tested through io.Copy. Actual Windows subprocess limit not exercised.

## Reproduce in isolated Linux lab

Use a disposable local directory, unprivileged account, free loopback port. Review source. Go 1.23.2 was available, not an approved dependency release lock. Python 3 is used for fixture generation and smoke only.

```sh
go test -v -count=1 ./...
go test -race -count=1 ./...
go vet ./...
go build -o eop ./cmd/eop
python3 tools/smoke.py ./eop
```

Manual first terminal:

```sh
./eop init ./lab-server
./eop serve ./lab-server
```

Second terminal:

```sh
./eop enroll ./lab-server ./lab-agent
./eop heartbeat ./lab-agent
python3 tools/make_fixture.py ./synthetic-system.xml
./eop import-reliability-fixture ./lab-agent ./synthetic-system.xml
python3 tools/make_application_fixture.py ./synthetic-application.xml
./eop import-application-fixture ./lab-agent ./synthetic-application.xml
```

Dashboard: https://127.0.0.1:8443/ (trust generated lab CA in an isolated browser/profile only; do not disable TLS or install CA system-wide). Username `lab-admin`, password in `lab-server/admin-password` (keep private). Use Reliability report, Application report or Change report links. Stop processes and dispose of generated lab directories after use. One token enrolls one device; cert expires after 24h, no renewal. Do not expose to LAN/internet or deploy to employees.

Windows candidate build only:

```sh
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o eop-lab.exe ./cmd/eop
```

`collect-application AGENT` and `collect-reliability AGENT` are explicit one-shot commands requiring a pre-enrolled local lab and authorized event log access. Non-Windows collection fails closed. No service install or continuous scheduling. Native Windows runtime, query compatibility/encoding, access control and actual failure coverage must be validated separately before deployment. Do not induce failures on production devices.

## Separate lab API (not canonical OpenAPI)

- POST `/lab/agent/application`: same required envelope as System snapshot (`device_id`, `source`, `collected_at`, `events`, `truncated`), source `synthetic_fixture` or `windows_application_snapshot`. Events require `provider`, `event_id`, `record_id`, `at`. Optional `app`, `module`, `exception` must form complete valid signature on Event 1000 or be absent/empty; bugcheck not allowed. Record ID unique in snapshot. Strict JSON checks; 32 KiB HTTP cap. Snapshot timestamps within -10/+2 minutes of server time; selected events within -48 hours/+2 minutes of collection time. Replayed/equal snapshot returns 409. Same status codes as System ingestion. The System endpoint rejects nonempty application signature fields. 
- GET `/lab/application/{id}`: admin-only JSON. GET `/lab/application-report/{id}`: HTML. Root cause always unknown. Report freshness threshold 15 minutes. Repeated marker flag is not proof of distinct failures. No LLM.
- See `docs/S3_2_IMPLEMENTATION_STATUS.md`, `tests/`, previous historical README files and master spec. Canonical OpenAPI unchanged; lab-only paths not approved for production.

## Validation
43 named Go tests passed (36 prior + 7 additional); Linux race detector and vet passed; Windows amd64 cross-build passed. Loopback CLI smoke enrolled a device, ingested both synthetic snapshots including a successful update marker, retrieved all three reports, restarted server and reconstructed all three again. No Windows runtime or enterprise data used. See logs, not a claim of full acceptance.

References: Microsoft [application crash troubleshooting](https://learn.microsoft.com/en-us/troubleshoot/windows-server/performance/troubleshoot-application-service-crashing-behavior), [process crash and faulting modules](https://learn.microsoft.com/en-us/troubleshoot/developer/webapps/iis/site-behavior-performance/process-termination-crash), [Windows event forwarding example filters](https://learn.microsoft.com/en-us/windows/security/operating-system-security/device-management/use-windows-event-forwarding-to-assist-in-intrusion-detection), [wevtutil](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/wevtutil).
