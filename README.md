# Needle-X

[![Release](https://img.shields.io/github/v/release/Josepavese/needlex?display_name=tag)](https://github.com/Josepavese/needlex/releases/latest)
[![Build](https://github.com/Josepavese/needlex/actions/workflows/dist.yml/badge.svg)](https://github.com/Josepavese/needlex/actions/workflows/dist.yml)
[![Installer smoke tests](https://github.com/Josepavese/needlex/actions/workflows/installer-smoke.yml/badge.svg)](https://github.com/Josepavese/needlex/actions/workflows/installer-smoke.yml)

**Needle-X is the evidence layer in an agent’s web research workflow.** Give it a URL and a research objective. It returns a compact packet of relevant excerpts, source locations and proof references that the agent can inspect before citing.

The agent owns search, source selection and synthesis. Needle-X runs locally and does the reading through an MCP server or a CLI.

![Web research workflow. The host agent searches and selects URLs, Needle-X compiles each selected page against the objective, and the host agent compares evidence and follows its source and proof references.](docs/assets/research-workflow.svg)

> [!NOTE]
> **Alpha.** CLI, MCP and output contracts are evolving. Pin a release for integrations that depend on a specific schema.

## Start with one URL

Already [installed](#install)? Read a source with a concrete question.

```bash
needlex read https://ts.sdk.modelcontextprotocol.io/v2/clients/calling \
  --objective "How does an MCP client discover and invoke tools?" \
  --json > packet.json
```

![Historical Needle-X v0.1.45 terminal capture. An excerpt about paginated MCP tool lists is paired with the source Markdown URL, its selector and a proof reference.](docs/assets/cli-evidence.png)

*Historical capture from a live read with v0.1.45. The terminal shows one shortened excerpt and its source and proof fields. For this page, Needle-X used the source’s published Markdown representation.* [Full-size capture](docs/assets/cli-evidence.png) · [Source page](https://ts.sdk.modelcontextprotocol.io/v2/clients/calling)

## Use it from an agent

Configure a local stdio MCP server with command `needlex` and argument `mcp`. In Codex:

```bash
codex mcp add needlex -- needlex mcp
```

For open-web research, use the host agent’s search tool to find URLs. Give `web_read` each URL you choose to analyze and reuse the same objective across sources you plan to compare. The host agent decides how many URLs to inspect.

The MCP server exposes eleven tools. This is the complete task map; the
[MCP tool reference](docs/wiki/MCP-And-Tool-Calling.md) gives arguments,
return shapes and boundaries, and the [CLI reference](docs/wiki/CLI.md) gives
the matching command detail.

| Task | MCP | CLI |
| --- | --- | --- |
| Read one selected URL and extract evidence | `web_read` | `needlex read` |
| Act once on a map returned by `web_read` | `web_act` | `needlex act` |
| Find the relevant page within a site from a verified seed | `web_query` | `needlex query` |
| Explore bounded links from a seed | `web_crawl` | `needlex crawl` |
| Save original HTTP bytes or linked assets | `web_fetch` | `needlex fetch` |
| Inspect a saved proof, trace or chunk | `web_proof` | `needlex proof` |
| Replay a stored trace deterministically | `web_replay` | `needlex replay` |
| Compare two stored traces | `web_diff` | `needlex diff` |
| Prune local artifacts or embedding cache | `web_prune` | `needlex prune` |
| Inspect or maintain Discovery Memory | `memory` | `needlex memory` |
| Diagnostics, value report, maintenance | `analytics` | `needlex analytics` |
| Create an authenticated navigation session | — (CLI setup) | `needlex session login` |

The [agent skill](skills/needlex-web-retrieval/SKILL.md) is the operating guide
an AI should read first: it explains when to use each tool, when to stop, and
which wiki contract or schema to consult for the exact boundary. `needlex
doctor` reports whether the installed skill matches the running binary.

Operator and setup surfaces outside the research loop are `needlex session
login`, `config`, `logs`, `support bundle`, `doctor`, `prune`, `memory` and
`analytics`; the [CLI reference](docs/wiki/CLI.md) documents each one and the
[agent skill](skills/needlex-web-retrieval/SKILL.md) marks which ones must not
be called during ordinary retrieval.

## Read the packet

- **Evidence.** Read `chunks` alongside the summary. Each chunk can carry a `source_url`, `source_selector` and `proof_ref`. Pass the proof reference to `web_proof` or `needlex proof` to inspect the source span and its recorded transformations.
- **Coverage.** Use `uncertainty` and `signals` to decide whether the excerpts cover the question. Needle-X can render pages when needed and include textual payloads from fetch/XHR, SSE and WebSockets within a capture budget. `content_source` distinguishes rendered DOM from DOM plus captured network data. Check `network_truncated` and `render_degraded` before drawing conclusions from missing content. When the delivered chunks cannot stand in for the page body, the packet adds `evidence` (`coverage: title_only|thin|none`) and raises `uncertainty`; `analytics.proof_backed` is provenance, not answer adequacy.
- **Visual evidence.** Add `--visual viewport|full|region` to `needlex read`, or `visual` to `web_read`, to capture a raster of the page the text came from. The packet adds `visual_capture` with the file path, pixel size, page height, coverage (`complete`, `capped_by`), tiles for tall pages and any degradation. Capture uses the same browser session, cookies and egress policy as the text, so the image and the excerpts describe one render. The image is annotated by default: every control gets a box in its kind color (`link` blue, `button` green, `input` amber, `js` violet, `disabled` gray), a numbered ref and a legend, while `visual_capture.interactive` carries the same map as text with counts, names and page-coordinate rects. `--visual-annotate off` returns a clean image. It is evidence, not OCR: pixels never enter ranking. `--visual-region x,y,width,height` and `--visual-selector CSS` address a section; `--visual-tiles=false` skips tiling. Interaction is a bounded dialog, not automation: `--explore` stores the map and returns a handle, and `needlex act <handle> --click "bottone 1"` (or `--type "campo 2" --text ... --enter`, or MCP `web_act`) performs one mapped step and returns a fresh read with a new map. The map walks open shadow roots and same-origin iframes, marks real click listeners rather than trusting inline attributes, and tints filled inputs with their type. [Visual contract](docs/wiki/CLI.md#visual-evidence) · [Dialog contract](docs/wiki/CLI.md#dialog-sessions-act-on-the-map)
- **Documents.** Public PDFs with embedded text are read directly. Their packet adds `document_extraction` (`schema: needlex.document.read.v1`) with `raw_sha256`, byte count, page counts, coverage, truncation and limits; chunks carry page ranges and proof spans carry a page. The extraction is static and local: no OCR, no system `pdftotext`, and no browser launch for PDFs. `render=required` is not applicable to PDFs. Scanned/image-only documents report `document_no_text` and require separate OCR tooling. [PDF contract](docs/wiki/CLI.md#pdf-document-reads)
- **Audit.** Use `trace_id` from the CLI, or `trace_path`, `proof_path` and `fingerprint_path` from MCP, to inspect the recorded run. The compact packet is the default. `web_read`/`web_query` accept `include_diagnostics: true` when you need the full `document`, `document_extraction` for PDFs, `web_ir`, `result_pack`, `agent_context` and `plan`; CLI `--json-mode full` exposes the same detail.

Needle-X uses multilingual dense embeddings to align page content with the objective. The runtime stores proofs, traces and reusable retrieval state locally. [Packet contract](docs/agent-answer-packet.md) · [Discovery memory](docs/wiki/Discovery-Memory.md)

## Get the original bytes

Use `web_fetch` or `needlex fetch` when the task needs the original HTML or a binary file. With `--assets`, the CLI also saves directly linked stylesheets, scripts, images, fonts, media, icons, manifests and other binary assets from the page’s origin. Use `--asset-origin` to include a trusted CDN. The MCP equivalents are `assets` and `asset_origins`.

```bash
needlex fetch https://example.com/ --assets --out-dir ./page-source
```

Both interfaces return a versioned receipt (`schema: needlex.fetch.receipt.v1`) with file paths, HTTP metadata and `sha256` for every saved file. [Raw download reference](docs/wiki/CLI.md#raw-downloads) · [Receipt schema](schemas/needlex-fetch-receipt.v1.json)

For authenticated pages and private APIs, point `--session` or `NEEDLEX_SESSION` at a navigation-session file, or pass `--header`/`--cookie` for the target origin. `needlex session login --credentials-file PATH` performs a plain username/password login in headless Chromium, with the username and password on two lines of a private file and no password on the command line; add repeatable `--render-cookie-origin ORIGIN` to establish sibling cookies such as an authenticated API in the same session. MFA, passkey and captcha are deliberately not automated; the automated path reports them as explicit failures, so rerun guided login without `--credentials-file` for those challenges. Bearer/API-key headers, cookies and URL `user:password@` credentials are scoped to their authorized origin or domain and are removed on cross-origin redirects. If the page calls one exact sibling origin during load, add `--render-cookie-origin https://api.example.com` and/or `--render-header-origin https://api.example.com` (or `render_cookie_origins` / `render_header_origins` in the session file) to reuse that origin's cookies or existing header rules. These are separate per-origin opt-ins for rendered reads (`read`, `query`, `crawl`, `act`), not for HTTP-only `fetch`; inline `--header` remains target-only, so a sibling header must be defined in the session file. A custom proxy and TLS client settings apply to the whole acquisition operation, not only to the target origin. [Navigation sessions](docs/wiki/CLI.md#authenticated-navigation-sessions)

For a plain username/password provider, create the session once with a private
two-line credentials file, then reuse the session:

```bash
chmod 600 "$HOME/.config/needlex/login.txt"
printf '%s\n%s\n' "$LOGIN_USER" "$LOGIN_PASSWORD" > "$HOME/.config/needlex/login.txt"

needlex session login \
  --profile "$HOME/.local/share/needlex/browser-login" \
  --url "https://app.example.com/" \
  --session "$HOME/.config/needlex/app.json" \
  --credentials-file "$HOME/.config/needlex/login.txt" \
  --render-cookie-origin "https://api.example.com"

needlex read "https://app.example.com/dashboard" \
  --session "$HOME/.config/needlex/app.json" --render required --json
```

Guided login is the fallback for MFA, passkey, captcha or a non-standard form;
the automated path deliberately refuses those challenges instead of guessing.

## Shared and restricted environments

By default Needle-X keeps its historical network behavior (`network.policy: any`). On a shared or untrusted host, set the optional public-only policy to keep acquisition and browser traffic on publicly routable destinations:

```bash
NEEDLEX_NETWORK_POLICY=public needlex read https://example.com/ --objective "..."
```

The policy covers HTTP acquisition, downloads and linked assets, redirects, meta-refresh and the browser’s autonomous requests (subresources, fetch/XHR, SSE, WebSocket). DNS answers are all validated and the validated address is dialed, so a second resolution cannot rebind the connection. Private, loopback, link-local, CGNAT and reserved destinations are rejected with a recognizable `ErrEgressDenied` error and no less-protected fallback. Explicit technical endpoints such as the local embedding service are not reachable through the policy and stay outside it. Configure it as top-level `{"network":{"policy":"public"}}` in the PAL config, or with `NEEDLEX_NETWORK_POLICY`.

## Install

Install the user-local binary on Linux or macOS:

```bash
curl -fsSL https://raw.githubusercontent.com/Josepavese/needlex/main/install/install.sh | bash
```

On Windows:

```powershell
irm https://raw.githubusercontent.com/Josepavese/needlex/main/install/install.ps1 | iex
```

The installer sets up the local embedding runtime and headless browser. Run `needlex doctor` to check readiness. [Installation and configuration](docs/wiki/Install.md)

## Evaluation

The October 2026 installed-MCP baseline on v0.1.43 returned nonempty packets with mapped proofs for **818 of 1,000 selected public URLs**. Of those, **762** had complete capture by the run’s diagnostics. A separate 60-question panel measured retention of source markers. The report records the sample, failures and limits of each measurement. [Public-web assessment](docs/popular-web-assessment.md) · [Benchmark protocols and reproduction](benchmarks/README.md)

## License

Needle-X is released under the MIT License (see [LICENSE](LICENSE)); copyright (c) 2026 Josè Pavese. The declaration covers this repository and native release artifacts from **v0.1.47 onward**. Every native archive ships `LICENSE` and `THIRD_PARTY_NOTICES.txt` with the binary, and release builds reject an archive that is missing them. Earlier tags through v0.1.46 were published without license material and should not be redistributed.

The binary links third-party Go modules under MIT, BSD, Apache-2.0 and ISC-compatible terms; their notices are reproduced in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt). Redistributors must preserve both files and comply with the included terms. No trademark rights are granted. [Licensing and redistribution](docs/licensing.md)
