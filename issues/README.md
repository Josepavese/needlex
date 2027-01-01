# Issues

This folder tracks engineering issues and product-development project plans that are too large or strategic to live as transient benchmark artifacts.

Rules:
1. Keep plans implementation-oriented.
2. State non-goals and failure risks explicitly.
3. Preserve the Needle-X semantic-first, multilingual, embeddings-first, zero-literal philosophy.
4. Do not place generated benchmark JSON artifacts here.
5. Do not use provider-specific or site-specific recipes as product architecture.

Maintenance review: 2027-01-01, against v0.1.74. This index is the status
surface; the individual files retain their original plans and evidence.
Closed files are kept for provenance and must not be deleted merely because
they are old. The GitHub issue queue is a separate surface: #5 (visual
paint-readiness) was resolved in v0.1.67, #7 (analytics retention) was resolved in v0.1.69, and
the two Active entries below
remain parked by their own stated gates.

## Active

1. [Trace-driven semantic calibration](2026-05-04-03-trace-driven-semantic-calibration.md) — feature registry and static calibrator implemented; the trace-trained artifact remains pending (parked).
2. [Local HNSW vector index](2026-05-04-04-local-hnsw-vector-index.md) — exact vector-index PAL implemented; the HNSW backend remains intentionally unshipped pending portability and recall gates (parked).

## Closed

1. [Core embeddings runtime](2026-05-07-core-embeddings-runtime.md) — closed in v0.1.27; current CLI/MCP/install gates still exercise the embeddings-first contract.
2. [PAL embedding cache](2026-05-08-pal-embedding-cache.md) — closed; the current runtime includes the documented cache, eviction, observability, and prune paths.
3. [Entity-family graph memory](2026-05-04-02-entity-family-graph-memory.md) — closed in v0.1.52 with persistence, active recall, diagnostics, export, and import tests.
4. [Semantic quorum provider fusion](2026-05-04-05-semantic-quorum-provider-fusion.md) — closed in v0.1.52 with provider observation and semantic cluster quorum tests.
5. [Renderer network-aware application data](2026-06-04-renderer-network-aware-application-data.md) — implemented and smoke-tested; the delivery gaps found afterwards are tracked separately.
6. [Renderer network delivery](2026-09-17-renderer-network-delivery.md) — closed in v0.1.36; the residual risk about empty trace metadata is explicitly retained in the document.
7. [External-agent compact output and evidence coverage](2026-10-15-external-agent-compact-output-and-evidence-coverage.md) — closed in v0.1.46.
8. [Brevo CLI reference header-only read](2026-05-25-brevo-cli-reference-header-only-read.md) — closed as of the 2026-11-15 check against v0.1.52; the reader now returns the Markdown body instead of page chrome.
9. [Local late-interaction reranker](2026-05-04-01-local-late-interaction-reranker.md) — closed in v0.1.53; bounded reranker retained, model-backed late-interaction promotion declined because the +10 gate was not met.
10. [Brevo web_query selected unrelated MiniMax docs](2026-05-25-brevo-web-query-selected-minimax.md) — closed in v0.1.53; the unrelated-family regression is fixed, with seedless source precision retained as an experimental residual.
11. [Analytics retention for long-lived state roots](2026-12-15-analytics-retention.md) — closed in v0.1.69 with `needlex analytics prune`.
12. [PDF document reads](2026-11-16-pdf-document-read.md) — closed in v0.1.54; page-aware PDF text for `read`/`web_read`, raw SHA-256, versioned `document.read.v1` coverage/limits contract, distinct document failures, and static proof propagation. OCR remains out of scope.
13. [Rendered asset and section inventory](2026-12-30-rendered-asset-and-section-inventory.md) — closed in v0.1.72; bounded selected-asset groups and rendered section bounds in `visual_layout`, with explicit sample limits and clipping visibility.
14. [Media track summary](2026-12-30-media-track-summary.md) — closed in v0.1.72; opt-in metadata-only MP4 audio/video track summary tied to the download receipt digest.
15. [Caller-owned visual output](2026-12-30-caller-owned-visual-output.md) — closed in v0.1.72; confined caller-owned raster directory with explicit `output` ownership and no persistent copy.
16. [Heading geometry beyond the default 12](2026-12-31-heading-geometry-limit.md) — closed in v0.1.73; independent bounded heading limit with lower-page coverage and truthful truncation metadata.
17. [Effective video crop evidence](2027-01-01-video-effective-crop.md) — closed in v0.1.74; intrinsic dimensions, computed object fit/position, tri-state clipping and visible bounds for same-frame video evidence.

The two v0.1.52 closures retain their benchmark claim as release-level residual
evidence: the implementation is closed, but a future deterministic benchmark
regression reopens the issue.

## Historical / superseded

1. [Semantic Jump Development Plan](2026-05-04-semantic-jump-index.md) — historical plan; the five individual issues above are authoritative and this file is not an active work queue.
2. [v0.1.27 post-release performance baseline](2026-05-08-v0.1.27-post-release-performance-baseline.md) — historical measurement snapshot, not evidence for the current v0.1.52 release.
