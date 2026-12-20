# Needle-X

[![Release](https://img.shields.io/github/v/release/Josepavese/needlex?display_name=tag)](https://github.com/Josepavese/needlex/releases/latest)
[![Build](https://github.com/Josepavese/needlex/actions/workflows/dist.yml/badge.svg)](https://github.com/Josepavese/needlex/actions/workflows/dist.yml)
[![Installer smoke tests](https://github.com/Josepavese/needlex/actions/workflows/installer-smoke.yml/badge.svg)](https://github.com/Josepavese/needlex/actions/workflows/installer-smoke.yml)

**Needle-X helps AI agents read the web and find their way around pages.** It pairs compact, source-backed text with annotated page images and a structured map of links, buttons and inputs. An agent can inspect the page, choose a mapped control, take one explicit action and read the result.

This local web harness runs through MCP or the CLI. The host agent owns search, reasoning and the choice of each next step. Needle-X supplies evidence, visual orientation and the controls that make that step possible.

![Needle-X workflow. Read a selected URL, inspect text and a visual control map, choose one mapped click, type or scroll action, then inspect the fresh page and map.](docs/assets/research-workflow.svg)

> [!NOTE]
> **Alpha.** CLI, MCP and output contracts are evolving. Pin a release for integrations that depend on a specific schema.

## See the page and its controls

A visual read returns an image of the rendered page, annotated with numbered controls. The same response includes a text map with names, kinds, input types and page coordinates. An agent can use either representation to locate a field, distinguish a button from a link and choose what to do next.

![Actual Needle-X annotated capture of Selenium's public web form. Inputs are amber, the Submit button is green, the return link is blue and the disabled field is gray. Numbered labels connect the image to the control map.](docs/assets/page-orientation.png)

*Captured with v0.1.66 on Selenium's public test form. The image is produced by Needle-X, including the boxes, numbered labels, input types and legend.* [Full-size image](docs/assets/page-orientation.png) · [Test page](https://www.selenium.dev/selenium/web/web-form.html)

| On the image | In the map | What the agent gets |
| --- | --- | --- |
| Blue outline | `link` | A destination and a reference to follow |
| Green outline | `button` | A named button or submit control |
| Amber outline | `input` | A field, its label, type and filled state |
| Violet outline | `js` | A control backed by a JavaScript click handler |
| Gray outline | `disabled` | A control marked unavailable |

The raster and text come from the same render, with the same session and final URL. For long pages, request `visual: "full"` and inspect the returned tiles. Use `region` or a CSS selector to focus a section. When the page paints late — a delayed video hero, a spinner replaced by content — `visual_ready` waits for the element that names the painted state and reports an explicit unready result if its deadline expires. [Visual evidence and map contract](docs/wiki/CLI.md#visual-evidence)

## Read, choose, act, inspect

Already [installed](#install)? Try this on the public test form.

```bash
needlex read https://www.selenium.dev/selenium/web/web-form.html \
  --objective "Identify the editable fields and the Submit button" \
  --visual viewport --explore --json > page.json
```

Open the image at `visual_capture.path` and inspect `visual_capture.interactive.elements`. The response also supplies `explore.id`. This example takes the reference for the field named **Text input** from that returned map, fills it and presses Enter in one call.

```bash
handle=$(jq -r '.explore.id' page.json)
field=$(jq -r '.visual_capture.interactive.elements[] |
  select(.kind == "input" and .name == "Text input") | .ref' page.json)

needlex act "$handle" --type "$field" --text "Needle-X" --enter --json
```

The test form returns **Received!**. The response records the action and returns fresh page evidence and a new map. A mapped button or link can also be clicked with `needlex act "$handle" --click "$ref" --json`.

Each action request performs one `click`, `type` or `scroll` step. A type step can include Enter to submit a form; a scroll step moves the viewport to reach feed content and targets no control. Each call reopens the stored URL and first rebuilds the transient page state the map was captured in by replaying the journey recorded since the last navigation (open menus, toggles, typed fields, lazy-loaded content), so multi-step dialogs carry forward across calls; the journey receipt reports what was rebuilt, what was skipped and why. Choose the next action from the latest map. [Dialog sessions and action limits](docs/wiki/CLI.md#dialog-sessions-act-on-the-map)

## Compile evidence for research

For research, give each selected source a concrete objective. Needle-X aligns content with that objective using multilingual dense embeddings and returns a compact packet of excerpts with source locations and proof references.

```bash
needlex read https://ts.sdk.modelcontextprotocol.io/v2/clients/calling \
  --objective "How does an MCP client discover and invoke tools?" --json
```

Read `chunks` alongside the summary. Each chunk can carry `source_url`, `source_selector` and `proof_ref`. Inspect the proof with `web_proof` or `needlex proof` to follow the recorded source span and transformations. Check excerpt coverage and `uncertainty` before citing.

For dynamic pages, Needle-X can capture textual application data from fetch/XHR, SSE and WebSockets. The packet reports `content_source`, `network_truncated` and `render_degraded` when rendering is involved. Visual captures report their own completeness and limits in `visual_capture`. Public PDFs with embedded text use local extraction with page references, coverage and a source SHA-256. [Packet contract](docs/agent-answer-packet.md) · [PDF reads](docs/wiki/CLI.md#pdf-document-reads)

## Connect your agent

Configure a local stdio MCP server with command `needlex` and argument `mcp`. In Codex, for example:

```bash
codex mcp add needlex -- needlex mcp
```

For open-web research, find URLs with the host agent's search tool and pass each selected URL to `web_read`. Add `visual: "viewport"` and `explore: true` when the task needs the page's appearance or controls. Use the returned handle and reference with `web_act`. The host agent decides research breadth and inspects the result between actions.

| Task | MCP | CLI |
| --- | --- | --- |
| Read evidence, capture the page and map its controls | `web_read` | `needlex read` |
| Click or fill one control from the current map | `web_act` | `needlex act` |
| Find the relevant page within a site from a verified seed | `web_query` | `needlex query` |
| Explore bounded links from a seed | `web_crawl` | `needlex crawl` |
| Save original HTTP bytes or linked assets | `web_fetch` | `needlex fetch` |
| Inspect a saved proof, trace or chunk | `web_proof` | `needlex proof` |
| Replay a stored trace deterministically | `web_replay` | `needlex replay` |
| Compare two stored traces | `web_diff` | `needlex diff` |
| Prune local artifacts or embedding cache | `web_prune` | `needlex prune` |
| Inspect or maintain Discovery Memory | `memory` | `needlex memory` |
| Diagnostics, value report and maintenance | `analytics` | `needlex analytics` |

The [agent skill](skills/needlex-web-retrieval/SKILL.md) explains tool selection, stop conditions and the reference map. `needlex doctor` reports whether the installed skill matches the running binary. [MCP tool reference](docs/wiki/MCP-And-Tool-Calling.md) · [CLI reference](docs/wiki/CLI.md)

## Sources, sessions and original files

- **Original bytes.** `web_fetch` and `needlex fetch` save HTML or binary responses. Optional linked-asset downloads include stylesheets, scripts, images, fonts and media. Both return a versioned receipt with paths, HTTP metadata and a SHA-256 for each file. [Raw download contract](docs/wiki/CLI.md#raw-downloads)
- **Authenticated pages.** Create a navigation session with `needlex session login`, then pass `--session` to reads and actions. Credentials and sibling origins follow explicit scope rules. Guided login supports providers that require human steps. [Session setup and boundaries](docs/wiki/CLI.md#authenticated-navigation-sessions)
- **Local state.** Proofs, traces, captures and reusable retrieval state live on the host. `config`, `logs`, `support bundle`, `doctor`, `memory` and `analytics` expose setup and diagnostics. [CLI reference](docs/wiki/CLI.md) · [Discovery Memory](docs/wiki/Discovery-Memory.md)
- **Network scope.** Shared hosts can opt into `network.policy: public` to restrict acquisition and browser requests to public destinations. [Network policy](docs/wiki/Install.md#network-policy)

## Install

Linux and macOS:

```bash
curl -fsSL https://raw.githubusercontent.com/Josepavese/needlex/main/install/install.sh | bash
```

Windows:

```powershell
irm https://raw.githubusercontent.com/Josepavese/needlex/main/install/install.ps1 | iex
```

The installer prepares the local embedding runtime and headless browser. Run `needlex doctor` to check readiness, and reconnect the MCP server after updating so the client discovers the current tools. [Installation and configuration](docs/wiki/Install.md)

## Evaluation

The October 2026 installed-MCP baseline on v0.1.43 returned nonempty packets with mapped proofs for **818 of 1,000 selected public URLs**. Of those, **762** had complete capture by the run's diagnostics. A separate 60-question panel measured retention of source markers. These measurements cover the retrieval path on that version. The visual map and dialog examples above were exercised separately on the public test form. [Public-web assessment](docs/popular-web-assessment.md) · [Benchmark protocols](benchmarks/README.md)

## License

Needle-X is released under the MIT License (see [LICENSE](LICENSE)); copyright (c) 2026 Josè Pavese. The declaration covers this repository and native release artifacts from **v0.1.47 onward**. Every native archive ships `LICENSE` and `THIRD_PARTY_NOTICES.txt` with the binary, and release builds reject an archive that is missing them. Earlier tags through v0.1.46 were published without license material and should not be redistributed.

The binary links third-party Go modules under MIT, BSD, Apache-2.0 and ISC-compatible terms; their notices are reproduced in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt). Redistributors must preserve both files and comply with the included terms. No trademark rights are granted. [Licensing and redistribution](docs/licensing.md)
