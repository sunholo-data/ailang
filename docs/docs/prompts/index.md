---
title: AI Prompts
sidebar_position: 0
reviewed: 2026-12-31
reviewBy: 2027-03-31
---

# AI Prompts for AILANG

By default, `ailang prompt` reads the teaching prompt bundled with your compiler (`--source embedded`).

## Current Prompt

Without a compiler, read the [site build’s teaching prompt](/docs/prompts/current) or call [`prompt_get`](/docs/guides/agent-mcp#language-reference-version-scoped). Use an AILANG release for `forVersion` and a prompt ID for the CLI’s `--version`.

## Using the CLI

Use `--source mcp` to require a hosted copy or `--source auto` to fall back to the bundled prompt on failure. Both modes check the local MCP cache first.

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
[Paste the output of ailang prompt here.]
Write an AILANG function that sums the odd numbers in a list.
Test it with [1, 2, 3, 4]. The expected sum is 4.
```

## Historical Versions & Metadata

Legacy prompt URLs on this site redirect to the current prompt. If your installation lacks the revision you need, look up its file in the [version registry](https://github.com/sunholo-data/ailang/blob/dev/prompts/versions.json) or browse the [prompt history](https://github.com/sunholo-data/ailang/commits/dev/prompts/).

For exact replay, save the output you sent to the model, including any compact variant. The CLI can add the compiler version to the active prompt’s heading. The registry’s SHA-256 covers the source file, so the saved output can have a different hash.

## For Eval Benchmarks

The teaching prompt explains AILANG. Each benchmark supplies a separate `task_prompt`. For example, [FizzBuzz](https://github.com/sunholo-data/ailang/blob/dev/benchmarks/fizzbuzz.yml) grants `IO` and lists the required output in `expected_stdout`.

With [ailang-ops installed](/docs/guides/agent-messaging), pass `--prompt-version` and a prompt ID to `ailang eval-suite`. Keep the model and tasks fixed and record each ID with its results. See the [evaluation guide](../guides/evaluation/README.mdx) and [benchmark dashboard](/docs/benchmarks/performance).

## Contributing Improvements

1. Save a new snapshot in `prompts/`. Leave frozen versions unchanged.
2. Register the file, SHA-256 hash and notes in `prompts/versions.json`. Mirror the snapshot and registry in `cmd/ailang/prompts/` and run `make check-prompt-freeze` from the repository root.
3. Compare the candidate with the active prompt before promoting it. Then update `active` in both registries, rerun `make check-prompt-freeze` and regenerate the site copy with `make sync-prompts`.

## Learn More

- **[For AI Agents](/docs/start-here/for-ai-agents)** — CLI + MCP routing table and repair loop
- **[AI Effect System](/docs/guides/ai-effect)** — Calling LLMs from inside AILANG via `std/ai`
