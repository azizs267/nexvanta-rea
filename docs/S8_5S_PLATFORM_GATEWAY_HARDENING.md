# S8.5s — Platform gateway resource bounds and certificate health (candidate)

Base S8.5r PR #19 head 16a0afe7d4b45362e24ec7a0ceece7c110f433c1; CI 47932102461 all three jobs and isolated restore passed; merge 1b9b108c6c95a9989c15a3bd35338288d797becb.

A fixed 32-slot listener semaphore bounds accepted TCP connections including pending TLS handshake and idle HTTP connections. Acquire before Accept, release exactly once on connection close or accept error; closing listener unblocks capacity wait. Saturation delays accepts, not a guarantee of client rejection or bounded OS backlog. This is per gateway, not fleet-wide rate limiting. Existing TLS and HTTP timeouts retained.

Health reports bounded aggregate accepted/active connection counts, accept capacity waits and HTTP 200/403/other response counts (saturating counters). No per-user/IP/certificate identifiers recorded by these counters, no HTTP response body logging added. Existing server logging unchanged. TLS handshake failures are not HTTP outcomes. Not a durable access audit or uptime probe. Health is an internal method, no new route or background scheduler.

Parse configured server chain and client trust anchors for validity intervals. Require parsed client CA certificates with valid basic constraints. Health reports earliest expiry and invalid-time/expiring/valid/unknown with provisional 30-day warning. Valid denotes certificate time range only, not a cryptographic or revocation guarantee. No operator certificate inventory (only pins), actual renewal, hot rotation or external alerts. Controlled replacement remains rotation strategy. Dedicated CA configuration still caller responsibility.

Tests cover loopback connection capacity and close, expiry boundaries, non-CA rejection, real HTTP outcome counters. Exact candidate CI pending, including cumulative race, Windows and PostgreSQL restore. Schema 18 unchanged; schema 19 independently blocked. No deployment, production NO-GO.
