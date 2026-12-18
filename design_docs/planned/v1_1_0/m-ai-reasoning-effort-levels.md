# M-AI-REASONING-EFFORT-LEVELS: `xhigh`/`max` Effort, Ollama Think Levels, CLI/`std/ai` Control & DeepSeek V4.1 Flash

- **Status**: Planned
- **Target**: v1.1.0
- **Priority**: P1
- **Estimated**: 2–3 days
- **Dependencies**: M-AI-REASONING-EFFORT (v0.31.0, implemented)
- **Origin**: `inbox_1797321010865_90edfacf` (`ple-harness`)

## Problem

`ple-harness` cannot run DeepSeek V4.1 Flash at reasoning effort `"max"` (stuck on the provider default `"high"`). Four gaps block end-to-end reasoning control from `ailang run` and `std/ai`:

1. **Effort vocabulary stops at `"high"`**: `internal/ai/reasoning.go:24-29,151-157` allows only `"" | "off" | "low" | "medium" | "high"`. Passing `"xhigh"` or `"max"` fails with `ErrInvalidReasoningEffort`.
2. **Ollama thinking is boolean-only and inconsistent across paths**:
   - `internal/ai/ollama/wire/types.go:37,58` types `GenerateRequest.Think` and `ChatRequest.Think` as `*bool`, so string levels (`"low"`, `"medium"`, `"high"`, `"max"`) cannot be serialized.
   - `resolveOllamaThink()` (`internal/ai/ollama/client.go:272-294`) only maps `"off"/"none"` → `false`.
   - Native `/api/chat` (`internal/ai/ollama/step.go:423`) never sets `chatReq.Think`.
   - `/v1` delegation (`internal/ai/ollama/step.go:335-351`, `streamstep.go:261-279`) delegates to `openai.NewClient("ollama", ...)` whose `Step`/`StreamStep` calls `ai.ResolveReasoning(req, "openai", req.Model)` — failing closed against the `"openai"` capability table instead of `"ollama"`.
3. **No CLI or `std/ai` control**: `ailang run` has no `--ai-reasoning-effort` flag, `ai.Handler` (`internal/ai/handler.go`) has no `WithReasoningEffort` option, and `std/ai` has no per-call reasoning parameter.
4. **Fail-closed capability table**: `internal/ai/reasoning_capability.go:26-42` registers only `openrouter -> "z-ai/glm-5.3-flash" ({"high": true})`. Explicit effort on DeepSeek V4.1 Flash fails with `ErrUnsupportedReasoningEffort`.

## Current Code & Verification Log

| Claim / Premise | Verified Against (`origin/dev` `32b8bce71`) | Result |
|---|---|---|
| Effort constants stop at `"high"` | `internal/ai/reasoning.go:24-29,151-157` (`isValidEffort`) | Confirmed |
| Anthropic effort mapper stops at `"high"` | `internal/ai/reasoning_anthropic.go:143-149` (`AnthropicEffortLevel`) | Confirmed; comment already notes Anthropic's vocabulary is `low/medium/high/xhigh/max` |
| `ResolveReasoning` forces `effortToBudget` on adaptive Anthropic | `internal/ai/reasoning.go:332-342` runs `effortToBudget` + `validateBudgetVsMaxTokens` for all `"anthropic"` models | Confirmed — adaptive models must bypass fixed budget mapping for `xhigh`/`max` |
| Ollama `Think` is `*bool` & omitted in native `Step` | `internal/ai/ollama/wire/types.go:37,58`; `ollama/step.go:423-427` | Confirmed |
| Ollama `/v1` delegates to `openai.Client` under `"openai"` | `internal/ai/ollama/step.go:335-351`, `streamstep.go:261-279`; `openai/step.go:111`, `streamstep.go:63` | Confirmed |
| No `--ai-reasoning-effort` flag or `WithReasoningEffort` | `cmd/ailang/ai_setup.go:14-31`, `internal/ai/handler.go:16-85` | Confirmed |
| `std/ai` stability tier | `std/STABILITY.toml:34` (`"std/ai" = "experimental"`) | Confirmed — additive `std/ai` export is permitted |
| Capability table has 1 entry | `internal/ai/reasoning_capability.go:26-42` | Confirmed (`openrouter` → `z-ai/glm-5.3-flash` only) |

## Exact API / Schema / CLI Design

### 1. Effort Vocabulary & Resolver (`internal/ai/reasoning.go`, `reasoning_anthropic.go`)

Add two constants and extend `isValidEffort`:

```go
const (
    ReasoningEffortOff    = "off"
    ReasoningEffortLow    = "low"
    ReasoningEffortMedium = "medium"
    ReasoningEffortHigh   = "high"
    ReasoningEffortXHigh  = "xhigh"
    ReasoningEffortMax    = "max"
)
```

- Add `reasoningProviderOllama = "ollama"`.
- Extend `AnthropicEffortLevel` (`internal/ai/reasoning_anthropic.go:143`) to accept `ReasoningEffortXHigh` and `ReasoningEffortMax` (1:1 pass-through to `output_config.effort`).
- In `ResolveReasoning` (`internal/ai/reasoning.go:332-342`), when `provider == reasoningProviderAnthropic` and `AnthropicThinkingStyleFor(model)` reports `style.Adaptive == true` and `resolvedEffort != ReasoningEffortOff`, return `ReasoningDecision{Kind: ReasoningEffortKind, Effort: resolvedEffort}` directly without calling `effortToBudget` or `validateBudgetVsMaxTokens` (adaptive models do not use fixed token budgets, and `xhigh`/`max` have no fixed-budget integer equivalent). Legacy budget-style Anthropic models and Gemini continue calling `effortToBudget` and reject `xhigh`/`max` via `checkCapability` + `effortToBudget`.

### 2. Ollama Wire Type & Consistent Path Handling (`internal/ai/ollama/`)

Replace `*bool` on `wire.GenerateRequest.Think` and `wire.ChatRequest.Think` with `*wire.ThinkValue`:

```go
// ThinkValue marshals as a JSON bool (true/false) or string ("low"/"medium"/"high"/"max").
// Nil pointer omits the field via omitempty, preserving default wire bytes.
type ThinkValue struct {
    Bool   *bool
    String string
}
func ThinkBool(b bool) *ThinkValue   { return &ThinkValue{Bool: &b} }
func ThinkLevel(s string) *ThinkValue { return &ThinkValue{String: s} }
```

- **Unified resolution**: Both `ollama.Client.Generate` and `ollama.Client.Step` (native `/api/chat`, buffered `/v1`, and streamed `/v1`) resolve reasoning via `ai.ResolveReasoning(req, "ollama", bareModel(req.Model))` BEFORE dispatch.
  - Native `/api/generate` and `/api/chat`: `ReasoningEffortOff` → `wire.ThinkBool(false)`; `low`/`medium`/`high`/`xhigh`/`max` → `wire.ThinkLevel(dec.Effort)`; `ReasoningNone` preserves existing `Options["think"].(bool)` compatibility or omits `think` (byte-identical default).
  - `/v1` delegation (`step.go:335`, `streamstep.go:261`): Add `openai.WithReasoningProvider(name string)` option (default `"openai"`). Ollama constructs `v1 := openai.NewClient("ollama", openai.WithReasoningProvider("ollama"), ...)` so `v1.Step`/`v1.StreamStep` validates against `"ollama"` in `reasoningCapabilities` and emits `reasoning_effort` on `/v1/chat/completions` (`"off"` maps to `"none"` or is rejected if unregistered on `/v1`, matching live-verified Ollama `/v1` behavior).

### 3. CLI & `ai.Handler` Control (`cmd/ailang/`, `internal/ai/handler.go`)

- Add `--ai-reasoning-effort <off|low|medium|high|xhigh|max>` flag to `ailang run` (`cmd/ailang/main_run.go`) and `aiSetup.ReasoningEffort string` (`cmd/ailang/ai_setup.go`).
- Validate early at flag-parse / `prepareRunAIHandler` time (reject invalid strings before executing user code; empty = unset, preserving byte-identical defaults).
- Add `ai.WithReasoningEffort(effort string) HandlerOption` (`internal/ai/handler.go`), stored on `Handler.reasoningEffort` and threaded into `Request.ReasoningEffort` in `Call`, `CallJson`, `CallWithContext`, `GenerateWithDetails`, `StepWithCache`, and `StepWithStream`.
- Thread `cfg.ReasoningEffort` in `prepareRunAIHandler` (`cmd/ailang/ai_prepare.go`), `setupAIHandlerFromConfig`, and `setupAIHandlerDirect` (`cmd/ailang/ai_handlers.go`).

### 4. `std/ai` Per-Call Surface (`std/ai.ail`, `internal/builtins/ai_step.go`, `internal/effects/ai_step.go`)

`std/ai` is `experimental` (`std/STABILITY.toml:34`). Keep existing `step`/`stepWithCache`/`stepWithStream` signatures unbroken and add one extensible options variant matching `callMediaResult`/`callSpeech`/`callImage`:

```ailang
-- options: JSON string, "" or "{}" = handler defaults.
-- Supported keys: "reasoning_effort" ("off"|"low"|"medium"|"high"|"xhigh"|"max").
-- Unknown keys fail loudly with Err(AIError{code: "SchemaValidation", retryable: false}).
export func stepWithOptions(
  model: string,
  messages: [Message],
  tools: [ToolSchema],
  cache_breakpoints: [CacheBreakpoint],
  options: string
) -> Result[StepResult, AIError] ! {AI} =
  _ai_step_with_options(model, messages, tools, cache_breakpoints, options)
```

- Precedence: non-empty per-call `options.reasoning_effort` overrides `--ai-reasoning-effort`; empty/omitted inherits handler default.
- Add optional interface `effects.AIHandlerWithOptions` (`StepWithOptions(model, messages, tools, cacheBreakpoints, opts)`) so `ai.Handler`, `FixtureAIHandler`, and `HostAIHandler` support it without breaking external `AIHandler` implementations.
- Single-shot `callResult` / `callJsonResult` inherit `--ai-reasoning-effort` automatically via `ai.Handler`.

### 5. Capability Table (`internal/ai/reasoning_capability.go`)

Per the file's live-verification invariant (`no entry without a live verification`), run a metered smoke probe before committing the capability entries for:
- `openrouter`: `"deepseek/deepseek-v4.1-flash"` (verify exact accepted set among `low`/`medium`/`high`/`xhigh`/`max`/`off` via OpenRouter Broadcast trace).
- `ollama`: `"deepseek-v4.1-flash:cloud"`, `"deepseek-v4.1-flash:1214-cloud"`, `"deepseek-v4.1-flash:1017-cloud"` (verify exact accepted `think` string values on native `/api/chat` and `/v1/chat/completions`).

## Conflict Surface

- **Touched layers**: `internal/ai/` (resolver, handler, ollama, openai), `internal/effects/`, `internal/builtins/`, `std/ai.ail`, `cmd/ailang/`. No parser/lexer/typechecker syntax changes.
- **Compatibility**: When `--ai-reasoning-effort` is unset and `options` is `""`/`"{}"`, `ResolveReasoning` returns `ReasoningNone` and every provider's wire body remains byte-identical (guarded by existing `Test*_Golden_NoReasoning_ByteIdentical` tests).
- **Existing fixtures that must keep passing**: `internal/ai/reasoning_hookpoints_test.go`, `internal/ai/reasoning_anthropic_test.go`, `internal/ai/ollama/wire/` golden tests, `internal/pipeline/testdata/builtin_types.golden` (updated for `_ai_step_with_options`).

## Implementation Plan

- **M1 — Resolver & Vocabulary** (`internal/ai/reasoning.go`, `reasoning_anthropic.go`, tests): Add `xhigh`/`max`, `reasoningProviderOllama`, adaptive Anthropic bypass, unit tests.
- **M2 — Ollama Think Levels & `/v1` Provider Name** (`internal/ai/ollama/wire/types.go`, `client.go`, `step.go`, `streamstep.go`, `internal/ai/openai/client.go`, `step.go`, `streamstep.go`, tests): `wire.ThinkValue`, native `/api/chat` + `/api/generate` wiring, `openai.WithReasoningProvider("ollama")`, wire golden tests.
- **M3 — CLI, Handler & `std/ai.stepWithOptions`** (`internal/ai/handler.go`, `cmd/ailang/main_run.go`, `ai_setup.go`, `ai_prepare.go`, `ai_handlers.go`, `internal/effects/ai.go`, `ai_step.go`, `ai_stub_fixtures.go`, `internal/builtins/ai_step.go`, `std/ai.ail`, `internal/pipeline/testdata/builtin_types.golden`): Flag, handler option, builtin, effect op, docs, unit tests.
- **M4 — Live Smoke & Capability Entries** (`internal/ai/reasoning_capability.go`): Probe DeepSeek V4.1 Flash on OpenRouter and Ollama Cloud; record verified effort sets and probe dates beside each entry.

## Acceptance Criteria & Tests

- [ ] `ResolveReasoning` accepts `"xhigh"` and `"max"`, rejects unknown strings with `ErrInvalidReasoningEffort`, and rejects unregistered models with `ErrUnsupportedReasoningEffort` before any HTTP dispatch.
- [ ] `wire.ThinkValue` marshals `false` as JSON `false`, `"max"` as JSON `"max"`, and `nil` as omitted; existing `ollama/testdata/wire` goldens stay green.
- [ ] Ollama `Generate`, native `Step`, buffered `/v1` `Step`, and streamed `/v1` `StreamStep` all resolve against `"ollama"` and emit the expected wire field.
- [ ] `ailang run --ai-reasoning-effort max ...` populates `Request.ReasoningEffort` across `callResult`, `step`, `stepWithCache`, and `stepWithStream`; invalid flag values fail before program execution.
- [ ] `std/ai.stepWithOptions` overrides handler effort per call and rejects unknown JSON option keys with `Err(SchemaValidation)`.
- [ ] DeepSeek V4.1 Flash entries in `reasoningCapabilities` carry recorded live-smoke verification notes.
- [ ] `make test` and `make check-boundaries` pass.
