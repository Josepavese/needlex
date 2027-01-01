---
name: needlex-web-retrieval
version: v0.1.74
description: Use Needle-X to read agent-selected URLs, inspect annotated page images and maps of links, buttons and inputs, and perform one explicit mapped click, type or scroll step whose transient page state is rebuilt from the session's journey. Trigger for compact source evidence, visual page orientation, locating controls, checking what a page actually paints, same-site exploration from a verified seed, or choosing between evidence reading, raw downloads and browser interaction.
---

# Needle-X Web Retrieval

## Purpose

Use Needle-X to read web sources and orient the host agent inside pages. A read can return compact source-backed text together with an annotated raster and a structured map of links, buttons and inputs. With an explore handle, the agent can choose one mapped control to click or fill, then inspect a fresh read and map. The host agent owns search, candidate selection, research breadth, synthesis and every action decision.

Needle-X must not impose or suggest a numeric candidate limit. If the agent chooses to analyze one URL or one hundred URLs, use Needle-X for every selected URL as allowed by the host's execution and concurrency controls.

A page title is optional. Use the source URL and proof references for attribution when the title is absent.

Use Needle-X first when the value is compact semantic evidence, proof-backed snippets, and low-token context for agent reasoning. Needle-X also reads public PDFs with embedded text and reports page-aware proof, coverage, limits and a full SHA-256 of the received bytes. It renders client-rendered pages and captures textual application data from fetch/XHR, SSE, and WebSocket payloads, so dynamic pages are in scope before any external escalation. The same render can also deliver a bounded raster of the page as `viewport`, `full`, or `region`, which answers "what does this page actually paint" without opening a second browser session. When the caller already owns the credentials, Needle-X can also acquire authenticated HTTP surfaces and inject session cookies into an isolated browser render. A rendered page that calls one exact sibling origin during load can opt that origin in with `render_cookie_origins` for cookies (CLI `--render-cookie-origin`) and/or `render_header_origins` for headers (CLI `--render-header-origin`); each origin needs a matching cookie or header rule in the session, wildcards are refused, and inline headers remain target-only. Use these only on rendered reads (`read`, `query`, `crawl`, `act`); HTTP-only `fetch` does not render and rejects them, and `render: off` makes them no-ops. Escalate when the task depends on unbounded image bytes, full-document completeness, or multi-step interaction that a single dialog step cannot carry.

## Reference Map

This skill is the operating summary for an agent. The canonical contracts live
in the repository and are linked here so an AI can consult them without
guessing:

1. [CLI reference](https://github.com/Josepavese/needlex/blob/main/docs/wiki/CLI.md)
2. [MCP tool reference](https://github.com/Josepavese/needlex/blob/main/docs/wiki/MCP-And-Tool-Calling.md)
3. [Discovery Memory](https://github.com/Josepavese/needlex/blob/main/docs/wiki/Discovery-Memory.md)
4. [Agent answer packet](https://github.com/Josepavese/needlex/blob/main/docs/agent-answer-packet.md)
5. [Fetch receipt schema](https://github.com/Josepavese/needlex/blob/main/schemas/needlex-fetch-receipt.v1.json)
6. [Install and doctor](https://github.com/Josepavese/needlex/blob/main/docs/wiki/Install.md)

The installed CLI is the final authority for flags and defaults: run
`needlex <command> --help`. When a boundary matters, read the linked wiki
contract instead of inferring behavior from an example. `needlex doctor`
reports whether the installed copy of this skill matches the running build.

## Policy Compatibility

Needle-X does not override higher-priority browsing, citation, copyright, official-source, legal, medical, financial, or freshness requirements. If policy or task risk requires current verification, official sources, or explicit citations, Needle-X is sufficient only when its output provides adequate source evidence for that requirement.

When the runtime is configured with `network.policy=public` (PAL config, or `NEEDLEX_NETWORK_POLICY=public`), Needle-X may acquire only publicly routable web destinations, including browser subresources and application data. Private, loopback, link-local and reserved destinations are denied with a recognizable egress error; do not retry the same URL through a less protected path. The default `any` policy preserves historical behavior for controlled environments.

## Decision Matrix

Use Needle-X when the task needs:

1. compact context from a known URL
2. proof-backed snippets and trace IDs
3. same-site exploration from a verified seed URL
4. lightweight extraction from text-heavy or documentation pages
5. reduced context before sending material to an LLM
6. consistent evidence packets across all URLs selected by the host agent
7. content that a page builds after load, up to the capture window and budget the runtime reports
8. public or caller-authorized authenticated HTTP pages and APIs, using a navigation session
9. public PDFs with embedded text when page-level evidence or a verifiable source hash is needed
10. a bounded raster of the page it just read, when a verdict depends on what is actually painted: above-the-fold state, chart shape, layout regressions, or a section that text extraction flattened

Do not rely on Needle-X alone when the task needs:

1. computed CSS values, exact coordinates, or rendered styling rules; capture shows the result, not the cascade
2. drag, hover-only menus, canvas or map input, or fully autonomous interaction; mapped click, type and scroll steps carry multi-level menus and multi-step widget flows across calls via journey rebuild, but nothing beyond those primitives
3. login-gated content without caller-provided credentials, paywalled state, cart/session state, or user-specific pages; when the caller owns a session, pass it explicitly instead of escalating
4. exact asset bytes when the runtime does not advertise `web_fetch`
5. legal/compliance-grade full-document review where omitted text is unacceptable
6. proof that a page is empty or missing when the result could be extraction loss
7. application data the page only requests after the capture window, or an unbounded stream still open when the render stopped

For those cases, keep the URL found by the host agent and escalate from Needle-X to a browser, direct download, raw HTTP fetch, OCR/PDF parser, or domain-specific extractor. PDFs with embedded text are already handled by `read`/`web_read`; escalate scanned or image-only PDFs to OCR because Needle-X does not perform OCR. For rule 7, check `signals.content_source`, `network_truncated`, and `render_degraded` first, and retry once with `render: "required"` before leaving Needle-X.

## Authenticated navigation

When the user has authorized access and credentials are available, use a
navigation session instead of escalating for login-gated HTTP content:

- `web_read`, `web_query`, `web_crawl`, `web_act` and `web_fetch` accept
  `session_path` to a session JSON file, plus inline `headers` and `cookies` for
  short-lived values.
- `needlex read`, `query`, `crawl`, `act` and `fetch` accept `--session`,
  `--header "Name: Value"` and `--cookie "name=value"`.
- URL `user:password@` is supported and is converted to Basic auth without being
  echoed in receipts or traces.
- A session may reference a Chromium `browser_profile`; its cookies are imported
  server-side and explicit session cookies override matching profile cookies.
  A guided `needlex session login` writes such a session without exposing the
  user's password to Needle-X. For a plain username/password form, automated
  login reads the username and password from the two lines of
  `--credentials-file PATH` and runs headless; add repeatable
  `--render-cookie-origin ORIGIN` to establish exact sibling cookies after
  login. MFA, passkey and captcha are explicit failures, so fall back to guided
  login once for those. Never put the password on the command line. If a
  successful headless login imports zero cookies, use a full Chrome executable
  with `--browser` or fall back to guided login.
- Header rules are scoped to one `scheme://host[:port]`; cookies are scoped by
  domain. Cross-origin redirects and assets do not receive another origin's
  credentials. The browser renderer applies the same request-header rules.

Never request, invent, log or persist credentials the user did not provide. Do
not use a session to bypass paywalls, CAPTCHA, 2FA, DRM or an authorization
boundary. A 401/403 from an authorized request is an HTTP failure, not a signal
to evade the control. Browser rendering applies per-origin request headers and cookies in an isolated
context. Browser custom CA/client certificates and non-cookie profile storage
are not part of this session version.

## Tool Choice

When the runtime advertises `web_fetch`, use it for exact HTTP response
bodies such as original HTML, CSS, JavaScript, or binary files. The tool
returns local file paths in a versioned receipt (`schema:
needlex.fetch.receipt.v1`) with a `sha256` of each saved file. For a page and
its directly linked stylesheets, scripts, images, fonts, media and other binary assets, set `assets: true` and add any
trusted CDN origins to `asset_origins`. Use `needlex fetch` from CLI when that
command is available.
When the artifact is a video or media file, pass `media_tracks: true`
(`--media-tracks`) to add a bounded metadata-only track summary tied to that
digest: `audio` is `present`, `absent` or `unknown`. Treat `unknown`,
`unsupported`, `invalid` or a digest mismatch as uninspected, never as
audio-free.

Prefer MCP tools when available. The server exposes eleven tools, grouped by
the job they do:

**Read and navigate**

1. `web_read`: read one known URL and return a compact proof-backed packet.
   Use it when the exact URL is known. Add `explore: true` to start a dialog
   session and receive an `explore` handle plus the current annotated map.
   HTML, text, JSON, XML and public PDFs with embedded text are supported.
   PDF reads add `document_extraction` (schema `needlex.document.read.v1`) with
   `raw_sha256`, `source_bytes`, page counts, coverage, truncation and limits;
   chunks carry `page_start`/`page_end` and proof spans carry `page`. Set
   `visual` to `viewport`, `full`, or `region` (with `visual_region` or
   `visual_selector`) to receive a raster from the same render plus a
   `visual_capture` manifest; add `visual_ready` (a CSS selector) when the page
   paints late, so the capture waits for that painted element and reports
   `visual_capture.readiness` instead of silently shooting a loading state.
   For responsive comparisons pin the layout with `viewport_width` /
   `viewport_height` (1-4096 CSS pixels, both together) and read the receipt's
   effective `viewport_width`/`viewport_height` to validate the comparison. The compact packet plus trace/proof/fingerprint
   paths is the default; set `include_diagnostics: true` only for the full
   document, Web IR, result pack, agent context and (for queries) plan.
2. `web_act`: perform exactly one dialog step on the map returned by
   `web_read` with `explore: true`. Pass `session_id`, `action` (`click` or
   `type`), and `ref` (`e12` or a phrase such as `bottone 1`); for `type` pass
   `text` and optional `submit: true`. The reply is a fresh read with an
   `action` receipt and a new map. Refs are renumbered, so use the new map for
   the next step. It is not an autonomous browser: it cannot drag, perform
   hover-only flows, or act on a control outside the current map.
3. `web_query`: route within a known site or documentation family only when a
   verified `seed_url` is supplied. Use `discovery_mode: "same_site_links"`;
   `"off"` is only for an already-verified canonical page. `"web_search"` is
   experimental explicit opt-in and must never be selected automatically.
   The compact default is the same as `web_read`; `include_diagnostics: true`
   adds `plan` and the full diagnostics.
4. `web_crawl`: traverse bounded same-domain links from a seed URL. Use it to
   map a small site area, not to answer one urgent question. Control it with
   `max_pages`, `max_depth` and `same_domain`; there is no implicit candidate
   count.
5. `web_fetch`: save the original HTTP response bytes, including binary files,
   to local paths with HTTP metadata and SHA-256. Use it when exact bytes or
   linked assets matter. Pass `urls` (2-8 independent URLs) for a bounded
   parallel batch: one result row per input URL in input order, each with its
   own outcome and artifact reference or stable error code, so failed items
   can be retried alone. Set `media_tracks: true` for a bounded metadata-only
   MP4 track summary tied to the artifact digest when audio presence matters.
   It does not render, so it does not accept
   `render_cookie_origins` or `render_header_origins`; use `web_read` for
   evidence and rendered access.

**Audit evidence**

6. `web_proof`: load saved proof records by exactly one of `trace_id`,
   `proof_id`, or `chunk_id`; the MCP handler rejects zero or multiple
   identifiers. Use it to verify the source span and recorded transformations
   behind an excerpt. It is not a fresh fetch and cannot make missing evidence
   appear.
7. `web_replay`: replay a stored `trace_id` and report deterministic stage
   completion. Use it to reproduce an audited run or diagnose which stage
   failed; it does not silently re-run live retrieval as a replacement for a
   failed read.
8. `web_diff`: compare two stored traces (`trace_a`, `trace_b`) and report
   changed stages. Use it when two runs disagree or a source changed between
   runs; inspect the changed stages and proofs before drawing a conclusion.

**Maintenance**

9. `web_prune`: operator maintenance. Prune local traces, proofs,
   fingerprints and genome files with `older_than_hours` or `all`, or target
   disposable PAL embedding cache files with `embedding_cache: true`. Use
   `dry_run: true` with `embedding_cache` to preview. This is destructive; do
   not call it during ordinary research. It does not touch the analytics
   database: that has its own retention command (`needlex analytics prune`,
   operator-only CLI).
10. `memory`: advanced Discovery Memory control. Actions are `stats`,
    `search`, `prune`, `export`, `import`, and `rebuild_index`; use `search`
    only for explicit local recall inspection and `rebuild_index` only after a
    semantic model or vector-space change. Normal retrieval already uses
    memory automatically.
11. `analytics`: advanced Analytics PAL control. Actions are `stats`,
    `recent_runs`, `value_report`, `hosts`, `providers`, `failures`, `daily`,
    and `export`. Use `value_report` for product value and the rollups for
    diagnostics or maintenance; ordinary reads already record analytics.

Do not call `web_prune`, `memory`, or `analytics` as part of a normal read
loop. They are explicit operator or audit surfaces. The linked MCP reference
documents the exact arguments, return shapes and CLI equivalents.

Use CLI fallback when MCP is unavailable:

```bash
needlex read https://example.com --json
needlex read https://example.com --json --visual full
needlex read https://example.com --explore --json --visual viewport
needlex act exp_261209120000abcd --click "bottone 1" --json
needlex act exp_261209120000abcd --type "campo 1" --text Milano --enter --json
needlex read https://example.com/pricing --json --visual-selector "#compare"
needlex read https://example.com/launch --json --visual viewport --visual-ready "#hero-content"
needlex read https://example.com --json --visual viewport --viewport-width 390 --viewport-height 844
needlex read https://example.com/sample.pdf --objective "Extract page evidence" --render off --json
needlex fetch https://example.com --assets --out-dir ./page-source
needlex query https://example.com --goal "pricing" --json
needlex crawl https://example.com --max-pages 10 --json
needlex proof trace_123 --json
needlex replay trace_123 --json
needlex diff trace_a trace_b --json
needlex prune --older-than-hours 24 --json
needlex memory stats --json
needlex analytics stats
needlex analytics prune --older-than-hours 720 --dry-run --json
```

Operator-only CLI surfaces are not part of the normal read loop: `session login`
(setup for authorized credentials), `config`, `logs`, `support bundle`,
`doctor`, `tool-catalog`, `prune`, `memory` and `analytics`. Use
`needlex doctor` to check installation, semantic readiness and installed-skill
drift; use the others only for explicit setup, diagnostics or maintenance.
Their exact contracts are in the [CLI reference](https://github.com/Josepavese/needlex/blob/main/docs/wiki/CLI.md).

## Examples

1. Multi-source research: use the host agent's search tool to obtain candidate URLs, then call `web_read` with the same objective for every URL the agent chooses to analyze. The agent decides the count and comparison strategy.
2. Known docs URL: use `web_read` on the official page, answer from cited chunks, and keep proof/trace IDs when the answer is implementation-sensitive.
3. Latest release/changelog: search with the host agent's current-information tool, then use `web_read` on every selected release or changelog URL before answering.
4. Same-site docs routing: use `web_query` with `seed_url` and `discovery_mode="same_site_links"` to find a specific concept inside a known documentation family.
5. Layout/table/assets needed: use Needle-X to compact the page first, then add `visual: "full"` or a `visual_selector` region when the answer depends on what the page paints; use `web_fetch` for original HTTP bytes when the task needs the source itself, and browser/OCR tooling for interaction or text that exists only inside an image.
6. PDF with embedded text: use `web_read` and answer from page-tagged chunks and proof spans. Check `document_extraction.truncated`/`coverage` before claiming full coverage. Do not pass `render: "required"` for a PDF; that strict mode returns `render_not_applicable`. For an image-only PDF, escalate to OCR tooling instead of retrying Needle-X.

## Query Strategy

Use `web_read` when the exact page URL is already known.

For research that starts from a natural-language question, use the host agent's own search tool first. Pass every URL the agent elects to analyze to a separate `web_read` call with the research objective. Run those calls concurrently when the host supports concurrency and the agent considers that appropriate.

Use `web_query` with `seed_url` and `discovery_mode="same_site_links"` when the target is likely inside the same site or documentation family.

Use `discovery_mode="off"` only for an exact canonical page that should be read directly. If that URL returns 404 or is not the intended page, use same-site routing from a valid seed or return to the host agent's search tool for a verified replacement URL.

Use `web_crawl` when the task is to map a small site area, not when the user needs one answer quickly.

Prefer specific semantic goals over search-term bags:

```text
Good: Find how clients pass credentials to agents during ACP session creation.
Weak: auth credentials token api key oauth login docs
```

## Reading Results

Browser-rendered reads use fresh isolated contexts, including when MCP reuses Chromium. Do not expect cookies or page storage to carry across tool calls.

Treat the compact result as the front door, not the whole truth. Check:

1. `selected_url` or `url`
2. `summary`
3. `chunks`
4. `proof_refs` or proof references inside chunks
5. `uncertainty`
6. `signals.content_source` when the page loads content dynamically
7. `trace_id` when debugging or auditing
8. `evidence` when present: limited extraction coverage
9. `document_extraction` when present: PDF page counts, coverage, truncation, limits and `raw_sha256`; chunks carry `page_start`/`page_end` and proof spans carry `page`

`signals.content_source` reports where the compiled content came from:

1. absent: the page was read without browser rendering
2. `dom`: the page was rendered and the content comes from the rendered DOM
3. `dom+network`: the page was rendered and application data captured from fetch, XHR, SSE, or WebSocket payloads also contributed content
4. `signals.network_truncated`: captured application data was cut by budget or a stream was still open, so more data exists upstream
5. `signals.render_degraded`: the browser path failed and only a DOM dump was available, so application data was not captured
6. `pdf_text`: the content came from a PDF's embedded text, not HTML or a rendered DOM

`evidence` appears only when the delivered chunks cannot stand in for the page body: `{"coverage":"title_only"|"thin"|"none","reason":"..."}`. It also raises `uncertainty.level`. Treat it as extraction insufficiency and escalate or read the source directly instead of answering from the title. `analytics.proof_backed` only says proof references exist; it is provenance, not answer adequacy.

`include_diagnostics` is a deliberate, expensive opt-in for audit or programmatic consumers. The default compact packet plus `trace_path`, `proof_path` and `fingerprint_path` is enough for ordinary answers.

If the answer depends on absent text, page structure, a table, a code block, or a binary asset that is not present in the compact context, assume possible extraction loss and escalate instead of guessing.

Anti-overclaim checklist:

1. selected URL is authoritative enough for the task
2. chunks or proof coverage contain the claim being made; `evidence` is absent or does not report insufficient coverage
3. uncertainty does not undermine the answer
4. missing tables, code, assets, or layout are not silently inferred
5. fallback or escalation is used when compact context is insufficient
6. `content_source` is checked before claiming a dynamic page has no more data

## Escalation Rules

Escalate beyond Needle-X when:

1. the user asks for computed CSS or exact pixel measurements; `visual` proves appearance, not the cascade
2. the page is heavily interactive or JavaScript-driven and Needle-X returns only shell text; mapped click, type and scroll steps with journey rebuild are available, but drag, hover-only controls and canvas input stay out of scope
3. the compact packet lacks the field, row, code block, or asset the user asked about
4. proof references are absent for a claim that needs verification
5. `uncertainty` is high or the extracted evidence does not support the task
6. a failed retrieval is a 404, block, timeout, or unsupported content type and another fetch method could reasonably recover
7. a PDF reports `document_no_text` and the task needs its image content; that is an OCR/escalation case, not a retry case
8. a PDF reports `document_encrypted`, `document_malformed`, `document_unsupported`, or `document_limit_exceeded`; retrying the same deterministic input is not useful, report the class or use an authorized alternative

Before leaving Needle-X for rule 2 or 3, retry the same URL once with `render: "required"`. That forces browser rendering with application-data capture and fails loudly when the rendered DOM cannot be obtained. Only escalate to an external browser path if the forced render still misses the data or reports `network_truncated` for the field you need. Never use `render: "required"` for a PDF: it returns `render_not_applicable`; use the PDF's `document_extraction` diagnostics and escalate to OCR only when the PDF has no embedded text.

When escalating, state why:

```text
Needle-X compacted the selected documentation page, but the requested data depends on rendered table structure. I will use a browser/raw DOM path for that part.
```

## Visual Evidence

`read` and `web_read` accept `visual` (`off`, `viewport`, `full`, `region`) and return a `visual_capture` manifest beside the compiled text. By default the image is annotated with an interactive map; `visual_annotate: "off"` (`--visual-annotate off`) returns a clean image and skips the map:

```json
{"visual_capture":{"mode":"full","capture":"beyond_viewport","path":".../full.png","format":"png","bytes":4821330,"width":1440,"height":18420,"page_height":18420,"complete":true,"lazy_triggered":true,"tiles":[{"path":".../tile-001.png","y":0,"height":1600}]}}
```

1. `viewport` captures the visible frame. `full` captures the whole page within `render.visual.max_pixels` and `render.visual.max_height`. `region` captures `visual_region` (`x,y,width,height` in page CSS pixels) or the box of `visual_selector`.
2. `viewport_width`/`viewport_height` (1-4096 CSS pixels, both together) pin the layout viewport before navigation, for mobile-versus-desktop comparisons on responsive pages: the breakpoint renders at the requested size instead of being cropped after layout, and the receipt's `viewport_width`/`viewport_height` report the effective viewport so the comparison can be validated. They require a capture mode. A dialog session retains the viewport of its creating read across `web_act` steps (override per step with the same arguments on `web_act`).
3. `visual_layout` (`--visual-layout`) adds the bounded layout projection to the receipt: the primary visible heading with its bounding box and computed font, the visible heading landmarks in page coordinates (a `display:none` responsive duplicate is not counted), the header/nav box, and the media state (`absent`/`hidden`/`visible` with dimensions, ready state, playback and an `occluded` hit-test that exposes a fixed consent panel over the hero). Use it when a comparison depends on typography or media state; `missing`/`truncated` say what sampling could not provide. It requires a capture mode.
   The same projection also reports `sections` in rendered order with vertical bounds and `assets` grouped by the browser-selected image/media URL, preserving repeated placements with `rect`, containing `section`/`section_ordinal`, `loaded`/`state` and `visible`/`clipped`. `sections_total`/`assets_total`/`asset_placements_total`, truncation flags and `limits` state the sample bounds; `visual_layout_limit` (`--visual-layout-limit`) bounds sections/media/assets, and `visual_layout_headings` (`--visual-layout-headings`, default 12, cap 500) bounds headings independently so lower-page heading geometry can be requested while `primary_heading` and truthful coverage metadata stay intact. For video, `media`/`media_items` add intrinsic dimensions when ready, computed `object_fit`/`object_position`, tri-state `clipping` (`clipped`/`unclipped`/`unknown`) and `visible_bounds` when measurable, so an oversized clipped element and an `object-fit: cover` crop stay distinguishable even when both play. Use it to compare responsive selected URLs and section/card geometry without fetching extra variants.
4. Asking for a raster forces a render: it is the same browser session, the same cookies, the same final URL, and the same egress policy as the text in the same packet. `visual` with `render: "off"` is rejected instead of silently returning nothing.
5. `complete: false` means coverage stopped short. `capped_by` says why (`max_height`, `max_pixels`, `capture_failed`) and `page_height` reports the full page height, so a partial capture is never mistaken for the whole page. `complete` is geometry only.
6. `visual_ready` (`--visual-ready`) is the opt-in paint-readiness gate for pages that paint late (a delayed video hero, a hydration layer, a spinner replaced by content): give the CSS selector of the element that names the painted state, and the capture waits until that selector matches a painted element before rasterizing. The wait is bounded by `visual_ready_timeout_ms` (`--visual-ready-timeout`, default `render.visual.ready_timeout_ms` = 10000 ms) and by the render deadline. When the deadline expires the frame is still returned, but `visual_capture.readiness` reports `satisfied: false` with `reason` (`deadline_expired`, `operation_deadline`, `evaluation_error`), `deadline_ms` and `waited_ms`, and the capture is marked `degraded` — treat such a frame as the loading state, not as the final page. A condition is meaningless without a capture mode and is rejected without one.
7. `degraded` with `degrade_reason` reports a downgraded artifact: `png_over_byte_budget` when the PNG exceeded `render.visual.max_bytes` and a JPEG replaced it, `full_capture_failed` when only a viewport frame could be produced, or a tile failure.
8. `tiles` are the readable artifact for a tall page. A multi-megapixel image is downscaled by vision consumers until body text stops being legible, so read `tile-001.png` and its siblings instead of the full raster when you need to read text. `downscaled: true` marks a tile wider than a vision consumer ingests without reduction.
9. `error` reports a capture that could not happen at all (no browser path, disabled by config, selector matched nothing, non-HTML surface). The text read still succeeds; do not invent an image when `error` is set.
10. Capture is read-only evidence. It never becomes ranking text, it is never OCR, and building a map triggers no clicks or typing; the only input dispatch is an explicit dialog step (`web_act` / `needlex act`), which runs before the response capture and is reported in `action`.
11. Artifacts live under the state root `visual/` directory and are pruned with `needlex prune`; `visual_capture.output` reports `caller_owned: false` and `persistent_copies: true`. Pass `visual_output_dir` (`--visual-output-dir`) to write beneath a caller-owned directory instead: the manifest then reports `caller_owned: true` and `persistent_copies: false`, all paths stay inside that directory, and the caller can retire the rasters without losing trace/proof/fingerprint metadata in the state root. In MCP responses the paths are absolute; open the listed file instead of re-capturing.
12. Two rendering facts are visible in the raster: `position:fixed`/`sticky` chrome is painted at its viewport offset, so a sticky header can appear once inside a `full` capture; and a `visual_selector` on a `display:contents` landmark resolves to the union of its painted descendants instead of failing with a zero box.

### Reading the interactive map

Every actionable control inside the capture is outlined on the image in its kind color, numbered, and summarized by a legend band below the page pixels. The packet carries the same map as text in `visual_capture.interactive`:

| Color | Kind | What the control is |
| --- | --- | --- |
| `#1E6FFF` | `link` | `a`/`area` with a real `href` |
| `#12A150` | `button` | `button`, submit/button/reset/image inputs, `summary`, `role=button, tab, menuitem, switch` |
| `#E0930B` | `input` | text inputs, `select`, `textarea`, `contenteditable`, `role=checkbox, radio, textbox, combobox` |
| `#A855F7` | `js` | a non-native control driven by a real click/pointer listener or a `javascript:` href; a `role=link` or `href="#"` control with no destination is reported as `js` |
| `#6B7280` | `disabled` | `disabled` attribute or `aria-disabled="true"` |

1. Orient before reading: use the map to find the navigation, the primary action and the form the objective needs, then read the compiled text for the content itself.
2. `total` counts every visible control on the page; `captured` counts the ones inside the capture (the element budget is spent on the captured window, not on the first controls in DOM order). `elements` is the first `render.visual.max_elements` of them, numbered `e1..eN` in reading order; `truncated: true` means the packet list was cut, while `interactive.path` (`interactive.json`) holds the whole capture up to `collection_limit` (2,000 controls), and its own `truncated` means that collection bound was hit.
3. `ref` names a control in this capture only. `key` is a short stable hash of the DOM path, so the same control keeps its key across captures: correlate with `key`, never assume `e7` means the same thing later.
4. `kind` is what the control is; `scripted: true` adds that it also runs JavaScript, backed by real listener evidence for non-native controls (not just an inline `onclick`). Inputs also carry `label`, `placeholder`, `required`, `filled` and `type`, and a filled input is tinted on the image. A `disabled` control is drawn and counted as `disabled`, so a dead action is never mistaken for an available one.
5. `rect` is in page CSS pixels and includes the scroll offset, so it stays meaningful for `viewport`, `full` and `region` captures. `body_height` is the page area and `height` includes the legend band; tiles cover only the page area.
6. The map itself is read-only: it never clicks, types or focuses while it is built. To act, start a dialog with `explore: true` and call `web_act` (or `needlex act`); only refs from the current map are accepted and you never supply a selector or JavaScript.
7. `interactive.error` means the DOM map could not be read and the image is unannotated; the capture and the text remain valid.
8. The map walks open shadow roots and same-origin iframes, so a component button or a field inside a frame appears with page-accurate coordinates. A closed shadow root or a cross-origin frame cannot be read from the page and is not listed.

### Acting on the map (dialog sessions)

When the shortest path to the content is the page's own control, use a dialog step instead of escalating:

1. `web_read` with `explore: true` (CLI `--explore`) returns `explore.id`, the session URL, `refs` and `steps`. The map in that response is the authorization for the step.
2. `web_act` (CLI `needlex act <id>`) performs exactly one step: `click` a mapped control, `type` into a mapped input, or `scroll` the viewport (`scroll_px`, CLI `--scroll PX`; it targets no control and maps what the scroll revealed). `ref` is `eN` or the phrase `<kind> <position>`: `link`/`collegamento`, `button`/`bottone`/`pulsante`, `input`/`campo`, `js`, `disabled`/`disabilitato`; position counts that kind in reading order, so `bottone 1` need not be `e1`.
3. `type` needs `text`; `submit: true` (CLI `--enter`) presses Enter in the same page state, which is how a search form is submitted. Typed text is retained only as journey state: a password field is never retained and its step is not replayed.
4. The reply carries `action` (`ref` resolved, `kind`, `name`, `matched_by`, `before_url`, `after_url`, `navigated`, `duration_ms`), `journey` (the state rebuild receipt) and a fresh read with a new map. Use the new refs for the next step; the old ones are stale.
5. Each call reopens the stored URL and first rebuilds the transient DOM state the map was captured in (open menus, toggles, typed fields, lazy-loaded content) by replaying the journey recorded after the last navigation, so multi-step dialogs without URL changes carry forward across calls - and across process restarts, since the journey lives in the session file. `journey.rebuilt` is `full` or `partial` with the reason; a replayed step landing on a different URL stops the rebuild (`journey_diverge`). A link inside a same-origin iframe navigates that frame, so `navigated` can stay false while the new map shows the new frame content.
6. Failures are explicit and never degrade into a static read: `explore_ref_unknown` (the ref is not in the current map, typically after the map was replaced), `action_ref_stale` (the element vanished from the page after the map), `action_target_changed` (control changed kind), `action_target_obscured` (covered at every sampled point), `action_target_disabled`, `action_target_not_editable`, plus session errors such as `explore_session_conflict`. If a step fails, re-read the page rather than guessing another ref.
7. The handle is safe to keep for the task: sessions are private files under the state root, expire after 7 days, keep a bounded journey journal (200 steps), and store no credentials. The page is fetched again with the caller's session on each step. `needlex journey <id>` (CLI) shows the recorded trace.
8. Do not script long autonomous sequences: verify the returned map or text between steps, and stop when the objective is met or the map no longer offers the control.

Use visual evidence to confirm a verdict, not to replace reading: the raster proves what the page shows, while chunks, proof spans and `signals` prove what the text says.

## Output Discipline

When answering from Needle-X:

1. cite the selected URL or source URL
2. mention uncertainty when relevant
3. preserve proof/trace IDs for audit-heavy tasks
4. do not claim full-page coverage unless the task verified full content separately
5. do not hide provider failures or extraction gaps

## Keeping This Skill Current

This skill ships with the Needle-X release and carries a `version:` marker in its frontmatter naming the release it documents.

An installed copy is a snapshot: host agents read it from disk and never refresh it on their own, so a copy installed at `vX.Y.Z` stays at `vX.Y.Z` even after the binary is upgraded. `needlex doctor` reports the installed copy against the running build and prints a refresh command when they differ.

If `needlex doctor` reports installed agent skill drift, refresh the copy before trusting this guidance: an older copy can describe tool behavior that no longer matches the running binary. The installer refreshes an existing copy automatically and keeps a backup of the previous one.

The installer prints the exact command for your host. For a Codex-style install layout it is:

```bash
python3 ~/.codex/skills/.system/skill-installer/scripts/install-skill-from-github.py --repo Josepavese/needlex --path skills/needlex-web-retrieval
```

Reinstalling that way requires removing or renaming the existing copy first, since the host installer refuses to overwrite; keep the old directory as a backup.

## Optional local decision observations

Ordinary reads and queries do not invoke Julia. To request an experimental,
source-scoped check, supply one factual `assertion` to `web_read`/`web_query`
(CLI: `--assertion`). Keep `objective`/`goal` focused on the evidence you need;
the assertion does not change retrieval or its objective.

With local observation configured, dense embeddings select one whole evidence
unit that fits the model budget, including its headings. `claim-support-v1`
returns `supported`, `contradicted` or `not_established` for that passage only.
The compact packet exposes `decision_observation` with the assertion, status,
verdict, evidence IDs, calibration and count of unassessed units. Other units
were not checked. A contradiction elsewhere may remain unexamined; a missing
fact in one passage is not proof that the full page lacks it.

Julia remains `unqualified_in_domain`. On the held-out qualification set it
never identified a supported claim; do not use it to certify truth, filter
content, skip rendering or change ranking. Probabilities are not verified
correctness or embedding similarity. Full distributions, model/revision,
selection similarity, cache status and latency remain in
`agent_context.decision_observation` and the trace.

`disabled`, `input_budget_exceeded`, `prompt_budget_exceeded`,
`insufficient_input`, `selection_unavailable` and `unavailable` mean no successful
check, not invalid or empty source content. Text is never cut to fit. Successful
answers are cached in memory for the current MCP service and model/specification;
configuration replacement invalidates that bounded cache. Ordinary retrieval,
Chromium contexts, proofs and captured application data retain their contracts.


### Experimental acquisition observation

Use `observe_acquisition: true` on `web_read`/`web_query` only when explicitly
studying acquisition decisions (CLI: `--observe-acquisition`). A read requires
an `objective`; a query uses its `goal`. Ordinary reads omit this option.

The local model inspects one selected whole passage from the original HTTP
surface and the permitted actions after operational retrieval has completed.
`acquisition_observation` reports a proposed route, the actual baseline route,
allowed actions, unassessed evidence count and `observation_only: true`.
The proposal does not execute, skip Chromium, stop retrieval or alter proofs.
Strict modes and remaining deadlines constrain the menu; a single permitted
route needs no inference. `render=required` reads the requested page in Chromium
even when it declares a machine-readable alternative.

Treat `unqualified_in_domain`, budget failures, abstentions and unassessed
passages explicitly. This diagnostic is not a completeness or truth verdict.
Browser trace `network_http_requests` counts HTTP(S) request events, separately
from captured application resources; it is not a wire-request total.
