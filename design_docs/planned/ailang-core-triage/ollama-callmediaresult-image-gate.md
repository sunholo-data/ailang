# std/ai.callMediaResult refuses Image parts on Ollama while std/ai.step accepts them

- **Date**: 2026-11-30
- **Class**: bug (provider-path inconsistency against the ruling design doc's stated intent)
- **Recommend**: design-doc
- **Searched**: `callMediaResult`, `MediaCallResult`, `typed media`, `ExtractLegacyImages`, `RejectUnsupportedInputMedia`, `capabilities` across `internal/`, `std/ai.ail`, `design_docs/`; `media|vision|ollama` in `design_docs/planned/ailang-core-backlog.md` (no matches — none found as a prior backlog row); the only existing ruling doc is `design_docs/planned/v0_60_7/std-ai-gemini-file-slicing.md`

## Why design-doc

Every factual claim in the report checks out against the code:

- **step works**: `internal/ai/ollama/step.go:382` routes `Message.media` through `ai.ExtractLegacyImages("ollama", m)` (`internal/ai/media.go:508`, `ExtractLegacyImages`), which explicitly accepts default-resolution `Image` parts on Ollama — so vision input via `std/ai.step` is real.
- **callMediaResult refuses**: `internal/ai/ollama/client.go:140` (`Generate`) calls `ai.RejectUnsupportedInputMedia("ollama", req)` (`internal/ai/media.go:539`), which fails the whole single-shot call with non-retryable `CapabilityNotSupported` if `req.InputMedia` is non-empty. Same gate fires in `internal/ai/{anthropic,openai,openrouter,configdriven}` — Ollama is not special-cased.

So this is a real inconsistency, and the recommendation is still **design-doc** because:

1. **The ruling doc contradicts itself and this fix must pick a ruling.** `std-ai-gemini-file-slicing.md` says under Transport: *"Everywhere — Image parts and File parts with `options: ""` degrade to today's exact wire behavior (inline/base64 vision input) on every provider that already supports images"* — but its Out-of-scope section says *"Anthropic/OpenAI/OpenRouter/Ollama file-slicing implementations — they get the typed decode + loud `CapabilityNotSupported`; native support lands per-provider later if their APIs grow the capability."* The implementation followed the second line; the report is asking for the first. A design doc must resolve which line governs and how (the doc is already at the merge-review stage; this is a genuine follow-up, not a re-litigation).
2. **The report's proposed fix changes a gate's contract** (row 4): `callMediaResult`'s per-provider error behavior is currently a deliberate fail-closed discipline ("never a silent drop", A11 in the doc). Replacing provider-gating with capability-gating needs a source of truth for "model supports vision": the report proposes Ollama's `/api/show` (or `/api/tags`) `capabilities` field — the wire already carries it (`internal/ai/ollama/wire_parity_test.go:259` shows `capabilities: ["completion","tools"]` in the models-list response) — but there is no vision/modality field in `internal/modelreg/models.yml` (only free-text notes, e.g. line 1557), and `task-input-attachments-and-image-read.md` in this same triage directory already flagged "no modality in the model registry" as an open decision. Runtime probe vs. registry field vs. per-provider hardcode is a real choice (row 3).
3. **Span**: the minimal fix touches `internal/ai/media.go` (new per-provider image-acceptance helper next to `RejectUnsupportedInputMedia`), `internal/ai/ollama/client.go` (convert `InputMedia` Image parts → legacy `images` on `/api/generate`, keeping File/resolution/slicing loud-failures), plus parity tests in `internal/ai/ollama/` and `internal/ai/media_test.go` — well over the 2-line/1-file direct-fix thresholds.

## Suggested shape for the design doc

- Ruling: on the single-shot path, `Image` parts degrade to legacy inline/base64 input on every provider whose model supports vision (matching the doc's "Everywhere" line); `File` parts, explicit `resolution`, and slicing options remain Gemini-only with the existing loud `CapabilityNotSupported`.
- Capability source: either a `vision: true|false` (or `input_modalities`) field in `internal/modelreg/models.yml` (shared with the attachments triage above — one registry decision serves both), or an Ollama-side capability check; if the latter, decide between `/api/show` (report's suggestion) and the `capabilities` field already on `/api/tags`.
- Text-only providers keep today's behavior exactly — no silent drops.
- `MediaCallResult` shape unchanged; token counts already flow (`ai.Response` carries usage).
- Note the external consumer: sunholo/ailang_parse's `layout_ai.describeImages` uses text-only `std/ai.call`, so it cannot reach a local vision model even after this fix — a separate stdlib-level ask (a `callResult` variant taking a prompt + media that returns text only), out of scope here but worth one paragraph.

## Related

- `design_docs/planned/v0_60_7/std-ai-gemini-file-slicing.md` — the ruling doc; its Transport "Everywhere" line vs. its Out-of-scope line is the exact tension this report exposes.
- `design_docs/planned/ailang-core-triage/task-input-attachments-and-image-read.md` — the model-registry modality gap, same decision surface.
- `design_docs/planned/ailang-core-triage/ollama-v1-default-timeout-vs-generation-timeout.md` — nearby Ollama single-shot-path work.
