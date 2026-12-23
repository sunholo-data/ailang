---
title: AI Prompts
sidebar_position: 0
reviewed: 2026-12-23
reviewBy: 2027-03-23
---

# AI Prompts for AILANG

Use `ailang prompt` to give a model the syntax and examples bundled with your installed compiler.

## Current Prompt

Without a local compiler, read the [Current Teaching Prompt](/docs/prompts/current) or call `prompt_get` through [Hosted Docs MCP](/docs/guides/agent-mcp). The website uses the active prompt at site build time. The hosted service and your local installation may carry different versions.

## Using the CLI

```bash
ailang prompt --version-active  # Print the active prompt ID
ailang prompt > syntax.md       # Save the prompt for your model
ailang prompt --list            # Find available versions
ailang prompt --version v0.16.20  # Retrieve a specific snapshot
```

## Example Request to AI

```text
Using AILANG (see teaching prompt below), write a program that:
- Reads a list of numbers from user input
- Filters out even numbers
- Returns the sum of remaining odd numbers

[Paste output from: ailang prompt]
```

## Historical Versions & Metadata

To reproduce an earlier run, use its prompt ID with `ailang prompt --version`. If your installation lacks that version, find its file and SHA-256 hash in the [version registry](https://github.com/sunholo-data/ailang/blob/dev/prompts/versions.json) or browse the [prompt history](https://github.com/sunholo-data/ailang/commits/dev/prompts/).

## Learn More

- **[AI Prompt Guide](/docs/guides/ai-prompt-guide)** — Detailed usage instructions and eval workflow
- **[Agent Integration Guide](/docs/guides/agent-integration)** — CLI + MCP routing table and repair loop
- **[AI Effect System](/docs/guides/ai-effect)** — Calling LLMs from inside AILANG via `std/ai`
