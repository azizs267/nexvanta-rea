# Nexvanta RAE — repository workflow

This private repository is the intended canonical development repository. Initial import of the S4.4 cumulative lab prototype and engineering documents is in progress. This bootstrap commit is not a complete import or production release.

For subsequent development: fetch the current remote head, make scoped changes, run relevant tests, update the implementation ledger, commit and push without force, and verify the remote commit. Keep credentials, enrollment tokens, device data, private keys and runtime state out of Git. Mark lab tests, cross-compilation and actual Windows/production execution separately.
