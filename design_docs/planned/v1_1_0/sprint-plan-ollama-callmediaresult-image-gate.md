# Sprint plan for single-shot vision input on Ollama

**Sprint ID** `M-OLLAMA-CALLMEDIARESULT-IMAGE-GATE`  
**Target** v1.1.0  
**Estimate** 8 working days, about 645 lines across implementation, tests, fixtures and documentation  
**Risk** Medium. The main dependency is a live Ollama endpoint with a vision and text model available.

Approved design [ollama-callmediaresult-image-gate.md](ollama-callmediaresult-image-gate.md).
Provenance [merged triage row](../ailang-core-triage/ollama-callmediaresult-image-gate.md) (PR #2509,
report `inbox_1796035972773_40680191` from sunholo/eparse). The coordinator checkout is
`coordinator/task-39aeb470`. The prior stage named `coordinator/task-506fa948` and its design file is
present in this checkout.

## Scope and rulings

- D1 makes default-resolution Image parts eligible for inline input on vision-capable providers.
  This sprint adopts the shared helper in Ollama. File parts, explicit resolution and slicing
  remain Gemini-only, with the existing loud `CapabilityNotSupported` on Ollama.
- D2 uses live `/api/tags` evidence for arbitrary local tags. A `models.yml` modality field is
  the considered alternative for pre-dispatch attachment routing. `/api/show` is the reporter's
  alternative to List if live evidence invalidates the chosen source.
- D3 keeps image requests to text-only models loud and non-retryable. The approved design changes
  the returned code from `CapabilityNotSupported` to `ModelNoVision` for that case.
- D4 leaves the Anthropic, OpenAI, OpenRouter and config-driven adapters for later adoption.
  D5 preserves the existing `step` behavior.
- Keep the `MediaCallResult` shape and token accounting. After the fix, `ailang_parse` can migrate
  `layout_ai.describeImages` from text-only `std/ai.call` to `callMediaResult` and read `.text`.
  The existing API covers the downstream need. The external migration is outside this sprint.

There are no open human-decision gates. M0 is an evidence prerequisite. The approved design's
Testing Strategy describes cases in prose, so this plan assigns `TST-OLLAMA-MEDIA` IDs to its
acceptance checks for the executor and evaluator.

## Baseline and estimate

The current Generate path uses the blanket gate. The step path already extracts typed images
and normalizes raw base64 and data URIs. The native wire already decodes `ListModelResponse.Capabilities`,
and Generate needs the new image field. The Ollama timeout triage overlaps in `client.go`; review
any intervening change there and preserve current timeout handling.

The velocity script saw one triage commit during the last seven days in this shallow checkout.
That sample cannot establish a rate or milestone completion history. The changelog records the
native wire migration and empty-stream fix on November 10. The eight-day estimate uses the design's
timeline and budgets roughly 81 changed lines per day as a planning target. No coverage baseline
was collected because `make` is unavailable here. Use the named branch and wire cases as the
coverage target.

## Registry reuse audit

`ailang pkg search vision` returned no packages. `ailang pkg search ollama` returned
`sunholo/ollama_stream` and `sunholo/email`. Inspection with `pkg info` and `pkg docs` showed
a chat-stream library and an email index, respectively. Each milestone records `none` for
registry reuse because it exercises or changes the existing built-in AI provider.

## Milestones

Split each multi-day milestone into short executor sessions with a focused check after each slice.
Dependencies follow milestone order.

### M0_LIVE_PROBE — Verify the live Ollama transport

**Estimate** 0.5 days, 35 implementation or documentation lines plus 0 test or fixture lines. Registry reuse is `none`. The probe measures the native Ollama endpoints directly.

Start from the approved design's partial `/api/tags` result on Ollama 0.40.17.
On an authorized Ollama endpoint with the models already available, record the server version,
exact model names and advertised capabilities, then send a small known OCR image to
`/api/generate` on `gemma4:e4b`. Use an image with a recognizable token absent from the prompt
so a generic HTTP 200 or plausible description cannot pass. Record the same direct request's
outcome on a text-only tag, including a possible ignored image. Record the oldest verified
version as evidence and leave an unverified version floor explicitly unknown. Put the evidence
in the design's M0 follow-up. If the endpoint is unavailable or evidence contradicts the selected
transport, report the blocker and end the run with M0 pending. Keep downstream milestones pending
until the probe succeeds or the design is revised.

- [ ] TST-OLLAMA-MEDIA-01 (manual): record server version and capabilities, image-dependent /api/generate output from gemma4:e4b, and the text-only control outcome before freezing the wire contract.

### M1_MEDIA_GATE — Validate and convert typed image parts

**Estimate** 1.5 days, 55 implementation or documentation lines plus 90 test or fixture lines. Registry reuse is `none`. This is a Go runtime helper for the built-in AI effect.

Add the provider-neutral single-shot degrade helper in `internal/ai/media.go` with table
tests in `internal/ai/media_test.go`. Keep the capability lookup lazy and error-capable. Validate
the entire media list before consulting it. Preserve image order and metadata. Use the legacy
single-shot error message from `RejectUnsupportedInputMedia` for unsupported Ollama shapes.
The single-shot helper consumes a request's role-free `InputMedia`. Pin non-user-role rejection
on the existing message extractor, or cover it in the new helper if it accepts a role-bearing
input. Keep the existing step extractor and provider gates in place.

- [ ] TST-OLLAMA-MEDIA-02 (helper tests): empty media bypasses the probe, while allowed default-resolution images retain order, bytes or source, and MIME metadata.
- [ ] TST-OLLAMA-MEDIA-03 (helper tests): File with or without slicing, explicit Image resolution, and mixed Image+File keep byte-identical CapabilityNotSupported and bypass probing. Existing non-user-role media refusal stays covered.
- [ ] TST-OLLAMA-MEDIA-04 (helper tests): a negative vision verdict returns non-retryable ModelNoVision, and a failed capability lookup propagates its error.

### M2_CAPABILITY_PROBE — Read the model's advertised generation and vision capabilities

**Estimate** 1.5 days, 65 implementation or documentation lines plus 120 test or fixture lines. Registry reuse is `none`. The Go provider already exposes the native List method.

Implement the probe in `internal/ai/ollama/capabilities.go` and exercise it with fake HTTP
responses in `capabilities_test.go`. Use the existing `wire.Client.List` and model-prefix
handling. Start with a per-media-call lookup to observe tag re-pulls directly. If probe measurements
justify caching, keep it per client, concurrency-safe and digest-aware, with a refresh regression.
Use the caller context and preserve the distinction between a successful list with negative
capability evidence and a transport or decode error.

- [ ] TST-OLLAMA-MEDIA-05 (capabilities tests): require completion and vision on the selected tag. Cover text-only, embedding+vision without completion, missing capabilities, unknown model, prefixed model selection and changed tag capabilities.
- [ ] TST-OLLAMA-MEDIA-06 (capabilities tests): List failures surface as a typed AIError such as CodeInternal and never yield a positive vision verdict.

### M3_GENERATE_WIRE — Connect the capability gate to single-shot generation

**Estimate** 2.5 days, 55 implementation or documentation lines plus 120 test or fixture lines. Registry reuse is `none`. The native Generate adapter and wire fixture harness live in the core repository.

Add `GenerateRequest.Images []ImageData` with `json:"images,omitempty"` and swap the Ollama
`Generate` gate. Preserve the existing context, routing and image-output checks. Reuse the legacy
base64 normalization. The step conversion skips undecodable input, so the single-shot path must
check every image and return a typed input error before emitting a generate request if decoding
fails. Exercise success and refusal through `Client.Generate`, including response text and usage.
Add the image case to `wire_parity_test.go` and `testdata/wire/generate.json`, retaining existing
text and chat goldens. If a new step regression needs a test file, add it in
`internal/ai/ollama/step_media_regression_test.go` since `step_test.go` is already 796 lines.

- [ ] TST-OLLAMA-MEDIA-07 (Generate call and wire parity): a vision tag receives ordered base64 images exactly once encoded, including a data URI, and returns text and both token counts. A malformed image aborts the whole batch before generation.
- [ ] TST-OLLAMA-MEDIA-08 (Generate call): text-only, missing capabilities, and unknown tags never issue /api/generate for an image request. Unsupported File, slicing, and resolution requests preserve their exact error text and make no HTTP request.
- [ ] TST-OLLAMA-MEDIA-09 (wire and provider regressions): plain-text Ollama Generate makes no tags request and omits images; existing step/chat and unadopted provider refusals retain their fixture behavior. Gemini media and Ollama image-output behavior pass their existing checks.

### M4_EXAMPLE_DOCS — Document and demonstrate local vision

**Estimate** 2 days, 70 implementation or documentation lines plus 35 test or fixture lines. Registry reuse is `none`. The example exercises the built-in std/ai API and deterministic repository fixtures.

Update the relevant `std/ai.ail` comments, add `examples/runnable/ai_local_vision.ail`
using a synthetic image and deterministic stub response, and register it in `examples/manifest.json`.
Use the media stub's existing dispatch conventions and add fixture coverage where needed. Document
the stub run and the local-model command in the applicable AI recipe. Regenerate `llms.txt` if that
recipe changes its indexed surface. Add a changelog fragment at
`changelogs/unreleased/YYYY-MM-DD-ollama-callmediaresult-image-gate.md` using the actual execution
date and a leading `### ` heading. Record a live call through std/ai on the authorized model.

- [ ] TST-OLLAMA-MEDIA-10 (example and stdlib): a repo-built CLI checks the stdlib and new example, stub execution returns deterministic text and usage, and the example manifest and targeted make gates pass.
- [ ] TST-OLLAMA-MEDIA-11 (manual end to end): a repo-built CLI runs the local example or equivalent callMediaResult OCR against ollama/gemma4:e4b and records matched image text plus input and output token counts.

## Daily sequence

| Day | Work |
|---|---|
| 1 | Complete M0 and start the helper matrix once the live transport passes. |
| 2 | Finish the helper and compatibility cases. |
| 3 | Implement and test the live capability lookup against fake HTTP responses. |
| 4 | Finish probe edge cases and start wiring Generate. |
| 5 | Add the Generate wire golden and full-call success and rejection fixtures. |
| 6 | Run provider regressions and check token usage and malformed input. |
| 7 | Add the stub example, manifest, and documentation. |
| 8 | Run focused validation, record live OCR through the CLI, and finish the changelog. |

## Example syntax and validation

AILANG prompt version loaded: v0.16.20 (installed CLI's active teaching prompt). The executor
should load the active prompt from its repo-built CLI before writing or checking the example.

| Showcase item | Plan |
|---|---|
| Contracts | Skip. The effectful OCR response depends on a provider and the example is checked under a fixture. |
| Effects | Include `main() -> () ! {AI, IO}` for the media call and output. |
| Inline tests | Skip for effectful `main`. Assert expected output in the stub run and pin transport and usage in Go fixtures. |

Use a repository-built CLI for `check std/ai.ail`, `check examples/runnable/ai_local_vision.ail`,
and `run --caps AI,IO --ai-stub examples/runnable/ai_local_vision.ail`. Run the focused Go packages
`./internal/ai`, `./internal/ai/ollama/...` and the existing provider regressions. Carry
`make test-changed`, `make check-file-sizes`, `make check-changelog`, `make verify-stdlib`
and `make verify-examples` into final validation. Use a valid `TEST_CHANGED_BASE` if
`origin/dev` is missing. CI owns the full test suite. M4 closes with both the deterministic
stub check and the live OCR evidence.
