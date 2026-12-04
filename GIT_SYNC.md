# Nexvanta RAE repository workflow

This private repository is the canonical development repository. The initial import includes the S4.4 cumulative lab prototype at the root, engineering material under `engineering/`, and original released packages and historical specifications under `history/`. The canonical product specification is `docs/SOURCE_OF_TRUTH_v1.0-rc1.md`. This is a lab baseline, not a production release.

For every subsequent development milestone: fetch the current remote head; make scoped changes; run relevant tests; update the implementation ledger and release notes; commit and push without force; verify the remote commit. Never commit private keys, credentials, enrollment tokens, live device data, or runtime state. Keep lab tests, cross-compilation, actual Windows execution, and production validation separate. The repository workflow applies during active development; no unattended background development is implied.
