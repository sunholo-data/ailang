# M-INVARIANT-KEYWORD-UN-ADVERTISE: stop teaching `invariant`, delete its dead contract kinds, say why at the parse site (#2298)

**Status**: Planned
**Target**: v1.0.2
**Priority**: P2 (diagnostic honesty; no language capability changes)
**Estimated**: 0.5–1 day (one milestone, parser + prompt + dead-code deletion)
**Dependencies**: None
**Author**: design-doc-creator role, coordinator task task-78eb344b (2026-12-15), verified at `origin/dev` = `8414251d9`
**Ruling**: Mark Edmondson, attended 2026-12-15, recorded on #2298 — this design implements the ruling, it does not re-open it.

---

## Problem Statement

`invariant` is lexed as a reserved keyword (`internal/lexer/token.go`: keyword map entry → `INVARIANT`, `IsKeyword` list, `IsReservedKeyword`) and is advertised to every agent as a Verification keyword alongside `requires`/`ensures` — in the active teaching prompt's reserved-keyword table and the docs reference page ("Invariant contract."). But **nothing in the parser ever produces an `invariant` contract**: the only parser rule that consumes contract blocks handles `requires` and `ensures` (`internal/parser/parser_contracts.go: parseContractBlocks`). The issue's sketch therefore dies on a diagnostic that sends the writer after the wrong thing:

```
$ ailang check r3.ail   # module r3 / export func k(x: int) -> int ! {} / invariant { x >= 0 } / { x }
Error: PAR_UNEXPECTED_TOKEN at r3.ail:3:1: expected next token to be {, got invariant instead
        Suggestion: Add or correct the { token
        PAR_NO_PREFIX_PARSE at r3.ail:3:1: unexpected token in expression: invariant
```

(Reproduced 2026-12-15 with the installed `ailang` v1.0.1 binary, commit `d12bfa3`; the parser, lexer, ast, core, effects, elaborate, runtime, format, iface and smt sources are byte-identical between `d12bfa3` and `origin/dev` `8414251d9` except `internal/parser/parser_pattern.go` (+7 lines, unrelated #2751 fix) — see Verification Log V1.)

Downstream of the keyword, `ast.InvariantKind` (`internal/ast/ast_decl.go`) and `core.InvariantKind` (`internal/core/core.go`) exist, and four code sites carry arms for a kind **nothing can ever construct**:

| Site | Dead arm |
|---|---|
| `internal/elaborate/file_funcs.go:75` | `case ast.InvariantKind: kind = core.InvariantKind` (plus the `!= ast.InvariantKind` filter term on line 58) |
| `internal/runtime/runtime.go:617` | `case core.InvariantKind:` in `attachContracts` (invariant = both pre- and post-condition) |
| `internal/effects/contracts.go:162` | `CheckInvariant(...)` — no non-test caller anywhere in the repo |
| `ast.ContractKind.String` / `core.ContractKind.String` | `"invariant"` cases |

The issue text says the "type checker (TC_CONTRACT_001 since #2283) and SMT paths that switch on it are dead". Verified reality is narrower: `internal/pipeline/check_bodies.go` (TC_CONTRACT_001) branches only on `core.EnsuresKind` (the `result` binding), and `internal/smt` contains **no** `InvariantKind` reference at all (grep: 0 hits). The dead arms are exactly the four listed above. This design deletes those four and only those four.

**Who is affected:** every eval/benchmark agent that trusts the teaching prompt. The prompt tells them `invariant` is a Verification keyword; they write `invariant { … }`; they get "Add or correct the { token" — the same defect class as the `ailang fmt` and `check_prompt_commands` incidents (a taught surface that does not exist), which CLAUDE.md treats as a measured, recurring failure mode.

**Impact:** correctness of what we teach, diagnostic honesty, ~40 lines of dead semantics code carrying a false claim ("invariant = pre AND post condition" in `attachContracts`) that a future implementer could wire up by accident.

## Goals

**Primary Goal:** agents are no longer told `invariant` exists, the dead kinds are gone, and a writer who uses `invariant { … }` where contracts go gets one positioned, actionable error — exactly per the ruling.

**Success Metrics:**
1. The active teaching prompt (`prompts/v0.16.21.md`) and `docs/docs/prompts/current.md` no longer list `invariant` as a Verification keyword; `make check-prompt-freeze` and `make check-llms-txt` stay green after the in-place edit.
2. `ast.InvariantKind` and `core.InvariantKind` no longer exist; `make build`, `make test`, `make lint` pass with zero references.
3. The issue's sketch fails with exactly one diagnostic: `PAR_INVARIANT_RESERVED` at the `invariant` token, saying it is reserved and not implemented and pointing to `requires`/`ensures`.
4. `{ invariant: int }` record-type fields, `{ invariant: 1 }` record literals and `r.invariant` field access still compile (verified working today — see Conflict Surface).
5. `invariant` remains in the lexer keyword map (still reserved, still rejected as a name with `PAR_RESERVED_KEYWORD`).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| Keep `invariant` reserved in the lexer (keyword map, `IsKeyword`, `IsReservedKeyword` untouched); only stop advertising it and add the contract-position diagnostic | Reservation is the ruling; removing the token would silently legalise `let invariant = ...` programs and change the `PAR_RESERVED_KEYWORD` surface | human (ruling) | design | low |
| Edit the LIVE active prompt `prompts/v0.16.21.md` in place (hash + mirror + llms.txt + current.md updates) rather than minting a v0.16.22 | The freeze rule is "only frozen versions are immutable"; v0.16.21 has no frozen marker (never banked), so in-place edit is the sanctioned path. A new version would leave the bad table in the registry's latest production tag chain for no benefit | human (ruling names the prompt-freeze rules) | design | med (one file + 4 regeneration steps, all gated) |
| New error code `PAR_INVARIANT_RESERVED` rather than reusing `PAR_RESERVED_KEYWORD` or `PAR_UNEXPECTED_TOKEN` | `PAR_RESERVED_KEYWORD` means "keyword used as a name"; here the keyword is used as a *contract*, which is a different intent needing a different fix. Codes are the eval harness's error-classification vocabulary | agent (implementer), within the ruling's required message | design | low |
| Delete `ContractContext.CheckInvariant` (public method on an internal type) along with the kind | Its only callers are its own tests; the evaluator's runtime interface (`internal/eval/eval_evaluator.go:579-580`) declares only `CheckRequires`/`CheckEnsures`, so it is unreachable in any engine | agent | design | low |
| Do not touch frozen prompt versions (≤ v0.16.20, `v0.16.21-compact`) that also list `invariant` | Immutability is the freeze contract; frozen versions are historical records, and the compact variant does not list `invariant` at all (verified) | human (ruling) | design | none |

### Design Freeze

All decisions above are settled by the ruling plus verification; none block implementation. The implementer may refine message wording and test placement within the specified behavior.

## Solution Design

### Overview

Three tightly-coupled slices in one milestone: (1) un-advertise the keyword in the live teaching prompt and the two docs surfaces, following the prompt-freeze update rules; (2) intercept `invariant` in the contract position with a dedicated positioned diagnostic; (3) delete the dead `InvariantKind` constants and their arms. No semantic behavior of any currently-compiling program changes.

### Architecture

**Slice A — un-advertise (prompt-freeze compliant).**

The freeze model (`internal/eval_harness/prompt_frozen.go`, D-41(c)): a version with NO `frozen` marker is mutable; every version's recorded hash must match its file bytes regardless (`ailang prompt freeze --check` via `make check-prompt-freeze`, `cmd/ailang/prompt_freeze_core.go: checkRegistries`). `prompts/versions.json` shows `v0.16.21` LIVE (no marker), `v0.16.20` and `v0.16.21-compact` frozen. Therefore:

1. Edit `prompts/v0.16.21.md` line 2688: `| Verification | \`requires\`, \`ensures\`, \`invariant\` |` → `| Verification | \`requires\`, \`ensures\` |`. This is the ONLY `invariant`-keyword mention in the file (line 653 is effect-row unification prose, unrelated; verified).
2. Update the recorded hash: `.agents/skills/prompt-manager/scripts/update_hash.sh v0.16.21` (computes SHA-256 and writes it into `prompts/versions.json` for the v0.16.21 entry).
3. Regenerate the mirrors and the deployed text surfaces — all are CI-gated:
   - `make build` (its `prepare-embed` step does `rm -rf cmd/ailang/prompts && cp -r prompts cmd/ailang/prompts` whenever the two differ) — the mirror prompt file and mirror `versions.json`.
   - `make generate-llms-txt` → `llms.txt`, `docs/llms.txt`, `docs/static/llms.txt` (index copies must reference the active version) and `docs/static/llms-full.txt` (must embed the active prompt **verbatim** — `scripts/check_llms_txt.sh` fails otherwise).
   - `make sync-prompts` (or `./docs/scripts/sync-prompts.sh`) → `docs/docs/prompts/current.md` (the site's verbatim copy of the active prompt).
4. Docs reference page `docs/docs/reference/reserved-keywords.md`: the row is currently `| \`invariant\` | Invariant contract. |` — false. Change the "current use" cell to: *Reserved; not implemented. No contract grammar produces it; `invariant { … }` after a function signature is `PAR_INVARIANT_RESERVED`. State entry/exit conditions with `requires`/`ensures`.* The row STAYS (that page's contract is the complete lexer map — "The lexer keyword map contains 41 entries … No words are released"); only the claim changes.

**Slice B — parser diagnostic.**

`parseContractBlocks` (`internal/parser/parser_contracts.go`) currently returns after the ensures blocks; the subsequent body parse then trips `peekError(LBRACE)` and the expression parser adds `PAR_NO_PREFIX_PARSE` — two diagnostics, both wrong-directed. Add, after the duplicate-ensures recovery at the end of `parseContractBlocks`:

```go
// `invariant` is reserved but no contract grammar consumes it (#2298): it
// was advertised as a Verification keyword, but nothing ever parsed it into
// a contract. Report the specific error at the keyword and consume the
// block so the body below still parses — the writer gets one actionable
// diagnostic instead of the generic "expected {" cascade.
for p.peekTokenIs(lexer.INVARIANT) {
	p.nextToken() // consume 'invariant'
	p.report("PAR_INVARIANT_RESERVED",
		"'invariant' is reserved and not implemented: AILANG has no invariant contracts",
		"Use 'requires { ... }' for entry conditions and 'ensures { ... }' for exit conditions")
	if p.peekTokenIs(lexer.LBRACE) {
		_ = p.parseContractBlock(ast.RequiresKind) // recovery only: result dropped
	}
}
```

The `for` loop (rather than an `if`) matches the duplicate-`requires` recovery style and also collapses repeated blocks (`invariant { a } invariant { b }`) into one diagnostic per block. `p.report` is the existing helper (`internal/parser/parser_error.go`) that builds a positioned `ParserError` with code, position, near-token and fix.

Companion, in `reservedKeywordError` (`internal/parser/parser_error.go`, the per-keyword suggestion switch), add:

```go
case lexer.INVARIANT:
	suggestions = append(suggestions,
		"'invariant' is reserved and not implemented",
		"For contracts, use requires (entry) or ensures (exit) instead")
```

so name-position uses (`let invariant = 5`, a parameter named `invariant`) — which today get only the generic "use a different name" pair — say the same thing the ruling mandates, consistently with how every other reserved word in that switch names its owner.

**Slice C — delete the dead kinds.**

- `internal/ast/ast_decl.go`: delete `InvariantKind` from the `ContractKind` iota (it is last — no renumbering) and its `String` case.
- `internal/core/core.go`: same for `core.InvariantKind`; update the `Contract.Kind` comment ("requires, ensures, or invariant" → "requires or ensures").
- `internal/elaborate/file_funcs.go`: drop `&& prop.Kind != ast.InvariantKind` from the filter (line 58) and the mapping case (lines 75-76). The filter keeps its `PropertyKind`-skip semantics.
- `internal/runtime/runtime.go` `attachContracts`: delete `case core.InvariantKind:` (the invariant-as-pre-AND-post arm); update the line-606 comment to `"requires", "ensures"`.
- `internal/effects/contracts.go`: delete `CheckInvariant` (unreachable: no non-test caller; the evaluator interface declares only CheckRequires/CheckEnsures); update the `ContractCheck.Kind` comment.
- Comment-only updates so no comment re-advertises the kind: `internal/format/decl.go` (`partitionProperties` doc: drop "InvariantKind is not produced by the current grammar"), `internal/iface/contracts.go` (line 13: "Property-test and invariant clauses" → "Property-test clauses"), `internal/trace/schema.go` (line 154: `// "requires", "ensures", "invariant"` → drop `invariant`).
- Tests that construct the kind synthetically: `internal/runtime/attach_contracts_test.go` (drop the `core.InvariantKind` row; pre/post counts 2/2 → 1/1), `internal/iface/contracts_test.go` (drop the `ast.InvariantKind` row), `internal/effects/contracts_test.go` (delete `TestCheckInvariant_OffMode`; drop the `ctx.CheckInvariant(...)` call and `invViolations` block from the `ViolationsByKind` test).

Deleting the kind is behavior-preserving by construction: the parser is the only producer of `ast.Property` kinds and it emits only `PropertyKind`, `RequiresKind`, `EnsuresKind` (grep for producers of `InvariantKind` outside its definition: only the elaborate mapping and tests — Verification Log V7).

### Implementation Plan

**Phase 1: one milestone (~0.5–1 day)**
- [ ] Parser: `PAR_INVARIANT_RESERVED` intercept in `parseContractBlocks`; `INVARIANT` case in `reservedKeywordError`; new tests (see Testing Strategy).
- [ ] Delete `ast.InvariantKind` / `core.InvariantKind` and the four dead arms; update the five comments; update the three tests.
- [ ] Prompt: edit `prompts/v0.16.21.md` Verification row; `update_hash.sh v0.16.21`; `make build` (mirror sync); `make generate-llms-txt`; `make sync-prompts`.
- [ ] Docs: `docs/docs/reference/reserved-keywords.md` row text; changelog entry in `changelogs/v0.32-current.md`.
- [ ] Gates: `make check-prompt-freeze`, `make check-llms-txt`, `make test` (or at minimum `make test-core` plus the touched packages), `make lint`, `make check-doc-samples` (contracts.mdx samples unchanged — should stay green).

### Files to Modify/Create

**New files:** none.

**Modified files:**
- `internal/parser/parser_contracts.go` — INVARIANT intercept, ~12 LOC
- `internal/parser/parser_error.go` — INVARIANT suggestion case, ~4 LOC
- `internal/ast/ast_decl.go` — delete kind + String case, −4 LOC
- `internal/core/core.go` — delete kind + String case, −4 LOC
- `internal/elaborate/file_funcs.go` — drop dead filter term + case, −4 LOC
- `internal/runtime/runtime.go` — drop dead arm + comment, −6 LOC
- `internal/effects/contracts.go` — drop `CheckInvariant` + comment, −7 LOC
- `internal/format/decl.go`, `internal/iface/contracts.go`, `internal/trace/schema.go` — comment updates, ±3 LOC
- `internal/runtime/attach_contracts_test.go`, `internal/iface/contracts_test.go`, `internal/effects/contracts_test.go` — drop kind rows/uses, ~−15 LOC
- New test file `internal/parser/invariant_contract_test.go` (or extend an existing contracts parser test), ~50 LOC
- `prompts/v0.16.21.md` — one table row, `prompts/versions.json` — one hash
- `docs/docs/prompts/current.md`, `llms.txt`, `docs/llms.txt`, `docs/static/llms.txt`, `docs/static/llms-full.txt` — regenerated, not hand-edited
- `docs/docs/reference/reserved-keywords.md` — one table row
- `changelogs/v0.32-current.md` — entry

## Examples

### The issue's sketch, before and after

**Before** (reproduced, v1.0.1 binary / origin/dev behavior):
```
PAR_UNEXPECTED_TOKEN at r3.ail:3:1: expected next token to be {, got invariant instead
  Suggestion: Add or correct the { token
PAR_NO_PREFIX_PARSE at r3.ail:3:1: unexpected token in expression: invariant
  Suggestion: This token cannot start an expression
```

**After** (specified by this design):
```
PAR_INVARIANT_RESERVED at r3.ail:3:1: 'invariant' is reserved and not implemented: AILANG has no invariant contracts
  2 | export func k(x: int) -> int ! {}
  3 | invariant { x >= 0 }
    | ^
  Suggestion: Use 'requires { ... }' for entry conditions and 'ensures { ... }' for exit conditions
```

Exactly one diagnostic; the position is the `invariant` token; the block is consumed so the body `{ x }` still parses.

### Unchanged, working programs (regression fixtures)

```ailang
-- record type field, record literal field, field access: all compile TODAY and must keep compiling
export type T = { invariant: int, y: int }
export func main() -> int ! {} =
  let r : T = { invariant: 1, y: 2 }
  r.invariant + r.y
```

```ailang
-- `invariant` as a name is still rejected (reservation unchanged), now with the tailored suggestion
let invariant = 5
→ PAR_RESERVED_KEYWORD … 'invariant' is reserved and not implemented … use requires (entry) or ensures (exit)
```

## Success Criteria

- [ ] `ailang check` on the issue's sketch emits exactly one diagnostic: `PAR_INVARIANT_RESERVED`, positioned at the `invariant` token, message says reserved + not implemented, fix says requires/ensures (acceptance test: new parser test asserting `len(errs) == 1` and code/position, mirroring `TestReservedKeywordInPatternBinder`).
- [ ] `grep -rn "InvariantKind" internal/ cmd/` returns zero hits.
- [ ] `prompts/v0.16.21.md` Verification row lists only `requires`, `ensures`; `ailang prompt` output no longer contains the keyword in the table; `make check-prompt-freeze` and `make check-llms-txt` green.
- [ ] `docs/docs/prompts/current.md` and `docs/static/llms-full.txt` match the edited prompt (regenerated, gates green).
- [ ] `docs/docs/reference/reserved-keywords.md` still lists `invariant` (still reserved) with the not-implemented use text.
- [ ] Record-field uses (`{ invariant: int }` type, `{ invariant: 1 }` literal, `r.invariant`) still pass `ailang check` (acceptance test: the Example above).
- [ ] All touched-package tests pass; `make test` green.

## Conflict Surface

### Syntactic positions touched

- Adds an explicit `lexer.INVARIANT` check in `parseContractBlocks` (`internal/parser/parser_contracts.go`), which runs in the post-signature position of `parseFunc` (`internal/parser/parser_func.go:128`) — after `requires`/`ensures` blocks, before tests/properties/body parse. It *consumes* `invariant { … }` for recovery; it does not add any accepted program (every input containing it still fails checking).

### What else lives here

| Position (after `! {Effects}` in a func declaration) | Existing valid form | Shape |
|---|---|---|
| Post-signature | requires block | `requires { pred, … }` |
| Post-signature | ensures block | `ensures { pred, … }` |
| Post-signature | tests / properties blocks | `tests [ … ]` / `properties [ … ]` |
| Post-signature | body | `{ <expr> }` |
| Post-signature (this change) | `invariant { … }` | rejected with `PAR_INVARIANT_RESERVED`, block consumed |

`INVARIANT` is emitted by the lexer only for the exact literal `invariant`, so the token-equality check is unambiguous at one token of lookahead. No currently-valid construct can begin with `INVARIANT` in this position (verified: the only grammar that accepts `INVARIANT` anywhere is contextual-field position, below).

**`INVARIANT` in other positions — untouched, must keep working:**
- Record-type fields and record-literal fields: `{ invariant: int }` / `{ invariant: 1 }` — accepted via `isContextualFieldKeyword` (`internal/parser/parser.go:258`, which lists `INVARIANT` alongside `REQUIRES`/`ENSURES`/`PROPERTY`/`TEST`) and `PAR_FIELD_NAME_EXPECTED` handling. **This arm is NOT removed.** Verified compiling today (V4).
- Field access `r.invariant` — verified compiling today (V4).
- Name positions (params, let binders, patterns, record fields as above) — `PAR_RESERVED_KEYWORD` / `PAR_FIELD_NAME_EXPECTED` paths; only the *suggestion text* gains an INVARIANT case.

### Disambiguation strategy

Pure token equality on `lexer.INVARIANT` in one position. The recovery reuses `parseContractBlock(ast.RequiresKind)` and drops the result — the block shape (`{ pred, pred }`) is identical to a requires block, so recovery cannot mis-parse anything a requires block could not already parse (and both `PAR_CONTRACT_UNCLOSED` and predicate errors inside the consumed block still surface, which is correct: they are real errors in the writer's predicate).

### Programs that MUST still work

1. `examples/runnable/contracts/scoring.ail` — requires/ensures in the exact post-signature position this change intercepts.
2. `examples/runnable/contracts/invoice.ail` — same, with multiple contract clauses.
3. `std/math.ail`, `std/string.ail` — stdlib contracts (`requires {` verified present).
4. The record-field fixture from Examples (new regression test).
5. `docs/docs/guides/contracts.mdx` samples — gated by `make check-doc-samples`, unchanged by this design.
6. Frozen prompt versions ≤ v0.16.20 and `v0.16.21-compact` — byte-immutability is itself a program of the freeze gate; this change must not touch them (the compact variant contains no `invariant` table row — V5).

### What deliberately changes

- The **diagnostic** for `invariant { … }` in contract position: from the two-error `PAR_UNEXPECTED_TOKEN` + `PAR_NO_PREFIX_PARSE` pair to the single `PAR_INVARIANT_RESERVED`. Any test pinning the old pair for this exact input would need a one-line update (verified: no existing test or golden mentions `invariant` in a contract position — V6).
- The **prompt bytes** of the LIVE v0.16.21 entry (hash re-recorded; all regeneration gates updated in the same change).
- `ContractContext.CheckInvariant` is removed. It is an exported method of an internal package with no production caller; no external consumer can import `internal/effects` (module-internal). If a future invariant lane lands, it will reintroduce what it needs.
- Nothing else: no currently-compiling program starts failing, no keyword is released, no frozen artifact changes.

## Testing Strategy

**Unit tests:**
- New parser test (e.g. `internal/parser/invariant_contract_test.go`), modeled on `TestReservedKeywordInPatternBinder` (#2751): (a) the issue's sketch yields **exactly one** error, code `PAR_INVARIANT_RESERVED`, at the `invariant` line/column, with message/fix containing "reserved"/"not implemented" and "requires"/"ensures"; (b) `invariant { a } invariant { b }` yields two `PAR_INVARIANT_RESERVED`, and the body still parses (no cascade errors); (c) `invariant` without a following `{` reports the code and does not panic; (d) `let invariant = 5` still yields `PAR_RESERVED_KEYWORD` whose suggestions mention requires/ensures.
- Regression: record-type field, record literal field and `r.invariant` access compile — assert via `ailang check`-level test or extend an existing contextual-field parser test.
- Updated: `attach_contracts_test` (1/1 pre/post), `iface/contracts_test` (filter drops nothing new), `effects/contracts_test` (invariant assertions removed; `ViolationsByKind` still covered by requires/ensures).

**Integration tests:**
- `ailang check` on a fixture file matching the issue sketch (add to the parser CLI integration tests or `tests/` fixtures if that is the existing convention) showing the single new diagnostic end-to-end.
- Gates as tests: `make check-prompt-freeze`, `make check-llms-txt`, `make check-prompt-commands` (devtools prompt unaffected), `make check-doc-samples`.

**Manual testing:**
- `ailang prompt | grep -i invariant` → no keyword-table hit (the effect-row unification prose on the Rand line may still legitimately contain the word "invariant").
- `ailang prompt --list` → v0.16.21 still active, not frozen.

## Non-Goals

- **Implementing `invariant` contracts** — the ruled-out half of #2298's either/or. If a future lane wants them, it re-adds a kind deliberately, with semantics.
- **Releasing the keyword** — explicitly rejected by the ruling; the lexer map keeps its 41 entries.
- **Editing frozen prompt versions** — immutable by the freeze contract; their historical tables are records, not advertisements.
- **Expression-position `invariant`** (e.g. a stray `invariant { … }` mid-body) — keeps the existing generic `PAR_NO_PREFIX_PARSE`; the advertised contract position is the one that must diagnose well.
- **Fixing the pre-existing "43 keywords" drift** in the prompt's intro sentence (the lexer map has 41 entries; the table listed 40 rows before this change, 39 after). Out of scope for this ruling; noted here as a candidate one-line follow-up so no reviewer rediscovers it as if this change caused it.
- **`TC_CONTRACT_001` / SMT changes** — the issue's premise that these switch on `InvariantKind` is false (V3); there is nothing to delete there.

## Deferred Decisions

- Exact wording of the `PAR_INVARIANT_RESERVED` message and fix, and whether the near-token excerpt window style matches sibling diagnostics — implementer may refine, provided the message states "reserved", "not implemented", and points to `requires`/`ensures` (ruling requirement).
- Whether the parser test lives in a new file or an existing contracts test file — implementer's choice by repo convention.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No runtime semantics change; the new diagnostic is a pure function of the token stream |
| A2: Replayability | 0 | Traces unchanged for all compiling programs |
| A3: Effect Legibility | 0 | No effect surface touched |
| A4: Explicit Authority | 0 | No capability change |
| A5: Bounded Verification | +1 | Removes a kind the verifier pipeline could never receive, and a false "invariant = pre+post" attach arm |
| A6: Safe Concurrency | 0 | Untouched |
| A7: Machines First | +1 | Agents stop being taught a keyword that fails, and the failure they do get is one positioned, fix-directed diagnostic — the exact defect class this axiom exists for |
| A8: Minimal Syntax | 0 | No syntax added; one dead keyword un-advertised |
| A9: Cost Visibility | 0 | Untouched |
| A10: Composability | 0 | Untouched |
| A11: Structured Failure | +1 | A wrong-directed generic error pair becomes one coded, positioned, fix-carrying diagnostic |
| A12: System Boundary | 0 | Untouched |

**Net Score: +3** → **Decision: Proceed**

Hard violations: none (no −1 on A1/A3/A4/A7; no scores below 0).

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Prompt edit missed a regeneration step → CI red (freeze, llms, docs gates) | Med | All four regeneration steps are listed with their gates in Slice A; the gates themselves are the checklist — run `make check-prompt-freeze`, `make check-llms-txt` before pushing |
| `check_prompt_commands`-style truth drift: some other prompt or doc still teaches `invariant` | Low | Verified: the only keyword-table mentions are the (frozen) historical prompts, `v0.16.21.md` line 2688, `docs/docs/prompts/current.md` (regenerated), `reserved-keywords.md` (row text changed, row kept), and `llms-full.txt` (regenerated). Prose uses of "invariant" (effect unification, `prompts/agent/convergence-workflow.md` "state the invariant", contracts guide "loop invariants") are English, not the keyword — left alone |
| Deleting `CheckInvariant` breaks an unknown external caller | Low | `internal/effects` is module-internal (not importable outside the repo); repo-wide grep shows only its own tests |
| Recovery loop mis-consumes tokens on malformed input (`invariant` with no `{`) | Low | Guarded: the block consume only runs `if p.peekTokenIs(lexer.LBRACE)`; otherwise the report stands and the existing cascade applies — covered by test case (c) |

## Verification Log

Every load-bearing claim above, checked at `origin/dev` = `8414251d9` on 2026-12-15 (working tree clean, identical to origin/dev):

| # | Claim | Method | Result |
|---|---|---|---|
| V1 | The issue's behavior reproduces on dev | `ailang check` (installed v1.0.1 binary, commit `d12bfa3`, an ancestor of dev); `git diff --stat d12bfa3..origin/dev` over lexer/parser/ast/core/effects/elaborate/runtime/format/iface/smt/prompts/reserved-keywords | Reproduced verbatim: `PAR_UNEXPECTED_TOKEN at r3.ail:3:1: expected next token to be {, got invariant instead` + `PAR_NO_PREFIX_PARSE`. Only diff in touched areas: `internal/parser/parser_pattern.go` (+7, #2751, unrelated) |
| V2 | Nothing parses `invariant` into a contract; the lexer reserves it | `grep -rn "InvariantKind" internal/parser/` → 0 hits; `internal/lexer/token.go` keyword map has `"invariant": INVARIANT`, listed in `IsKeyword` and covered by `IsReservedKeyword`; `parseContractBlocks` handles only `REQUIRES`/`ENSURES` (read in full) | Confirmed |
| V3 | Dead arms are exactly: elaborate mapping, runtime attach, effects `CheckInvariant`, the two `String` cases; TC_CONTRACT_001 and SMT have no `InvariantKind` arm | `grep -rn "InvariantKind" --include="*.go" .` (full inventory in Problem Statement); read `internal/pipeline/check_bodies.go` (branches only on `core.EnsuresKind`); `grep -rn "InvariantKind\|invariant" internal/smt/` → 0 kind hits | Confirmed; the issue's "type checker and SMT paths" premise is corrected to the four real sites |
| V4 | Record-field and field-access uses of `invariant` compile today and are accepted via `isContextualFieldKeyword` | `ailang check` on two fixtures (`{ invariant: 1, y: 2 }` + `r.invariant`; `export type T = { invariant: int, y: int }`) — both `✓ No errors found!`; read `internal/parser/parser.go:250-262` | Confirmed — these MUST still work post-change |
| V5 | `v0.16.21` is LIVE (in-place edit permitted); `v0.16.20` and `v0.16.21-compact` are frozen; the compact variant does not list `invariant` | `prompts/versions.json`: `v0.16.21` has no `frozen` marker, `active: v0.16.21`; `v0.16.21-compact` and `v0.16.20` have frozen markers; `grep -n "invariant" prompts/v0.16.21-compact.md` → 0 hits | Confirmed |
| V6 | An in-place edit requires hash + mirror + llms.txt + current.md updates (all gated) | Read `cmd/ailang/prompt_freeze_core.go` (`checkRegistries` verifies recorded hash vs file bytes for EVERY entry and source-vs-mirror entry equality), `make/build.mk` `prepare-embed` (full `cp -r prompts cmd/ailang/prompts`), `scripts/check_llms_txt.sh` (3 index copies + verbatim embed in `docs/static/llms-full.txt`), `docs/scripts/sync-prompts.sh` → `docs/docs/prompts/current.md`, `.agents/skills/prompt-manager/scripts/update_hash.sh` exists | Confirmed |
| V7 | The parser is the only producer of `ast.Property` kinds (so deleting the kind is behavior-preserving) | `grep -rn "InvariantKind"` across all `.go`: non-test references are exactly the const definitions, `String` cases, the elaborate mapping, the runtime arm, `CheckInvariant` — no producer outside the parser; the parser emits only Property/Requires/Ensures (read `parseContractBlocks`, tests/properties parsing) | Confirmed |
| V8 | `PAR_INVARIANT_RESERVED` is unallocated | `grep -rn "PAR_INVARIANT" . --include="*.go" --include="*.md"` → 0 hits; existing parser contract/reserved codes are `PAR_CONTRACT_INVALID_PRED`, `PAR_CONTRACT_UNCLOSED`, `PAR_RESERVED_KEYWORD`, `PAR_UNEXPECTED_TOKEN`, `PAR_NO_PREFIX_PARSE` | Free |
| V9 | No test, golden, example, stdlib or benchmark pins `invariant` as a contract keyword | `grep -rn "\binvariant\b" std/ examples/ eval_projects/ tests/ goldens/ stability/` → only English-prose comments (e.g. `examples/runnable/contracts/scoring.ail:9`); the three test files that reference the kind construct it synthetically (read all three) | Confirmed |
| V10 | The prompt's only keyword-table mention is line 2688; line 653 is effect-row prose | `grep -n "invariant" prompts/v0.16.21.md` → 2 hits, both read | Confirmed |
| V11 | "AILANG reserves 43 keywords" is a pre-existing drift (not caused or fixed by this design) | `sed -n '/^var keywords/,/^}/p' internal/lexer/token.go | grep -c '":'` → 41 entries; prompt table rows before this change: 40 (counted); `docs/docs/reference/reserved-keywords.md` says "41 entries" | Confirmed as pre-existing; logged, not fixed |
| V12 | `CheckInvariant` has no non-test caller | `grep -rn "CheckInvariant" internal/ cmd/ std/` → definition + `contracts_test.go` only; `internal/eval/eval_evaluator.go:579-580` interface declares only `CheckRequires`/`CheckEnsures`; `internal/` not importable outside the module | Confirmed |

Negative-existence claims relied on by this design (V2, V3, V5, V7, V8, V9, V12) each carry their grep/read above.

## Related Documents

The auto-search's top matches (pi-harness sprint plans, bytecode interpreter, OpenRouter routing) are unrelated noise — no design doc covers this topic (checked: the only #2298 mentions in `design_docs/` are the issue-sweep tables). Genuinely related:

- [design_docs/planned/issue-sweep/2026-12-15.md](../issue-sweep/2026-12-15.md) — records #2298 as NEEDS-DECISION with the same reproduction; this design is the ruled answer.
- [design_docs/planned/v1_1_0/m-contract-verification-coverage.md](../v1_1_0/m-contract-verification-coverage.md) — contract *verifier* statuses; orthogonal (no keyword semantics).
- `internal/parser/reserved_keyword_pattern_test.go` (#2751) — the "exactly one diagnostic" precedent this design's parser test mirrors.
- [docs/docs/reference/reserved-keywords.md](../../../docs/docs/reference/reserved-keywords.md) — the reference page whose one row text changes.

## References

- Issue #2298 — `invariant` is a reserved contract keyword but is never parsed into a contract (ruled 2026-12-15).
- Issue #2283 — contracts are type-checked (TC_CONTRACT_001); the issue text's claim that this path switches on `InvariantKind` is corrected in V3.
- [Design Axioms](/docs/references/axioms) — scoring above.
- Prompt freeze: D-41(c) (`internal/eval_harness/prompt_frozen.go`), `make check-prompt-freeze`, `make check-llms-txt`, `make check-prompt-commands`.

---

**Document created**: 2026-12-15
**Last updated**: 2026-12-15
