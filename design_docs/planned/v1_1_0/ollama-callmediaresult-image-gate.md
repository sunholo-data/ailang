# std/ai.callMediaResult — Image parts degrade to legacy vision input on vision-capable non-Gemini models (Ollama first)

**Status**: Planned
**Target**: v1.1.0 (post-1.0 queue; does not gate the v1.0.0-rc)
**Priority**: P1 (Medium) — blocks a production consumer's "100% local AI" goal (eparse OCR); no in-flight sprint depends on it
**Estimated**: ~1 week (M0 probe ~0.5d · Phase 1 gate + degrade ~2d · Phase 2 parity/unit tests ~2.5d · Phase 3 docs + example ~1.5d, 2× the naive ~2.5-day estimate)
**Dependencies**: None new — rides [M-STD-AI-GEMINI-FILE-SLICING](../v0_60_7/std-ai-gemini-file-slicing.md) (merged on dev: `MediaPart`, `Message.media`, `callMediaResult`, `MediaCallResult` all verified present, Verification Log #1/#9)

> **Provenance**: merged triage row PR #2509 —
> [ailang-core-triage/ollama-callmediaresult-image-gate.md](../ailang-core-triage/ollama-callmediaresult-image-gate.md).
> Reporter: sunholo/eparse (message `inbox_1796035972773_40680191`), repro `ollama/gemma4:e4b`, goal
> "100% local AI" — local OCR of image attachments through `std/ai.callMediaResult`. This doc is the
> follow-up ruling the triage asked for: it resolves the ruling doc's internal contradiction and picks
> the capability source for "model supports vision".
>
> **Scope shape**: stdlib-behaviour + Ollama provider-adapter change — **no new syntax, no
> parser/typechecker/codegen work, no new AILANG type** (`MediaCallResult` shape is unchanged). The
> Conflict Surface section is therefore a compatibility surface, not a grammar surface.

## Verification Log

Every behavioural claim below was checked against the current dev tree this session, not assumed.

| # | Claim | Method | Result |
|---|-------|--------|--------|
| 1 | The typed media surface is live: `MediaPart` variant, `Message.media`, `MediaCallResult = {text, input_tokens, output_tokens}`, `callMediaResult` builtin | Read [`std/ai.ail:89-117,182-189`](../../../std/ai.ail#L89-L189) | **Confirmed** — M-STD-AI-GEMINI-FILE-SLICING is implemented on dev; this doc changes gate *behaviour*, not shape |
| 2 | The multi-turn path accepts Image parts on Ollama: `Step` routes each `Message` through `ai.ExtractLegacyImages("ollama", m)` | Read [`internal/ai/ollama/step.go:382`](../../../internal/ai/ollama/step.go#L382) | **Confirmed** — vision input via `std/ai.step` is real today |
| 3 | The single-shot path refuses: `Client.Generate` calls `ai.RejectUnsupportedInputMedia("ollama", req)`, failing the whole call with non-retryable `CapabilityNotSupported` when `req.InputMedia` is non-empty | Read [`internal/ai/ollama/client.go:140`](../../../internal/ai/ollama/client.go#L140), [`internal/ai/media.go:536-545`](../../../internal/ai/media.go#L536-L545) | **Confirmed** — the reporter's repro is the expected failure, not a bug in the repro |
| 4 | The same single-shot gate fires in **all five** non-Gemini providers — Ollama is not special-cased | `grep -n "RejectUnsupportedInputMedia" internal/ai/*/*.go` → `anthropic/client.go:209`, `openai/client.go:85`, `openrouter/client.go:172`, `configdriven/provider.go:88`, `ollama/client.go:140` | **Confirmed** — a provider-only patch to Ollama leaves four loud gates; a shared helper patch (this design) is the systemic fix |
| 5 | `ExtractLegacyImages` accepts default-resolution Image parts and fails closed on File parts, explicit `Resolution`, slicing options, and non-user roles — but performs **no model-vision check** (it converts for any model) | Read [`internal/ai/media.go:502-534`](../../../internal/ai/media.go#L502-L534) | **Confirmed** — the shared degrade helper exists; the missing piece is the capability check, which is single-shot-path-only work |
| 6 | `wire.GenerateRequest` (`/api/generate` body) has **no `images` field** today — the degrade needs a wire addition | Read [`internal/ai/ollama/wire/types.go:31-40`](../../../internal/ai/ollama/wire/types.go#L31-L40) (negative-existence claim, freshly read this session; `Message.Images []ImageData` on `/api/chat` is at types.go:77) | **Confirmed** — `Images []ImageData json:"images,omitempty"` must be added; whether the reporter's ollama version honours it is an M0 probe item (see Deferred Decisions), NOT a verified fact |
| 7 | Ollama's `/api/tags` capabilities field is **already decoded** (`ListModelResponse.Capabilities []string`, types.go:136) and `/api/tags` is **already called** (`Client.CheckConnection` via `c.client.List`, client.go:101) | Read [`internal/ai/ollama/wire/types.go:124-137`](../../../internal/ai/ollama/wire/types.go#L124-L137), client.go:101; parity fixture shows `capabilities:["completion","tools"]` on a text-only tag ([`wire_parity_test.go:259`](../../../internal/ai/ollama/wire_parity_test.go#L259)) | **Confirmed** — the recommended capability source needs no new client endpoint; the exact `"vision"` value on the reporter's server is an M0 probe item |
| 8 | **No `/api/show` call exists** in the Ollama client | `grep -rn "Show\|/api/show" internal/ai/ollama/` (negative-existence claim, freshly grepped) | **Confirmed empty** — the reporter's suggestion would need a new wire client method; `/api/tags` needs none |
| 9 | `internal/modelreg/models.yml` has **no vision/modality field** — "vision" appears only in free-text `notes`/`description` strings | `grep -n "vision" internal/modelreg/models.yml` → hits at :1557 (claude-opus-5 notes), :6026 (ollama-gemma4-26b notes "Tools + thinking + vision capabilities"), :6031/:6674 (tags/descriptions); read `ModelSpec` fields at [`internal/modelreg/models.go:18-39`](../../../internal/modelreg/models.go#L18-L39) — no modality key | **Confirmed** — the registry-side alternative is a real, unbuilt decision (the same gap flagged by the attachments triage) |
| 10 | Ollama accepts **arbitrary local tags**: `bareModel` only strips the `"ollama:"`/`"ollama/"` routing prefix, and `GuessProvider` routes any `ollama/…` name to this provider | Read [`internal/ai/ollama/step.go:232-244`](../../../internal/ai/ollama/step.go#L232-L244), [`internal/ai/config.go:57-63`](../../../internal/ai/config.go#L57-L63) | **Confirmed** — a models.yml-only gate cannot classify unregistered local tags; the call-time probe can |
| 11 | **No new error code is needed**: `ModelNoVision` (v0.30.0, "model cannot accept vision input") and `CapabilityNotSupported` both exist in the canonical enum | Read [`internal/ai/errors.go:40-44`](../../../internal/ai/errors.go#L40-L44); live precedent: `configdriven/step.go:33` returns `ModelNoVision` for image input a provider cannot accept | **Confirmed** — no `MODxxx`/`Exxx` allocation in this design |
| 12 | Usage already flows on the single-shot path: `CallMediaResult` returns the full `ai.Response` (`InputTokens`/`OutputTokens` from `usageMetadata`/`Metrics`), and `MediaCallResult` is encoded from it | Read [`internal/ai/media.go:549-577`](../../../internal/ai/media.go#L549-L577) (`Handler.CallMediaResult`), ollama `tokens.go` metrics mapping | **Confirmed** — the degrade changes *which wire field* the images ride, nothing about metering |
| 13 | The ruling doc's tension is exactly as the triage states: Transport says "Everywhere — Image parts … degrade to today's exact wire behavior … on every provider that already supports images"; Non-Goals say "Anthropic/OpenAI/OpenRouter/Ollama file-slicing implementations — they get the typed decode + loud CapabilityNotSupported" | Read [`v0_60_7/std-ai-gemini-file-slicing.md`](../v0_60_7/std-ai-gemini-file-slicing.md) Transport + Non-Goals sections | **Confirmed** — and the Non-Goal names *file-slicing* implementations, which never intended to refuse plain **Image** input; this doc rules the Transport line governs Image parts |
| 14 | `step`'s image path does **no** model-vision check either — a text-only tag gets the images sent to `/api/chat` regardless (server-side failure/ignore, not a typed gate) | Read [`internal/ai/ollama/step.go:377-388`](../../../internal/ai/ollama/step.go#L377-L388) | **Confirmed** — pre-existing gap, explicitly out of scope here (Non-Goals) but recorded so the implementer does not "fix" it mid-sprint |
| 15 | The AILANG *shapes* in this doc's examples compile: the `match e.code { "ModelNoVision" => … }` dispatch (Example 1) and the Image/File constructions incl. the deliberately-invalid `resolution: "high"` (Example 2 — construction compiles, the effect boundary rejects it, exactly the ruling table's third row) | Live `ailang check` (twice): a module with Example 1's match shape → `✓ No errors found!`, exit 0; a module with Example 2's three constructions → `✓ No errors found!`, exit 0. An earlier draft's `case e.code { … }` syntax was **rejected** by the same check (`PAR_UNEXPECTED_TOKEN … expected =>, got .`) and corrected — the gate does bite. Helper names (`useText`, `routeToGemini`, …) are illustrative call-sites, not stdlib claims | **Confirmed** — the first draft of Example 1 did not compile; the shipped shapes do |

**Conclusion**: the triage row is accurate. `callMediaResult` rejects all typed media on every non-Gemini
provider while `step` accepts Image parts — the ruling doc's own Transport section says that should
degrade, and the single-shot gate is the only piece missing.

## Problem Statement

A merged-triage-reported inconsistency (PR #2509), plus a production consumer blocked behind it:

1. **Provider-path inconsistency.** `std/ai.step` accepts Image parts on Ollama
   (`step.go:382` → `ExtractLegacyImages`), but `std/ai.callMediaResult` fails the entire call
   with `CapabilityNotSupported` on the same model, same images (`client.go:140` →
   `RejectUnsupportedInputMedia`). Same provider, same input, opposite verdicts — and the same
   single-shot gate fires on anthropic/openai/openrouter/configdriven (Verification Log #4).
2. **The ruling doc contradicts itself.** M-STD-AI-GEMINI-FILE-SLICING's Transport section
   promises Image parts degrade to legacy inline/base64 vision input "on every provider that
   already supports images"; its Non-Goals section was read (and implemented) as "loud
   `CapabilityNotSupported`" for the other four providers. The implementation followed the
   second line; the reporter's request is the first. A ruling must pick one.
3. **A consumer is blocked.** sunholo/eparse wants local OCR of image attachments ("100% local
   AI") via a local vision model (`ollama/gemma4:e4b`, repro in `inbox_1796035972773_40680191`).
   Today every route to a local vision model through `std/ai` single-shot calls is closed.

**Impact:** eparse (primary, via `ailang_parse` — see Downstream Ask), any AILANG agent doing local
image understanding, and the benchmark harness's local-vision lanes (`ollama-granite3-2-vision`,
`ollama-paddleocr-vl` exist in models.yml but are unreachable from `callMediaResult`). Severity:
feature gap on a shipped typed surface with a live consumer asking — significant, not
language-blocking.

## Goals

**Primary Goal:** on the single-shot path, let Image parts degrade to legacy inline/base64 vision
input on any provider whose model supports vision (Ollama first), while File parts, explicit
`resolution`, and slicing options stay Gemini-only loud `CapabilityNotSupported` — resolving the
ruling doc's contradiction in favour of its Transport "Everywhere" line.

**Success Metrics:**
- `callMediaResult("describe this image", [Image({source, mime, resolution: ""})], "")` against
  `ollama/gemma4:e4b` returns `Ok(MediaCallResult{text, input_tokens, output_tokens})` — locally,
  no cloud call, deterministic seed already on the wire.
- The same call against a text-only local tag (e.g. `qwen3:8b`) still fails loudly —
  `Err(AIError{code:"ModelNoVision"})`, never a silent drop of the image.
- File parts / explicit resolution / slicing options on Ollama keep failing
  `Err(AIError{code:"CapabilityNotSupported"})` byte-for-byte with today's messages.
- `MediaCallResult` shape unchanged; `std/ai.ail` types unchanged (comment updates only).
- eparse's `layout_ai.describeImages` has a viable stdlib path to a local vision model (one
  migration decision, Downstream Ask — no stdlib change required for it).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| **D1: The Transport "Everywhere" line governs Image parts** — single-shot Image parts degrade to legacy inline/base64 input on any vision-capable provider; File parts, explicit `resolution`, and slicing options remain Gemini-only with the existing loud `CapabilityNotSupported` | This is the ruling the whole report turns on: picking the Non-Goals line instead keeps eparse blocked and leaves the step/callMediaResult inconsistency in place as documented behaviour | **human** (contradicts a shipped doc's Non-Goals reading; this doc IS the ruling vehicle) | design | **high** (freezes gate semantics across five providers) |
| **D2: Capability source = Ollama's own `/api/tags` `capabilities` field, probed call-time and fail-loud** — not a `models.yml` modality field, not `/api/show` (reporter's suggestion) | The gate's contract depends on it: models.yml cannot see arbitrary local tags (Verification Log #10), and a wrong "vision" answer silently drops images into a text model or silently blocks a vision one | **human** (recommended here; the alternative is stated below and the attachments triage consumes whichever registry decision lands) | design | **med** |
| **D3: Text-only models keep today's fail-loud behaviour, surfaced as the existing `ModelNoVision` code** (not a new code; `CapabilityNotSupported` remains for File/resolution/slicing) | Error-code choice is wire-visible to consumers matching on codes; `ModelNoVision` is the v0.30.0 code allocated for exactly "model cannot accept vision input" | agent (code reuse, no allocation) — ratified by this doc | design | low |
| **D4: Degrade helper is shared, rollout is Ollama-first** — the capability-checked degrade lives in `internal/ai/media.go` next to `RejectUnsupportedInputMedia`; anthropic/openai/openrouter adopt it per-provider later, each gated on their own capability source | A helper shaped Ollama-only would hand-roll the same four-provider patch later (the incremental special-casing anti-pattern); a provider-shaped helper means each adapter only supplies its capability source + wire mapping | agent | design | med |
| **D5: `step`'s missing model-vision check is out of scope** — recorded (Verification Log #14), not fixed here | Touching the multi-turn gate changes tool-loop behaviour for every existing step caller in one stroke; it deserves its own conflict-surfaced design | **human** | design | low (to *not* do) |

### Design Freeze

All five decisions are settled by this doc and must be ratified together (D1 is the ruling; D2 is
the recommendation with the stated alternative; none breaks AILANG source):

- [x] D1 — Transport "Everywhere" line governs: Image parts degrade on vision-capable providers;
      File/resolution/slicing stay Gemini-only loud failures.
- [x] D2 — capability source: Ollama `/api/tags` `capabilities` (call-time, fail-loud). Alternative
      considered: `models.yml` modality field — see Capability Source for why it loses for this gate
      (and remains the right decision for the attachments triage's *dispatcher* need).
- [x] D3 — text-only model + Image input → `ModelNoVision` (existing code, v0.30.0 discipline);
      no new error code.
- [x] D4 — shared helper in `internal/ai/media.go`, Ollama-first rollout.
- [x] D5 — step path untouched.

## Solution Design

### Overview

Replace `RejectUnsupportedInputMedia`'s blanket refusal in the Ollama single-shot path with a
capability-checked degrade: if the target tag advertises vision (via `/api/tags` `capabilities`),
default-resolution Image parts are converted to legacy `ImagePart`s and ride `/api/generate`'s
`images` field — exactly what `step` already does on `/api/chat` (`step.go:382`), so the two paths
converge on one verdict per provider. File parts, explicit `resolution`, and slicing options keep
today's exact `CapabilityNotSupported` messages. A tag that does not advertise vision (or a server
whose `/api/tags` response carries no capabilities field) keeps a loud failure — now
`ModelNoVision`, the code that exists for precisely this condition.

`MediaCallResult`, `MediaPart`, `Message`, and `callMediaResult`'s signature are untouched: the
std/ai surface already carries everything; this is gate + wire work.

### The ruling (D1), stated precisely

`std-ai-gemini-file-slicing.md`'s Transport section wins for **Image** input on the single-shot
path; its Non-Goals section wins for **File** input and all slicing controls:

| Input, single-shot, non-Gemini provider | v1.0.0-rc behaviour | v1.1.0 behaviour (this doc) |
|---|---|---|
| Image part, `resolution: ""`, vision-capable model | `Err(CapabilityNotSupported)` | degrade to legacy inline/base64 vision input |
| Image part, `resolution: ""`, text-only model | `Err(CapabilityNotSupported)` | `Err(ModelNoVision)` — still loud, still non-retryable, no silent drop |
| Image part with explicit `resolution` | `Err(CapabilityNotSupported)` | unchanged — `Err(CapabilityNotSupported)` |
| File part (any options) | `Err(CapabilityNotSupported)` | unchanged — `Err(CapabilityNotSupported)` |
| File part with slicing options | `Err(CapabilityNotSupported)` | unchanged — `Err(CapabilityNotSupported)` |
| Media on non-user roles (multi-turn only) | n/a (step path, out of scope) | unchanged |

The reading that makes the ruling doc self-consistent: its Non-Goal names *file-slicing*
implementations for the other providers — refusing `File`+`options` was always the intent — and
nothing in that section ever proposed refusing plain **Image** input that the provider's own chat
endpoint already accepts. The single-shot blanket gate was the implementation shortcut, not the design.

### Capability source (D2): recommendation and alternative

**Recommendation — Ollama's own `capabilities` field on `/api/tags`, probed call-time, fail-loud:**

1. **Coverage.** Ollama accepts arbitrary tags (`bareModel` strips only the routing prefix;
   any pulled model is callable, Verification Log #10). A `models.yml`-sourced gate classifies
   only registered rows — every unregistered local tag would need a policy, and "unregistered →
   text-only" silently blocks eparse's next model pull, while "unregistered → vision" silently
   drops images into text models. The server that will actually run the tag is the only source
   that knows.
2. **The wire already carries it, and we already decode it.** `ListModelResponse.Capabilities`
   ([`wire/types.go:136`](../../../internal/ai/ollama/wire/types.go#L136)) is live, and
   `Client.CheckConnection` already exercises `/api/tags` (`client.go:101`). The parity fixture
   even shows the vocabulary: `["completion","tools"]` on a text-only tag
   ([`wire_parity_test.go:259`](../../../internal/ai/ollama/wire_parity_test.go#L259)) — a
   vision-capable tag is expected to add `"vision"`. Confirming that value on the reporter's
   server (and the ollama version floor that emits it) is the M0 probe.
3. **Cheaper than the reporter's `/api/show`.** `/api/show` would need a new wire client method
   (none exists — Verification Log #8) and is per-model, so a call-time gate would pay one GET
   per tag. `/api/tags` is one GET listing every local tag; the probe caches per `Client` with the
   tag digest as key, refreshing on miss.
4. **Fail-loud default.** Capabilities field absent (older server), tag missing from the list
   (pulled after cache), or no `"vision"` value → the model is treated as text-only → loud
   `ModelNoVision`. No optimistic pass-through, matching the `reasoning_capability.go` discipline
   ("unknown capability is not an optimistic pass-through").

**Alternative — a `models.yml` modality field (`vision: true|false` or `input_modalities: [text, image]`):**
the right decision for the *attachments* triage
([task-input-attachments-and-image-read.md](../ailang-core-triage/task-input-attachments-and-image-read.md)),
whose consumer is the **dispatcher** refusing image-attachment tasks to text-only models *before*
scheduling — a static, cross-provider, registry-shaped need that a runtime probe cannot serve
(tasks are routed before any provider call). One registry decision there serves that row; but for
*this* gate the call-time probe is strictly better (coverage + freshness + no registry churn for
every local tag). The two are complementary, not competing: if a models.yml modality field lands,
Ollama's probe still wins call-time truth for local tags; the field should be added for the
dispatcher's need, not this gate's. If a reviewer overrides D2 to the registry field anyway, the
gate MUST then define unregistered-tag policy explicitly (recommendation: unregistered → loud
`ModelNoVision`, never an optimistic vision assumption).

### Architecture

**Components:**
1. **Capability probe** (`internal/ai/ollama/capabilities.go`, new): `supportsVision(ctx, tag)` —
   GET `/api/tags` (existing `wire.Client.List`), match `bareModel(tag)` against `ListModelResponse.Name`,
   check `Capabilities` for `"completion"` AND `"vision"` (an embedding tag can advertise vision — M0). Cached per `Client` keyed by `name+digest`; absent
   capabilities field or unknown tag → `false` (which the caller turns into the loud error, never
   a silent drop).
2. **Shared degrade helper** (`internal/ai/media.go`): `ExtractLegacyInputMedia(provider string,
   req *Request, visionCapable func() bool)` — or a sibling `SplitLegacyInputMedia` returning
   `(images []ImagePart, err *AIError)`. Reuses `ExtractLegacyImages`' per-part rules verbatim
   (File/resolution/slicing → `CapabilityNotSupported`; non-user roles are single-shot-impossible
   but the helper still fails closed on them), adds the one check `ExtractLegacyImages` lacks:
   Image parts on a non-vision-capable model → `ModelNoVision`. `RejectUnsupportedInputMedia`
   stays for the providers that have not adopted the helper (D4: anthropic/openai/openrouter/
   configdriven keep today's exact behaviour until each lands its own capability source).
3. **Wire field** (`internal/ai/ollama/wire/types.go`): `GenerateRequest.Images []ImageData
   json:"images,omitempty"` — same `ImageData` type the chat path uses; base64 encoding is the
   existing `encoding/json` behaviour (`ImageData []byte`, types.go:26).
4. **Ollama `Generate`** (`internal/ai/ollama/client.go:140`): the gate call becomes
   `ExtractLegacyInputMedia("ollama", req, probe)`; on success the returned images attach to
   `genReq.Images` alongside the existing request build.

### Implementation Plan

**M0: live probe + freeze** (~0.5 day)

> **M0 partial result (attended, 2026-11-30, rig ollama 0.40.17, `GET /api/tags`):** the
> `capabilities` field is present on every tag. `gemma4:e4b` → `[completion, vision, audio, tools,
> thinking]`; text-only `qwen3:8b` → `[completion, tools, thinking]`; the fine-tuned
> `gemma4-12b-ailang-p5c` → `[completion, tools, thinking]` (derived model LOST vision — a real
> fail-loud case). **Design correction:** `embeddinggemma-2` → `[embedding, vision, audio]`, so
> "has `vision`" alone is wrong: the probe must require **`completion` AND `vision`**, and an
> embedding-only tag with `vision` gets `ModelNoVision` (add a capabilities_test fixture for it).
> Still open for M0: `/api/generate` with `images` on `gemma4:e4b` (not run attended — it loads a
> model on a shared rig).
- [ ] Against the reporter's Ollama server (or the rig's, `ollama 0.33.1` measured 2026-08-28):
      GET `/api/tags` with `gemma4:e4b` and a known text-only tag pulled; record the exact
      `capabilities` values (expected: vision tag carries `"vision"`; confirm the version floor
      that emits the field).
- [ ] POST `/api/generate` with `images: [base64]` on `gemma4:e4b`; confirm 200 + a description
      (the `images` field on the generate endpoint is documented by Ollama but is NOT verified
      against the reporter's server version — Verification Log #6 flags this explicitly).
- [ ] Same request against a text-only tag; record the server's own failure mode (informs the
      error-classification table, not the gate — our gate fires first).
- [ ] Record probe output in this doc's follow-up; only then freeze the wire field + capability
      vocabulary in code.

**Phase 1: helper + probe + degrade** (~2 days)
- [ ] `internal/ai/media.go`: `ExtractLegacyInputMedia` (or sibling) next to
      `RejectUnsupportedInputMedia`; per-part rules copied from `ExtractLegacyImages`
      (do NOT refactor `ExtractLegacyImages` itself — the step path is frozen, D5).
- [ ] `internal/ai/ollama/capabilities.go`: probe + cache; errors from `List` surface as
      `AIError` (`CodeInternal`, non-retryable) — a failed probe never degrades to "assume vision".
- [ ] `internal/ai/ollama/wire/types.go`: `GenerateRequest.Images`.
- [ ] `internal/ai/ollama/client.go`: swap the `RejectUnsupportedInputMedia` call for the
      capability-checked degrade; attach `genReq.Images`.
- [ ] `std/ai.ail`: comment blocks on `callMediaResult`/`MediaPart` updated to name the
      per-provider rule (vision-capable → inline degrade; text-only → `ModelNoVision`;
      File/resolution/slicing → Gemini-only). No type changes.

**Phase 2: tests** (~2.5 days)
- [ ] `internal/ai/ollama/capabilities_test.go`: wiregolden `/api/tags` fixtures — vision tag,
      text-only tag, missing capabilities field, unknown tag, `List` transport error.
- [ ] `internal/ai/media_test.go`: helper matrix — all rows of the ruling table above, plus
      non-user-role media (fails closed) and mixed Image+File parts (File still loses loudly).
- [ ] `internal/ai/ollama/wire_parity_test.go` + `testdata/wire/generate.json`: generate-with-images
      golden (vision path sends `images`; text-only path sends no request at all — the gate fires
      client-side); `client_test.go` full-call fixtures for both verdicts.
- [ ] Regression: `step` path fixtures byte-identical (D5 — prove the multi-turn gate was untouched).

**Phase 3: example + docs** (~1.5 days)
- [ ] `examples/runnable/` example calling `callMediaResult` with an Image part (stub-runnable via
      `--ai-stub`; the existing media fixtures already key by part shape).
- [ ] `docs/docs/recipes/*` vision-recipe note: local vision via `callMediaResult` +
      `ollama/<vision-tag>`; `llms.txt` regeneration if the recipe surface changes.

### Files to Modify/Create

**New files:**
- `internal/ai/ollama/capabilities.go` (~70 LOC) — `/api/tags` vision probe + per-Client cache
- `internal/ai/ollama/capabilities_test.go` (~120 LOC) — wiregolden `/api/tags` fixtures
- `examples/runnable/ai_local_vision.ail` (~40 LOC) — Image part → `callMediaResult` on a local tag

**Modified files:**
- `internal/ai/media.go` (+~55/-0 LOC) — capability-checked degrade helper; `RejectUnsupportedInputMedia` unchanged for unadopted providers
- `internal/ai/media_test.go` (+~90 LOC) — helper matrix
- `internal/ai/ollama/wire/types.go` (+2 LOC) — `GenerateRequest.Images`
- `internal/ai/ollama/client.go` (+~25/-3 LOC) — gate swap + wire attach
- `internal/ai/ollama/wire_parity_test.go` (+~40 LOC) — generate-with-images parity case
- `internal/ai/ollama/client_test.go` (+~60 LOC) — full-call verdicts
- `std/ai.ail` (comments only) — per-provider rule documented at `callMediaResult`

## Examples

### Example 1: eparse's ask — local OCR of an image attachment, single-shot with usage

**Before (v1.0.0-rc, fails on every non-Gemini provider):**
```ail
let img = Image({ source: png_b64, mime: "image/png", resolution: "" })
match callMediaResult("OCR every line of this receipt", [img], "") {
  Ok(r)  => useText(r.text)
  Err(e) => -- ollama: "CapabilityNotSupported: callMediaResult / typed media input is not supported (use Gemini)"
    fallbackToCloud(e)          -- the only path today: a cloud vision model
}
```

**After (v1.1.0, `ollama/gemma4:e4b`)** — verified with a live `ailang check` (Verification Log #15):
```ail
let img = Image({ source: png_b64, mime: "image/png", resolution: "" })
match callMediaResult("OCR every line of this receipt", [img], "") {
  Ok(r)  => useText(r.text),    -- local model; r.input_tokens / r.output_tokens carry the measured cost
  Err(e) => match e.code {
    "ModelNoVision"          => pullVisionModelAndRetry(e),  -- typed: the TAG lacks vision, not the API
    "CapabilityNotSupported" => routeToGemini(e),           -- File/resolution/slicing: still Gemini-only
    _                         => surfaceFailure(e)
  }
}
```

### Example 2: what deliberately does NOT change

```ail
-- All three still fail loudly on Ollama, byte-for-byte with v1.0.0-rc:
File({ uri: "gs://eu-bucket/report.pdf", mime: "application/pdf", resolution: "", options: "" })
Image({ source: png_b64, mime: "image/png", resolution: "high" })
File({ uri: "https://example.com/x.xlsx", mime: "...spreadsheetml.sheet", resolution: "",
        options: "{\"sheet_index\":0}" })
-- → Err(AIError{code:"CapabilityNotSupported", retryable:false}) each; the Gemini-only line stands.
```

## Downstream Ask: sunholo/ailang_parse `layout_ai.describeImages` (scoped, one paragraph)

`ailang_parse`'s `layout_ai.describeImages` calls **text-only** `std/ai.call` — a prompt string, no
media parameter — so even after this fix it cannot feed an image to a local vision model: the
builtin it uses has no media parameter to degrade. Two shapes resolve it: (a) a new text-returning
media-call variant (`callWithMedia(prompt, media) -> Result[string, AIError]`), or (b) migrating
`describeImages` to the existing `callMediaResult`, whose `.text` field is exactly the string
`call` would have returned. **This doc scopes (b) as the recommendation and requires no stdlib
work**: `MediaCallResult` already carries `text` first-class, the `input_tokens`/`output_tokens`
fields are a bonus (parse-adjacent cost telemetry), and a new text-only variant would add stdlib
surface to subtract a record field. The migration itself is one call-site change in the external
`sunholo/ailang_parse` repo (out of scope here — AILANG docs cover the stdlib side only), and it
completes eparse's "100% local AI" chain: image attachment → `callMediaResult` →
`ollama/gemma4:e4b` → text, no cloud call. If `ailang_parse` later wants the JSON-schema-enforced
variant, that is the ruling doc's already-queued `callJsonResultMedia` future work, not a new ask.

## Success Criteria

- [ ] `callMediaResult` with a default-resolution Image part against a vision-advertising local tag returns `Ok(MediaCallResult)` — asserted in `client_test.go` with a wiregolden `/api/tags` + `/api/generate` fixture pair
- [ ] The generate wire request carries `images` (base64 array) — asserted in `testdata/wire/generate.json` parity golden
- [ ] Same call against a tag without `"vision"` in `capabilities` → `Err(AIError{code:"ModelNoVision", retryable:false})`; image never reaches the wire
- [ ] `/api/tags` response with no `capabilities` field → same loud `ModelNoVision` (fail-loud default, no optimistic pass-through)
- [ ] File parts, explicit `resolution`, slicing options on Ollama → `CapabilityNotSupported`, messages byte-identical to v1.0.0-rc (fixture-pin the message strings)
- [ ] `step` path fixtures byte-identical (D5: multi-turn gate untouched)
- [ ] anthropic/openai/openrouter/configdriven Generate gates byte-identical (D4: Ollama-first rollout, nothing else moves)
- [ ] `std/ai.ail` type surface unchanged (`ailang check std/ai.ail` clean); comment blocks name the per-provider rule
- [ ] M0 probe output recorded (capabilities values + generate-with-images behaviour on the measured server) before the wire field freezes
- [ ] All tests passing (`make test`; `make test-core` unaffected); docs updated

## Testing Strategy

**Unit tests:**
- `capabilities_test.go`: vision tag / text-only tag / missing capabilities field / unknown tag /
  `List` transport error (→ `AIError`, never "assume vision").
- `media_test.go`: helper matrix — every row of the ruling table, mixed Image+File parts, non-user
  roles fail closed, empty `InputMedia` short-circuits with no probe call.

**Integration tests:**
- `wire_parity_test.go` + `testdata/wire/generate.json`: generate-with-images golden (request shape
  on the wire) and the text-only verdict (no request emitted).
- Full-call fixtures in `client_test.go`: both verdicts end-to-end through `Client.Generate`.

**Regression-surface tests:**
- One test per "Programs that MUST still work" entry below; the File/resolution/slicing message
  strings are fixture-pinned so a wording drift is a visible failure, not test churn.

**Manual testing:**
- M0 live probe items (three, listed above) against a real Ollama server; recorded in this doc's
  follow-up before the wire field freezes. A single manual `callMediaResult` OCR round-trip on
  `gemma4:e4b` closes the sprint.

## Compatibility Surface

No syntax, typechecker, or codegen positions change — the risk surface is **gate behaviour** and
one **wire field**, both internal:

| Position | v1.0.0-rc form | v1.1.0 form |
|---|---|---|
| `callMediaResult(prompt, [Image(...)], "")` on Ollama | `Err(CapabilityNotSupported)` | `Ok(MediaCallResult)` on vision tags; `Err(ModelNoVision)` on text-only tags |
| `callMediaResult(prompt, [File(...)], _)` on Ollama | `Err(CapabilityNotSupported)` | unchanged (byte-identical) |
| Same calls on anthropic/openai/openrouter/configdriven | `Err(CapabilityNotSupported)` | unchanged (D4) |
| `wire.GenerateRequest` JSON | no `images` key | `"images"` present iff media degrades |

**Programs that MUST still work (regression fixtures):**
- `examples/runnable/ai_file_slicing.ail` — File parts + slicing options keep failing loudly off-Gemini
- `examples/runnable/ai_vision_input.ail` — step-path vision input (byte-identical)
- `examples/runnable/ai_tool_loop.ail`, `ai_caching.ail`, `ai_streaming.ail` — `Message` literals untouched
- `std/ai.ail` + `std/ai/streaming.ail` — `make test-core`

**What deliberately changes:** exactly one observable behaviour — single-shot Image parts on
vision-capable Ollama tags flip from `Err(CapabilityNotSupported)` to `Ok`, and text-only tags'
error code moves to `ModelNoVision` (still loud, still non-retryable — the invariant "no media
ever silently dropped" is preserved in both directions). Anything else that changes is a regression.

## Deferred Decisions

- Probe cache lifetime (per-Client map vs. per-call GET) — agent may choose; if cached, the cache
  key MUST include the tag digest so a re-pulled model refreshes
- Whether the probe's `List` failure surfaces as `CodeInternal` or a dedicated message prefix — agent
- Helper naming (`ExtractLegacyInputMedia` vs. `SplitLegacyInputMedia`) and whether it takes a
  `func() bool` or a narrow interface — agent
- Stub-fixture shape for the vision-degraded `callMediaResult` response (existing media fixtures
  key by part shape; whether an image-specific key is needed) — agent
- Example file name (`ai_local_vision.ail` vs extending `ai_vision_input.ail`) — agent
- Whether the recipe gets its own page or a section in the existing vision recipe — agent

## Non-Goals

- **File parts / explicit `resolution` / slicing options on non-Gemini providers** — stay loud
  `CapabilityNotSupported`, exactly the ruling doc's Non-Goals line (D1)
- **`step` path model-vision gating** — the multi-turn path's missing capability check
  (Verification Log #14) is recorded, not fixed: it changes tool-loop behaviour for every existing
  caller and needs its own conflict-surfaced design (D5)
- **anthropic/openai/openrouter/configdriven adoption** — the helper is shared (D4) but each
  adapter lands separately with its own capability source (vendor model matrix vs. models.yml
  field); none of them moves in this sprint
- **`MediaCallResult` shape changes** — untouched; usage already flows (Verification Log #12)
- **New error codes** — none; `ModelNoVision` (v0.30.0) and `CapabilityNotSupported` cover both
  verdicts (Verification Log #11)
- **`ailang_parse` migration** — external repo; scoped to one recommendation paragraph
  (Downstream Ask), not executed here
- **Image *generation* on Ollama** — `RequestsImage` keeps refusing (client.go:137); input and
  output vision are different capabilities

## Timeline

**Week 1** (~6.5 days):
- M0 probe (0.5d) → Phase 1 helper + probe + wire + gate swap (2d) → Phase 2 tests start (2.5d)

**Week 2** (~1.5 days + buffer):
- Phase 2 finish + Phase 3 example/docs (1.5d) → full `make test` + one manual live OCR round-trip

**Total: ~8 days** (2× the naive ~4-day estimate, per skill guidance)

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Reporter's ollama version does not emit `capabilities` (or emits it without `"vision"` for gemma4:e4b) | High — D2's source goes dry | M0 probe first; the fail-loud default degrades to today's exact behaviour (`Err`, no drop), and the probe abstraction leaves room for a `/api/show` fallback method without reshaping the gate |
| `/api/generate` ignores the `images` field on the measured server version (chat-only vision) | Med | M0 probe pins it before the wire field freezes; fallback is routing media-carrying single-shot calls to `/api/chat` (one message) — the measured 15-26s vs 0.6s scheduling gap makes this a last resort, recorded not chosen |
| Per-call `/api/tags` GET adds latency to every media call | Low | Local endpoint, ~ms; cache deferred-decision if measured as material |
| D1 ruling is read as re-litigating a shipped design | Med | This doc cites the ruling doc's own Transport text and scopes the change to Image input only; File/slicing stays exactly as shipped — nothing in M-STD-AI-GEMINI-FILE-SLICING's acceptance criteria moves |
| Helper drift between `ExtractLegacyImages` (step) and the new degrade (single-shot) | Med | Per-part rules are copied verbatim, not refactored; a fixture pins both paths' message strings so drift is a visible failure |
| eparse migrates `describeImages` before this lands and hits the old gate | Low | Downstream Ask names the precondition explicitly: the migration pays off only with this fix; sequencing is one line in the hand-off |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Axiom Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | All change inside `! {AI}`; the probe makes the gate *more* deterministic relative to the server's actual capabilities (no optimistic guessing); seed/options untouched |
| A2: Replayability | +1 | The degraded request (prompt + base64 images) is exactly what `step` already records today; the single-shot path becomes replayable-compatible with the multi-turn trace shape |
| A3: Effect Legibility | 0 | No new effects; everything stays inside `! {AI}` |
| A4: Explicit Authority | 0 | No ambient access; the probe is the same `/api/tags` endpoint `CheckConnection` already hits, same capability boundary |
| A5: Bounded Verification | +1 | The ruling table is fully enumerable (six rows) and every row is a fixture-pinned assertion; both verdicts are checkable without a live model |
| A6: Safe Concurrency | 0 | No concurrency change |
| A7: Machines First | +1 | The gate's verdict becomes machine-checkable against the server's own capability advertisement instead of a hardcoded provider list a program cannot query or reason about |
| A8: Minimal Syntax | +1 | Zero new syntax, zero new types, zero signature changes — one wire field, one helper, one gate swap |
| A9: Cost Visibility | +1 | `MediaCallResult.input_tokens/output_tokens` become *usable* on the local path (today the call cannot succeed at all); local-model pricing 0/0 keeps the cost telemetry honest |
| A10: Composability | +1 | `step`/`callResult`/`callJsonResult`/`callImage*` signatures untouched; the degrade converges single-shot and multi-turn on one verdict per provider |
| A11: Structured Failure | +1 | Both refusal modes stay typed and loud (`ModelNoVision` / `CapabilityNotSupported`); the fail-loud default on unknown capabilities closes the silent-drop trap in *both* directions |
| A12: System Boundary | +1 | The provider capability boundary (tag advertises vision or not) becomes an explicit, probed, error-carrying crossing instead of a compile-time provider allowlist that drifts from the local server |

**Net Score: +7** → **Decision: Proceed to implementation** ✅

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced; probe failures fail loud, never guess
- [x] A3 (Effects): no hidden side effects; the probe is the AI provider's own endpoint
- [x] A4 (Authority): no ambient access granted
- [x] A7 (Machines First): capability verdict is queryable and typed, not a prose convention

### Decision Thresholds

Net +7 ≥ +2 → **proceed**. No −1 on A1/A3/A4/A7.

## Related Documents

The auto-search hits on the scaffold (`m-debug-erasure-release-mode` 1.00, `m-cost2-dashboard…` 0.95,
`sprint-plan-m-ai-go-to-language` 1.00, …) were keyword noise on "ollama callmediaresult image
gate" — none is topically adjacent and they are not cited. The genuinely related documents, read
during drafting:

- [design_docs/planned/v0_60_7/std-ai-gemini-file-slicing.md](../v0_60_7/std-ai-gemini-file-slicing.md) — **the ruling doc**: this design resolves its Transport-vs-Non-Goals tension in favour of the Transport line, for Image input only; everything else it shipped stays byte-identical
- [design_docs/planned/ailang-core-triage/ollama-callmediaresult-image-gate.md](../ailang-core-triage/ollama-callmediaresult-image-gate.md) — the merged triage row (PR #2509) this doc executes, incl. its Suggested shape
- [design_docs/planned/ailang-core-triage/task-input-attachments-and-image-read.md](../ailang-core-triage/task-input-attachments-and-image-read.md) — shares the modality/capability-source decision surface; this doc's D2 recommendation scopes the *call-time* gate and leaves the *dispatcher*-shaped registry field to that row
- [design_docs/implemented/v0_30_0/m-std-ai-vision-input.md](../../implemented/v0_30_0/m-std-ai-vision-input.md) — the precedent: `ModelNoVision`, "typed error, never silent drop", and the per-provider vision discipline this design extends to the typed-media surface
- [design_docs/planned/ailang-core-triage/ollama-v1-default-timeout-vs-generation-timeout.md](../ailang-core-triage/ollama-v1-default-timeout-vs-generation-timeout.md) — nearby Ollama single-shot-path work; sequencing note: independent, no shared files beyond client.go (verify at sprint-planner)

Distinction note (duplicate gate): no existing doc covers single-shot Image-part degradation on
non-Gemini providers — verified by the triage row's search (`callMediaResult`/`RejectUnsupportedInputMedia`/
`capabilities` across `internal/`, `std/ai.ail`, `design_docs/`) and re-confirmed this session.

## References

- **Triage row**: PR #2509 — [ailang-core-triage/ollama-callmediaresult-image-gate.md](../ailang-core-triage/ollama-callmediaresult-image-gate.md)
- **Reporter**: sunholo/eparse, message `inbox_1796035972773_40680191` — "100% local AI", local OCR of image attachments; repro `ollama/gemma4:e4b`
- **Ruling doc**: [M-STD-AI-GEMINI-FILE-SLICING](../v0_60_7/std-ai-gemini-file-slicing.md) — Transport "Everywhere" line (governs) vs Non-Goals line (File/slicing stays loud)
- **Axiom reference**: [Design Axioms](/docs/references/axioms)
- **Ollama wire surface**: `/api/tags` `capabilities` (decoded, wire/types.go:136) — exact vocabulary on the reporter's server pinned by the M0 probe, deliberately not cited from memory

## Swarm Execution Contract (Optional — omit if single-agent)

Single-agent scope (one provider, one helper, shared test files) — no swarm split. If a sprint
planner splits M0 from Phases 1–3, the probe artifact is the hand-off: Phase 1 freezes wire
vocabulary only after M0's recorded output.

## Future Work

- **anthropic/openai/openrouter/configdriven adoption** of the shared degrade helper — each needs
  its own capability source (vendor model matrix or the models.yml modality field); D4's helper
  is shaped so each adapter supplies only those two things
- **step-path model-vision gating** — the multi-turn gap recorded at Verification Log #14 / D5;
  its own conflict-surfaced design
- **`models.yml` modality field for the dispatcher** — the attachments triage's decision, serving
  task routing (refuse image-attachment tasks to text-only models); explicitly NOT this gate's source
- **`callJsonResultMedia`** — already queued in the ruling doc's Future Work; would serve
  `ailang_parse` if its extraction wants schema-enforced output over local vision input
- **`/api/show` client method** — only if the M0 probe kills `/api/tags` capabilities on target
  servers; the probe abstraction leaves the room

---

**Document created**: 2026-11-30
**Last updated**: 2026-11-30