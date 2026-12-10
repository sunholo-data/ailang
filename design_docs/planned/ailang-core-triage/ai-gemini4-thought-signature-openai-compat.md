# Gemini 4 thought_signature stripped on re-sent tool_calls via the OpenAI-compatible path (HTTP 400)

- **Date**: 2026-12-10
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `thought_signature`, `extra_content` across `internal/` and `design_docs/`; `ThoughtSignature` in `internal/ai/gemini/`; `extra_content` in `internal/ai/openai/`. No existing doc covers the OpenAI-compatible half. none found.
- **Estimate**: not a direct fix — touches wire types, `std/ai.ToolCall` surface, and two client paths

**Why**: Half-solved already, and the report's framing hides a design choice. The **native** Gemini Step path already preserves the signature: it rides in the tool-call ID (`toolCallID`/`splitToolCallID`, `internal/ai/gemini/types.go:126-135`, comment at `types.go:76-80`; tests in `internal/ai/gemini/thought_signature_test.go`). The gap is the **OpenAI-compatible** path: Gemini 4 returns `extra_content.google.thought_signature` on assistant `tool_calls`, and `internal/ai/openai/step.go`'s `ChatStepToolCall` has no such field, so it is dropped on parse and the re-sent history 400s. Two acceptable remedies: (a) extend `std/ai.ToolCall`/`Message` with provider-opaque metadata (a public type change — `std/ai` is experimental tier, so allowed, but it is a surface change and needs a round-trip story through `runTools`), or (b) apply the native path's ride-in-ID trick to the OpenAI-compatible client. The report prescribes (a); (b) exists in-tree and needs no surface change. That is row 3 of the rubric (more than one acceptable way), plus row 4 (public surface of `std/ai.ToolCall` if (a)). Design doc should pick one, reconcile with the native ID scheme, and pin a Gemini-4 multi-turn fixture.
