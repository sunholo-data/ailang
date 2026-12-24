# std/ai step calls send the `openrouter:` prefix to OpenRouter as part of the model name

- **Date**: 2026-09-15
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `rg -il "openrouter prefix model step" design_docs/`; `grep -rln "openrouter" design_docs/planned/`; `ls design_docs/planned/ailang-core-triage/` (prefix/step/rout/model) — no existing triage or design doc covers this defect; `none found` for the bug itself
- **Duplicate-of (partial)**: `design_docs/planned/v0_38_0/m-openrouter-eu-routing.md` already covers the `OPENROUTER_BASE_URL` testing hook the report asks for (lines 23, 97–99, 135)

## Verified reproduction

Ran live against OpenRouter with `AILANG v1.4.1 (9f6afb7)`; the TrimPrefix sites are
unchanged at current HEAD `dd782ebbd`, so dev behaves the same:

- `--ai openrouter:z-ai/glm-4.6` + per-call `stepWithStreamOptions("openrouter:z-ai/glm-4.6", ...)` → `ERR [ProtocolError]: openrouter:z-ai/glm-4.6 is not a valid model ID`
- Same `--ai`, per-call `stepWithStreamOptions("z-ai/glm-4.6", ...)` → `OK: finish=stop out=4`

The reporter's claim is confirmed exactly.

## Cause (code-verified)

`resolveRoute` (`internal/effects/ai_routes.go`, `resolveRoute`) only applies the
explicit `<provider>:`/`<provider>/` prefix split (branch 2) when
`len(c.routes) > 0`. With no secondary routes configured — the normal
single-`--ai` case — branch 1 short-circuits to `c.resolveModel(model)`, and
`makeModelResolver` (`cmd/ailang/ai_handlers.go`, `makeModelResolver`) passes
names unknown to models.yml through **verbatim**. The OpenRouter client
(`pkg/ai/openrouter/step.go`) then sends `openrouter:z-ai/glm-4.6` as `req.Model`
on the wire. Meanwhile the handler-bound default *was* trimmed at creation
(`cmd/ailang/ai_handlers.go` ~:339, `cmd/ailang/ai_prepare.go` ~:213), so the same
user-visible name works at `--ai` but breaks at per-call `step*` — the divergence
the report describes.

This contradicts the already-approved routing semantics in
`design_docs/planned/v1_2_0/m-ai-provider-surface-v1-2.md` (§ routing order,
"doc says" line 189): an explicit prefix matching a configured route **or the
primary bound provider** should dispatch with the stripped model. The code only
implements the stripped form when secondary routes exist.

## Corrections to the report

- **The `ollama:` half is not a bug.** `pkg/ai/ollama/step.go` (`bareModel`)
  strips `ollama:`/`ollama/` client-side before every API call, precisely so the
  routing prefix never reaches Ollama. The OpenRouter client lacks the
  equivalent — that asymmetry *is* the defect.
- **`OPENROUTER_BASE_URL` is already planned** in
  `design_docs/planned/v0_38_0/m-openrouter-eu-routing.md`; no new doc needed for
  that item.

## Why design-doc, not direct-fix

Two acceptable fixes at different layers, and the choice changes semantics
coverage (row 3 of the triage rubric):

1. **Effects layer**: strip the primary-provider prefix in `resolveRoute`'s
   no-routes path (~5–10 lines in `internal/effects/ai_routes.go`). Matches the
   v1-2 design doc's documented routing order, fixes all providers uniformly,
   and covers non-streaming `step*` variants too.
2. **Provider layer**: strip `openrouter:` in `pkg/ai/openrouter` mirroring
   ollama's `bareModel` (~3 lines). Smaller, but leaves the resolver-level
   divergence from the design doc in place and must be repeated per provider.

Either way the change exceeds `DIRECT_FIX_MAX_LINES` (2) and needs a test
(second file), and the design doc should also decide the prefix-split hazard:
`splitExplicitProviderPrefix` cuts at the first `:`, and OpenRouter slugs
legitimately contain `:` (`z-ai/glm-4.6:free`) — today that only fails to match
a route, but a naive "strip any known prefix" could eat a slug segment.

The doc can be small: one decision (fix layer), the reproduction above, and the
test plan (unit on `resolveRoute` no-routes path; live harness optional once
`OPENROUTER_BASE_URL` from m-openrouter-eu-routing lands).
