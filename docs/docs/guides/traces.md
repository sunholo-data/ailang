---
sidebar_position: 12
title: Execution Traces
description: Capture, replay, score, and export AILANG program execution traces
tier: experimental
reviewed: 2027-01-02
reviewBy: 2027-04-02
---

# Execution Traces

`ailang run --emit-trace jsonl` writes structured execution traces to `stdout` while routing program output and diagnostics to `stderr`. At the default `standard` tier, traces record module boundaries, effects, budget deltas, runtime contract checks (when `--verify-contracts` is set), and explicit `std/trace` spans. Pass `--trace-tier deep` (or `AILANG_TRACE=deep`) to also record every function call and return.

```mermaid
flowchart LR
    Run["ailang run --emit-trace jsonl\n(--trace-tier standard | deep)"] --> Trace["trace.jsonl"]
    Trace --> Replay["ailang dev replay trace.jsonl\n(determinism check)"]
    Trace --> Score["ailang dev export-training --score\n(0.0-1.0 quality score)"]
    Score --> Export["ailang dev export-training --min-score 0.5\n(source + trace JSONL)"]
```

## Quick Start

```bash
# 1. Capture a trace (add --trace-tier deep to include every function call)
ailang run --emit-trace jsonl --trace-tier deep --caps IO examples/runnable/hello.ail > trace.jsonl

# 2. Inspect events
jq . trace.jsonl

# 3. Verify determinism (match the recording tier via AILANG_TRACE when deep)
AILANG_TRACE=deep ailang dev replay trace.jsonl

# 4. Score and export training pairs (ailang replay / export-training aliases also work)
ailang dev export-training --score trace.jsonl
ailang dev export-training --min-score 0.5 traces/ > training.jsonl
```

## Capturing Traces, Tiers & Redaction

`--emit-trace` accepts `jsonl`, `otel`, `jsonl,otel`, or `auto` (`auto` activates automatically when `OTEL_EXPORTER_OTLP_ENDPOINT` enables OTLP trace export; see [Telemetry & Tracing](./telemetry.md)). `--entry` defaults to `main`, and single-expression script files without a `module` header can also be traced (with no capabilities granted).

- **Tier precedence**: `--trace-tier` (`off|standard|deep`) > `AILANG_TRACE` > `AILANG_NO_TRACE=1` > `standard`. `standard` omits automatic `function_enter`/`function_exit` events without rendering their arguments; `deep` records every call; `off` disables trace collection.
- **Redaction & retention**: `AILANG_TRACE_VALUES=off` replaces arguments, results, and `std/trace` span names with byte-length descriptors (`<redacted:N bytes>`); calls carrying static IFC labels (`string<secret>`) redact values across their dynamic extent as `<redacted:LABEL>`. Each rendered value is capped at 1,024 bytes (`…(+N bytes elided)`), and the collector retains at most 32 MB in memory, evicting oldest events with a `trace_truncated` marker.

### Trace Event Types

Every JSONL line carries `"version": "1.0"`, `"event"`, `"timestamp_ns"`, W3C `"trace_id"` and `"span_id"`, plus `"parent_span_id"` and `"depth"` when nested.

| Event | When Emitted | Key Payload Fields |
|---|---|---|
| `module_start` | Program begins (`standard`+) | `name`, `caps` |
| `function_enter` | Function called (`deep`) or `std/trace.spanStart` (`standard`+) | `name`, `args` (`deep` calls) |
| `function_exit` | Function returns (`deep`) or `std/trace.spanEnd` (`standard`+) | `name`, `result`, `duration_ns` |
| `effect` | Effect or `std/trace.event` invoked (`standard`+) | `effect_name`, `op_name`, `args`, `result`; optional `deterministic: false` (`Clock`, `Net`, stdin/terminal `IO`), `mode`, `contract`, `route` (OpenRouter AI model/tokens/cost) |
| `contract_check` | `requires`/`ensures` tested (`--verify-contracts` only) | `kind`, `passed`, `message`, `location`, `function` |
| `budget_delta` | Effect called in a budgeted scope (`@limit=N` or `--policy`) | `effect`, `used`, `limit`, `remaining`, `physical` (`-1` if unlimited) |
| `trace_truncated` | 32 MB retention cap evicted older events | `dropped_events`, `max_retained_bytes`, `reason` |
| `module_end` | Program finishes (`standard`+) | `name`, `duration_ns`, `engine` (`"vm"` or `"evaluator"`), `engine_reason` |

The schema also accepts `error` (`message`, `location`) in external traces read by `replay` and `export-training`; `ailang run` reports runtime errors on `stderr` and still writes `module_end`.

<details>
<summary>Example JSONL trace output (default <code>standard</code> tier)</summary>

```json
{"version":"1.0","event":"module_start","timestamp_ns":950,"trace_id":"4b8e9a01c2d3e4f567890123456789ab","span_id":"a1b2c3d4e5f60718","module":{"name":"examples/runnable/hello","caps":["IO"]}}
{"version":"1.0","event":"effect","timestamp_ns":28400,"trace_id":"4b8e9a01c2d3e4f567890123456789ab","span_id":"a1b2c3d4e5f60718","effect":{"effect_name":"IO","op_name":"print","args":["Hello, AILANG!"],"result":"()"}}
{"version":"1.0","event":"module_end","timestamp_ns":35100,"trace_id":"4b8e9a01c2d3e4f567890123456789ab","span_id":"a1b2c3d4e5f60718","module":{"name":"examples/runnable/hello","duration_ns":34150,"engine":"vm","engine_reason":"default"}}
```

</details>

## Replaying Traces (`ailang dev replay`)

`ailang dev replay` (`ailang replay`) reads `module_start` to resolve `<module>.ail` and `--caps`, re-runs the program, and compares event order, depths, function calls, contracts, budgets, and deterministic effect payloads. Timestamps, durations, span IDs, `engine`, and `args`/`result` on `"deterministic": false` effects are ignored.

```bash
ailang dev replay trace.jsonl                       # exit 0 = match, 1 = mismatch, 2 = error
AILANG_TRACE=deep ailang dev replay --json trace.jsonl
ailang dev replay --file modified.ail --caps IO --entry main --quiet trace.jsonl
```

`replay` re-invokes `ailang run --emit-trace jsonl --quiet` using the current environment's tier and without `--verify-contracts`. Prefix `AILANG_TRACE=deep` when replaying a `deep` trace, and pass `--file` for moduleless scripts or when running outside the module root.

## Scoring & Exporting Training Data (`ailang dev export-training`)

Capture training traces with `--trace-tier deep`: `Complexity` (25%) counts `function_enter` events and call depth, which stay `0` at the default `standard` tier unless `std/trace` spans are used.

```bash
ailang dev export-training --score --json trace.jsonl
ailang dev export-training --min-score 0.5 --source-dir . --output training.jsonl --quiet traces/
```

| Component | Weight | Scoring Rule |
|---|---|---|
| **Completion** | 30% | `1.0` with `module_end` and no `error` events (`0.8` without `module_end`, `0.0` if `error`) |
| **Complexity** | 25% | Mean of distinct functions (`/5`), max depth (`/5`), and `log10(calls)/2` |
| **Contracts** | 20% | `requires`/`ensures` pass rate (`0.5` neutral if none checked) |
| **Budget efficiency** | 15% | `1.0` at 20–80% of finite limit, `0.5` above 80% or with no finite budget, `0.3` below 20% |
| **Effect diversity** | 10% | `0.0` (0 effects), `0.4` (1), `0.7` (2), `1.0` (3+) |

Each exported JSONL record pairs `"source"`, `"trace"`, `"score"`, and `"metadata"`, resolving `<module>.ail` from `--source-dir`, the trace file's directory, then the working directory.

## Custom Spans (`std/trace`), WASM & Agent Traces

`std/trace` emits custom `function_enter`/`function_exit` spans (`spanStart`, `spanEnd`) and `Trace.<name>` effect events (`event`) even at the `standard` tier. Grant `--caps Trace` on the CLI or `ailangGrantCapability("Trace")` in browser WASM:

```ailang
import std/trace (spanStart, spanEnd, event)

func scoreItem(label: string, x: int) -> int ! {Trace} {
  spanStart("scoreItem");
  event("label", label);
  let doubled = x * 2;
  spanEnd("scoreItem");
  doubled
}
```

In browser WASM ([WebAssembly Guide](./wasm-integration.md)), `ailangSetTraceHandler((evt) => ...)` attaches a `deep`-tier collector and streams event objects live during execution; pass `null` to unregister. For multi-turn agent and session traces stored in `observatory.db` (`ailang chains`, requiring [`ailang-ops`](./agent-messaging.md)), see [Telemetry & Tracing](./telemetry.md) and [Coordinator](./coordinator.md).
