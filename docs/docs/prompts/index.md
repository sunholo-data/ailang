---
title: AI Prompts
sidebar_position: 0
reviewed: 2026-12-30
reviewBy: 2027-03-30
---

# AI Prompts for AILANG

Use `ailang prompt` to give a model the syntax and examples bundled with your installed compiler.

## Current Prompt

Without a local compiler, read the [Current Teaching Prompt](/docs/prompts/current) or call `prompt_get` through [Hosted Docs MCP](/docs/guides/agent-mcp). The website uses the active prompt at site build time. The hosted service and your local installation may carry different versions.

## Using the CLI

```bash
ailang prompt --version-active          # Show the active prompt ID
ailang prompt > syntax.md               # Save the full prompt
ailang prompt --compact                 # Print a shorter syntax sheet
ailang prompt --list                    # List bundled snapshots
ailang prompt --version v0.16.20        # Print a specific snapshot
ailang prompt --version v0.16.20 --info # Show metadata and a hash prefix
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

Legacy prompt URLs on this site redirect to the current prompt. If your installation lacks the revision you need, look up its file in the [version registry](https://github.com/sunholo-data/ailang/blob/dev/prompts/versions.json) or browse the [prompt history](https://github.com/sunholo-data/ailang/commits/dev/prompts/).

For exact replay, save the output you sent to the model, including any compact variant. The CLI can add the compiler version to the active prompt’s heading. The registry’s SHA-256 covers the source file, so the saved output can have a different hash.

## Learn More

- **[AI Prompt Guide](/docs/guides/ai-prompt-guide)** — Detailed usage instructions and eval workflow
- **[For AI Agents](/docs/start-here/for-ai-agents)** — CLI + MCP routing table and repair loop
- **[AI Effect System](/docs/guides/ai-effect)** — Calling LLMs from inside AILANG via `std/ai`
