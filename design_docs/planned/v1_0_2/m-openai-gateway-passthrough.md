# Per-call model names through a caller-set OpenAI-compatible gateway (`AILANG_OPENAI_GATEWAY=passthrough`)

**Status**: Planned
**Target**: v1.0.2
**Priority**: P1 (Medium-High) — restores a documented calling convention that registry growth silently breaks on every upgrade
**Estimated**: 2 days (gate helper + env var 0.5d, unified resolver + passthrough 0.5d, tests 0.5d, docs 0.5d)
**Dependencies**: None
**Issue**: sunholo-data/ailang#2655 (limitation; reads as a bug from the caller's side)
**Ruling**: Mark Edmondson, attended 2026-12-15 — recorded on the issue. The rulings below are **decided, not open**; this design works within them.

## The Ruling (constraints this design must satisfy)

1. **Explicit opt-in only.** Cross-provider per-call names are allowed only when the caller sets e.g. `AILANG_OPENAI_GATEWAY=passthrough`. The new environment variable must be registered in `internal/config`'s `Registry` like every other variable.
2. **Only behind a caller-set endpoint.** The opt-in takes effect only when `OPENAI_BASE_URL` is set to a **non-default** URL. Default (`https://api.openai.com/v1`) or unset means the refusal stays.
3. **The OpenRouter spending rule is NOT relaxed.** `TestModels_FirstPartyVendorsNeverViaOpenRouter` (`internal/modelreg/resolve_test.go:263`) keeps enforcing that Anthropic/OpenAI/Google first-party models are never listed in the registry under the `openrouter` provider. No registry row changes in this design.
4. **No silent fallback.** Without the opt-in the refusal stays, and its message **names the opt-in** so the caller can act on it. An opt-in that cannot take effect (invalid value, missing/default base URL) is a hard startup error, never a quiet ignore.

## Problem Statement

**Reporter:** issue #2655 (verified; see Verification Log V1 for a reproduced transcript).

An OpenAI-compatible gateway (LiteLLM proxy, vLLM, llm-gateway, …) serves many vendors' models under their plain names from **one** OpenAI-compatible endpoint. When `--ai gpt5` binds the `openai` handler and `OPENAI_BASE_URL` points at such a gateway, every per-call model name that the embedded registry lists under another provider is refused **before any request is sent**:

```
$ OPENAI_BASE_URL=http://127.0.0.1:9/v1 OPENAI_API_KEY=not-a-real-key \
    ailang run --caps AI,IO --ai gpt5 --entry main repro.ail
models registry: source=embedded version=d8e99ea3696b84b3
gemini-4-neon: ModelNotAllowed: per-call model "gemini-4-neon" resolves to provider "google", but the bound --ai handler is "openai"; per-call routing stays within the bound provider (use --ai gemini-4-neon to switch providers)
claude-opus-5-5: ModelNotAllowed: per-call model "claude-opus-5-5" resolves to provider "anthropic", but the bound --ai handler is "openai"; per-call routing stays within the bound provider (use --ai claude-opus-5-5 to switch providers)
a-name-the-registry-does-not-list: Internal: openai error: request failed
```

(Reproduced verbatim on the installed v1.0.1 binary, commit `d12bfa3`, 2026-12-15 — V1. The endpoint is a closed local port, so a name that gets past the check fails at connect, proving the refusal happens before any request.)

**Current State (all citations read at origin/dev HEAD `8414251d`):**

- **Two duplicated refusal sites.** `cmd/ailang/ai_prepare.go:216` (`frozenModelResolver`, the `ailang run` lazy path) and `cmd/ailang/ai_handlers.go:210` (`makeModelResolver`, the eager `setupAIHandler*` paths used by hosts/serve-api) return the same typed `CodeModelNotAllowed` `AIError` whenever a per-call name resolves (via models.yml) to a provider different from the bound `--ai` handler. The two functions are the same algorithm over two lookup helpers (V10) — a systemic-fix opportunity, not two patches.
- **Names unknown to the registry already pass through.** `frozenModelResolver` returns an unknown name unchanged (`ai_prepare.go:216` `GetModel` error → `return name, nil`); same in `makeModelResolver` (`ai_handlers.go:199-204`). That is why `a-name-the-registry-does-not-list` reaches the connection attempt.
- **Image per-call models route through the same resolver.** `internal/effects/ai_image.go:36-56` (`resolveImageOptions`) runs the options `"model"` key through the injected resolver (V13), so image models inherit both the refusal and (after this design) the opt-in.
- **The registry is embedded and always loaded.** `modelreg.InitModelsConfig` precedence is explicit path → published → embedded floor; the `models registry: source=embedded` line comes from `internal/modelreg/provenance.go:69` (V3). The embedded registry lists `gpt5` (openai, models.yml:98), `gemini-4-neon` (google, models.yml:2032) and `claude-opus-5-5` (anthropic, models.yml:1496) (V4).
- **Every registry row can break a working gateway setup on upgrade.** The issue documents it: v0.60.4's registry did not list `gemini-4-neon`, so the name went through; v1.0.0-rc.4 lists it and the same call is refused. The refusal is keyed on *registry contents*, which grow every release — the caller's program did not change.

**Existing workaround (heavy):** point `AILANG_MODELS_PATH` at a registry that lists only the bound row. That replaces the shared registry — losing every other row's `--ai` resolution and `max_output_tokens` for the whole process — just to stop the registry from refusing names the caller deliberately typed. The issue explicitly asks for a way to say "send this name as it is" that does not mean replacing the registry.

**Impact:**
- **Who:** any AILANG program (or host embedding `internal/effects`) driven through an OpenAI-compatible gateway the caller controls — the configuration the `OPENAI_BASE_URL` variable exists for (`internal/config/ai.go:11`, unauthenticated lane `internal/ai/factory/factory.go:38,134`).
- **How significant:** blocker for gateway deployments; it regresses silently on registry growth (upgrade hazard), and the only escape hatch replaces global model metadata.

## Goals

**Primary Goal:** Under an explicit, two-part opt-in (`AILANG_OPENAI_GATEWAY=passthrough` **and** a non-default `OPENAI_BASE_URL`), a per-call model name reaches the caller's gateway instead of being refused locally; without the opt-in, behavior is byte-identical to today except the refusal message names the opt-in.

**Success Metrics:**
- The #2655 repro: all three per-call names reach the connection attempt under the opt-in (the two listed names change `ModelNotAllowed` → `Internal: openai error: request failed`).
- Without the opt-in: same refusals as today, message extended with the opt-in sentence (test-asserted).
- Invalid `AILANG_OPENAI_GATEWAY` value, or `passthrough` with unset/default `OPENAI_BASE_URL`: hard error at AI setup, before any request; message names both variables.
- `TestModels_FirstPartyVendorsNeverViaOpenRouter` passes unmodified; no `internal/modelreg` production file changes.
- `make docs-env` regenerates `docs/docs/reference/env-vars.md` with the new variable; `registry_test.go` passes (every `Env*` constant in `Registry` exactly once).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Opt-in is one new env var `AILANG_OPENAI_GATEWAY` with the single value `passthrough` (any other value = hard error) | Names the operator contract forever; a second value (e.g. `off`) would create a silent-default trap | **human** (ruling: "for example AILANG_OPENAI_GATEWAY=passthrough; any new env var goes in the internal/config Registry") | design | low |
| Gate applies only when the bound provider is `openai` and `OPENAI_BASE_URL` is set to a non-default URL | The `openai` provider is the only one that honours `OPENAI_BASE_URL` (factory.go:134-142); widening it to lyceum/zai/openrouter would exceed the ruling | **human** (ruling) + compiler (endpoint ownership) | design | low |
| Passthrough sends the registry **api_name** for listed names (literal string only for names the registry does not know) | Determines the wire contract callers write against; gateways serve api-style names (`gemini-2.5-flash`), and it keeps "one name → one wire string" uniform with the same-provider path | agent (within ruling) — see D3 rationale | design | med |
| Fail-loud on misconfigured opt-in (invalid value; missing/default/`openrouter.ai` base URL) at AI setup, before any request | A quiet ignore is the silent fallback the ruling forbids; a mid-run downgrade is worse | **human** (ruling: "No silent fallback") | design | low |
| Passthrough refuses `OPENAI_BASE_URL` = OpenRouter's endpoint | Without it, the opt-in becomes a one-line bypass of the ruled no-first-party-via-OpenRouter spending rule | agent (upholds ruled rule) — flagged for reviewer confirmation | design | low |
| Unify the two duplicated resolvers (`frozenModelResolver`, `makeModelResolver`) into ONE builder in `cmd/ailang` | Patching both with the same special case is the incremental-special-casing anti-pattern; the refusal must not drift between the two paths | agent | design | low |
| Startup announcement line when passthrough is active (`AI: gateway passthrough …`) | Operators must see, in the same place lane announcements print, that names are leaving the vendor's own endpoint | agent | compile (wording) | low |

### Design Freeze

- [x] Opt-in variable name, value set, and Registry placement (ruled).
- [x] Gate scope: bound provider `openai` + non-default `OPENAI_BASE_URL` (ruled).
- [x] Default behavior unchanged; refusal message names the opt-in (ruled).
- [x] OpenRouter rule untouched; plus explicit OpenRouter-endpoint refusal in the new path (agent decision upholding the rule — reviewer may strike it, see Risks).
- [x] Translation semantics: listed name → registry `api_name`; unlisted name → literal (agent decision, D3).
- [ ] Exact appended sentence in the refusal message (wording only; must name `AILANG_OPENAI_GATEWAY=passthrough` and the non-default `OPENAI_BASE_URL` requirement).

## Deferred Decisions

The following are intentionally left open for the implementer:

- Exact wording of the refusal's opt-in sentence and the startup announcement — agent may choose (constraints: names both variables, no line over ~100 chars, matches the existing message style).
- URL normalization depth for "non-default": trailing-slash trim is required; host case-folding and default-port elision — agent may choose (tests must cover the trailing-slash form).
- Whether the gate helper lives in `cmd/ailang/ai_gateway.go` (chosen default) or a sibling file — agent may choose.
- Test file organization (extend `ai_prepare_test.go` vs new `ai_gateway_test.go`) — agent may choose.

## Solution Design

### Overview

Add one operator opt-in (`AILANG_OPENAI_GATEWAY=passthrough`) that relaxes exactly one check — the provider gate in the per-call model resolver — and only for the `openai` handler behind a caller-set, non-default `OPENAI_BASE_URL`. The resolver keeps doing its real job (friendly name → api_name translation, max-token coherence) and stops refusing cross-provider names under the opt-in. Everything else in the call path is untouched: capability gating, effects, traces, the unauthenticated lane, and the modelreg OpenRouter rule.

The change is confined to `internal/config` (one env var), `internal/ai/openai` + `internal/ai/openrouter` (export two existing constants), and `cmd/ailang` (one new gate helper; the two duplicated resolvers merged into one builder). `internal/effects` gets a contract-comment update only — its behavior is unchanged.

### Architecture

**Components:**

1. **The variable** — `internal/config/ai.go`:
   - `EnvOpenAIGateway = "AILANG_OPENAI_GATEWAY"`.
   - `aiVars` entry (Area `AreaAI`), so `registry_test.go` (every `Env*` constant appears in `Registry` exactly once — `internal/config/doc.go:23-28`, V11) and `make docs-env` pick it up automatically.
   - Getter `OpenAIGateway() string` returning the trimmed value. Doc sentence: "Set to passthrough to let per-call model names the registry lists under other providers reach the OpenAI handler's OPENAI_BASE_URL gateway; requires OPENAI_BASE_URL set to a non-default URL; any other value fails AI setup."

2. **The gate** — new `cmd/ailang/ai_gateway.go`:

   ```go
   // openAIGatewayPassthrough reports whether per-call model names may cross
   // the provider gate because the openai handler is pointed at a caller-set
   // OpenAI-compatible gateway. Ruling #2655: explicit opt-in only, non-default
   // endpoint only, never OpenRouter (modelreg's first-party rule), and a
   // misconfigured opt-in is a hard error — never a silent no.
   func openAIGatewayPassthrough(bound string) (bool, error)
   ```

   Truth table (`bound` is the resolved `--ai` provider string):

   | Condition | Result |
   |---|---|
   | `bound != "openai"` | `(false, nil)` — the variable configures the OpenAI provider's transport, exactly like `OPENAI_BASE_URL` itself; it is not an error for a gemini run to leave it set |
   | `config.OpenAIBateway()` unset/empty | `(false, nil)` — today's behavior |
   | value ≠ `passthrough` | `(false, error)` naming the value and the single valid one (no silent fallback) |
   | `= passthrough`, `config.OpenAIBaseURL()` unset or `""` | `(false, error)`: requires a non-default `OPENAI_BASE_URL` |
   | `= passthrough`, base URL == `openai.DefaultBaseURL` (after trailing-slash trim) | `(false, error)`: default endpoint, gateway semantics do not apply |
   | `= passthrough`, base URL == `openrouter.DefaultBaseURL` | `(false, error)`: names the no-first-party-via-OpenRouter rule |
   | `= passthrough`, any other base URL | `(true, nil)` |

   Requires exporting two existing private constants (V12): `internal/ai/openai/client.go:22` `defaultBaseURL` → `DefaultBaseURL`; `internal/ai/openrouter/client.go:24` `defaultBaseURL` → `DefaultBaseURL`. No behavior change in either client.

   **Call sites (fail at setup, before any request):**
   - `prepareRunAIBinding` (`ai_prepare.go:134`) — after `provider` is resolved, before the resolver is frozen. `prepareRunAIHandler` runs this eagerly at process start (`ai_prepare.go:46`), so a bad opt-in kills the run at startup, not at the first AI effect.
   - `setupAIHandlerFromConfig` (`ai_handlers.go:155`) when `model.Provider == "openai"`.
   - `setupAIHandlerDirect` (`ai_handlers.go:271/:290`) when the guessed provider is `openai`.

   The result is threaded into the resolver builder (below). `readyForCalls` additionally prints one announcement when active — `AI: OpenAI gateway passthrough active (OPENAI_BASE_URL=<url>)` — in the same place the Google lane line prints, so the operator sees the names are leaving the vendor's own endpoint.

3. **The resolver** — one builder, both paths. Replace the duplicated pair (V10) with a single function in `cmd/ailang`:

   ```go
   // boundModelResolver builds the per-call ModelResolver for a --ai handler.
   // lookup maps a per-call name to (apiName, provider); names it does not
   // know are passed through unchanged. Under the #2655 gateway opt-in,
   // cross-provider names resolve to their api_name instead of refusing;
   // otherwise they return a typed CodeModelNotAllowed whose message names
   // the opt-in.
   func boundModelResolver(lookup func(string) (string, string, error), bound string) (effects.ModelResolver, error)
   ```

   - `prepareRunAIBinding` passes a lookup over its frozen snapshot (`GetModel` → `(row.APIName, row.Provider, nil)`); `setupAIHandler*` passes one over `eval_harness.ResolveModelName` — the exact lookups the two current implementations already use.
   - The builder calls `openAIGatewayPassthrough(bound)` once and closes over the result; the gate error propagates as the setup error.
   - Resolution per name: unknown → return the name unchanged (unchanged); known and `row.Provider == bound` → `row.APIName` (unchanged); known and different provider → **passthrough**: `row.APIName`; **default**: typed `CodeModelNotAllowed` (unchanged code, message extended).

4. **The message** (default mode, ruling requirement 4). Both refusal sites are the builder now, so the sentence is written once:

   ```
   per-call model "X" resolves to provider "P", but the bound --ai handler is "B"; per-call routing stays within the bound provider (use --ai X to switch providers, or opt in to an OpenAI-compatible gateway with AILANG_OPENAI_GATEWAY=passthrough and a non-default OPENAI_BASE_URL)
   ```

   Existing tests assert the *code*, not the message text (V8), so the extension breaks nothing.

5. **What deliberately does NOT change:**
   - `internal/effects` runtime: `ModelResolver` contract, `AIContext.resolveModel`, `resolveImageOptions` — behavior identical; only the doc comment at `internal/effects/ai.go:112-128` gains one line describing the opt-in mode of *implementations*.
   - `internal/modelreg`: no row, no rule, no test changes (ruling requirement 3).
   - Credential/lane logic: a gateway run keeps whatever lane it has today (`OPENAI_API_KEY` → API-key lane; bare `OPENAI_BASE_URL` → unauthenticated lane, factory.go:134-142).
   - Per-call `max_output_tokens`: `frozenModelMaxTokens` already resolves by name regardless of provider (`ai_prepare.go:196-205`, V14), so a passthrough call for `gemini-4-neon` gets that row's declared output budget without new code.
   - `std/ai` surface: no new function, no signature change.

### Implementation Plan

**Phase 1: The opt-in surface** (~3 hours)
- [ ] `internal/config/ai.go`: constant, `aiVars` entry, `OpenAIGateway()` getter.
- [ ] Export `openai.DefaultBaseURL`, `openrouter.DefaultBaseURL` (rename private consts; update in-package references).
- [ ] `cmd/ailang/ai_gateway.go`: `openAIGatewayPassthrough` with the truth table above.
- [ ] Unit tests: one case per truth-table row (`cmd/ailang/ai_gateway_test.go`), including trailing-slash `https://api.openai.com/v1/`.

**Phase 2: One resolver, both paths** (~4 hours)
- [ ] Add `boundModelResolver`; refactor `frozenModelResolver` and `makeModelResolver` to thin adapters (their lookup functions unchanged).
- [ ] Thread the gate through `prepareRunAIBinding`, `setupAIHandlerFromConfig`, `setupAIHandlerDirect`; propagate setup errors.
- [ ] Extend the refusal message with the opt-in sentence (one site).
- [ ] Startup announcement in `readyForCalls` when passthrough is active (thread the flag through the existing setup plumbing; a field on the run binding / a package-scoped setup struct — implementer's choice).
- [ ] Tests: passthrough active → `binding.resolver("claude-opus-5-5")` returns `"claude-opus-5-5"` (api_name), no error, under a fixture registry row listed under `anthropic`; passthrough active + friendly cross-provider name → api_name translation asserted; default mode → refusal, message contains `AILANG_OPENAI_GATEWAY=passthrough`; existing cross-provider tests (`ai_prepare_test.go:260`, `:318`; `internal/effects/ai_test.go:196`; `ai_image_test.go:122`) pass **unmodified** (they assert `CodeModelNotAllowed` only — V8, V9).

**Phase 3: Docs + end-to-end** (~4 hours)
- [ ] `make docs-env`; confirm the new variable renders under "AI clients".
- [ ] Update the contract comment `internal/effects/ai.go:112-128` and the per-call-model doc lines in `std/ai.ail` (`step` model param, `callImage` options — both mention `ModelNotAllowed` today) and `internal/builtins/ai_image.go` `imageOptionsDoc` to name the opt-in.
- [ ] End-to-end check of the #2655 repro under the opt-in against a closed port: all three names print `Internal: openai error: request failed` (i.e. they reached the transport).
- [ ] `make test`, `make lint`, `make fmt`; confirm `TestModels_FirstPartyVendorsNeverViaOpenRouter` untouched and green.

### Files to Modify/Create

**New files:**
- `cmd/ailang/ai_gateway.go` (~50 LOC) — the gate helper (truth table, URL normalization, fail-loud errors).
- `cmd/ailang/ai_gateway_test.go` (~120 LOC) — truth-table tests.

**Modified files:**
- `internal/config/ai.go` (+8 LOC) — `EnvOpenAIGateway`, `aiVars` entry, `OpenAIBateway()` getter.
- `internal/ai/openai/client.go` (+2/−2 LOC) — export `DefaultBaseURL`.
- `internal/ai/openrouter/client.go` (+2/−2 LOC) — export `DefaultBaseURL`.
- `cmd/ailang/ai_prepare.go` (+30/−15 LOC) — `boundModelResolver` adapter for the frozen snapshot; gate call in `prepareRunAIBinding`.
- `cmd/ailang/ai_handlers.go` (+35/−25 LOC) — `boundModelResolver` adapter for `ResolveModelName`; gate calls in the three setup sites; announcement.
- `internal/effects/ai.go` (+3 LOC) — contract comment.
- `internal/builtins/ai_image.go` (+2 LOC) — `imageOptionsDoc` sentence.
- `std/ai.ail` (+4 LOC) — doc comments for `step`'s model param and `callImage`'s options.
- `docs/docs/reference/env-vars.md` (regenerated via `make docs-env`).

**Unchanged by design:** all of `internal/modelreg`, `internal/effects` runtime behavior, `std/ai` signatures, `internal/ai/factory` lanes.

## Conflict Surface

This design touches `cmd/ailang`'s resolver construction and one `internal/effects` *comment* (no runtime change there), not the parser/typechecker/codegen. The position being extended is not syntactic but **the per-call model-string contract of `effects.ModelResolver`** (`internal/effects/ai.go:112-129`), so the surface is enumerated in the same spirit:

### Positions touched

- The per-call `model` string of `step` / `stepWithCache` / `stepWithStream` (`AIContext.resolveModel`, ai.go:179-183) and the `"model"` key of image options (`resolveImageOptions`, ai_image.go:36-56) — resolution outcome for names the registry lists under a provider ≠ the bound handler, when the bound handler is `openai`.

### What else lives in the same position (per-call model strings)

| Form | Today | Under this design |
|---|---|---|
| Name listed under the **bound** provider (e.g. `step("gpt5")` under `--ai gpt5`) | → `row.APIName` (`gpt-5`) | unchanged |
| Name **unknown** to the registry (e.g. `step("a-name-the-registry-does-not-list")`) | passed through literally | unchanged |
| Name listed under **another** provider | typed `ModelNotAllowed` | unchanged by default; under the two-part opt-in → `row.APIName`; refusal message otherwise names the opt-in |
| Empty string | short-circuits to the handler's bound model (ai.go:180) | unchanged |

### Disambiguation strategy

There is nothing to disambiguate syntactically: the mode is decided **once at setup** from `(bound provider, AILANG_OPENAI_GATEWAY, OPENAI_BASE_URL)` — a pure function of frozen inputs, evaluated before any call — and applies uniformly to every per-call name in the process. No per-name or per-call inspection changes.

### Programs that MUST still work (regression fixtures)

1. `cmd/ailang/ai_prepare_test.go` — `TestPrepareRunAIHandler_ModelProviderAndOptionsFrozen` and the cross-provider assertions at `:260` and `:318` (`CodeModelNotAllowed`, message not asserted — V8, V9).
2. `internal/effects/ai_test.go:189-197` — cross-vendor refusal through a mimicked resolver.
3. `internal/effects/ai_image_test.go:58-123` — image-options model refusal through `friendlyResolver`.
4. The #2655 repro program (this doc, Problem Statement) under *both* modes.
5. `internal/modelreg/resolve_test.go:263` — `TestModels_FirstPartyVendorsNeverViaOpenRouter`, byte-identical.

### What deliberately changes

- The **text** of the `ModelNotAllowed` message (both injection paths): the existing sentence is preserved verbatim and one opt-in clause is appended. Tests assert the code, not the text (V8); anything that breaks on the text is test churn, not a regression.
- Behavior **only** under `AILANG_OPENAI_GATEWAY=passthrough` + non-default `OPENAI_BASE_URL` + bound `openai`: cross-provider listed names are sent to the gateway's api_name instead of refused. Programs that relied on the refusal under those exact conditions do not exist today (the opt-in is new), so there is no silent break; the operator set both variables explicitly.

## Testing Strategy

**Unit tests (`cmd/ailang/ai_gateway_test.go`, extended `ai_prepare_test.go`):**
- Gate truth table: every row of the table in Architecture, including trailing-slash variants of both default URLs and an invalid value (`AILANG_OPENAI_GATEWAY=on`).
- Resolver, passthrough on: listed cross-provider name → `api_name`, no error; friendly cross-provider name → translated api_name; unknown name → literal passthrough (pre-existing).
- Resolver, passthrough off: refusal code `ModelNotAllowed`; message contains `AILANG_OPENAI_GATEWAY=passthrough`; same-provider and unknown names unchanged.
- Setup failure propagation: `prepareRunAIBinding` and each `setupAIHandler*` site return the gate error (fixture registry via `modelreg.ModelsPathEnv`, the existing pattern in `ai_prepare_test.go:237-243`).

**Integration / regression:**
- The four existing refusal tests listed in Conflict Surface pass unmodified.
- #2655 repro run both ways (manual/scripted): refusals + opt-in clause without the opt-in; three connection failures with it.
- `make docs-env` diff contains exactly the one new row.

**Not tested here (and why):** the OpenRouter rule — it keeps its own enforcement (`resolve_test.go:263`) which this design must not modify (ruling requirement 3); the gate's OpenRouter-endpoint refusal is unit-tested as a truth-table row instead.

## Non-Goals

**Not in this feature:**
- **Cross-provider alternates by credential** (planned in [m-ai-cross-provider-routing](../v0_57_1/m-ai-cross-provider-routing.md)) — routing per-call calls to *other providers' own handlers* when their keys are present. This design only relaxes the name check for the *already-bound* `openai` handler. The two compose later; neither replaces the other.
- **Relaxing or moving the modelreg OpenRouter rule** — ruled out; untouched (ruling requirement 3).
- **Passthrough for other OpenAI-compatible providers** (lyceum, z-ai) — out of scope; the ruling names `OPENAI_BASE_URL` specifically.
- **A gateway-models registry section or per-call `base_url`** — the caller's gateway already defines its model list; duplicating it in models.yml recreates the upgrade hazard this design removes.
- **Fixing the pre-existing unlisted-name hole** (see Risks) — documented, filed as follow-up, deliberately not expanded into here.

## Examples

**Caller: LiteLLM-style gateway serving Gemini, Claude and GPT under plain names.**

```bash
# Before (any release; refusal before any request):
$ OPENAI_BASE_URL=http://127.0.0.1:9/v1 OPENAI_API_KEY=k ailang run --caps AI,IO --ai gpt5 --entry main repro.ail
gemini-4-neon: ModelNotAllowed: per-call model "gemini-4-neon" resolves to provider "google", but the bound --ai handler is "openai"; per-call routing stays within the bound provider (use --ai gemini-4-neon to switch providers)

# After, WITHOUT the opt-in — identical refusal, now actionable:
gemini-4-neon: ModelNotAllowed: per-call model "gemini-4-neon" resolves to provider "google", but the bound --ai handler is "openai"; per-call routing stays within the bound provider (use --ai gemini-4-neon to switch providers, or opt in to an OpenAI-compatible gateway with AILANG_OPENAI_GATEWAY=passthrough and a non-default OPENAI_BASE_URL)

# After, WITH the opt-in — the name reaches the caller's endpoint, which decides what it serves:
$ AILANG_OPENAI_GATEWAY=passthrough OPENAI_BASE_URL=http://127.0.0.1:9/v1 OPENAI_API_KEY=k \
    ailang run --caps AI,IO --ai gpt5 --entry main repro.ail
AI: OpenAI gateway passthrough active (OPENAI_BASE_URL=http://127.0.0.1:9/v1)
gemini-4-neon: Internal: openai error: request failed
claude-opus-5-5: Internal: openai error: request failed
a-name-the-registry-does-not-list: Internal: openai error: request failed
```

**Misconfigured opt-in fails loudly at startup (no silent fallback):**

```bash
$ AILANG_OPENAI_GATEWAY=passthrough ailang run --caps AI,IO --ai gpt5 --entry main repro.ail
Error: AILANG_OPENAI_GATEWAY=passthrough requires OPENAI_BASE_URL set to a non-default URL
(non-default = not https://api.openai.com/v1); the cross-provider per-call refusal stays active without it

$ AILANG_OPENAI_GATEWAY=yes OPENAI_BASE_URL=http://gw.local/v1 ailang run ...
Error: AILANG_OPENAI_GATEWAY=yes is not a valid value; the only valid value is "passthrough" (or unset)

$ AILANG_OPENAI_GATEWAY=passthrough OPENAI_BASE_URL=https://openrouter.ai/api/v1 ailang run ...
Error: AILANG_OPENAI_GATEWAY=passthrough with OPENAI_BASE_URL=https://openrouter.ai/api/v1 would route
first-party models through OpenRouter, which the model registry forbids (modelreg rule, 2026-09-29);
point OPENAI_BASE_URL at your own gateway instead
```

## Success Criteria

- [ ] The #2655 repro: all three names reach the connection attempt under `AILANG_OPENAI_GATEWAY=passthrough` + non-default `OPENAI_BASE_URL` (closed-port check), and the registry's friendly→api_name translation still applies to listed names (test-asserted).
- [ ] Without the opt-in: refusals identical to today, message names the opt-in (test-asserted on the message contents).
- [ ] Invalid `AILANG_OPENAI_GATEWAY` value, and `passthrough` with unset/default/OpenRouter `OPENAI_BASE_URL`: hard setup error before any request (unit tests for each truth-table row).
- [ ] The four existing `CodeModelNotAllowed` tests pass **unmodified**; `TestModels_FirstPartyVendorsNeverViaOpenRouter` passes **unmodified**.
- [ ] `registry_test.go` green with the new `Env*` constant (exactly one `Registry` entry); `make docs-env` output contains it under "AI clients".
- [ ] Startup announcement prints when passthrough is active.
- [ ] All tests passing (`make test`), `make lint`, `make fmt` clean. Engine parity is evaluator + strict VM only (no Go backend since #2389) — nothing here is engine-visible, so no parity work.
- [ ] Documentation updated: `env-vars.md` (generated), `std/ai.ail` doc comments, `imageOptionsDoc`, `internal/effects/ai.go` contract comment.

## Timeline

**Total: ~2 days (11 hours + buffer)**

- Phase 1 — opt-in surface (3h): env var, Registry entry, constant exports, gate helper, truth-table tests.
- Phase 2 — one resolver, both paths (4h): builder, adapters, gate threading, message, announcement, resolver tests.
- Phase 3 — docs + end-to-end (4h): docs-env, doc comments, repro both modes, full make targets.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Passthrough + `OPENAI_BASE_URL=https://openrouter.ai/api/v1` becomes a one-line bypass of the no-first-party-via-OpenRouter spending rule | Medium (metered spend on models we hold direct lanes for) | The gate refuses that endpoint explicitly with the rule in the message (truth-table row + unit test). Reviewer may strike this guard — flagged in Design Freeze; striking it does not violate the ruling, keeping it upholds the rule's *intent* in the one new path this design opens. |
| **Pre-existing hole (documented, not fixed here):** an *unlisted* per-call name (e.g. a vendor slug `anthropic/claude-x` that is not a registry key) already passes through to whatever `OPENAI_BASE_URL` points at — including `openrouter.ai` — **today, with no opt-in** (`GetModel` miss → literal passthrough). | Medium | Out of scope; file a follow-up issue proposing either an endpoint guard on the openai handler generally, or leaving it as intended behavior for caller-set endpoints. Do not silently fix it in this sprint — it changes behavior the ruling did not cover. |
| Registry translation sends an api_name the gateway does not list (e.g. an `openrouter/…` slug row translated for a LiteLLM endpoint) | Low | The gateway answers `ModelNotFound` — exactly the "endpoint decides" semantics of the issue; the escape hatch is unchanged (call a name the registry doesn't map, or the `AILANG_MODELS_PATH` single-row registry from the issue). |
| Two gate call sites drift (a future fourth setup path forgets the gate) | Low | `boundModelResolver` is the ONE constructor of per-call resolvers; the gate lives inside it, so a new path inherits the opt-in by construction. Grep-able invariant: no other `effects.ModelResolver` construction in `cmd/ailang`. |
| Message extension breaks a consumer matching exact text | Low | Verified no test or fixture asserts the current message text (V8); the extension preserves the existing sentence verbatim and only appends. |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

### Scoring

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | The mode is a pure function of `(bound provider, AILANG_OPENAI_GATEWAY, OPENAI_BASE_URL)` evaluated once at setup and frozen into the resolver — no per-call ambient re-probing; default runs are byte-identical |
| A2: Replayability | 0 | Trace shape unchanged; per-call model strings appear in traces exactly as before |
| A3: Effect Legibility | 0 | No new effects; everything stays inside existing `! {AI}` / `! {AI, FS}` rows |
| A4: Explicit Authority | +1 | Cross-provider reach requires an explicit operator opt-in naming both the mode and the endpoint; the refusal remains the default, and a misconfigured opt-in grants nothing silently |
| A5: Bounded Verification | 0 | No typechecker or contract change |
| A6: Safe Concurrency | 0 | Setup-time decision; the resolver stays a frozen single-threaded closure (existing AIContext contract) |
| A7: Machines First | +1 | The refusal becomes machine-actionable (names the exact opt-in instead of implying a re-bind); gateways become usable without registry surgery |
| A8: Minimal Syntax | 0 | No language syntax; one documented env var in the existing Registry pattern |
| A9: Cost Visibility | +1 | The startup announcement puts gateway mode next to the lane announcements, so an operator sees that per-call names leave the vendor's own endpoint; provider-side traces (rawRequest, host) still record the actual wire destination |
| A10: Composability | +1 | One gate + one resolver builder covers `step`/`stepWithCache`/`stepWithStream` and all four image ops via the single injected `ModelResolver`; replaces two duplicated implementations |
| A11: Structured Failure | +1 | Refusal stays a typed `AIError` (`ModelNotAllowed`); misconfiguration is a hard setup error before any spend, not a mid-run surprise |
| A12: System Boundary | 0 | Same process, same handler, one HTTP endpoint chosen by the caller — no new boundary; the OpenRouter-endpoint guard keeps the existing spending boundary |

**Net Score: +6** → **Decision: Move forward**

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced (setup-time pure function of env + registry)
- [x] A3 (Effects): no hidden side effects
- [x] A4 (Authority): no ambient access granted — cross-provider names still require the `AI` capability and an explicit operator opt-in
- [x] A7 (Machines First): the change adds a machine-readable opt-in path and actionable error text, not human-only convenience

## References

- **Issue:** sunholo-data/ailang#2655 (limitation; ruling recorded on the issue, Mark Edmondson, attended 2026-12-15)
- **Related (distinct) design:** [m-ai-cross-provider-routing](../v0_57_1/m-ai-cross-provider-routing.md) — planned cross-provider *alternates by credential*; this doc is the ruled, narrower gateway passthrough. Key overlap to keep separate: that design routes to other providers' own handlers; this one only relaxes the name check of the bound `openai` handler.
- **The rule this design must not touch:** `internal/modelreg/resolve_test.go:250-285` (`TestModels_FirstPartyVendorsNeverViaOpenRouter`, rule dated 2026-09-29)
- **Precedent for the env-var pattern:** `internal/config/ai.go` (the `*_BASE_URL` variables and their Registry entries), `internal/config/doc.go:23-28` (Registry single-source contract)
- **Axiom reference:** [Design Axioms](/docs/references/axioms)

## Future Work

- Follow-up issue for the pre-existing unlisted-name hole (Risks): whether any caller-set `OPENAI_BASE_URL` run should refuse OpenRouter's endpoint regardless of the opt-in.
- If gateway use grows, consider surfacing gateway mode in `ailang doctor` output (it already reads the Registry).
- Composition with m-ai-cross-provider-routing, if that design is ever revived: alternates for credentialed providers + passthrough for the bound gateway are orthogonal and should stay separate switches.

## Verification Log

Every code claim in this doc was checked against origin/dev HEAD `8414251d` (fetched 2026-12-15; the working tree equals that commit). The design environment has no Go toolchain, so live verification used the installed `ailang` v1.0.1 binary (commit `d12bfa3`, an ancestor of origin/dev, 24 commits behind) plus direct reads of the origin/dev sources for every cited line. `git log --oneline d12bfa3..origin/dev -- cmd/ailang/ internal/config/ai.go internal/modelreg/resolve_test.go internal/ai/openai/client.go internal/ai/openrouter/client.go internal/effects/ai.go internal/effects/ai_image.go` is **empty** — none of the 24 intervening commits touches any cited file, so the binary's observed behavior and the HEAD sources agree exactly.

| # | Claim | How verified |
|---|---|---|
| V1 | The repro's actual behavior (two `ModelNotAllowed` refusals before any request; unlisted name reaches the transport) | **Reproduced live**: exact transcript in Problem Statement, run 2026-12-15 with the installed v1.0.1 binary against the closed port `http://127.0.0.1:9/v1` |
| V2 | Refusal sites: `cmd/ailang/ai_prepare.go:216` (`frozenModelResolver`) and `cmd/ailang/ai_handlers.go:210` (`makeModelResolver`); identical message text at both | Read both functions at origin/dev; the binary↔HEAD agreement check (see log preamble) is empty for `cmd/ailang/`, so the reproduced transcript matches the HEAD sources exactly |
| V3 | Registry is embedded and always loaded; `models registry: source=embedded` provenance line | Read `modelreg.InitModelsConfig` (`internal/modelreg/models.go:240-247`, precedence explicit path → published → embedded) and `provenance.go:69` |
| V4 | Registry rows: `gpt5`→openai (`models.yml:98`), `gemini-4-neon`→google (`:2032`), `claude-opus-5-5`→anthropic (`:1496`); `gemini-4-neon` and `claude-opus-5-5` have `api_name` == the friendly name (so translation and literal coincide for the repro) | `grep -A3` on `internal/modelreg/models.yml` |
| V5 | `OPENAI_BASE_URL` is env-only for the openai handler: no CLI flag sets the factory base URL; `factory.WithEndpoint` has no `cmd/ailang` caller | `grep -rn "WithBaseURL\|WithEndpoint\|base-url" cmd/ailang/` — only dashboard URL helpers; factory option defined (`factory.go:74`) but unused from cmd for openai |
| V6 | The OpenRouter rule and its test exist as described and are untouched by this design | Read `internal/modelreg/resolve_test.go:250-285`; this doc's Files list contains no `internal/modelreg` entry |
| V7 | Negative existence: **no `AILANG_OPENAI_GATEWAY` anywhere in the repo** (name is free) | `grep -rn "AILANG_OPENAI_GATEWAY" --include="*.go" --include="*.md" --include="*.yml" .` — empty except this doc |
| V8 | Negative existence: **no test asserts the refusal message text** (only the code) | `grep -rn "stays within the bound\|switch providers" --include="*_test.go" cmd/ internal/` — empty |
| V9 | Existing cross-provider tests assert `CodeModelNotAllowed` only: `ai_prepare_test.go:260`, `:318`; `internal/effects/ai_test.go:189-197`; `ai_image_test.go:67`, `:122-123`; `ai_host_test.go:374`, `:409-410` | Read the assertion lines in each test body |
| V10 | The two resolvers are duplicated logic (systemic-fix premise) | Read both: `ai_prepare.go:211-222` (snapshot `GetModel`) vs `ai_handlers.go:190-212` (`eval_harness.ResolveModelName`) — same algorithm, same message, different lookup |
| V11 | New `Env*` constants must appear in `Registry` (registry_test enforces; docs generated from it) | Read `internal/config/doc.go:23-28` and `registry.go:50-64`; pattern followed by every var in `internal/config/ai.go` |
| V12 | Negative existence: OpenAI and OpenRouter default base URLs are **private constants** — exporting them is required for the gate's comparisons | Read `internal/ai/openai/client.go:22` (`defaultBaseURL = "https://api.openai.com/v1"`), `internal/ai/openrouter/client.go:24` (`defaultBaseURL = "https://openrouter.ai/api/v1"`) |
| V13 | Image options `"model"` key routes through the same injected resolver (inherits opt-in automatically) | Read `internal/effects/ai_image.go:36-56` (`resolveImageOptions` → `c.modelResolver`) |
| V14 | Per-call `max_output_tokens` lookup is provider-independent (passthrough calls keep declared budgets with no new code) | Read `frozenModelMaxTokens` (`ai_prepare.go:196-205`) — resolves by name via `models.Resolve`, no provider filter |
| V15 | A gateway run without a key is a supported lane today | Read `internal/ai/factory/factory.go:38` (LaneUnauthenticated) and `:134` (the OPENAI_BASE_URL error message inviting it) |
| V16 | `prepareRunAIBinding` runs eagerly at startup (misconfigured opt-in fails before the first AI effect) | Read `prepareRunAIHandler` (`ai_prepare.go:31-47`): binding prepared before the lazy context is built |
| V17 | Version targeting: current release is v1.0.1 → planned folder `v1_0_2` | `std/VERSION` = `v1.0.1`; existing `design_docs/planned/v1_0_1/`; create-script suggestion `v1_0_2` |
| V18 | Related-doc duplicate gate: no existing/planned doc covers gateway passthrough; `m-ai-cross-provider-routing` (planned v0_57_1) is the nearest neighbor and is distinct (alternates-by-credential vs name passthrough) | Skill search results (unrelated noise) + direct read of `m-ai-cross-provider-routing.md`; distinction recorded in References |

*If the sprint executor observes drift in any cited line number, re-anchor to the function and identifier names, which are stable.*
