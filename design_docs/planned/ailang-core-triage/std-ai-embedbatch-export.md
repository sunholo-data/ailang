# std/ai: export `embedBatch(texts: [string]) -> Result[[[float]], AIError] ! {AI}` backed by the existing Go `EmbedBatch`

- **Date**: 2026-12-06
- **Class**: feature
- **Recommend**: design-doc
- **Searched**: `embedBatch`, `batch embed`, `embedding` over `design_docs/`; `design_docs/planned/ailang-core-triage/` listing; `m-persistent-semantic-store.md` and `sprint-plan-persistent-semantic-store.md`
- **Related**: `design_docs/planned/v1_1_0/m-persistent-semantic-store.md` (Future Work section names "Batch embed (`embedBatch`) through the same AI op — `Embedder.EmbedBatch` already exists"; Deferred Decisions: "agent may choose to expose later via the same op (out of scope there)")

## Why

Report verified against origin/dev. `std/ai.ail` exports only `embed(text: string) -> Result[[float], AIError] ! {AI}` (the `_ai_embed` wrapper, `std/ai.ail:467`), while all three Go embedders already implement batch: `OllamaEmbedder.EmbedBatch` (`internal/messaging/embedder.go:463`), `OpenAIEmbedder.EmbedBatch` (`internal/messaging/embedder_openai.go:168`) and `GeminiEmbedder.EmbedBatch` (`internal/messaging/embedder_gemini.go:167`). The measured case is real: ple-harness indexing a 3,745-passage corpus takes 754 s via per-passage `std/ai.embed` vs 315 s for a Python prototype batching 64 inputs per `/api/embed` call (~2.4x), and the win is generic to any AILANG program bulk-indexing into `std/sharedindex`.

**Why design-doc, not direct-fix.** The reporter's proposal (`export func embedBatch(texts: [string]) -> Result[[[float]], AIError] ! {AI}`, all-or-nothing error) is one of several acceptable designs, and the choice is not obvious:

1. **Wiring.** Today `_ai_embed` routes through `effects.Call(ctx, "AI", "embed", args)` (`internal/builtins/ai_embed.go`). A batch export either adds a new `AI` effect op `embedBatch` (which is what m-persistent-semantic-store's Future Work sketch implies — "through the same AI op", and it keeps the AI budget gate uniform, axiom A9) or reaches the messaging embedder from the builtin directly, bypassing the op layer. These have different trace/budget/replay consequences.
2. **Error semantics.** All-or-nothing `Result[[[float]], AIError]` (reporter's ask) vs per-item results; what partial progress means when input 60 of 3,745 fails mid-batch.
3. **Budget.** Whether a batch call charges the AI capability budget once or per-item, and how it appears in `AIError`/traces.
4. **Public surface.** This is a new stdlib export (`std/ai`), a v1.1.0-touched module already carrying a Planned design doc that explicitly parked this exact function — the design doc should extend or reference `m-persistent-semantic-store.md` rather than freelance a second route.

Estimated change is well over the direct-fix threshold: a new builtin registration (`internal/builtins/ai_embed.go` or a sibling), a new effects op + provider routing, `std/ai.ail` export, tests, and a docs/prompt-teaching update — multi-file.

**Searches that came up empty:** no design doc designs the `embedBatch` std surface itself (`embedBatch`, `batch embed` found only inside `m-persistent-semantic-store.md` as deferred/future-work bullets). `design_docs/planned/ailang-core-triage/dogfood-logreg-correction-embedding-native.md` and the std/embedding native-op work are about vector math ops, unrelated to provider embedding batching.
