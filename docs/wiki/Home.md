# Needle-X Wiki

Needle-X helps AI agents read web content and find their way around pages. Its local runtime pairs compact source evidence with annotated page images and a structured map of links, buttons and inputs. The agent can choose one mapped control to click or fill, then inspect a fresh read and map.

## Start with the task

| Task | Entry point | Reference |
| --- | --- | --- |
| Read a selected source for an objective | `web_read` / `needlex read` | [Evidence packet](../agent-answer-packet.md) |
| See the page and locate its controls | `visual` on a read | [Visual evidence](./CLI.md#visual-evidence) |
| Click, fill or scroll one mapped step | `web_act` / `needlex act` | [Dialog sessions](./CLI.md#dialog-sessions-act-on-the-map) |
| Save original bytes and assets | `web_fetch` / `needlex fetch` | [Raw downloads](./CLI.md#raw-downloads) |
| Use an authenticated page | `needlex session login` and `--session` | [Navigation sessions](./CLI.md#authenticated-navigation-sessions) |

The host agent owns search, source selection, reasoning and each action decision. Needle-X supplies the text, visual evidence and mapped references for that workflow. Actions reopen the stored URL and rebuild the transient page state the map was captured in from the recorded journey, so multi-step dialogs carry forward across calls. [Current walkthrough and screenshot](../../README.md)

## Setup and contracts

1. [Install](./Install.md) and run `needlex doctor` to check readiness and the installed skill version.
2. Read the [agent skill](../../skills/needlex-web-retrieval/SKILL.md) for tool selection, stop conditions and reference links.
3. Consult the [MCP reference](./MCP-And-Tool-Calling.md) for the complete tool index, arguments and response boundaries.
4. Use the [CLI reference](./CLI.md) for commands, session setup, configuration and diagnostics.

## Evidence and evaluation

[Discovery Memory](./Discovery-Memory.md) · [Benchmarks](./Benchmarks.md) · [Public-web assessment](../popular-web-assessment.md)

## Product and architecture

[README](../../README.md) · [Product intent](../../idea.md) · [Runtime specification](../../spec.md) · [Architecture](../architecture.md) · [Operator guide](../operator-guide.md)
