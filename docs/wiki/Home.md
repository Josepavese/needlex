# Needle-X Wiki

Needle-X is a local-first runtime that turns noisy web pages into compact, proof-carrying context for AI agents.

This wiki is the shortest navigation layer for the project.

Start here if you want:
1. a quick orientation
2. the main commands
3. the install path
4. MCP and tool-calling entrypoints
5. the benchmark story
6. the installed agent skill and its reference map

## Start

1. [Install](./Install.md)
2. [CLI](./CLI.md)
3. [MCP And Tool Calling](./MCP-And-Tool-Calling.md)
4. [Discovery Memory](./Discovery-Memory.md)
5. [Benchmarks](./Benchmarks.md)
6. [Agent skill](../../skills/needlex-web-retrieval/SKILL.md)

## For an AI Agent

1. Read the [agent skill](../../skills/needlex-web-retrieval/SKILL.md) first: it
   maps every MCP and CLI operation, says when to stop and links the exact
   contract.
2. Use the [MCP tool reference](./MCP-And-Tool-Calling.md) for arguments,
   return shapes and the complete eleven-tool index.
3. Run `needlex doctor` to check that the installed skill version matches the
   running binary; a stale skill is reported with a refresh command.

## What Needle-X Is

1. a compact web context compiler
2. a proof-carrying retrieval layer
3. a local-first runtime with CLI and MCP surfaces
4. a reading layer for every URL the host agent chooses to analyze

## What Needle-X Is Not

1. a browser agent
2. a generic search engine
3. a raw scraper with no provenance model

## Primary References

1. [README](../../README.md)
2. [Install Guide](../install.md)
3. [Operator Guide](../operator-guide.md)
4. [Tool Calling](../tool-calling.md)
5. [Benchmark Report](../benchmark-report.md)
6. [Experimental Specs](../experimental/README.md)
