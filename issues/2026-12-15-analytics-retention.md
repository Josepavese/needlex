# Analytics retention for long-lived state roots

Source: external integration report for Needle-X v0.1.65 on Linux (GitHub #7).

## Report

`needlex prune --older-than-hours` retires traces, proofs, fingerprints, genome
files and visual captures, but had no retention policy for the analytics
SQLite database. `--dry-run` applied only to the embedding cache. Per-worker
state roots therefore grew without a bounded analytics lifecycle.

## Resolution

`needlex analytics prune --older-than-hours N [--dry-run] [--vacuum] [--json]`
is the native, bounded retention policy for the analytics database.

1. runs completed before the cutoff are removed, together with their stage
   events; orphaned stage events are removed in the same transaction
2. `--dry-run` reports the removed and remaining counts without deleting
3. rows and disk are separate policies: the file shrinks only with `--vacuum`
4. `needlex prune` still does not touch the analytics database and says so

Non-goals: automatic or scheduled retention, an MCP action for the prune, and
retention for runtime logs and discovery memory, which keep their own
lifecycle. The cutoff comparison uses `julianday`, because RFC3339Nano strings
with variable fractional length do not order correctly as text.

Evidence: `internal/analytics/store_prune_test.go` (fresh runs kept, dry run
equals applied report, integrity check, vacuum, concurrent appends and reads
during a prune) and `TestRunnerAnalyticsPruneReportsBeforeApplying`.

Status: implemented on `main`; the installed channel picks it up with the next
release.

## Risk

`--vacuum` rewrites the database file and needs free space comparable to its
size; a concurrent writer is held by `busy_timeout` for the duration, so a
very large database can make a simultaneous append fail after five seconds.
