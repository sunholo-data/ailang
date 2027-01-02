---
sidebar_position: 20
title: Telemetry & Tracing
description: Export OpenTelemetry traces from AILANG programs, choose a tracing tier, and link traces across processes
tier: internal
reviewed: 2027-01-02
reviewBy: 2027-04-02
---

# Telemetry & Tracing

`ailang run`, `check` and `repl` export OpenTelemetry (OTEL) traces to Google Cloud Trace, to any OTLP collector (Jaeger, Grafana, Honeycomb), or to both. Export is off until you set a destination.

## Quick Start

```bash
# OTLP over HTTP: Jaeger here, or http://localhost:1957 for the local Observatory
docker run -d --name jaeger -p 16686:16686 -p 4318:4318 jaegertracing/all-in-one:latest
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
ailang run --caps IO --entry main examples/runnable/hello.ail   # then open http://localhost:16686

# Google Cloud Trace, using Application Default Credentials
export OTLP_GOOGLE_CLOUD_PROJECT=your-project-id
```

`ailang trace status`, `trace list` and `trace view <trace-id>` inspect Cloud Trace from the terminal. They need the [`ailang-ops`](./agent-messaging.md) companion binary.

## Tracing Tiers & Environment Variables

Precedence: `--trace-tier` flag > `AILANG_TRACE` > `AILANG_NO_TRACE=1` > `standard`.

| Tier | Emits |
|---|---|
| `off` | No traces, and no trace exporter is started. OTLP metrics continue |
| `standard` (default) | Command, compile, module and AI spans, plus top-level effects with their arguments and results |
| `deep` | `standard`, plus every function call and nested effect. Roughly 2× overhead |

| Variable | Purpose |
|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Collector URL; turns on OTLP export. AILANG always sends HTTP/protobuf and passes `OTEL_EXPORTER_OTLP_PROTOCOL` only to the agents it starts |
| `OTLP_GOOGLE_CLOUD_PROJECT` | Turns on Cloud Trace export and names the project. `GOOGLE_CLOUD_PROJECT` alone does not |
| `OTEL_SDK_DISABLED=true` | Stops all export, whatever else is set |
| `OTEL_TRACES_EXPORTER=none` | Stops trace export and keeps OTLP metrics |
| `AILANG_TRACE_VALUES=off` | Hides program arguments and results in effect and function spans. AI `*.generate` spans still carry previews of up to 100 characters |
| `AILANG_TRACE_MAX_SPANS` | Cap on `eval.*` spans per run (default 500). One `trace.truncated` span reports what was dropped |
| `OTEL_ENVIRONMENT` | `deployment.environment` attribute (default `development`) |

## Spans

| Source | Spans | Key attributes |
|---|---|---|
| `ailang run` | `ailang run: <file>` | `file.path`, `entry.function`, `caps.granted` |
| `ailang check` | `ailang.check`, `check.result` | `passed`, `errors.count`, `timed_out` |
| REPL | `repl.session`, `repl.input` | `input.type`, `input.text` |
| Compiler, module files | `compile: <file>`, `compile.{load,topo_sort,modules}` | `file.size_bytes`, `modules.count` |
| Compiler, REPL input | `compile: <repl>`, `compile.{parse,elaborate,typecheck,validate,lower}` | `error.category`, `error.message` |
| Program | `eval.module.*`, `eval.effect.*`, `eval.function.*` (`deep`) | `ailang.effect.args`, `ailang.function.result` |
| Effect timing | `effect.<Effect>.<op>` (`Debug` and console `IO` only at `deep`) | `fs.path`, `net.url`, `process.command`, `process.exit_code` |
| AI providers | `<provider>.generate`; also `.step` and `.streamStep` for Anthropic, OpenAI and OpenRouter | `ai.model`, `ai.tokens_in`, `ai.tokens_out` |

`eval.*` spans are collected automatically only when an OTLP endpoint is set. With Cloud Trace alone, add `--emit-trace otel`. `ailang-ops` adds its own spans for eval suites, messaging and the coordinator.

## Cross-Process Trace Linking (`TRACEPARENT`)

`ailang run`, `check` and `repl` join the trace named by `TRACEPARENT` and `TRACESTATE`. `run` and `check` also record `AILANG_TASK_ID` and `AILANG_SESSION_ID` as span attributes, which correlates traces when `TRACEPARENT` is lost on the way. Agent executors set all of these for the processes they start.

`TRACEPARENT` must be a valid W3C value: 32 hex digits of trace ID, 16 of span ID, and the `01` (sampled) flag. Malformed values are ignored, and flag `00` stops OTLP-only export. To group the steps of a GitHub Actions job:

```yaml
- run: echo "TRACEPARENT=00-$(openssl rand -hex 16)-$(openssl rand -hex 8)-01" >> "$GITHUB_ENV"
- run: ailang check src/
```

## Observatory Integration (`ailang serve`)

```mermaid
flowchart LR
    CC["Claude Code"] -->|"POST /v1/logs, /v1/metrics"| Server["ailang serve\n(localhost:1957)"]
    Run["ailang run / check"] -->|"POST /v1/traces"| Server
    Server --> DB[("observatory.db\n(read via ailang chains)")]
```

`ailang serve` and `ailang chains` need [`ailang-ops`](./agent-messaging.md). To send Claude Code telemetry, set these under `env` in `~/.claude/settings.json`: `CLAUDE_CODE_ENABLE_TELEMETRY=1`, `OTEL_LOGS_EXPORTER=otlp`, `OTEL_METRICS_EXPORTER=otlp`, `OTEL_EXPORTER_OTLP_PROTOCOL=http/json` and `OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:1957`.

## Troubleshooting

An unreachable collector never fails a program. Each export attempt times out after 3 seconds and the final flush after 2, and nothing is spooled to disk.

| Problem | Cause or fix |
|---|---|
| A failed `run` or `check` is missing from the trace | Both flush only on success. A nonzero exit drops the command's root span and any spans not yet sent |
| `Warning: telemetry init failed` | The endpoint is not an absolute `http://` or `https://` URL, or Cloud Trace credentials are missing. `run` continues without telemetry; `check` and `repl` do the same without a warning |
| No traces in Cloud Trace | Run `gcloud auth application-default login` and check the Cloud Trace Agent role. From a checkout, test with `OTLP_GOOGLE_CLOUD_PROJECT=<id> go test -tags=integration -v -run TestGoogleCloudTrace ./internal/platform/otel/...` |

## See Also

- [Execution Traces](./traces.md) · [Debugging Guide](./debugging.md) · [Collaboration Hub](./collaboration-hub.md) · [Evaluation Framework](./evaluation/README.mdx)
