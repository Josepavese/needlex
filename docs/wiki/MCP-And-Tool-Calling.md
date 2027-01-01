# MCP And Tool Calling

Needle-X exposes:
1. `MCP` as the canonical interoperable runtime surface
2. provider JSON catalogs for direct tool/function calling

## MCP

Start the stdio server with:

```bash
needlex mcp
```

Transport compatibility:
1. accepts standard `Content-Length` framing
2. accepts raw newline-delimited JSON-RPC
3. replies in the same framing style used by the client

State and logging:
1. MCP uses `NEEDLEX_HOME` when set
2. installed MCP uses `NEEDLEX_CONFIG` from the wrapper to read the PAL SSOT config
3. otherwise it falls back to a stable absolute PAL-aware state root
4. diagnostics go to the shared PAL runtime log
5. inspect diagnostics with `needlex logs path` and `needlex logs tail`

Semantic prerequisite:
1. Semantic retrieval requires dense embeddings
2. default installed backend is local Ollama `embeddinggemma:latest`
3. change it with `needlex config set`, not per-tool MCP arguments

Current MCP tool set:

| Tool | Required input | What it does | CLI equivalent |
| --- | --- | --- | --- |
| `web_read` | `url` | Turn one URL into compact proof-backed context. `explore: true` starts a dialog and returns `explore.id`; `visual` adds a raster from the same render; PDFs add `document_extraction`; `include_diagnostics: true` opts into bulky detail. | `needlex read` |
| `web_act` | `session_id`, `action` | One mapped step on the current `explore` map - `click` a ref, `type` into one (`text` required, optional `submit: true`), or `scroll` the viewport (`scroll_px`) - after rebuilding the session's transient state from its journey; then a fresh read, the `journey` receipt and a new map. `ref` is required for click and type; optional `viewport_width`/`viewport_height` pin one step's CSS viewport (default: the session's retained viewport). | `needlex act` |
| `web_query` | `goal` | Goal-oriented routing from a verified `seed_url`; `same_site_links` is the normal mode, `off` is exact-page only, and `web_search` is experimental explicit opt-in. | `needlex query` |
| `web_crawl` | `seed_url` | Bounded link traversal from a seed with `max_pages`, `max_depth`, and `same_domain`. | `needlex crawl` |
| `web_fetch` | `url` or `urls` | Save original HTTP bytes and linked assets to local paths, with HTTP metadata and SHA-256. `urls` (2-8) runs a bounded parallel batch with one result row per input URL. It does not render. | `needlex fetch` |
| `web_proof` | one of `trace_id`, `proof_id`, `chunk_id` | Saved proof records: source span and recorded transformations behind an excerpt. Not a fresh fetch. | `needlex proof` |
| `web_replay` | `trace_id` | Deterministic replay of a stored trace with stage completion. It audits an existing run; it is not a live retrieval retry. | `needlex replay` |
| `web_diff` | `trace_a`, `trace_b` | Changed stages between two stored traces, for run-to-run comparison or source drift investigation. | `needlex diff` |
| `web_prune` | one of `all`, `older_than_hours`, `embedding_cache` | Destructive local maintenance: traces/proofs/fingerprints/genome files or disposable PAL embedding cache. `dry_run` previews embedding-cache deletion. | `needlex prune` |
| `memory` | `action` | Advanced Discovery Memory dispatcher: `stats`, `search`, `prune`, `export`, `import`, `rebuild_index`. Normal retrieval already uses memory. | `needlex memory` |
| `analytics` | `action` | Advanced Analytics dispatcher: `stats`, `recent_runs`, `value_report`, `hosts`, `providers`, `failures`, `daily`, `export`. | `needlex analytics` |

### Audit and evidence tools

`web_proof` is the evidence inspector: pass exactly one identifier (the MCP
handler rejects zero or multiple identifiers) and it
returns the saved proof records for that trace, proof, or chunk. Use it when a
claim needs its source span and transformations audited; it does not fetch the
page again or repair a missing proof.

`web_replay` is for reproducibility, not recovery. It replays a stored
`trace_id` and reports which deterministic stages completed; use `web_diff`
with two trace IDs to see which stages changed between runs. Neither tool
replaces a failed `web_read`: if the live page or budget failed, read it again
with the appropriate `render` mode.

### Maintenance tools

`web_prune` is destructive and operator-only. Supply exactly one of `all`,
`older_than_hours`, or `embedding_cache: true`; `dry_run: true` is valid with
the embedding-cache form. It can remove traces, proofs, fingerprints, genome
files or disposable PAL embedding cache files, so inspect the result and never
call it as part of ordinary research.

`memory` and `analytics` are advanced dispatchers. Use their `action` parameter
instead of exposing many separate MCP tools. Normal `web_read`, `web_query`,
and `web_crawl` calls already record analytics and use Discovery Memory; call
these only for explicit inspection, diagnostics, export/import, or maintenance.
Their action lists are below.

### Create a session before authenticated calls

MCP has no login tool. Create a navigation session with the CLI, then pass its
path as `session_path`; this keeps credentials out of tool arguments:

```bash
needlex session login --profile "$HOME/.local/share/needlex/browser-login" \
  --url "https://app.example.com/" --session "$HOME/.config/needlex/app.json"
```

For a plain username/password form, add
`--credentials-file "$HOME/.config/needlex/login.txt"` and optionally
`--render-cookie-origin https://api.example.com`. MFA, passkey and captcha are
explicit failures; fall back to guided login once. The
[CLI authenticated navigation section](./CLI.md#authenticated-navigation-sessions)
documents the file, browser, cookie and origin rules.

### Authenticated navigation

1. `web_read`, `web_query`, `web_crawl`, `web_act` and `web_fetch` accept `session_path`, pointing to a navigation-session JSON file.
2. They also accept inline `headers` (an object scoped to the target origin) and `cookies` (an array scoped to the target host) for short-lived caller credentials. Inline cookies are host-only unless `host_only: false` is set.
3. `browser_profile` accepts `{"path": "...", "profile": "Default"}` to import cookies from a local Chromium profile; `path` is required. Imported host-only cookies stay host-only. Imported cookies are the baseline identity and explicit `cookies` override matching profile cookies. `render_cookie_origins` is an array of exact origins whose cookies are also seeded into the rendered page for sibling-origin subresources. `render_header_origins` is the parallel opt-in for existing header rules scoped to those exact origins.
4. `proxy` and `insecure_tls` are available for explicit transport overrides; `session_path` also carries custom CA and client-certificate settings. Browser proxy URLs with embedded credentials are rejected because Chromium does not apply them.
5. Credentials are never echoed in compact packets, receipts or diagnostics. Cross-origin redirects and assets receive only rules scoped to their own origin; cookies remain domain- or host-scoped, and the browser renderer applies matching header rules through CDP interception. A rendered page seeds only cookies scoped to the requested URL by default, and applies only target-origin headers by default. For a page that calls one exact sibling origin during load, pass `render_cookie_origins` for its cookies and/or `render_header_origins` for its headers; each origin must already have a matching cookie or header rule in the session, and wildcards or paths are rejected. Inline `headers` are target-only; a sibling header must be defined in the session file. Only rendering tools accept these origins: `web_read`, `web_query`, `web_crawl` and `web_act`. `web_fetch` is HTTP-only and its schema omits both arguments. With `render: "off"` the options have no effect because no sibling request can occur.
6. A session file may carry `browser_profile` (a Chromium user-data or profile directory) to import cookies without copying their values into MCP arguments. Cookie values are resolved server-side and never returned.
7. The MCP server does not read a session from `NEEDLEX_SESSION` if it is running in a different environment; pass `session_path` explicitly or set the variable in the server environment.

Example arguments:

```json
{
  "url": "https://api.github.com/user",
  "headers": {"Authorization": "Bearer token-from-the-agent-host"},
  "cookies": [{"name": "sid", "value": "cookie-value"}]
}
```

`memory` and `analytics` are non-core advanced dispatchers.
Use their `action` parameter instead of exposing many separate MCP tools.

Memory actions:
1. `stats`
2. `search`
3. `prune`
4. `export`
5. `import`
6. `rebuild_index`

Use `force_embeddings=true` with `action="rebuild_index"` only for explicit
semantic memory maintenance after embedding model or vector-space changes.

Analytics actions:
1. `stats`
2. `recent_runs`
3. `value_report`
4. `hosts`
5. `providers`
6. `failures`
7. `daily`
8. `export`

Canonical query discovery values:
1. `same_site_links`
2. `web_search` (experimental explicit opt-in)
3. `off`

Agent note:
1. only the canonical values above are accepted
2. do not generate alias spellings such as `same-site` or `web-search`

Retrieval effort:
1. `retrieval_effort` is optional on `web_read` and `web_query`
2. valid values are `minimal`, `light`, `balanced`, `standard`, and `exhaustive`
3. default is `standard`
4. agents should omit it unless explicit semantic extraction or internal retrieval escalation control is needed
5. `retrieval_effort` is not a result count, page count, crawl depth, candidate limit, token budget, or timeout
6. `lane_max` is not part of the public agent-facing schema

Compact-first output rule:
1. `content.text` exposes the compact packet first
2. `structuredContent` is the same compact packet by default, plus only `trace_path`, `proof_path`, and `fingerprint_path`
3. full diagnostics are explicit opt-in: `include_diagnostics: true` on `web_read` or `web_query` adds a nested `diagnostics` object with `document`, `web_ir`, `result_pack`, `agent_context` (and `plan` for `web_query`); a `web_read` of a PDF also adds `document_extraction`; the default response never duplicates those payloads
4. `web_crawl` returns one compact crawl shape (`kind`, `summary`, `documents`, `stored_runs`) without a duplicate `compact` copy
5. agents should default to the compact packet before opening diagnostics
6. the `analytics` dispatcher follows the same compact-first rule: headline numbers first, richer rollups in structured payloads

Evidence coverage rule:
1. the compact packet adds `evidence` only when extraction is limited: `{"coverage":"title_only"|"thin"|"none","reason":"..."}`
2. `title_only` means the delivered chunks carry only page title or heading text; `thin` means the delivered body is shorter than a sentence or two; `none` means no usable body text
3. limited coverage also adds an uncertainty reason (`title_only_extraction`, `thin_extraction`, or `no_extraction`) and raises `uncertainty.level`
4. `analytics.proof_backed` means proof references exist for the delivered chunks; it is provenance, not answer adequacy
5. treat a present `evidence` field as a signal to read a broader source or request diagnostics, not as a normal packet annotation

PDF document rule:
1. `web_read` accepts public PDFs with embedded text; there is no separate document tool and no new MCP tool name
2. the compact packet carries `document_extraction` (`schema: "needlex.document.read.v1"`) with `raw_sha256`, `source_bytes`, `pages_total`, `pages_processed`, `pages_with_text`, `truncated`, `coverage`, `limits`, and `pages_failed[]` when applicable
3. compact chunks carry `page_start`/`page_end`; proof source spans carry `page` and use `/pdf/page[N]/block[M]` selectors; the top-level `url` is the final URL
4. `raw_sha256` is the full SHA-256 of the received PDF bytes; `limits` states the exact byte, page, output-character and timeout budgets that applied
5. extraction is static and page-aware: no JavaScript, no browser launch for PDFs, no system `pdftotext`, and no OCR; image-only PDFs return `document_no_text`
6. `render="required"` is strict and fails with `render_not_applicable` for PDFs; omit `render` or use `render="off"` for PDFs
7. PDFs use the same `NEEDLEX_NETWORK_POLICY` and privacy rules as HTML; the policy is never relaxed for document reads
8. distinct document failure classes are `document_encrypted`, `document_malformed`, `document_no_text`, `document_unsupported`, `document_limit_exceeded`, and `document_timeout`; do not retry a deterministic failure as if it were a transient network error
9. a truncated or partial extraction is reported through `truncated`/`coverage`/`pages_processed`; never infer completeness from a present text chunk alone
10. inspect full `document` and `document_extraction` only with `include_diagnostics: true`; the compact packet is the normal answer surface

Tool scope rule:
1. `web_extract` is intentionally not added yet
2. Needle-X should first get better through clearer schema, examples, and compact-first packets

Agent routing rule:
1. use `web_read` when the exact URL is known and page layout fidelity is not the goal
2. use the host agent's search tool to obtain candidate URLs, then call `web_read` for every URL the agent chooses to analyze
3. do not impose a candidate limit; breadth and concurrency belong to the host agent
4. use `web_query` with a verified `seed_url` for same-site routing
5. use `memory` with `action="search"` only for explicit local recall inspection
6. use `discovery_mode=off` only after the exact canonical page has already been verified
7. omit `seed_url` only for explicit experimental testing with `discovery_mode="web_search"`; this mode is never an automatic fallback

## Raw downloads

Call `web_fetch` when the user needs the original HTTP body, including a
binary file. It works independently of semantic retrieval.

```json
{"url":"https://example.com","assets":true,"asset_origins":["https://cdn.example.com"]}
```

Pass `urls` (2-8 independent absolute URLs, mutually exclusive with `url`) for
a bounded parallel batch: at most 4 transfers overlap and the reply under
`structuredContent.download_batch` (`"schema": "needlex.fetch.batch.v1"`)
carries one row per input URL in input order, each with its `outcome`
(`downloaded`/`failed`), artifact reference or stable error `code`, so a
caller retries exactly the failed items. Every item runs the single-download
contract — same network policy, timeout, cancellation, per-item `max_bytes`
and per-item file cleanup — so the batch's total resource budget is bounded
by the item count and the concurrency ceiling.

The tool saves files on the MCP host and returns their absolute paths under
`structuredContent.download` with HTTP metadata and a `sha256` digest. The
optional `media_tracks=true` adds a bounded metadata-only MP4 track summary
(`state`, `audio` `present`/`absent`/`unknown`, track counts) tied to that
digest; a malformed or truncated file is never reported as audio-free. The
download object is a versioned receipt identified by
`"schema": "needlex.fetch.receipt.v1"` (see
[needlex-fetch-receipt.v1.json](../../schemas/needlex-fetch-receipt.v1.json)).
Use a client with access to that host filesystem to open the files and verify
the digest. Successful downloads stay in a fresh directory under
`NEEDLEX_HOME/downloads`. Set `max_bytes` to override the total byte budget.
The [CLI raw download contract](./CLI.md#raw-downloads) describes asset
discovery, permissions, the complete receipt, stable error codes and origin
restrictions.

## Provider Catalogs

Export tool definitions directly from the binary:

```bash
needlex tool-catalog --provider openai
needlex tool-catalog --provider openai --strict
needlex tool-catalog --provider anthropic
```

## Render Mode And Content Provenance

`web_read`, `web_query`, and `web_crawl` accept a `render` argument with `auto`, `off`, or `required`.

1. `auto` reads declared agent-readable sources first, then renders when the static surface is thin, client-rendered, or does not cover the objective, capturing rendered DOM plus textual application data from fetch/XHR, SSE, and received WebSocket frames
2. `off` forbids browser rendering
3. `required` forces a browser read even for non-HTML content and fails if the rendered DOM cannot be obtained

Render waiting is adaptive: it may wait up to `render.timeout_ms` and never past the remaining operation deadline, and it stops as soon as the page and its streams go idle.

Read `signals` in the compact packet to know what was delivered:

1. `content_source` is `dom` when content comes from the rendered DOM, and `dom+network` when captured application data also contributed
2. `network_truncated` means more application data exists upstream than was captured
3. `render_degraded` means the browser path failed and application data was not observed

Before escalating to an external browser, retry the same URL once with `render: "required"`.

## Visual Evidence

`web_read` accepts `visual` with `off`, `viewport`, `full`, or `region`. The
compact packet then carries `visual_capture` next to the excerpts:

```json
{"visual_capture": {"mode": "region", "capture": "beyond_viewport",
 "path": "<state>/visual/20260104/20260104T101500-1f3c9a21/region.png",
 "format": "png", "width": 1440, "height": 900,
 "region": {"x": 0, "y": 1400, "width": 1440, "height": 900},
 "complete": true}}
```

1. `region` needs `visual_region` (`x,y,width,height` in page CSS pixels) or `visual_selector` (a CSS selector); either one implies `visual: "region"`
2. `visual` forces a render and is rejected with `render: "off"`, because a raster only exists after the page is painted
3. `complete: false` plus `capped_by` reports coverage cut by `render.visual.max_pixels` or `render.visual.max_height`; `page_height` reports the full page height
4. `visual_ready` is an opt-in paint-readiness gate: a CSS selector that must match at least one painted element (non-empty box, visible computed style) before the raster is taken, for pages that paint late (a delayed video hero, a hydration layer, a spinner replaced by content). The wait is bounded by `visual_ready_timeout_ms` (default `render.visual.ready_timeout_ms`, 10000) and by the render deadline; on expiry the frame is still returned but `visual_capture.readiness` reports `satisfied: false` with `reason` (`satisfied`, `deadline_expired`, `operation_deadline`, `evaluation_error`), `deadline_ms`, `waited_ms` and `matches`, and the capture is marked `degraded` with `readiness: <reason>`. `complete` stays a geometry field, so `readiness` is what says whether the frame shows what the page finally painted
5. `viewport_width`/`viewport_height` (1-4096 CSS pixels, both together) pin the layout viewport before navigation, so responsive breakpoints render at the requested size for mobile-versus-desktop comparisons; the receipt's `viewport_width`/`viewport_height` report the effective viewport that validated the comparison. They require a capture mode
6. `visual_layout: true` adds the bounded layout projection (`visual_capture.layout`) from the same frame: `primary_heading` with its box and computed font, visible heading landmarks with `headings_total`/`headings_truncated` (a `display:none` responsive duplicate is not counted), the `header_nav` box and position, `media` with an explicit state (`absent`/`hidden`/`visible` plus dimensions, `ready_state`, `playback`, `muted` and a center-point `occluded` hit-test) and for visible video `intrinsic` dimensions when ready, computed `object_fit`/`object_position`, tri-state `clipping` (`clipped`/`unclipped`/`unknown`) and measurable `visible_bounds`; `media_items`/`media_total`/`media_truncated` carry the bounded same-frame media list, `sections` in rendered order with vertical bounds, and `assets` grouped by the browser-selected image/media URL with every placement (`rect`, `section`/`section_ordinal`, `loaded`/`state`, `visible`/`clipped`). `sections_total`/`assets_total`/`asset_placements_total`, the truncated flags and `limits` report sample bounds; `visual_layout_limit` bounds sections/media/assets and `visual_layout_headings` bounds headings independently (default 12, cap 500). `missing`/`truncated` say what sampling could not provide. It requires a capture mode
6b. `visual_output_dir` writes the capture beneath a caller-owned directory and reports `visual_capture.output` (`caller_owned: true`, `persistent_copies: false`), leaving reading metadata in the state root; omitting it keeps the managed `visual/` tree with `persistent_copies: true`
7. `degraded`/`degrade_reason` reports a downgraded artifact, and `error` reports a capture that could not happen while the text read still succeeded
8. `tiles` are the readable artifact for a tall page
9. `visual_annotate` is `elements` (default) or `off`: `elements` draws a box in the kind color, a numbered ref and a legend band, while `off` returns a clean image and no map
10. the kinds are `link` (#1E6FFF), `button` (#12A150), `input` (#E0930B), `js` (#A855F7) and `disabled` (#6B7280); `js` is a non-native control driven by a real click/pointer listener or a `javascript:` href, and a `role=link` or `href="#"` control with no destination is reported as `js`
11. `visual_capture.interactive` carries the same map as text: `total`, `captured`, `counts`, `legend`, the first `render.visual.max_elements` `elements` (`ref`, `key`, `kind`, `tag`, `role`, `name`, `href`, `label`, `placeholder`, `required`, `filled`, `scripted`, `disabled`, `rect` in page coordinates) and `path` to the complete `interactive.json` (up to 2,000 controls, `collection_limit`; its own `truncated` reports that bound)
12. `ref` is valid for one capture; `key` is a stable hash of the DOM path for correlating captures; `body_height` is the page area while `height` includes the legend band
13. the map walks open shadow roots and same-origin iframes, and input boxes are tinted when filled with the input type printed at their right edge
14. capture is evidence only: no OCR, no ranking input, and no clicking or typing while the map is built

`web_read` with `explore: true` starts a dialog session instead of ending at
the map:

```json
{"explore": {"id": "exp_261209120000abcd", "url": "https://www.wikipedia.org/",
  "refs": 12, "steps": 0}}
```

Then `web_act` performs exactly one mapped step and returns a fresh read with a
new map:

```json
{"name": "web_act",
 "arguments": {"session_id": "exp_261209120000abcd", "action": "click", "ref": "bottone 1"}}
```

1. `ref` is the `eN` label or the phrase `<kind> <position>`: kind is `link`/`collegamento`, `button`/`bottone`/`pulsante`, `input`/`campo`, `js`, `disabled`/`disabilitato`, and position counts controls of that kind in reading order
2. the action runs inside the render that produces the response, after the journey rebuild below, so the reply carries `action` (`ref`, `kind`, `name`, `matched_by`, `before_url`, `after_url`, `navigated`, `duration_ms`), `journey` (the state rebuild receipt) and the next `visual_capture.interactive` map
3. `action: "type"` requires `text`; `submit: true` presses Enter in the same page state, which is how a search form is submitted; `action: "scroll"` requires `scroll_px`, moves the viewport by that many CSS pixels (positive scrolls down), targets no control, and maps what the scroll revealed
4. a ref the current map no longer contains fails with `explore_ref_unknown`, an element that vanished from the page with `action_ref_stale`, a changed control with `action_target_changed`, a covered control with `action_target_obscured`; the action never degrades into a static DOM dump
5. each call reopens the stored URL and first rebuilds the transient DOM state the map was captured in (open menus, toggles, typed fields, lazy-loaded content) by replaying the journey recorded after the last navigation; the `journey` receipt reports `rebuilt: full|partial` with what was skipped and why, a step whose text is not retained (a secret field) is not replayed and marks the rebuild partial, and a replayed step that lands on a different URL than before stops the rebuild with `journey_diverge` instead of faking state the agent never saw
6. a link inside a same-origin iframe navigates that frame, so `navigated` can stay false while the new map shows the frame's new content
7. session files live under the state root (`explore/`), are private to the user, expire after 7 days and keep a bounded journey journal (200 steps), inspected with `needlex journey <session-id>` or the full `web_act` diagnostics
8. a responsive dialog keeps the CSS viewport of its creating read (recorded from the effective viewport of the capture); `viewport_width`/`viewport_height` pin a different bounded size for one step, which the session then retains

## Mapping

1. `web_read` -> `needlex read`
2. `web_act` -> `needlex act`
3. `web_query` -> `needlex query`
4. `web_crawl` -> `needlex crawl`
5. `web_proof` -> `needlex proof`
6. `web_replay` -> `needlex replay`
7. `web_diff` -> `needlex diff`
8. `web_prune` -> `needlex prune`
9. `memory` with `action="stats"` -> `needlex memory stats`
10. `memory` with `action="search"` -> `needlex memory search`
11. `memory` with `action="prune"` -> `needlex memory prune`
12. `memory` with `action="export"` -> `needlex memory export`
13. `memory` with `action="import"` -> `needlex memory import`
14. `memory` with `action="rebuild_index"` -> `needlex memory rebuild-index`
15. `analytics` with `action="stats"` -> `needlex analytics stats`
16. `analytics` with `action="recent_runs"` -> `needlex analytics recent`
17. `analytics` with `action="value_report"` -> `needlex analytics value-report`
18. `analytics` with `action="hosts"` -> `needlex analytics hosts`
19. `analytics` with `action="providers"` -> `needlex analytics providers`
20. `analytics` with `action="failures"` -> `needlex analytics failures`
21. `analytics` with `action="daily"` -> `needlex analytics daily`
22. `analytics` with `action="export"` -> `needlex analytics export`
23. `web_fetch` -> `needlex fetch`

## Next

1. [CLI](./CLI.md)
2. [Agent skill](../../skills/needlex-web-retrieval/SKILL.md)
3. [Benchmarks](./Benchmarks.md)

## Full Reference

1. [README](../../README.md)
2. [Tool Calling](../tool-calling.md)
3. [Install](./Install.md)
