# Anthropic Step paths report cache-EXCLUSIVE input_tokens — breaks cross-provider pricing contract

- **Date**: 2026-12-07
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `cache-inclusive`, `cache-INCLUSIVE`, `6ce73d99b`, `last_user`, `FreshTokens` across `design_docs/`; `ls design_docs/planned/ailang-core-triage/` (87 files, no token-usage parity row); `grep cache|step` over `design_docs/planned/`. The closest existing docs (`design_docs/implemented/v0_18_4/m-ai-prompt-caching.md`, `design_docs/implemented/v0_31_0/m-anthropic-cache-hit-rate.md`) cover caching capability and hit-rate measurement, not usage-field normalisation. **none found for this bug.**
- **Estimate**: ~15 lines across 3 files (`internal/ai/anthropic/step.go`, `internal/ai/anthropic/streamstep.go`, plus a shared helper home in the same package) + ~30 lines of parity test

**Why design-doc, not direct-fix.** The bug is verified exactly as reported: the Generate path sums
cache tokens into the prompt count (`internal/ai/anthropic/client.go`, `inputTotal :=` before the
`ai.Response` return; comment states the cache-INCLUSIVE contract and cites the 2026-12-03 fix),
while the two step paths pass Anthropic's raw, cache-exclusive `input_tokens` field through
(`internal/ai/anthropic/step.go` — `InputTokens: result.Usage.InputTokens` and the matching
`TotalTokens` sum on the next line — and `internal/ai/anthropic/streamstep.go`,
`dispatchAnthropicSSEEvent` `message_start` case). Neither `internal/ai/handler.go`
(`StepWithCache` / `StepWithStream`) nor `internal/builtins/ai_step.go` normalises afterwards —
confirmed by reading both; the builtin just projects the fields into `StepResult`. OpenAI's step
path is naturally cache-inclusive (`internal/ai/openai/chat.go` passes `Usage.PromptTokens`,
which contains cached tokens), so the parity break is real, not theoretical.

But the rubric kills `direct-fix` on two independent rows: the minimum fix touches **2 files**
(two call sites, two separate code paths in the same package), and the report asks for a **shared
helper so the three paths cannot drift again** — a deliberate shape decision (where the helper
lives, whether `TotalTokens` and the `ai.tokens_in` span attribute at step.go:126 /
streamstep.go:112 follow, and the parity-test contract across Generate/Step/StepWithStream) that a
reviewer could reasonably shape differently. State the estimate, obey the estimate: >2 lines,
>1 file → rows 5 and 6 fire → design-doc.

**Severity framing for whoever picks it up.** Today the error is small but nonzero (only the
system prompt is cached on step). It becomes live the moment the `last_user` cache breakpoint
lands — no such triage row existed yet as of this writing (searched `last_user` in
`design_docs/planned/ailang-core-triage/`; it may be filed in parallel by another agent), so
sequence this before or with that change, not after.
