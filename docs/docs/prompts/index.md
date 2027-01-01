---
title: AI Prompts
sidebar_position: 0
reviewed: 2027-01-01
reviewBy: 2027-04-01
---

# AI Prompts for AILANG

## Current Prompt

Run `ailang prompt` for the copy bundled with your compiler. Without the CLI, read the [site build’s prompt](/docs/prompts/current) or call [`prompt_get`](/docs/guides/agent-mcp#language-reference-version-scoped).

## Using the CLI

- **Embedded (default)** uses a prompt ID from `--list`. Use this for historical and compact prompts.
- **`--source mcp`** uses an AILANG release from `ailang_versions`. Pass it with `--version` because the CLI can reject a numbered response to the default `latest` request.
- **`--source auto`** tries MCP, then looks up the same version locally. Fallback can fail if the release has no matching prompt ID.

Both MCP modes check the cache first. Set `AILANG_MCP_VERBOSE=1` to see the source on stderr when redirecting output.

```bash
ailang prompt --version-active          # Show the active prompt ID
ailang prompt > syntax.md               # Save the full prompt
ailang prompt --compact                 # Print a shorter syntax sheet
ailang prompt --list                    # List bundled snapshots
ailang prompt --version v0.16.20        # Print a specific snapshot
ailang prompt --version v0.16.20 --info # Show metadata and a hash prefix
```

## Example Request to AI

Paste the prompt, then ask “Write an AILANG function that sums the odd numbers in a list. Test that `[1, 2, 3, 4]` gives `4`.”

## Historical Versions & Metadata

Old site URLs redirect to the current prompt. Find earlier snapshots in the [version registry](https://github.com/sunholo-data/ailang/blob/dev/prompts/versions.json) or [prompt history](https://github.com/sunholo-data/ailang/commits/dev/prompts/).

For exact replay, save what you sent. The registry hashes the source file before the CLI adds the compiler version to the active prompt’s heading.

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
