# std/ai tool steps fail on OpenAI GPT-6/5.6 Luna models — Step/StreamStep are Chat-only, and provider APIs as AILANG packages

- **Date**: 2026-12-23
- **Class**: bug (primary) + feature (bundled idea)
- **Recommend**: design-doc
- **Searched**: `detectAPIType responses api chatgpt`, `reasoning_effort gpt-5 gpt-6 responses`, `reasoning` in `design_docs/planned/*.md`, `std/ai provider package`, `ohmyailang` (none found), full listing of `design_docs/planned/` incl. `ailang-core-triage/` (109 existing rows — none on this subject; only false positive `ai-cancellable-provider-context.md`)
- **Estimate**: n/a (design-doc route; the shared-builder + wire-semantics change spans ≥4 files: `pkg/ai/openai/step.go`, `pkg/ai/openai/streamstep.go`, `pkg/ai/openai/client.go`, `pkg/ai/chatgpt/client.go`, plus `pkg/ai/provider.go` semantics)

## Verified against HEAD 8dc0e083

Every load-bearing claim in the report checks out in code:

- `pkg/ai/openai/step.go:88` (`Client.Step`) posts unconditionally to `c.baseURL + "/chat/completions"` (step.go:133, logAIWire at :141); `streamstep.go:42` (`StreamStep`) is the same shape. Only `Generate` (client.go:113) switches on `detectAPIType` and can use `/responses`.
- `detectAPIType` (client.go:179) routes `strings.HasPrefix(lower, "gpt-5")` to Responses — so any `gpt-6*` model falls through to Chat Completions. This is exactly the failure mode `usesMaxCompletionTokens` (client.go:229) already documented and fixed for itself by *parsing* the generation (`gptGenerationRe`, client.go:216) after `gpt-6-astra` broke it on 2026-09-05 — `detectAPIType` never got the same treatment. The report's "unlike usesMaxCompletionTokens" is correct.
- The local refusal path is real: `pkg/ai/reasoning_capability.go:53` emits "no verified reasoning-capable models registered … fail-loud: unknown capability is not an optimistic pass-through", so a program cannot work around the Chat-vs-Responses conflict by setting `reasoning_effort`.
- `pkg/ai/chatgpt/client.go` (`Generate`/`Step`/`StreamStep`, client.go:76-87) speaks Responses with tools and streaming. Its two divergences are real: (1) it sets `out.OutputTokens = u.OutputTokens` (the Responses API's total, which includes reasoning) while `ai.Response` documents `ReasonTokens` as **DISJOINT** from `OutputTokens` (pkg/ai/provider.go:410-413, "cost callers bill OutputTokens+ReasonTokens") — so chatgpt double-counts reasoning in billing; (2) `buildRequest` (client.go:146) emits only message items — no reasoning items are carried between tool steps and there is no `include: ["reasoning.encrypted_content"]`/`store:false`, so the model loses its reasoning chain across tool turns.
- The second gap is real but **already covered**: `stepWithStreamOptions`-returned `StepResult`/`StreamChunk.Usage` dropping reasoning tokens is issue #2601, planned in `design_docs/planned/v1_2_0/m-ai-provider-surface-v1-2.md` (Part A: "Every provider already populates `ai.Response.ReasonTokens` … but `StepResult` and `StreamChunk.Usage` drop `ReasonTokens` on the floor"; A1 adds them to both records).

## Reasoning (why design-doc)

The primary bug is not a two-line fix and does not have one obvious shape, so rows 3–5 of the triage rubric all fire:

1. **Multiple acceptable mechanisms (row 3).** At least three: (a) share `pkg/ai/chatgpt`'s Responses request builder + SSE stream parser with the `openai` client (the reporter's suggestion — least duplication, but chatgpt is a subscription/Codex lane whose semantics differ); (b) teach `Step`/`StreamStep` to route through the same `detectAPIType` switch `Generate` already has; (c) fix `detectAPIType` to parse the GPT generation (as `usesMaxCompletionTokens` already does) and keep Step Chat-only where it works. These have different blast radii on the chatgpt lane and on wire-compat guarantees (step.go:200 documents "wire body byte-identical to pre-v0.31.0 when no reasoning control is requested").
2. **Public-surface/semantics change (row 4).** Fixing chatgpt's `OutputTokens` to exclude reasoning changes a documented `ai.Response` contract and every cost metering caller; carrying reasoning items between tool steps (`include: ["reasoning.encrypted_content"]`, `store:false`) changes multi-turn tool-loop behavior and interacts with `--ai-stub`/replay fixtures.
3. **Spans more than one file (row 5).** ≥4 files as listed above, plus tests and the capability table in `pkg/ai/reasoning_capability.go` (which currently fail-louds exactly the models this bug breaks).

The bundled items:

- **reasoning_tokens in streaming step results** → `already-covered` by `design_docs/planned/v1_2_0/m-ai-provider-surface-v1-2.md` (issue #2601). The new design doc should reference it, not re-solve it.
- **Provider APIs as AILANG packages + a package registering as a `std/ai` provider** → a genuinely open design question, **not** the same doc. The core problem the reporter names is real: a package provider pays through `Env`/`Stream` capabilities, so it bypasses the `AI` capability's budgets, cost metering, `--ai-stub` and replay guarantees — that is a capability/authority redesign (which capability carries the key vs. which carries the accounting), and Oh My AILANG's `ohmyailang/openai.ail` (~120 lines, pure) + `worker_openai.ail` (on `httpStreamPost`) is working evidence it is feasible without language change. It needs its own design doc with quorum when someone picks it up; do not let it ride the bug fix.

**Recommend: design-doc** for the primary bug (shared Responses builder/parser, generation-parsed API detection, disjoint-token contract fix, reasoning-item carry-over), with the reasoning_tokens sub-item deduplicated to M-AI-PROVIDER-SURFACE-V1-2 and the provider-as-package idea split into its own future design doc.
