# M-STD-JSONSCHEMA: Pure `std/jsonschema` Validator for JSON Schema Draft 2020-12

**Status**: Planned
**Target**: v1.2.0 (additive `tier: experimental` stdlib module)
**Priority**: P2 (Medium — issue-sweep triage marks #1888 `KEEP-PLANNED`)
**Estimated**: 4–6 days (3–4 days pure-AILANG Draft 2020-12 core/validation evaluator + regex integration + tests; 1–2 days Draft 2020-12 edge-case conformance suite, docs, and `std/STABILITY.toml` / `.stdlib-golden/` updates; doubled from initial estimate per house convention)
**Dependencies**: None hard. Reuses `std/json` (Stable), `std/list` (Stable — including `all`, verified present at `std/list.ail:176`), `std/string` (Stable — rune-counted `length` at `std/string.ail:12`), and `std/regex` (Experimental — linear-time RE2).
**Change class**: **Additive stdlib module (`tier: experimental`)** — no parser, type-checker, evaluator, bytecode VM, or Stable-surface changes; zero `stability/overrides.yaml` entries required.

**Source**: GitHub issue #1888 (sunholo-data/ailang); prior triage in `design_docs/planned/ailang-core-triage/std-jsonschema-validator.md` (2026-10-19) and `design_docs/planned/issue-sweep/2026-12-15.md` line 152.

## Problem Statement

AI agents, API servers, and data pipelines written in AILANG frequently consume `std/json.Json` documents that must conform to a JSON Schema (Draft 2020-12). Today, the standard library provides encoding and decoding (`std/json.encode` / `decode` / `repair`) and accessor helpers, and the API server converts AILANG types *to* JSON Schema (`internal/apiserver/schema/schema.go`), **but nothing in `std/` validates a `Json` instance *against* a JSON Schema** (V1, V2).

**Current State (verified)**:
- No `std/jsonschema.ail` exists in `std/` (V1).
- `internal/apiserver/schema/schema.go` only generates JSON Schema descriptions *from* AILANG type signatures for OpenAPI, MCP, and A2A — it performs no instance validation (V2).
- `go.mod:20` already lists `github.com/google/jsonschema-go v0.4.4`, used in `internal/apiserver/feedback_tool.go:8` and `cmd/ailang-microrag-mcp/main.go:25` to construct MCP tool `InputSchema` structs, **not** exposed to AILANG programs (V3).
- Production callers currently hand-write repetitive per-schema validators (e.g., the ~150-line `schemacheck.ail` stopgap in `sunholo-data/clients` for `decision-envelope.json`, cited in `design_docs/planned/ailang-core-triage/std-jsonschema-validator.md:8`) or shell out to Python `jsonschema`.
- **Correction to prior triage docs**: Both `design_docs/planned/ailang-core-triage/std-jsonschema-validator.md:12-18` (2026-10-19) and `design_docs/planned/issue-sweep/2026-12-15.md:152` state that `std/list` lacks `all`. That is now **stale**: `std/list.ail:176-177` already exports `pure func all[a](p: a -> bool, xs: [a]) -> bool` (V4).

**Impact**: Every AILANG service, MCP tool, or agent workflow that validates untrusted JSON inputs (webhook payloads, config files, LLM structured outputs) either duplicates brittle manual checks or adds an external `Process` dependency solely to run JSON Schema validation.

## Goals

**Primary Goal:** Provide a pure, deterministic, WASM- and VM-portable `std/jsonschema` module that validates `std/json.Json` instances against JSON Schema Draft 2020-12 (core + validation vocabulary, local `$ref` only) with structured RFC 6901 error paths and fail-closed strictness on unknown keywords.

**Success Metrics:**
- Pure API (`! {}`) — zero network, filesystem, or process effects; remote `$ref` URIs are rejected deterministically.
- Identical validation results and error ordering on the evaluator, strict bytecode VM, and WASM builds (`cmd/wasm/`).
- Covers the Draft 2020-12 core, applicator, and validation keywords listed below, including `if`/`then`/`else`, `dependentRequired`, `dependentSchemas`, `allOf`/`anyOf`/`oneOf`/`not`, local `#/$defs/...` `$ref` with cycle detection, and correct JSON numeric equality across `JInt` and `JNumber`.
- Zero new Go module dependencies and zero expansion of the `serveapi` protocol build closure guarded by `scripts/check_protocol_closure.sh`.
- Registered as `"std/jsonschema" = "experimental"` in `std/STABILITY.toml`, reflected in `docs/docs/reference/stability.md` (`TestStabilityDocMatchesManifest` passes), and frozen in `.stdlib-golden/jsonschema.json`.

## Non-Goals

- **Remote `$ref` fetching** (`http://`, `https://`, `file://`): prohibited in pure `std/jsonschema` (violates A1 Determinism, A4 Explicit Authority, and A12 System Boundary). Callers that fetch external schemas must do so explicitly with `Net`/`FS` capabilities and pass the resolved schema `Json`.
- **ECMA-262 regex parity**: `pattern` and `patternProperties` use Go's RE2 engine (via `std/regex`), which guarantees linear-time matching with no catastrophic backtracking (ReDoS). Backreferences and lookarounds are rejected at `compile` time rather than silently accepted.
- **`$dynamicRef` / `$dynamicAnchor` and full vocabulary meta-schema negotiation**: deferred to a future revision.
- **Format assertions by default**: JSON Schema Draft 2020-12 treats `format` as annotation-only unless format-assertion vocabulary is enabled; this design keeps `format` annotation-only unless explicitly opted in later (never silently pretending unsupported formats are validated).
- **Schema generation from AILANG types**: already handled on the Go side by `internal/apiserver/schema/schema.go`; out of scope for `std/jsonschema`.
- **Modifying `std/json`**: `std/json` is `tier: stable` (`std/STABILITY.toml:20`) and remains untouched.

## Design Options

### Option A — Pure AILANG module (`std/jsonschema.ail`) reusing `std/json` and `std/regex` (Recommended for v1.2.0)

Implement `std/jsonschema.ail` in pure AILANG, reusing:
- `std/json` (`Json`, `get`, `asString`, `asNumber`, `asBool`, `asArray`, `asObject`, `keys`)
- `std/list` (`all`, `any`, `foldl`, `map`, `filter`, `length`, `find`)
- `std/string` (`length`, which uses `utf8.RuneCountInString` in `internal/builtins/string.go:109` — matching Draft 2020-12 Unicode code-point counting!)
- `std/regex` (`compile`, `isMatch` — linear-time RE2)

- **Pros**:
  - **Zero new Go code, zero new Go deps**, and zero risk to `scripts/check_protocol_closure.sh` or the interpreter's binary closure.
  - **Automatic evaluator + strict bytecode VM + WASM parity** — no new `internal/vm/builtins_adapted.go` entries or `internal/builtins/` registrations needed.
  - Direct, readable port path from the existing ~150-line pure-AILANG stopgap in `sunholo-data/clients` (`std-jsonschema-validator.md:8`).
  - Full control over **strict-mode unknown-keyword rejection**, **deterministic error ordering**, and **`JInt`/`JNumber` numeric equality**.
- **Cons**:
  - Slower than a native Go implementation on very large schemas/instances (e.g., megabyte arrays with `uniqueItems` or deeply nested `oneOf` branches).
  - Pre-compiling regexes via `std/regex.compile` still invokes the underlying `_regex_compile` cache on `pattern` keywords (pure, memoized in `internal/builtins/regex.go:51-60`).
  - Note: `std/regex` is currently `tier: experimental` (`std/STABILITY.toml:45`), which is fine because `std/jsonschema` also starts as `tier: experimental`.

### Option B — Stdlib-only Go builtin (`internal/builtins/jsonschema.go`)

Add pure registry builtins (`_jsonschema_compile`, `_jsonschema_validate`) in Go following `internal/builtins/json_decode.go` and `internal/builtins/yaml.go`, exposed to the strict VM via `internal/vm/builtins_adapted.go`.

- **Pros**: Fast on large payloads; full access to `encoding/json`, `regexp`, and `math/big` for exact `multipleOf` / `JInt` arithmetic; portable to `cmd/wasm/` (pure Go stdlib).
- **Cons**: Larger maintenance surface in Go, duplicates validation logic outside AILANG, requires VM adapted-builtin wiring and parity tests (`internal/vm/builtins_json_parity_test.go` precedent). Not needed until measured pure-AILANG latency proves insufficient.

### Option C — Wrap `github.com/google/jsonschema-go v0.4.4`

Wrap the existing `go.mod:20` dependency inside `internal/builtins/`.

- **Pros**: Reuses an existing dependency.
- **Cons**: Pulls `google/jsonschema-go` into the **core interpreter/runtime dependency closure** (today it is only imported by `internal/apiserver/feedback_tool.go:8` and `cmd/ailang-microrag-mcp/main.go:25`, V3); couples AILANG's error shape and strict-mode semantics to an external Go library's API and Draft behavior; still requires converting `eval.Value` (`Json` ADT) to Go `any` and back (losing `JInt` vs `JNumber` fidelity if routed through `float64`).
- **Verdict**: **Rejected** as core stdlib backing.

### Comparison Matrix

| Criterion | **Option A (Pure AILANG)** | Option B (Go stdlib builtin) | Option C (`google/jsonschema-go`) |
|---|---|---|---|
| New Go dependencies | **None** | None | Already in `go.mod`, **widens core closure** |
| Evaluator + VM + WASM parity | **By construction** | Via `builtins_adapted.go` + tests | Via `builtins_adapted.go` + tests |
| Strict fail-closed unknown keywords | **Exact control** | Exact control | Library-dependent |
| `JInt` vs `JNumber` exactness | **Native on `Json` ADT** | Native on `TaggedValue` | Risky (`float64` round-trip) |
| Large-payload throughput | Good for typical API/agent docs | Fastest | Fast |
| Effort / blast radius | **Lowest** (`std/jsonschema.ail` only) | Medium | Medium + closure coupling |

**Recommendation**: Ship **Option A (pure AILANG `std/jsonschema.ail`)** as `tier: experimental` in `v1.2.0`. Keep the public API opaque enough (`Schema` newtype + `compile`/`validateCompiled`/`validate`) that a future **Option B** Go-backed implementation can drop in behind the exact same signatures without breaking callers if profiling justifies it.

## Solution Design

### API Surface (`std/jsonschema.ail`, `tier: experimental`)

```ailang
module std/jsonschema
import std/json (Json)
import std/result (Result, Ok, Err)

-- One deterministic validation failure.
-- path is an RFC 6901 JSON Pointer ("" for root, "/items/2/count" for nested).
-- keyword is the failing JSON Schema keyword (e.g. "type", "required", "$ref").
export type ValidationError = {
  path: string,
  keyword: string,
  message: string
}

-- Compiled schema handle (construct via compile).
-- Holds the validated root schema, resolved local $defs index, and pre-checked
-- keyword/regex metadata.
export type Schema = Schema(Json)

-- Compile and strictly validate a JSON Schema (Draft 2020-12 subset).
-- Fails closed on invalid schema structure, unknown/unsupported keywords,
-- remote $ref URIs, and invalid/non-RE2 regex patterns.
export pure func compile(schema: Json) -> Result[Schema, string]

-- Validate a Json instance against a pre-compiled Schema.
-- Returns Ok(()) when valid, or Err(errors) with a non-empty, deterministically
-- ordered list of ValidationError records.
export pure func validateCompiled(schema: Schema, instance: Json) -> Result[(), [ValidationError]]

-- Convenience one-shot validation: compile(schema) then validateCompiled.
-- Schema compile errors are returned as Err([{ path: "", keyword: "$schema", message: msg }]).
export pure func validate(schema: Json, instance: Json) -> Result[(), [ValidationError]]

-- Boolean convenience wrapper: true iff validate(schema, instance) is Ok(()).
export pure func isValid(schema: Json, instance: Json) -> bool

-- Format errors as stable, human- and agent-readable lines ("<path> [<keyword>]: <message>").
export pure func formatErrors(errors: [ValidationError]) -> string
```

*(Signature conventions match `std/regex.ail`: two-stage `compile -> Result[Handle, string]` plus pure total/structured operations; data arguments ordered `(schema, instance)` matching `std/json` data-first style.)*

### Draft 2020-12 Keyword Coverage

| Category | Keywords | Semantics & Notes |
|---|---|---|
| Boolean schemas | `true`, `false` | `true` accepts everything; `false` rejects everything with `keyword: "false"` |
| Core / identifiers | `$schema`, `$id`, `$defs`, `$ref`, `$comment` | Local JSON Pointer `$ref` (`#`, `#/$defs/...`, `#/...`) only; RFC 6901 unescaping (`~1` → `/`, `~0` → `~`). Remote URIs (`http://`, `https://`, `file://`, or any non-`#` ref) fail closed at `compile` time. Cycle-safe via visited-ref/depth guard. |
| Annotations (accepted in strict mode) | `title`, `description`, `default`, `examples`, `deprecated`, `readOnly`, `writeOnly` | Accepted without failing strict unknown-keyword check; do not alter validation verdict. |
| Type & value | `type`, `enum`, `const` | `type`: string or array of strings from `null`, `boolean`, `integer`, `number`, `string`, `array`, `object`. `enum` and `const` use **JSON equality** (see below), not AILANG derived `Eq`. |
| Numeric | `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum`, `multipleOf` | Accepts both `JInt` and `JNumber` (see numeric rules below). `multipleOf` requires divisor `> 0`. |
| String | `minLength`, `maxLength`, `pattern` | `minLength`/`maxLength` count **Unicode code points** via `std/string.length` (`utf8.RuneCountInString`, V6). `pattern` uses RE2 (`std/regex.compile`/`isMatch`); non-RE2 features fail at `compile` time. |
| Array | `items`, `prefixItems`, `minItems`, `maxItems`, `uniqueItems`, `contains`, `minContains`, `maxContains` | `prefixItems` validates positional elements; `items` validates remaining elements (Draft 2020-12 rule — NOT Draft-07 `additionalItems`). `uniqueItems` uses JSON canonical equality. |
| Object | `properties`, `patternProperties`, `additionalProperties`, `required`, `minProperties`, `maxProperties`, `propertyNames`, `dependentRequired`, `dependentSchemas` | `required` checked in listed/sorted order; `additionalProperties` sees only keys not matched by `properties` or `patternProperties`. |
| Applicators | `allOf`, `anyOf`, `oneOf`, `not`, `if` / `then` / `else` | `if` applies `then` if valid, else `else` (if present); `if` failures themselves do not emit errors. `oneOf` passes iff **exact count == 1**. |
| Fail-closed / unsupported | Any other keyword (e.g. `$dynamicRef`, `$dynamicAnchor`, `unevaluatedProperties`, `unevaluatedItems` in MVP, `format` assertion, unknown typos) | Rejected at `compile` time with an error naming the keyword and schema path (CLAUDE.md §2 — never silently ignored!). |

*(Note: `unevaluatedProperties` and `unevaluatedItems` require tracking evaluated annotation sets through `allOf`/`anyOf`/`oneOf`/`if`/`then`/`else`/`$ref`. Either implement annotation tracking in Phase 2 or explicitly reject them at `compile` time in MVP so callers never assume they were enforced.)*

### Crucial `std/json` Semantic Details

`std/json.ail:14` defines:

```ailang
export type Json = JNull | JBool(bool) | JNumber(float) | JString(string)
                 | JArray([Json]) | JObject([{ key: string, value: Json }])
                 | JInt(int) deriving (Eq)
```

Three subtleties must be handled explicitly in `std/jsonschema`:

1. **`JInt` vs `JNumber` numeric equality**: AILANG's derived `Eq` treats `JInt(3)` and `JNumber(3.0)` as **unequal**, because they have different constructors. JSON Schema Draft 2020-12 treats `3` and `3.0` as equal in `enum`, `const`, and `uniqueItems`. `std/jsonschema` MUST define a dedicated `jsonEqual(a: Json, b: Json) -> bool` helper that:
   - Compares numbers numerically (exact int-to-int for `JInt`/`JInt`, float-to-float for `JNumber`/`JNumber`, and exact whole-number range-checked comparison for `JInt`/`JNumber` without silently rounding integers > 2^53).
   - Compares objects independent of field order (same key set and equal values per key).
   - Compares arrays element-by-element in order.
2. **`type: "integer"`**: Per Draft 2020-12 §6.1.1, a JSON number with zero fractional part (e.g., `JNumber(3.0)` as well as `JInt(3)`) is a valid `integer` — matching `std/json.ail`'s `integralFloat` convention (`std/json.ail:234-237`). Non-finite floats (`NaN`, `Infinity`) are neither `integer` nor `number`.
3. **RE2 vs ECMA-262 regex**: Document in `std/jsonschema.ail`'s module header and `docs/docs/reference/stdlib.md` that `pattern` and `patternProperties` use RE2: guaranteed linear time (no ReDoS), matching anywhere in the string (unanchored, matching JSON Schema spec), with backreferences and lookarounds rejected loudly at `compile` time.

### Determinism, Safety & Bounds

- **Pure (`! {}`)**: No `IO`, `FS`, `Net`, `Process`, or `Clock` effects.
- **No remote `$ref`**: Any `$ref` not starting with `#` fails `compile` loudly with `"remote $ref is not supported in pure std/jsonschema: <uri>"`.
- **Deterministic error order**: Object keys are processed in a stable order (matching `required` order and instance/schema order, never Go map order — `JObject` is already an ordered list `[{ key, value }]`).
- **Bounded recursion (A5, A9)**: Track both AST nesting depth and active `$ref` expansion chain; enforce an explicit ceiling (e.g., `maxDepth = 64`) that emits a structured `ValidationError` with `keyword: "$ref"` / `"$schema"` instead of overflowing the stack.

### Handling Duplicate Object Keys

`std/json.decode` returns `JObject([{ key: string, value: Json }])` preserving decoded order. `std/json.get` returns the first match (`std/json.ail:85-95`). `std/jsonschema` should follow `std/json.get` semantics consistently for instance property lookups and document the assumption that valid JSON objects have unique keys.

## Implementation Plan

### Files to Create
- `std/jsonschema.ail` — pure AILANG implementation of Draft 2020-12 validator (~350–500 lines, reusing `std/json`, `std/list`, `std/string`, `std/regex`, `std/option`, `std/result`).
- `examples/tests/std_jsonschema_test.ail` — unit + conformance tests covering every supported keyword, `JInt`/`JNumber` equality, Unicode code-point string lengths, local `$ref` + cycle rejection, remote `$ref` rejection, strict unknown-keyword rejection, non-RE2 pattern rejection, and RFC 6901 pointer escaping.
- `examples/runnable/jsonschema_validate.ail` — minimal runnable example demonstrating `compile`, `validate`, `formatErrors`.

### Files to Modify
- `std/STABILITY.toml` — add `"std/jsonschema" = "experimental"` under `# Experimental`.
- `docs/docs/reference/stability.md` — add `std/jsonschema` row to Experimental stdlib table (keeps `internal/iface/tier_test.go:134` `TestStabilityDocMatchesManifest` green).
- `docs/docs/reference/stdlib.md` — document `std/jsonschema` API, supported Draft 2020-12 subset, and RE2 vs ECMA-262 note.
- `.stdlib-golden/jsonschema.json` + `.stdlib-golden/jsonschema.sha256` — generated via `make freeze-stdlib`.

### Files Explicitly Unchanged
- `std/json.ail`, `std/list.ail`, `std/string.ail`, `std/regex.ail`
- `stability/overrides.yaml`
- `internal/types/`, `internal/eval/`, `internal/vm/`, `internal/builtins/`
- `go.mod` / `go.sum`

## Conflict Surface

None in compiler/runtime layers: `std/jsonschema` is a purely additive `tier: experimental` stdlib module. No parser, lexer, type-checker, elaborator, evaluator, or VM changes. Existing `std/json` and `internal/apiserver/schema/` are untouched.

- **Fixtures / gates that MUST still pass**: `make verify-stdlib`, `make check-stable-surface`, `go test ./internal/iface -run TestStabilityDocMatchesManifest`, `make check-protocol-closure`.
- **Intentional incompatibilities**: None.

## Testing Strategy & Acceptance Criteria

- [ ] `compile` rejects malformed schemas (non-object/non-bool root, wrong keyword value types like `"required": "foo"`, non-positive `multipleOf`, negative `minLength`/`minItems`/`minProperties`).
- [ ] `compile` fails closed on unknown keywords (e.g., `"typee": "string"`) naming the unknown keyword and schema path.
- [ ] `compile` fails closed on remote `$ref` (`"https://example.com/s.json"`, `"file:///etc/passwd"`) and invalid/non-RE2 regexes (backreferences, lookarounds).
- [ ] Local `#/$defs/...` `$ref` resolves cleanly, handles RFC 6901 `~0`/`~1` escaping, supports mutually recursive schemas on valid finite instances, and stops cleanly with a structured error when depth exceeds `maxDepth`.
- [ ] `JInt(3)` and `JNumber(3.0)` compare equal under `const`, `enum`, and `uniqueItems`; both satisfy `type: "integer"` and `type: "number"`; `JInt` values above `2^53` compare accurately without float-rounding collisions.
- [ ] `minLength` / `maxLength` count Unicode code points (e.g., `"é"` and `"🚀"` each have length `1`, matching `std/string.length`).
- [ ] `prefixItems` + `items`, `contains` + `minContains`/`maxContains`, `allOf`/`anyOf`/`oneOf`/`not`, `if`/`then`/`else`, `dependentRequired`, `dependentSchemas`, `patternProperties`, `additionalProperties`, `propertyNames` all match Draft 2020-12 semantics.
- [ ] `validate` returns `Ok(())` on valid instances and `Err(nonEmpty)` with deterministic RFC 6901 `path`, `keyword`, and `message` on invalid instances.
- [ ] Evaluator and strict bytecode VM produce byte-identical output on `examples/runnable/jsonschema_validate.ail` and `examples/tests/std_jsonschema_test.ail`.
- [ ] `std/jsonschema` appears as `experimental` in `std/STABILITY.toml` and `docs/docs/reference/stability.md`; `TestStabilityDocMatchesManifest`, `make verify-stdlib`, `make check-stable-surface`, and `make check-protocol-closure` all pass.

## Risks

| Risk | Impact | Mitigation |
|---|---|---|
| Pure-AILANG validator is slow on large arrays with `uniqueItems` (O(n²)) or deep schemas | Medium | Benchmark representative API/agent payloads in the sprint; keep `Schema` opaque so an Option B Go builtin (`internal/builtins/jsonschema.go` via `internal/vm/builtins_adapted.go`) can replace the internals with zero API break. |
| `pattern` uses RE2, so a real-world Draft 2020-12 schema with lookahead/backreference fails to compile | Low–Medium | Fail loudly at `compile` time with an explicit message naming RE2; never silently skip pattern validation. Document difference prominently. |
| `std/jsonschema` depends on `std/regex`, which is `tier: experimental` | Low | `std/jsonschema` itself launches as `tier: experimental` in `std/STABILITY.toml`; both may stabilize together or `std/jsonschema` wraps only `compile`/`isMatch`. |
| `JObject` duplicate keys or large `JInt` (> 2^53) edge cases | Low | Explicit `jsonEqual` and integer comparison tests; document first-key-wins matching `std/json.get`. |
| Recursion/expansion DoS from cyclic `$ref` schemas | Medium | Explicit depth cap and visited-ref guard returning structured `ValidationError`. |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Pure, deterministic validation and error ordering; no remote fetches or map-order nondeterminism |
| A2: Replayability | +1 | Pure function of `(schema, instance)`; replays identically everywhere |
| A3: Effect Legibility | +1 | All exports are `pure` (`! {}`) |
| A4: Explicit Authority | +1 | Remote `$ref` prohibited; callers must fetch explicitly with `Net`/`FS` |
| A5: Bounded Verification | +1 | Depth-capped `$ref`/recursion and linear-time RE2 regexes |
| A6: Safe Concurrency | +1 | Pure immutable values; trivially safe to run concurrently |
| A7: Machines First | +1 | Structured `{ path, keyword, message }` errors with RFC 6901 pointers for AI self-repair |
| A8: Minimal Syntax | 0 | Zero syntax changes |
| A9: Cost Visibility | 0 | No hidden I/O; documented performance trade-off of Option A vs Option B |
| A10: Composability | +1 | Composes directly with `std/json`, `std/yaml` (which decodes to `std/json.Json`), and `std/regex` |
| A11: Structured Failure | +1 | Fail-closed unknown keywords and typed `Result[(), [ValidationError]]` |
| A12: System Boundary | +1 | First-class boundary validation for untrusted JSON payloads |

**Net Score: +10** ✅ Proceed to planning.

### Hard Violation Check

- [x] A1 (Determinism): no network/FS, deterministic error order, RE2 linear-time matching
- [x] A3 (Effects): pure (`! {}`)
- [x] A4 (Authority): no ambient access; remote `$ref` rejected
- [x] A7 (Machines First): structured RFC 6901 `ValidationError` records

## References

- **Source issue**: #1888 (sunholo-data/ailang)
- **Prior triage**: `design_docs/planned/ailang-core-triage/std-jsonschema-validator.md` (2026-10-19); `design_docs/planned/issue-sweep/2026-12-15.md` line 152
- **Existing JSON / schema code**: `std/json.ail`, `internal/builtins/json_decode.go`, `internal/builtins/json_encode.go`, `internal/apiserver/schema/schema.go`, `internal/apiserver/feedback_tool.go` (`github.com/google/jsonschema-go v0.4.4` at `go.mod:20`)
- **Existing stdlib building blocks**: `std/list.ail` (`all` at line 176, `any` at line 172), `std/string.ail` (`length` at line 12), `internal/builtins/string.go` (`strLenImpl` at line 101), `std/regex.ail`, `internal/builtins/regex.go`
- **Stability & gates**: `std/STABILITY.toml`, `docs/docs/reference/stability.md`, `internal/iface/tier_test.go` (`TestStabilityDocMatchesManifest`), `scripts/check_protocol_closure.sh`, `internal/vm/builtins_adapted.go`

## Verification Log

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | No `std/jsonschema.ail` exists | `ls std/jsonschema.ail` | **Confirmed** — `No such file or directory` |
| V2 | `internal/apiserver/schema/schema.go` converts AILANG type strings *to* JSON Schema, not instance validation | Read `internal/apiserver/schema/schema.go` in full (322 lines) | **Confirmed** — exports `FromTypeString`, `TypeToSchema`, `RequestSchema`, `ResponseSchema` only |
| V3 | `github.com/google/jsonschema-go v0.4.4` is in `go.mod:20` and used only by `internal/apiserver/feedback_tool.go:8` and `cmd/ailang-microrag-mcp/main.go:25` | `grep -rn "jsonschema-go" go.mod internal/ cmd/` | **Confirmed** |
| V4 | `std/list.ail` already exports `all` (stale note in 2026-10-19 triage doc and 2026-12-15 issue sweep) | Read `std/list.ail:169-178` | **Confirmed** — `export pure func all[a](p: a -> bool, xs: [a]) -> bool = !_list_any(\x. !p(x), xs)` |
| V5 | `std/regex.ail` is `tier: experimental` and backed by Go's linear-time RE2 (`internal/builtins/regex.go`) | Read `std/regex.ail` in full, `internal/builtins/regex.go:1-60`, `std/STABILITY.toml:45` | **Confirmed** |
| V6 | `std/string.length` counts UTF-8 runes (`utf8.RuneCountInString`), matching JSON Schema Unicode code points | Read `std/string.ail:12-14` and `internal/builtins/string.go:101-112` | **Confirmed** |
| V7 | `std/json.Json` has separate `JInt(int)` and `JNumber(float)` constructors with `deriving (Eq)` | Read `std/json.ail:14` and `integralFloat` at `std/json.ail:234-237` | **Confirmed** |
| V8 | `scripts/check_protocol_closure.sh` guards the `serveapi` build closure | Read `scripts/check_protocol_closure.sh:1-45` | **Confirmed** |
| V9 | `std/STABILITY.toml` and `docs/docs/reference/stability.md` are checked for drift by `TestStabilityDocMatchesManifest` | `grep -rn "TestStabilityDocMatchesManifest" internal/` (`internal/iface/tier_test.go:134`) | **Confirmed** |
| V10 | Pure AILANG stdlib modules require no `internal/vm/builtins_adapted.go` registration; Go-backed upgrade path uses it | Read `internal/vm/builtins_adapted.go:1-45` | **Confirmed** |

## Open Questions (for quorum / sprint planning)

1. Should `unevaluatedProperties` and `unevaluatedItems` be included in the initial `v1.2.0` MVP (requires annotation-set threading through applicators and `$ref`), or explicitly fail closed at `compile` time until a follow-up?
2. Should `compile` support an optional `CompileOptions` record (e.g., `{ strict: bool, maxDepth: int }`) in a `compileWith` function, or stay minimal with strict-only defaults until a caller needs non-strict annotation skipping?
3. When `validate(schema, instance)` encounters a schema *compile* error, is `Err([{ path: "", keyword: "$schema", message: msg }])` preferred, or a distinct ADT variant? Current recommendation keeps `Result[(), [ValidationError]]` flat so callers match one error list, while `compile` separates schema errors cleanly.
4. For `multipleOf` on floating-point `JNumber` values, what tolerance/exact-decimal strategy should avoid binary float drift (e.g., `0.3` as a multiple of `0.1`)? Pure AILANG can use integer scaling or exact decimal parsing; document the chosen algorithm and test `multipleOf: 0.1` against `0.3`.
