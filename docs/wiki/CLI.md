# CLI

The public command is:

```bash
needlex
```

## Documentation map

Use this page for command behavior and flags. The other agent-facing contracts
are:

1. [MCP tool reference](./MCP-And-Tool-Calling.md) for arguments and return shapes
2. [Agent skill](../../skills/needlex-web-retrieval/SKILL.md) for operating guidance
3. [Discovery Memory](./Discovery-Memory.md) for the local semantic substrate
4. [Agent answer packet](../agent-answer-packet.md) for the packet contract
5. [Install](./Install.md) for setup, state root and `doctor`

Run `needlex <command> --help` for the exact flags of the installed binary.

## Core Commands

1. `needlex read <url> --json`
2. `needlex query <seed-url> --goal "<goal>" --json`
3. `needlex crawl <seed-url> --json`
4. `needlex proof <trace-id|proof-id|chunk-id> --json`
5. `needlex replay <trace-id> --json`
6. `needlex diff <trace-a> <trace-b> --json`
7. `needlex memory stats|search|prune|export|import|rebuild-index`
8. `needlex analytics stats|recent|value-report|hosts|providers|failures|daily|export|prune`
9. `needlex config path|show|init|set`
10. `needlex logs path|stats|tail`
11. `needlex support bundle --out DIR`
12. `needlex doctor [--json]`
13. `needlex fetch <url> [--assets]`
14. `needlex session login --profile DIR --url URL --session PATH [--browser PATH] [--profile-name Default] [--credentials-file PATH] [--render-cookie-origin ORIGIN]...`
15. `needlex prune (--all | --older-than-hours N | --embedding-cache | --browser-payloads) [--dry-run]` — also removes visual capture artifacts under `<state>/visual`; `--browser-payloads` retires superseded render browser payload versions
16. `needlex mcp` / `needlex tool-catalog --provider openai|anthropic`
17. `needlex act <session-id> (--click REF | --type REF --text TEXT [--enter] | --scroll PX)`
18. `needlex journey <session-id> [--json]`
19. `needlex version`

## Minimal Examples

```bash
needlex read https://example.com --json
needlex read https://example.com --json --visual full
needlex read https://example.com --explore --json --visual viewport
needlex act exp_261209120000abcd --click "bottone 1" --json
needlex act exp_261209120000abcd --scroll 800 --json
needlex journey exp_261209120000abcd --json
needlex query https://example.com --goal "pricing" --json
needlex proof proof_1 --json
needlex analytics stats
needlex analytics value-report
needlex analytics failures
needlex analytics daily --limit 30
needlex config show
needlex logs stats
needlex support bundle --out /tmp/needlex-support
needlex doctor
```

For open-web research, obtain URLs with the host agent's search tool and run `needlex read` on every URL the agent selects. Needle-X does not impose a candidate limit.

Seedless query is experimental and requires explicit opt-in:

```bash
needlex query --goal "company profile" --discovery web_search --json
```

## PDF document reads

`read` extracts the embedded text of a public PDF instead of rejecting it as
unsupported content. The same path is available through MCP `web_read`; no
separate tool is required.

```bash
NEEDLEX_NETWORK_POLICY=public \
needlex read https://pdfobject.com/pdf/sample.pdf \
  --objective "Extract the title and first sentence from page one" \
  --render off --json
```

The compact JSON packet adds a page-aware `document_extraction` object before
`chunks`. Its stable schema is `needlex.document.read.v1`; the JSON Schema is
[needlex-document-read.v1.json](../../schemas/needlex-document-read.v1.json).

```json
{
  "document_extraction": {
    "schema": "needlex.document.read.v1",
    "format": "pdf",
    "raw_sha256": "229defbb0cee6f02673a5cde290d0673e75a0dc31cec43989c8ab2a4eca7e1bb",
    "source_bytes": 18810,
    "pages_total": 1,
    "pages_processed": 1,
    "pages_with_text": 1,
    "truncated": false,
    "coverage": "complete",
    "limits": {
      "max_bytes": 4000000,
      "max_pages": 100,
      "max_output_chars": 200000,
      "timeout_ms": 5000
    }
  }
}
```

`raw_sha256` is the full SHA-256 of the received PDF bytes, so a caller can
verify the source independently. `coverage` is `complete`, `partial` or `none`
when pages were skipped, text was truncated, or some pages failed. When pages
fail, `pages_failed[]` carries the `page`, stable error `code` and message.

Chunks add `page_start` and `page_end`; proof records add `source_span.page` and
use selectors of the form `/pdf/page[N]/block[M]`. The top-level `url` is the
final URL after redirects, and the proof references in the packet remain
verifiable with `needlex proof <proof-id> --json`.

The extraction is static, local and page-aware. It does not run JavaScript,
does not launch a browser for PDFs, does not call `pdftotext` or another system
helper, and does not perform OCR. Scanned/image-only PDFs therefore return
`document_no_text`; use separate OCR tooling for those files.

Limits are enforced before and during extraction. `max_bytes` follows
`runtime.max_bytes`; `max_pages`, `max_output_chars` and `timeout_ms` are the
`document` config values and default to `100`, `200000` and `5000`. A
truncated or partial extraction is reported in `document_extraction`, never
silently rounded up to complete.

Distinct failure classes are emitted for PDFs:

| Class | Meaning |
| --- | --- |
| `document_encrypted` | the PDF requires a password or unsupported encryption |
| `document_malformed` | the bytes are not a usable PDF structure |
| `document_no_text` | the PDF opened but contains no extractable text |
| `document_unsupported` | the PDF feature is outside the extractor's support |
| `document_limit_exceeded` | the byte, page, output or time budget was exceeded |
| `document_timeout` | extraction did not finish inside the deadline |
| `render_not_applicable` | `--render required` was requested for a PDF |

`render=off` and `render=auto` use the static document path. `render=required`
is strict and fails with `render_not_applicable` for PDFs because there is no
browser-rendered PDF surface. PDF acquisition uses the same
`NEEDLEX_NETWORK_POLICY` and privacy constraints as HTML acquisition; the
network policy is never relaxed for documents.

## Visual evidence

`read` can capture a raster of the page it just compiled. Capture uses the same
browser session as the text, so the image, the cookies and the final URL
describe one render.

```bash
needlex read https://example.com --json --visual viewport
needlex read https://example.com/docs --json --visual full
needlex read https://example.com/pricing --json --visual-region 0,0,1440,900
needlex read https://example.com/pricing --json --visual-selector "#compare"
needlex read https://example.com/launch --json --visual viewport --visual-ready "#hero-content"
needlex read https://example.com/launch --json --visual viewport --visual-layout --visual-layout-limit 8
needlex read https://example.com/guide --json --visual viewport --visual-layout --visual-layout-headings 24
needlex read https://example.com/launch --json --visual full --visual-output-dir ./renders
```

`--visual` accepts `viewport`, `full`, or `region`. `--visual-region` and
`--visual-selector` imply `--visual region`; supplying both a rectangle and a
selector is rejected. `--visual-tiles=false` disables tiling for a tall
capture.

`--visual-ready` is the opt-in paint-readiness gate: the capture waits until
the CSS selector matches a painted element (non-empty box, visible computed
style) before rasterizing. It exists for pages that paint late — a delayed
video hero, a hydration layer, a spinner replaced by content — where the
generic network settle ends before the content that matters appears. The wait
is bounded by `--visual-ready-timeout` (milliseconds, default
`render.visual.ready_timeout_ms`, 10000) and always by the remaining render
deadline; it never blocks unbounded. On expiry the frame is still returned,
explicitly unready. Both flags require a capture mode.

`--viewport-width` and `--viewport-height` (1-4096 CSS pixels, set together)
pin the layout viewport before navigation, so responsive breakpoints render
at the requested size instead of being cropped after the fact. They exist for
mobile-versus-desktop visual comparisons; a region rectangle cannot exercise
a breakpoint because it crops after layout. The manifest reports the
effective `viewport_width`/`viewport_height`, so a comparison can be
validated against what actually rendered. These flags require a capture mode.

`--visual-layout` adds the bounded layout projection to the receipt
(`layout`), sampled from the same rendered frame with one runtime evaluation —
no supplied JavaScript and no extra navigation. It reports the primary
visible heading with its bounding box and computed font (family, size,
weight, line height), the visible heading landmarks in page coordinates with
a total count and truncation flag (a responsive duplicate that is
`display: none` is not counted), the header/navigation box and position, and
the media state: `absent`, `hidden`, or `visible` with dimensions, ready
state, playback state and a center-point hit-test that exposes a fixed panel
covering the hero. Absent sections are named in `missing`; bounded lists
report truncation. It requires a capture mode and is independent of the
raster and the control map.

The compact packet adds a manifest beside the excerpts:

```json
{"visual_capture": {
  "mode": "full", "capture": "beyond_viewport",
  "path": "<state>/visual/20260104/20260104T101500-1f3c9a21/full.png",
  "format": "png", "bytes": 4821330, "width": 1440, "height": 18420,
  "page_width": 1440, "page_height": 18420, "complete": true,
  "lazy_triggered": true,
  "output": {"directory": "<state>/visual/20260104/20260104T101500-1f3c9a21",
    "caller_owned": false, "persistent_copies": true},
  "tiles": [{"path": "<state>/visual/.../tile-001.png", "y": 0, "height": 1600}]
}}
```

Read the manifest before trusting the image:

1. `complete: false` means coverage stopped short; `capped_by` names the binding limit (`max_height`, `max_pixels`, `capture_failed`) and `page_height` reports the real page height
2. `viewport_width`/`viewport_height` report the effective layout viewport the frame was rendered in, which is what validates a pinned responsive comparison (`--viewport-width`/`--viewport-height`)
3. `layout`, present only with `--visual-layout`, is the bounded layout projection: `primary_heading` (text, level, `rect`, `font`, `occluded`), `headings`/`headings_total`/`headings_truncated`, `header_nav` (box, `position`, `visible`), `media` (`state` `absent`/`hidden`/`visible` plus `tag`, `rect`, `ready_state`, `playback`, `muted`, `occluded`; for visible video also `intrinsic` width/height when metadata is ready, computed `object_fit`/`object_position`, `clipping` `clipped`/`unclipped`/`unknown`, and `visible_bounds` when the clipping intersection is measurable), `media_items` with the bounded same-frame media list (`media_total`/`media_truncated` report coverage; `media` remains the first item), `sections` in rendered order with `ordinal`, `label` and `rect` bounds, and `assets` grouped by the URL the browser selected at this viewport (`url`, `kind`, `url_truncated`, and `placements` with `rect`, `section`/`section_ordinal`, `loaded`/`state`, `visible`/`clipped`). Repeated selected URLs keep every placement; `sections_total`, `assets_total`, `asset_placements_total`, `sections_truncated`, `assets_truncated` and `limits` report the sample bounds. `--visual-layout-limit` / `render.visual.max_layout_samples` bounds sections, media and assets, while `--visual-layout-headings` / `render.visual.max_layout_headings` bounds the heading list independently: the default stays 12, and a higher value (up to 500) requests lower-page heading geometry while keeping `primary_heading`, `headings_total`/`headings_truncated` and `limits.headings` truthful. `missing`/`truncated` say what sampling could not provide
3b. `output` states where the artifacts were written and whether persistent copies were created: `caller_owned: false` with `persistent_copies: true` under the state `visual/` tree, or, with `--visual-output-dir DIR`, `caller_owned: true` with `persistent_copies: false` and every path inside `DIR`. A caller-owned capture keeps trace/proof/fingerprint reading metadata in the state root and lets the caller retire the raster tree independently
4. `degraded` with `degrade_reason` reports a downgraded artifact, such as `png_over_byte_budget` when the PNG exceeded `render.visual.max_bytes` and a JPEG replaced it
5. `readiness`, present only with `--visual-ready`, reports the bounded paint wait: `satisfied`, `reason` (`satisfied`, `deadline_expired`, `operation_deadline`, `evaluation_error`), `deadline_ms`, `waited_ms` and `matches`. `complete` describes capture geometry only, so this is the field that says whether the frame shows what the page finally painted; on expiry `degraded` is also set with `readiness: <reason>`
6. `error` reports a capture that could not happen at all, for example a non-HTML surface, a disabled policy, or a selector that matched nothing; the text read still succeeds
7. `tiles` are the readable artifact for a tall page: a multi-megapixel image is downscaled by vision consumers until body text stops being legible

### Interactive map

By default the capture is also an orientation map: every actionable control in
the captured area is outlined in its kind color and numbered, and a legend band
below the page pixels repeats the colors with their counts.

| Color | Kind | What the control is |
| --- | --- | --- |
| `#1E6FFF` | `link` | `a`/`area` with a real `href` |
| `#12A150` | `button` | `button`, submit/button/reset/image inputs, `summary`, `role=button, tab, menuitem, switch` |
| `#E0930B` | `input` | text inputs, `select`, `textarea`, `contenteditable`, `role=checkbox, radio, textbox, combobox` |
| `#A855F7` | `js` | a non-native control driven by a click handler or a `javascript:` href |
| `#6B7280` | `disabled` | `disabled` attribute or `aria-disabled="true"` |

`--visual-annotate off` keeps a clean image and skips the map. The same map is
text in the packet, so an agent that never reads pixels still gets it:

```json
{"visual_capture": {"annotated": true, "body_height": 18420,
 "interactive": {"total": 132, "captured": 36, "annotated": true,
  "counts": {"link": 120, "button": 8, "input": 4, "js": 2, "disabled": 1},
  "legend": [{"kind": "link", "color": "#1E6FFF", "label": "LINK"}, "..."],
  "elements": [{"ref": "e7", "key": "39daf69d", "kind": "button",
    "tag": "button", "name": "Open navigation.", "scripted": true,
    "rect": {"x": 724, "y": 8, "width": 40, "height": 40}}],
  "truncated": true, "max_elements": 30, "path": "<state>/visual/.../interactive.json"}}}
```

Read it as a map, not as an instruction:

1. `body_height` is the page area; `height` includes the legend band, and tiles cover only the page
2. `total` counts every visible control on the page; `captured` counts the ones inside the capture; `elements` carries the first `render.visual.max_elements` of them, numbered `e1..eN` in reading order
3. `ref` is valid for this capture only; `key` is a short stable hash of the DOM path, so two captures can be correlated
4. `scripted: true` marks a native control that also runs JavaScript; `kind` still describes what the control is
5. `disabled` controls are drawn and counted as `disabled`, never as their native kind
6. `counts` and the legend describe the captured controls, so with `truncated: true` they can exceed the boxes drawn: fewer boxes than controls, never a silent cut
7. `interactive.path` is `interactive.json`, which carries the whole capture (up to 2,000 controls, `collection_limit`); the packet carries only the bounded head, and `truncated` inside the sidecar means the 2,000-control collection bound was hit
8. a destinationless `role=link` or `href="#"` control is reported as `js`, not `link`, because clicking it cannot navigate
9. `scripted: true` is backed by real listener evidence for non-native controls: the renderer asks the debugger for click/pointer listeners, so `addEventListener` handlers are detected even without an inline attribute
10. inputs carry `label`, `placeholder`, `required`, `filled` and `type`; the image tints input boxes and prints the type on their right edge, so a filled search field and an empty one are distinguishable without opening the manifest
11. open shadow roots and same-origin iframes are walked: a component button and a field inside a frame appear in the same map with page-accurate coordinates

Capture never runs OCR, never enters ranking, and never clicks or types while it
builds the map. Only a bounded lazy-load scroll precedes a `full` capture.
Artifacts are pruned with `needlex prune`.

## Dialog sessions: act on the map

`--explore` turns one read into the first step of a dialog. It persists the
annotated map and returns an `explore` handle:

```bash
needlex read https://www.wikipedia.org --visual viewport --explore --json
```

```json
{"explore": {"id": "exp_261209120000abcd", "url": "https://www.wikipedia.org/",
  "refs": 12, "steps": 0, "created_at": "...", "updated_at": "..."}}
```

A responsive dialog keeps the CSS viewport it has been rendering in: the
session records the effective viewport of the creating read, every `act`
renders at that size, and `--viewport-width`/`--viewport-height` on `act`
pin a different bounded size for that step (which the session then retains).
A comparison started at 390 × 844 therefore stays at 390 × 844 across clicks.

The next call acts on one control from the current map and returns a fresh read
of the resulting page, with a new map, so each step's authorization is the map
the previous step returned:

```bash
needlex act exp_261209120000abcd --click e12 --json
needlex act exp_261209120000abcd --click "bottone 1" --json
needlex act exp_261209120000abcd --type "campo 1" --text Milano --enter --json
```

A ref is either the `eN` label printed on the map or the same phrase a person
uses: `<kind> <position>`, where kind is `link`/`collegamento`,
`button`/`bottone`/`pulsante`, `input`/`campo`, `js` or
`disabled`/`disabilitato`. Position counts controls of that kind in reading
order, so `bottone 1` need not be `e1`. The resolved ref is reported back as
`action.ref`.

The action happens inside the same render that produces the response: the
session URL is opened, the transient page state the map was captured in is
rebuilt from the recorded journey, the control is scrolled into view,
hit-tested, clicked or filled through trusted input events, and the resulting
page is captured and read. The response adds an `action` receipt and a
`journey` receipt (how much of that transient state was actually rebuilt):

```json
{"action": {"action": "click", "ref": "e12", "kind": "button", "name": "Search",
  "matched_by": "key", "before_url": "https://www.wikipedia.org/",
  "after_url": "https://en.wikipedia.org/wiki/Milano", "navigated": true,
  "duration_ms": 1626},
 "journey": {"rebuilt": "full", "replayed": 2, "skipped": 0}}
```

`navigated` compares the top-level URL before and after. A link inside a
same-origin iframe navigates that frame, so the top URL can stay unchanged while
the returned map shows the new frame content. `--type` fills the field and
`--enter` presses Enter in the same page state, which is what submits a search
form. `--scroll PX` moves the viewport by that many CSS pixels (positive scrolls
down), targets no control, and returns the map of what the scroll revealed -
the primitive for feeds and lazily loaded lists.

## The journey: traced and resumable

Every step is recorded in the session's journey, and every act rebuilds the
transient page state that journey describes before acting. Navigation is the
boundary: a step that navigates is a milestone, because a fresh load of its
landing URL reproduces that state; only the steps after the last milestone
(opened menus, toggles, typed fields, scroll-triggered content) are re-applied
on the next call. That is what keeps multi-level menus, client-side modals and
multi-step flows without URL changes addressable across calls, and it survives
process restarts: the journey lives in the session file, so `needlex act` on
the same handle resumes where the dialog was.

Inspect the trace with `needlex journey <session-id>` (or `--json` for the full
journal): one line per step, with the milestones that bound the state chain and
the steps a next act will rebuild.

Limits, stated rather than hidden:

1. every act reopens the stored URL and replays the journey chain after the last navigation to rebuild transient state; the `journey` receipt reports what was rebuilt, and a click that only mutates transient state still reports `navigated: false`
2. a journey step that no longer resolves on the fresh page is skipped with its reason and the rebuild continues (`journey.rebuilt: partial`); a replayed step that lands on a different URL than it did before stops the rebuild with `journey_diverge` instead of faking state the agent never saw
3. a `type` into a password field is recorded as a step but its text is not retained, so the rebuild reports it as `not_replayable` and partial instead of replaying without it
4. refs are valid only for the map that returned them; a ref the current map no longer contains fails with `explore_ref_unknown`, an element that vanished from the page after the map fails with `action_ref_stale`, and a control that changed kind fails with `action_target_changed` rather than clicking something else
5. an action is never degraded to a static DOM dump: if the CDP render fails, `act` fails and says why
6. only refs from the current map are accepted, only `click`, `type` and `scroll` are supported, and the caller never supplies a selector or JavaScript
7. a control the top document can hit-test fails with `action_target_obscured` when another element covers every sampled point, instead of clicking the overlay; a control inside a shadow root or a frame is clicked at its reported map geometry, because the top document cannot see through that boundary
8. session files live under `<state>/explore` with mode `0600`, expire after 7 days, and keep a bounded journey journal (200 steps); a journal that hit its bound reports `journey_truncated` and a partial rebuild instead of silently replaying less state, and `needlex prune` removes expired sessions early. Pass the same `--session`, headers or browser profile as `read` when the page needs the caller's credentials

Two rendering facts show up in the raster:

1. `position: fixed` and `sticky` chrome is painted at its viewport offset, so a sticky header can appear once inside a `full` capture
2. a `--visual-selector` on a `display: contents` landmark such as `<main>` resolves to the union of its painted descendants instead of failing on a zero box; a selector with several matches uses the first one that paints

## Audit and maintenance commands

These commands inspect or maintain local state. They are not part of an
ordinary read loop; use them only when the task explicitly needs audit,
reproduction, comparison, or maintenance. Their MCP equivalents are
`web_proof`, `web_replay`, `web_diff`, `web_prune`, `memory`, and `analytics`.
Each command's `--help` states whether it is audit-only or destructive.

### Inspect evidence

```bash
needlex proof trace_123 --json
needlex proof proof_123 --json
needlex proof chk_123 --json
```

`proof` resolves exactly one trace, proof or chunk identifier and prints the
saved source span and recorded transformations. It does not fetch the live page
again; a missing proof is an audit failure, not a reason to invent a citation.

```bash
needlex replay trace_123 --json
needlex diff trace_a trace_b --json
```

`replay` runs the stored deterministic stages for one trace and reports which
completed. `diff` compares two stored traces and reports changed stages. Use
them to reproduce or explain a result; if live retrieval failed, perform a new
`read`/`query` with the appropriate `--render` mode instead of treating replay
as recovery.

### Prune local state

```bash
needlex prune --older-than-hours 24 --json
needlex prune --all --json
needlex prune --embedding-cache --dry-run --json
```

`prune` removes traces, proofs, fingerprints and genome files selected by the
retention rule, and also removes visual capture artifacts under
`<state>/visual`. `--embedding-cache` targets the disposable PAL embedding
cache instead. Use `--dry-run` with the embedding-cache form to preview before
deleting. This is destructive: do not run it during ordinary research or to
make a failing read disappear.

### Discovery Memory and analytics

```bash
needlex memory stats --json
needlex memory search "pricing" --json
needlex memory export --out /tmp/needlex-memory
needlex memory import --in /tmp/needlex-memory
needlex memory rebuild-index --json
needlex analytics stats
needlex analytics value-report
needlex analytics recent --limit 10
needlex analytics failures --limit 20
needlex analytics export --out /tmp/needlex-analytics
needlex analytics prune --older-than-hours 720 --dry-run --json
needlex analytics prune --older-than-hours 720 --vacuum --json
```

`analytics prune` applies a bounded retention window to the analytics database
only (`<state>/analytics/analytics.db`); `needlex prune` never touches it. It
removes runs completed before the cutoff together with their stage events, and
reports removed and remaining counts. `--dry-run` reports those counts without
deleting anything. Removing rows does not shrink the file: pass `--vacuum` to
reclaim the space, which is slower and rewrites the database. Reads and writes
by running sessions stay available during the prune. Export first
(`analytics export`) if the expired history is still needed for reporting.

`memory` is the advanced local semantic-memory surface; normal reads and
queries already use it automatically. `analytics` is the local metrics surface;
`value-report` is user-facing, `stats` and `recent` are quick diagnostics, and
`hosts`, `providers`, `failures`, `daily` and `export` are maintainer rollups.
See [Discovery Memory](./Discovery-Memory.md) for the data model and retention
rules.

## Raw downloads

```bash
needlex fetch https://example.com --out-dir ./page-source
needlex fetch https://example.com --assets --asset-origin https://cdn.example.com
needlex fetch https://example.com/archive.zip --max-bytes 134217728
needlex fetch https://example.com/demo.mp4 --media-tracks
needlex fetch https://example.com/a.zip https://example.com/b.zip https://example.com/c.zip
```

`fetch` accepts an absolute HTTP(S) URL. Two to eight URLs run as one bounded
parallel batch: at most 4 transfers overlap, and the result is one row per
input URL in input order (`schema: needlex.fetch.batch.v1`), each with its own
`outcome` (`downloaded`/`failed`), artifact reference or stable error `code`,
so a caller retries exactly the failed items. Every item runs the
single-download contract — same network policy, timeout, cancellation,
per-item `--max-bytes` and per-item file cleanup — so the batch's total
resource budget is bounded by the item count and the concurrency ceiling. A
batch with any failed item exits 1 while still printing the full result;
batch items write per-item directories under the managed downloads directory,
so `--out-dir` and other per-request options need the single-URL form. With a navigation session it can use caller-provided headers, cookies, URL `user:password@` Basic auth, a custom proxy and TLS client settings. It saves
the final successful response body after HTTP redirects and returns JSON with
absolute local paths, requested and final URLs, HTTP status, MIME type,
content encoding, byte counts and the SHA-256 of every saved file. Binary
bodies work without an embedding runtime. The primary file is named
`body.html` for an HTML MIME type and `body` otherwise. HTTP transfer framing
is removed. The request asks for identity content encoding and any encoding
the server sends is preserved. `--config PATH` selects the JSON config that
supplies the network policy and other acquisition settings; without it the
default PAL config is used.

`--media-tracks` adds an optional, bounded, metadata-only `media_tracks` summary
to each saved artifact, tied to its receipt `sha256` (`artifact_sha256`). It
reports `state` (`analyzed`, `unsupported`, `invalid`, `digest_mismatch`) and
`audio` (`present`, `absent`, `unknown`), plus `video_tracks`/`audio_tracks`.
A malformed or truncated MP4 is reported as `audio: unknown`, never as
audio-free. Callers that omit the flag keep the existing receipt contract.

## Authenticated navigation sessions

`read`, `query`, `crawl`, `act` and `fetch` accept a caller-owned navigation session.
Persistent credentials belong in one JSON session file; one-off credentials can
be passed for the target origin with `--header` and `--cookie`.

```bash
export NEEDLEX_SESSION="$HOME/.config/needlex/session.json"
needlex read https://api.github.com/user --json
needlex fetch https://example.com/private/archive.zip --session ./session.json
needlex read https://github.com/settings/profile --render required \
  --header "Authorization: Bearer $GITHUB_TOKEN" --json
```

Example session file:

```json
{
  "headers": [
    {
      "origin": "https://api.github.com",
      "name": "Authorization",
      "value": "env:GITHUB_TOKEN"
    },
    {
      "origin": "https://api.example.com",
      "name": "X-API-Key",
      "value": "file:api-key.txt"
    }
  ],
  "cookies": [
    {
      "name": "sessionid",
      "value": "env:EXAMPLE_SESSION",
      "domain": ".example.com",
      "host_only": false,
      "path": "/",
      "secure": true,
      "http_only": true
    }
  ],
  "browser_profile": {
    "path": "/home/me/.config/google-chrome",
    "profile": "Default"
  },
  "render_cookie_origins": ["https://api.example.com"],
  "render_header_origins": ["https://api.example.com"],
  "proxy": "http://127.0.0.1:8080",
  "tls": {
    "ca_file": "/etc/needlex/private-ca.pem",
    "client_cert_file": "/etc/needlex/client.pem",
    "client_key_file": "/etc/needlex/client-key.pem",
    "insecure_skip_verify": false
  }
}
```

- `origin` is exactly `scheme://host[:port]`; a header is sent only to its
  authorized origin. A redirect or asset on another origin receives it only
  when that exact origin is separately declared in `render_header_origins` for
  a rendered page. The browser renderer applies target-origin rules by default
  and sibling rules only for declared origins. Inline CLI/MCP `headers` are
  target-origin; a sibling header must live in the session file.
- `value` may be a literal, `env:VARIABLE` or `file:PATH` (relative to the
  session file); use `literal:` when a literal starts with `env:` or `file:`.
- `--session` wins over `NEEDLEX_SESSION`, which wins over `session_file` in the
  PAL config. `--header NAME: VALUE` is scoped to the target origin; `--cookie
  NAME=VALUE` is host-only for the target host. A `cookies[]` entry defaults to
  host-only when its domain has no leading dot and to a domain cookie when it
  starts with `.`; `host_only` overrides that default explicitly. Both are
  intended for short-lived credentials.
- `user:password@` in the URL is converted to a Basic authorization rule for
  that origin and removed from receipts, traces and output.
- `--browser-profile DIR` imports cookies from a Chromium-family profile for
  this command. `--browser-profile-name` selects the profile inside a
  user-data directory (`Default` by default). The session-file form is
  `browser_profile` with `path` and optional `profile`. Imported cookies keep
  their Chrome host-only or domain scope; a host-only cookie is never sent to a
  subdomain. Profile cookies form the baseline identity; explicit `cookies`
  override a profile cookie with the same name, domain, path and host-only
  scope. Chrome host-only cookies stay host-only: they are not
  sent to subdomains. A profile with no readable cookies is rejected when no
  explicit cookie or header credential is present, instead of producing a
  session that silently cannot authenticate. Rendered pages seed only the
  cookies scoped to the target URL by default; cookies for unrelated
  subresources or cross-origin redirect targets are not injected. When a page
  calls one exact sibling origin during load, name it in
  `render_cookie_origins` (repeatable CLI flag `--render-cookie-origin`) to
  seed that origin's cookies too. Each origin must already have a matching
  cookie in the session; wildcards, paths and credentials are rejected. This
  is an explicit opt-in, not a global cookie export.

  Only rendered surfaces accept it: `read`, `query`, `crawl` and `act`.
  `fetch` is HTTP-only, does not render, and rejects a session that declares
  `render_cookie_origins` or `render_header_origins`; neither flag is
  registered on `fetch`. When a read explicitly uses `--render off`, the
  options have no effect because no sibling request can occur.

  Header rules use the same explicit-origin model. Target-origin headers are
  always applied; a header scoped to a sibling origin is ignored by the
  renderer unless that origin is named in `render_header_origins` (repeatable
  CLI flag `--render-header-origin`). The origin must already have a matching
  header rule in the session file, and wildcards or paths are rejected. This
  is separate from cookies: declaring an origin for headers does not seed its
  cookies, and vice versa.

  ```bash
  needlex read https://task.example.com/dashboard --render required \
    --session ./session.json \
    --render-cookie-origin https://api.example.com \
    --render-header-origin https://api.example.com --visual viewport
  ```
- `--proxy`/session `proxy` requires `network.policy=any`; under the public
  policy the proxy cannot be inspected and the command rejects the combination.
  The browser uses the proxy for autonomous traffic when it launches its
  session-scoped context; proxy URLs with embedded credentials are rejected for
  rendered navigation because Chromium does not apply them, while HTTP
  acquisition supports them.
- TLS custom roots and client certificates apply to HTTP acquisition. Relative
  `ca_file`, `client_cert_file` and `client_key_file` values resolve against the
  session file directory. `insecure_skip_verify` is also applied to the browser as an explicit
  certificate-error opt-in; the CLI shorthand is `--insecure`. Browser custom CA and client-certificate support is
  not provided by this version; those settings are rejected for rendered
  navigation instead of being silently ignored.

Credentials are resolved by the caller and are never echoed in receipts,
traces, proof records or logs. A failed HTTP authentication remains an
`http_status` fetch failure (`401`/`403`); invalid session configuration is
reported before the network request. Use a private (`0600`) session file and
prefer `env:` references so secrets do not enter shell history or the repo.

### Guided browser login

For sites whose session is created by an interactive login, use a dedicated
profile and let the user complete the login in a real browser window:

```bash
needlex session login \
  --profile "$HOME/.local/share/needlex/browser-login" \
  --url "https://github.com/login" \
  --session "$HOME/.config/needlex/github.json"
```

Needle-X launches a non-headless Chromium with that profile
(`--password-store=basic` so its Linux cookies remain importable), waits for the
user to close the browser, then writes a session containing only the profile
path. A browser that cannot be started fails the command; a normal user exit is
not treated as a login failure, but zero imported cookies still prevents a
useless session file.
It imports the profile cookies when the session is used; guided mode never reads
or writes the password. Use `--browser /path/to/chrome` when the configured
renderer is a headless shell. Existing session files are never overwritten,
and a profile already owned by a running browser (its `SingletonLock` exists)
is rejected instead of importing stale cookies.

### Automated username/password login

When the caller already owns the credentials and the provider uses a plain
username/password form, `--credentials-file` performs the login in a headless
Chromium instead of opening an interactive window:

```bash
chmod 600 "$HOME/.config/needlex/login.txt"
printf '%s\n%s\n' "$LOGIN_USER" "$LOGIN_PASSWORD" > "$HOME/.config/needlex/login.txt"

needlex session login \
  --profile "$HOME/.local/share/needlex/browser-login" \
  --url "https://app.example.com/" \
  --session "$HOME/.config/needlex/app.json" \
  --credentials-file "$HOME/.config/needlex/login.txt" \
  --render-cookie-origin "https://api.example.com"
```

The file must contain exactly two non-empty lines: the username on line 1 and
the password on line 2. Never pass the password as a command-line flag. The
command fills the first visible username/password form, submits it, waits for
the password step to disappear, and refuses to write a session when the login
is rejected, times out, or reaches an MFA, passkey or captcha step. Those
challenges are deliberately not automated; rerun guided login without
`--credentials-file` and complete them once. Credentials are read only into
process memory: they are not echoed, logged or written into the session file.
If the login succeeds but zero cookies are imported, the provider used
session-only cookies that the headless browser discarded; retry with a full
Chrome executable via `--browser`, or use guided login.

`--render-cookie-origin` is repeatable. After login, Needle-X visits each exact
origin once so its cookie is established in the same persistent profile, then
stores the origins as `render_cookie_origins` in the new session. This is how a
task host and an authenticated sibling API can share one command-created
session. Origins accept only `scheme://host[:port]` (no path, wildcard or
userinfo), are limited to 16, and require a matching imported cookie; the
session is not written otherwise. The options apply only with
`--credentials-file`.

Browser cookie import supports Chromium's plaintext cookies and the legacy
Linux `v10`/`v11` AES-CBC format (for example Chrome started with
`--password-store=basic`), including the SHA-256 host prefix used by Chrome
130+ cookie stores. Keychain, DPAPI, app-bound encryption and custom
keyring stores are reported as skipped cookies, not guessed. Only cookies are
imported: profile local storage, IndexedDB and service-worker state are not
copied; use `--render required` with a live login only when the site's session
cookie is sufficient.

`fetch --assets` follows linked stylesheets, scripts, images, fonts, media and
other binary assets from the final page origin and explicitly allowed origins.
The same session headers and cookies are applied to those asset requests.

Current boundary: browser custom CA/client certificates and importing
non-cookie browser storage remain out of scope; `fetch --render` is not a fetch
option (use `read --render required` for rendered access).

### Receipt contract v1

The JSON output is a stable adapter contract identified by
`"schema": "needlex.fetch.receipt.v1"`. The JSON Schema is
[needlex-fetch-receipt.v1.json](../../schemas/needlex-fetch-receipt.v1.json).
The top-level fields are `schema`, `directory`, `primary`, and optionally
`assets` and `skipped_asset_origins`. `primary` and every `assets[]` entry
carry `url` (requested), `final_url` (after redirects), `path`, `bytes`, HTTP
`status`, `sha256`, and `content_type`/`content_encoding` when present.

`sha256` is computed from the bytes actually saved, so an adapter can read the
file, hash it independently and compare. An adapter in any language can parse
the JSON, require the expected `schema`, verify the digest and adopt the file;
it does not need the Go implementation. A future receipt version changes the
`schema` value, so adapters can reject an unknown contract instead of
misreading it.

The default destination is a fresh directory under `NEEDLEX_HOME/downloads`.
`--out-dir` names a new directory under an existing parent. An existing path
is refused. Created directories are private (`0700`) and files are created
without overwrite (`0600`). The bytes are written to the caller's chosen
location, not into private retrieval state. Successful downloads belong to
the caller and stay on disk; a failed invocation removes only the files and
directory it created.

### Fetch errors

A failed fetch writes `fetch: code=<code> error=<message>` to stderr and exits
non-zero. The error message does not suggest an alternative path or a weaker
policy. Stable codes:

| Code | Meaning |
| --- | --- |
| `invalid_url` | not an absolute HTTP(S) URL, an asset URL or redirect contains credentials or leaves the allowed origins |
| `invalid_arguments` | invalid flag combination or `asset_origins` value |
| `network_denied` | the configured network policy rejected the URL, redirect, DNS answer or dial |
| `output_directory` | the destination exists or cannot be created |
| `max_bytes_exceeded` | the body and assets exceed the total byte budget |
| `http_status` | the server returned a non-2xx or partial response |
| `assets_unsupported` | `--assets` was used with a non-HTML response or an encoded HTML body |
| `cancelled` / `timeout` | the operation was cancelled or its deadline expired |
| `download_failed` | unclassified transport, storage or partial-bundle failure |

MCP `web_fetch` returns the same receipt under `structuredContent.download`
and embeds the same `code=...` in its error when the download fails.

With `--assets`, Needle-X scans the saved HTML for direct stylesheets, scripts, images, fonts, media, icons, manifests, preload links and related binary references. It resolves relative URLs using the final page URL and the first HTML base URL. Discovery is limited to those direct HTML links. The saved HTML and assets retain their original bytes. Link
scanning requires an HTML MIME type and identity content encoding.

Only the final page origin and origins supplied with `--asset-origin` are
requested for linked assets. Other origins appear in `skipped_asset_origins`.
The same origin restrictions apply to asset redirects. You can repeat
`--asset-origin` for additional trusted origins.

The entire operation has a one-minute deadline, a 64 MiB default byte budget
and a limit of 64 distinct asset references. `--max-bytes` overrides the total byte
budget for the body and assets together. A failed allowed asset, incomplete
HTTP response, cancellation or exceeded limit fails the download and removes
files written by that invocation.

## Config

Installed Needle-X uses one PAL-home SSOT config:

```bash
needlex config path
needlex config show
needlex config set semantic.provider_model nomic-embed-text:latest
needlex config set semantic.embedding_url http://127.0.0.1:11434/api/embed
```

Do not ask users or agents to export semantic env vars per command.
The installer wrapper sets `NEEDLEX_CONFIG` to the PAL config path.

## Output Rule

Default JSON is compact and AI-first:
1. less noise
2. proof-aware
3. diagnostics only when needed
4. `read` and `query` include a compact `analytics` footer so the value delivered by Needle-X is visible inline
5. `analytics stats` surfaces the fast headline view: runs, saved chars, estimated tokens, estimated cost

## Runtime Logs

Use `logs` when stderr gives a `diagnostic_id`:

```bash
needlex logs path
needlex logs stats
needlex logs tail --limit 20 --json
```

Runtime diagnostics live in the PAL state root at `<state-root>/logs/needlex.jsonl` and rotate automatically.

## Support Bundle

Use `support bundle` when a maintainer needs a portable diagnostic snapshot:

```bash
needlex support bundle --out /tmp/needlex-support
needlex support bundle --out /tmp/needlex-support --json
```

It exports doctor output, analytics JSON, log stats, log tail, and copied runtime log files.

## Doctor

Use `doctor` when install, MCP, analytics, or local state behavior looks inconsistent:

```bash
needlex doctor
needlex doctor --json
```

It reports:
1. installed version and executable path
2. `NEEDLEX_HOME` and effective state root
3. analytics and discovery database paths
4. local state subdirectories
5. runtime log path and event count
6. semantic endpoint/model/vector-space readiness
7. active MCP processes when detectable

## Next

1. [MCP And Tool Calling](./MCP-And-Tool-Calling.md)
2. [Discovery Memory](./Discovery-Memory.md)

## Full Reference

1. [Operator Guide](../operator-guide.md)
2. [Agent Answer Packet](../agent-answer-packet.md)
3. [Fetch Profiles](../fetch-profiles.md)
