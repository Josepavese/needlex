# Install

> [!WARNING]
> Needle-X is alpha software. The install flow, local state layout, CLI details, and output shape may still change.

## Current install path

Needle-X is installable today, but the honest current story is:
1. alpha
2. binary-first from GitHub Releases
3. wrapper-based local install

Installed command:
1. `needlex`

## Quick install

### Linux and macOS

```bash
curl -fsSL https://raw.githubusercontent.com/Josepavese/needlex/main/install/install.sh | bash
```

What it does:
1. downloads the latest release binary for your OS and architecture
2. installs a user-local wrapper command `needlex`
3. creates the local state root and subdirectories
4. creates the PAL SSOT config at `<state-root>/configs/needlex.json`
5. sets `NEEDLEX_HOME` and `NEEDLEX_CONFIG` inside the wrapper
6. installs or verifies local Ollama semantic prerequisites
7. pulls the default embedding model `embeddinggemma:latest`
8. installs or verifies a PAL-local headless render browser
9. enables render in the PAL SSOT config
10. updates PATH persistence for future shells or terminals
11. reconciles a previous install without duplicating PATH hooks
12. refreshes an already installed host agent skill with the copy from this repository
13. leaves unrelated commands untouched

Default paths:
1. binary wrapper: `~/.local/bin/needlex`
2. real binary: `~/.local/lib/needlex/needlex-real`
3. state root:
   Linux: `~/.local/share/needlex`
   macOS: `~/Library/Application Support/NeedleX`
4. runtime log: `<state-root>/logs/needlex.jsonl`
5. config: `<state-root>/configs/needlex.json`
6. render browser: `<state-root>/browsers/`

Diagnostic export:

```bash
needlex support bundle --out /tmp/needlex-support
```

Linux note:
1. the installer prefers `~/.local/share/needlex`
2. if `XDG_DATA_HOME` comes from a Snap-scoped shell such as VS Code Snap, the installer ignores that Snap path and keeps using the user-local default

### Windows

```powershell
irm https://raw.githubusercontent.com/Josepavese/needlex/main/install/install.ps1 | iex
```

Default paths:
1. binary wrapper: `%LOCALAPPDATA%\NeedleX\bin\needlex.cmd`
2. real binary: `%LOCALAPPDATA%\NeedleX\bin\needlex-real.exe`
3. state root: `%LOCALAPPDATA%\NeedleX`
4. config: `%LOCALAPPDATA%\NeedleX\configs\needlex.json`

## MCP clients

Configure clients to launch the installed `needlex` wrapper with the single
argument `mcp`. Use the absolute wrapper path reported by `command -v needlex`
on Linux/macOS, or `Get-Command needlex` on Windows. The wrapper supplies the
installed state root and SSOT config. A binary left in an old checkout can run
an older protocol implementation even after the installed command is upgraded.

For [OpenCode 2](https://dev.opencode.ai/v2/docs/mcp-servers/), merge this entry
into `~/.config/opencode/opencode.json`, replacing the placeholder with that
absolute wrapper path:

```json
{
  "mcp": {
    "servers": {
      "needlex": {
        "type": "local",
        "command": ["/absolute/path/to/needlex", "mcp"]
      }
    }
  }
}
```

After changing a running OpenCode installation, reload configuration and check
the connection:

```bash
opencode reload
opencode mcp list
```

If startup reports `Request timed out`, run the configured executable's
`version` and `mcp --help` commands, rather than checking a different binary
from your shell. Current Needle-X accepts newline-delimited JSON-RPC over
stdio and also supports Content-Length framing. Old binaries that only accept
Content-Length can wait indefinitely when a client sends JSON on separate
lines. Use `opencode debug config` to check for a higher-precedence command
override before changing transport timeouts.

## Semantic Prerequisites

Needle-X is embeddings-first and has no production mode without dense embeddings.

Default installed semantic backend:
1. runtime: local Ollama
2. endpoint: `http://127.0.0.1:11434/api/embed`
3. embedding model: `embeddinggemma:latest`
4. vector space: `ollama-embeddinggemma-v1`

The installer attempts to prepare these prerequisites:
1. Linux: installs Ollama through the official install script when `ollama` is missing
2. macOS: uses Homebrew when available; otherwise it stops with the official Ollama download URL
3. Windows: uses `winget install Ollama.Ollama` when available; otherwise it falls back to the official Ollama PowerShell installer
4. all platforms: starts the local Ollama API when needed, pulls the embedding model, and probes `/api/embed`

Skip only for controlled CI or packaging tests:

```bash
NEEDLEX_INSTALL_SKIP_SEMANTIC_PREREQS=1 bash install/install.sh
```

Change semantic config through the PAL SSOT file, not per-command env:

```bash
needlex config path
needlex config show
needlex config set semantic.provider_model nomic-embed-text:latest
needlex doctor
```

## Render Prerequisites

Needle-X prepares JavaScript rendering during installation because render is a required escalation path for client-rendered sites and future discovery quality.

Default installed render backend:
1. provider: `exec-dump-dom`
2. browser payload: Chrome for Testing `chrome-headless-shell` on supported platforms
3. Linux ARM64 payload: Playwright Chromium headless shell under the PAL browser directory
4. config fields: `render.enabled=true` and `render.browser_path=<PAL browser executable>`
5. network-aware CDP capture defaults: `render.network_max_bytes=64000000`, `render.network_resource_max_bytes=64000000`, `render.network_max_resources=32`, `render.network_max_messages=4096`

The installer does not install a global Chrome package. It downloads the browser payload into the PAL state root, probes the renderer, and writes the PAL SSOT config. Existing installs are reconciled by updating the `render.*` config keys. Render is enabled by default; use `--render off` only when you intentionally need static-only acquisition.

Runtime note: `exec-dump-dom` is the installed provider name. The implementation first uses Chrome DevTools Protocol against the PAL browser so the rendered DOM can carry the final `location.href` and same-origin textual application payloads from fetch/XHR bodies, SSE messages, and received WebSocket frames; `--dump-dom` remains a fallback, and a fallback render is reported as degraded because it captures no application data. Older experimental provider names such as `remote-cdp` and `playwright-worker` are not accepted config values unless a future implementation wires them explicitly.

Render waiting is adaptive: a render may wait up to `render.timeout_ms` (default 30000) and never past the remaining operation deadline. Quiet pages settle as soon as the page and its streams go idle; pages with active application requests keep waiting while they produce. A capture cut by a budget or by a still-open stream is reported as truncated (`network_truncated`, `network_streams_open`) instead of being presented as complete.

Skip only for controlled CI or packaging tests:

```bash
NEEDLEX_INSTALL_SKIP_RENDER_PREREQS=1 bash install/install.sh
```

Linux ARM64 note: Chrome for Testing does not currently publish a `linux-arm64` package. On `linux/arm64`, the installer uses Playwright with `PLAYWRIGHT_BROWSERS_PATH=<state-root>/browsers/playwright`. If Node.js/npm is missing, a Node.js LTS binary is downloaded into `<state-root>/browsers/node` for installation-time use.

## Agent Skill

The shipped agent skill lives at `skills/needlex-web-retrieval` and declares the release version it documents in its frontmatter (`version: vX.Y.Z`).

An installed skill copy is a snapshot: a host agent does not re-read it or update it by itself. The installer therefore refreshes a copy that is already present in a host skill directory:

1. it acts only when the skill is already installed (Codex: `<codex-home>/skills/needlex-web-retrieval` with `<codex-home>/skills/.system/skill-installer/scripts/install-skill-from-github.py` present)
2. it moves the current copy to `<codex-home>/skill-backups/needlex-web-retrieval-pre-<installed-version>-<utc-timestamp>/`
3. it re-runs the host installer for `skills/needlex-web-retrieval`
4. if the refresh fails it deletes the partial result and restores the backup, and the install itself still succeeds
5. it never installs a skill that was not already there

Skip only when you manage agent skills yourself:

```bash
NEEDLEX_INSTALL_SKIP_SKILL_REFRESH=1 bash install/install.sh
```

Manual install for any host agent:

```bash
python3 ~/.codex/skills/.system/skill-installer/scripts/install-skill-from-github.py --repo Josepavese/needlex --path skills/needlex-web-retrieval
```

This repository's skill installer refuses to overwrite an existing copy: move the current copy aside first, or re-run the installer script from this repository, which does that for you.

Check drift at any time:

```bash
needlex doctor
```

`Agent Skill: ... stale=true` means the installed copy documents a different release than the running binary, and the report prints the refresh command to fix it. Refreshing is idempotent and keeps a backup, so acting on the warning is always safe.

## Local Footprint

An install keeps local state under `NEEDLEX_HOME`. Measured envelope (linux64,
2026-12-20), disk:

1. render browser: one version directory per payload family under `<state-root>/browsers/`; 282 MB measured for a single Chrome for Testing `chrome-headless-shell` linux64 version
2. embedding model: 621 MB for `embeddinggemma:latest`, held by Ollama in its own model store, not under `NEEDLEX_HOME`
3. traces and proofs: grow with every read, under `<state-root>/traces/` and `<state-root>/proofs/`
4. embedding cache: reusable vectors, under `<state-root>/data/embeddings/cache`

RAM while working:

1. Ollama daemon idles at roughly 21 MB; the embedding model is resident only while embedding calls run and unloads afterwards
2. a render runs one browser process at a time (`render.max_concurrency=1` default) with a sampled peak around 200 MB of process-tree PSS
3. CLI renders use a per-render browser lifetime: N parallel CLI processes mean N browsers, so parallel runs serialize through `render.max_concurrency` or share one MCP server instead

Browser payload retention: every install retires superseded render browser
payload versions and keeps only the version the PAL SSOT config points at, so
`<state-root>/browsers/` stays at one version per family. The same retention is
available as operator maintenance:

```bash
needlex prune --browser-payloads --dry-run   # report superseded payload versions
needlex prune --browser-payloads             # remove them
```

Reclaiming space without losing configuration:

```bash
needlex prune --older-than-hours 48   # drop older traces, proofs and derived state
needlex analytics prune --older-than-hours 720 --vacuum   # bound the analytics database
needlex prune --embedding-cache       # drop cached embeddings; they are recomputed on demand
needlex prune --browser-payloads      # drop superseded render browser payload versions
```

Small machines and shared hosts:

1. the semantic endpoint is provider-neutral: point `NEEDLEX_SEMANTIC_EMBEDDING_URL` (or `semantic.embedding_url`) at one shared local/no-key embedding service and every machine drops its own model copy; `NEEDLEX_INSTALL_SKIP_SEMANTIC_PREREQS=1` skips the local Ollama setup entirely
2. `OLLAMA_KEEP_ALIVE` bounds how long the embedding model stays resident after its last call; `OLLAMA_MAX_LOADED_MODELS=1` bounds concurrent resident models
3. `render.max_concurrency` is the render serialization knob; a configuration with zero concurrency is rejected, never interpreted as unlimited

## Re-running the installer

The installer is designed to converge, not just append.

Unix:
1. reuses the same wrapper path and real binary path
2. rewrites the `needlex` wrapper deterministically
3. keeps a single `# needlex-path` block in shell startup files
4. reuses or updates the PAL-local render browser
5. refreshes an installed host agent skill in place, with a backup copy
6. leaves unrelated commands untouched
7. preserves old state roots on disk if you intentionally switch to a new one

Windows:
1. rewrites `needlex.cmd` deterministically
2. deduplicates the user PATH before appending the install directory
3. reuses or updates the PAL-local render browser
4. refreshes an installed host agent skill in place, with a backup copy
5. leaves unrelated commands untouched
6. preserves old state roots on disk if you intentionally switch to a new one

## Build from source

```bash
go build -o needlex ./cmd/needle
```

Repo-local runs keep using the current local default state root unless you override it:

```bash
export NEEDLEX_HOME=/path/to/needlex-state
./needlex read https://example.com --json
```

## State root

Needle-X local state is controlled by:

```text
NEEDLEX_HOME
```

If unset, Needle-X uses the platform application data directory:
1. Linux: `$XDG_DATA_HOME/needlex` or `~/.local/share/needlex`
2. macOS: `~/Library/Application Support/NeedleX`
3. Windows: `%LOCALAPPDATA%\NeedleX`

## Fetch profiles

Needle-X now defaults to a browser-like fetch profile for real-world targets.

Current defaults:
1. `fetch.profile = browser_like`
2. `fetch.retry_profile = hardened`

Why:
1. the product default should maximize successful acquisition on the noisy web
2. benchmark/debug mode can still force a stricter transport profile

Operator overrides:

```bash
export NEEDLEX_FETCH_PROFILE=standard
export NEEDLEX_FETCH_RETRY_PROFILE=browser_like
```

Accepted values:
1. `standard`
2. `browser_like`
3. `hardened`

## Release packaging

Release archives are built with:

```bash
./scripts/release/build_release.sh dist
```

Current target artifacts:
1. `needlex_linux_amd64.tar.gz`
2. `needlex_linux_arm64.tar.gz`
3. `needlex_darwin_amd64.tar.gz`
4. `needlex_darwin_arm64.tar.gz`
5. `needlex_windows_amd64.zip`
6. `needlex_windows_arm64.zip`

## Recommendation

For now:
1. use the installer scripts if you want a user-local install
2. use source builds if you are working inside the repo
3. GitHub Releases are the binary distribution channel
4. treat every install as alpha-grade, not production-stable
