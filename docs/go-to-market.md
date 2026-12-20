# Product presentation

Needle-X is a local web harness that helps AI agents read content, see pages and identify the controls for their next step. It brings compact source evidence, annotated page images and a structured control map into the same workflow.

## One-line description

Help your agent read the web, understand the page and choose its next control.

## Short presentation

Give Needle-X a URL and an objective. It returns relevant excerpts with source locations and proof references. Ask for visual evidence and it also renders the page, labels links, buttons and inputs, and returns their names, kinds and coordinates. With an explore handle, the agent can choose one mapped control to click or fill, then inspect fresh evidence and a new map.

The host agent owns search, reasoning and each action decision. Needle-X runs locally through MCP or the CLI, keeping the page's text, appearance and controls connected to the render that produced them.

## What to show first

1. A real annotated page with a visible input and button. Explain how each number corresponds to a reference in the returned map.
2. The same response's text evidence and source references. Explain how an agent checks a claim against the source.
3. One explicit action on a mapped control, followed by the returned page and refreshed map.

Use the [README demo](../README.md#read-choose-act-inspect) and its actual capture of Selenium's public test form. Keep the captured version and source beside the image.

## Three capabilities in one workflow

| Capability | Delivered to the agent | Useful when |
| --- | --- | --- |
| Read | Objective-aligned excerpts, source locations and proof references | Comparing and citing sources |
| Orient | Annotated viewport, full page or region, plus a structured control map | Finding a button, input, link or page section |
| Act | One explicit click, type or scroll request, an action record, a journey rebuild receipt and a fresh read | Following a link, submitting a search or form, or paging through a feed |

Raw downloads, page-aware PDF reads, authenticated sessions and local retrieval memory extend these paths. Their exact contracts belong in the [CLI](wiki/CLI.md) and [MCP references](wiki/MCP-And-Tool-Calling.md).

## Claims and boundaries

Describe the visible behavior directly. The image and excerpts come from the same render. The map names controls and supplies coordinates and references. Click and type are explicit caller choices, and each response gives the agent a new observation to assess.

Each action reopens the stored URL and rebuilds the transient page state the map was captured in from the recorded journey, so navigation, multi-level menus and multi-step flows carry forward across calls. A type step with Enter can submit in the same call, and a scroll step reaches feed content. The `journey` receipt says what was rebuilt and what was not. The [dialog contract](wiki/CLI.md#dialog-sessions-act-on-the-map) owns the detailed limits.

Visual capture and control mapping use rendered page structure and listener evidence. The host agent can inspect the image with its own visual capabilities. Text alignment uses dense embeddings, and the packet reports source coverage and capture degradation. Proof records establish provenance and recorded transformations. Answer adequacy still requires checking the delivered evidence.

## Evaluation in the presentation

Attach a version, date, sample and metric definition to every number. The October 2026 public-web baseline is retrieval evidence for installed v0.1.43. Control mapping, action success, visual coverage and retention of a task's answer need their own evaluation denominators. [Measured baseline and limits](popular-web-assessment.md) · [Reproduction](../benchmarks/README.md)

The README's public-form walkthrough demonstrates the read/map/action path on a named page. A successful demonstration establishes that case and supplies inspectable artifacts.

## Audience

- Agent builders combining research with navigation on public or authorized pages.
- Operators who need local artifacts, explicit session scope and inspectable actions.
- Teams using multilingual source evidence together with page appearance and controls.

[Current public presentation](../README.md) · [Product intent](../idea.md) · [Runtime specification](../spec.md)
