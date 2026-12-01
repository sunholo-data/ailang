# M-FIRST-CLASS-BITWISE-OPS: bitwise operators as VM opcodes and as 64-bit bit-vectors in the verifier

**Status**: Implemented 2026-12-01 (PR #2537). All ten sprint milestones are complete; see the [sprint plan](sprint-plan-m-first-class-bitwise-ops.md) and the [Implementation Report](#implementation-report). Strict-VM perft(4) measured 5.30 s → 3.26 s (1.63×).
**Target**: v1.1.0
**Priority**: P2. Language-wide performance and verification gain, motivated by the chess engine; nothing is broken without it.
**Estimated**: 4–5 days (VM ~1.5 days, verifier ~2.5 days, KPI/docs ~1 day). Doubled from the first guess.
**Dependencies**: None hard. **Coordinates with** [M-VM-QUICK-WINS](../../planned/v0_55_0/m-vm-quick-wins.md) W5 (integer `%` as an opcode), which has the same fix site; whichever lands first does the routing (see Phase 1). Respects the D2 (a′) ruling of [M-VERIFY-SOUNDNESS-COVERAGE](../../planned/v0_61_0/m-verify-soundness-coverage-program.md) (see H2).
**Motivating workload**: [M-CHESS-ENGINE](../../implemented/v1_0_0/m-chess-engine.md) (`examples/chess/`, bitboards).
**Quorum**: trigger 1 fires (design-freeze item F1 needs a human ruling, because it builds on Mark's D2 ruling).
- Round 1 (2026-11-30) was BLOCKED: kimi-k3 and glm-5-3 rejected, astra was absent (quota), and the controller passed. All objections were accepted:
  - **The callee-closure premise was unverified.** Answered by V21/V22. The trigger is now the existing skip, so there is no separate selection pass. TST-BITOP-13/14 test the callee boundary.
  - **BV division by zero and `MIN / -1`.** Answered by V19 and TST-BITOP-15.
  - **Shift semantics at counts ≥ 64.** Answered by V20.
  - **Other `stmt` consumers.** Answered by V18.
- Round 2 (same day) was BLOCKED: kimi-k3 and gemini-4-carbon rejected, astra was absent (quota), glm-5-3 returned invalid output (salvaged as a reject), and the controller passed. Both objections were accepted and answered in the doc:
  - **The trigger did not cover bitwise ops in contracts**, which skip by a second path. Answered by V23, the two-site trigger and TST-BITOP-17.
  - **`b - 1` at `b = MIN` overflows**, so `clearLowest` with `requires { b != 0 }` is a violation under `--int-model=int64`. Answered by V24; TST-BITOP-06 now uses `b > 0`, and TST-BITOP-16 pins the overflow behaviour.
- The re-quorum-once guardrail is spent. The revised doc goes to the human together with F1, and has not been reviewed a third time.

## Axiom Compliance

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | 0 | No semantics change: every new opcode computes what the registered builtin computes today, gated by evaluator/VM parity tests |
| A2: Replayability | 0 | Chess replay fixtures must stay byte-identical across both engines |
| A3: Effect Legibility | 0 | Pure operators; no effect rows touched |
| A4: Explicit Authority | 0 | No capabilities |
| A5: Bounded Verification | +1 | Contracts on bitwise code go from SKIPPED (`unsupported_encoding`) to decided, with exact 64-bit machine semantics |
| A6: Safe Concurrency | 0 | None |
| A7: Machines First | +1 | Agents writing hash, PRNG, codec or bitboard code get a counterexample (e.g. `sq = 63`) instead of a skip |
| A8: Minimal Syntax | 0 | No syntax. `|` stays a function (`bitwiseOr`), per [M-BITWISE-OPS](../../implemented/v0_10_1/m-bitwise-operators.md) |
| A9: Cost Visibility | +1 | A bitwise op stops costing ~15× an arithmetic op (V9); perft becomes a tracked VM KPI |
| A10: Composability | 0 | Opcodes and sort selection are internal |
| A11: Structured Failure | +1 | A possibly-negative shift becomes a reported obligation, not just a runtime `RT_SHIFT` |
| A12: System Boundary | 0 | None |

**Net Score: +4** → **Decision: Move forward.** No −1 on A1/A3/A4/A7.

## Problem Statement

`& ^ ~ << >>` are core operators (`core.OpBitwise*`, `core.OpShift*`). After operator lowering, though, they become ordinary builtin calls (`$builtin.bitwiseAnd_Int` and the like, `internal/pipeline/op_table.go:46-51`). `+ - * / < ==` lower to dedicated forms instead. Two subsystems treat these builtin calls as second-class, for the same reason:

**1. On the VM they take the slowest builtin path.** `internal/gen/lower/expr.go:255-260` turns every `$builtin.X` application into `stmt.BuiltinCall{"_X"}`. The `_bitwise*_Int` and `_shift*_Int` names are not native VM builtins (`internal/bytecode/builtin_names.go` has none). They fall into the generic adapter (`internal/vm/builtins_adapted.go:30-58`), which, on every call:
- allocates an `[]eval.Value`;
- converts each argument VM→evaluator;
- installs a `defer`/`recover`;
- calls the registry Impl;
- converts the result back.

The measured cost (V9) is that a loop doing three bitwise ops per iteration runs **4.1× slower** than the same loop doing three arithmetic ops (1.06 s vs 0.26 s for 5M iterations).

The chess engine shows the real-program cost (V8). In a CPU profile of a depth-4 search, `adaptBuiltin` is **27% cumulative** and `bytecodeToEval` alone 9%. In perft(4), `adaptBuiltin` is **37%**.

`std/math.bitwiseOr` makes `|` worse. It is defined as `~(~a & ~b)` (`std/math.ail:131`), which is four adapted builtin calls plus a function call, although a registry builtin `bitwiseOr_Int` exists (V5).

**2. In the verifier they are unencodable.** `internal/smt/types.go` `BuiltinToSMTOp` maps `add_Int`, `lt_Int` and so on, but no bitwise name. Any function using `&`, `<<` and friends is therefore SKIPPED with `unsupported_encoding`, even under `--int-model=int64` (V1).

There is a `bvand`/`bvshl` table in `internal/smt/codegen_operators.go:20-22, 45-46`, but only for pre-lowered `Intrinsic`/`BinOp` nodes, which the file's own comment says "should not appear" after lowering. It is also ill-sorted: it would apply `bvand` to `Int`-sorted terms (V2).

So nothing in a bitboard engine, hash, PRNG or codec can be proved. The cost is concrete: a contract like `ensures { result > 0 }` on `1 << sq` is wrong at `sq = 63`, and Z3 finds that in milliseconds once the operator is encoded (V10).

**Impact:**
- Any integer-heavy AILANG program on the VM: chess, SplitMix64/FNV/murmur ports (stapledons-godot `sim/rng.ail`) and the hash benchmarks.
- Every contract on such code is silently unverifiable. "Bit-vector encoding for bitwise operators (currently skipped)" is already listed as Future Work in the verify program and in [M-VERIFY-COVERAGE-TAIL](../../planned/v0_64_0/m-verify-coverage-tail.md). This doc is that item.

## Goals

**Primary Goal:** bitwise operators are first-class on both engines and in the verifier. They compile to VM opcodes, and verify under an exact 64-bit bit-vector encoding, without changing any existing verdict or runtime result.

**Success Metrics:**
- The opcost micro-benchmark bitwise loop is within 1.5× of the arithmetic loop (today 4.1×).
- perft(4) on the strict VM is ≥ 1.4× faster than the pre-change binary, measured as an interleaved base-vs-head A/B on one host (on the Studio: 1.41–1.53 s → ≤ 1.0 s), and `adaptBuiltin` is gone from the chess profile top 30.
- The three probe contracts in V10 verify (two) or produce a counterexample (one). Today all three are SKIPPED.
- The default-mode verify gap map shows **no verdict change** for any function without a bitwise operator.

## High-Impact Decisions

| # | Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|----------|-----------------|-----------|----------|-------------|
| H1 | VM route: lower the `$builtin` int-operator names to `stmt` operator kinds compiled to new opcodes (recommended), **or** add native `BuiltinTable` entries | Opcodes remove the call, the moves and the conversions; native entries keep the call overhead but touch less | agent (measure both on opcost, keep the faster) | design | med |
| H2 | Verifier encoding: **per-goal 64-bit bit-vectors.** A goal that the existing check skips today because its own body uses a bitwise builtin is re-encoded whole, including contracts and callees, with every `int` as `(_ BitVec 64)`. Every other goal keeps `Int` exactly as today, even if it calls a bitwise helper | D2 rejected a global BitVec mode because it "changes the solver theory for everything". The trigger is the existing skip, so only goals with no verdict today change theory. Measured: the per-operation `int2bv`/`bv2int` alternative takes 2.5 s on a trivial query, pure BV64 takes < 10 ms for three (V10) | **human** (builds on D2) | design | high |
| H3 | Overflow in a BV goal mirrors D2 (a′): a sign-extension check (65-bit for add/sub/neg, 128-bit for mul; V25) feeds the existing `%int64` obligation, a caveat by default and a violation under `--int-model=int64` | Same user-visible contract as `Int` goals; the reason code stays `int_overflow` | compiler | design | low |
| H4 | A shift whose amount may be negative is an obligation. New reason code `shift_negative` on the obligation channel, always a violation (the runtime traps `RT_SHIFT`) | Additive reason code in the evidence schema | agent | design | low |
| H5 | `std/math.bitwiseOr` becomes `bitwiseOr_Int(a, b)` (the existing registry builtin), lowered to an opcode | Same signature, so `make freeze-stdlib` shows no interface change; the body gets 5× shorter | agent | compile | low |

### Design Freeze

- [x] **F1 (H2):** ruled **approved** by Mark, 2026-11-30 (attended session). Per-goal BV64, triggered only by today's bitwise skip at either site (body pre-check or contract encoder), is consistent with D2 (a′). Goals that are not skipped today stay `Int`, and nothing that verifies today changes theory.

## Solution Design

### Overview

There are two independent halves with one root cause, plus a standing measurement:
1. **VM:** route the int-operator builtins to opcodes at the one lowering site.
2. **Verifier:** give bitwise operators an exact encoding by choosing the bit-vector sort for the goals that use them.
3. **KPI:** make the chess engine's perft the VM benchmark that keeps this honest. Use it with Z3 contracts and the replay fixtures as a cheap filter that rejects a wrong optimisation before anyone measures its speed.

### Architecture

**VM (Phase 1).**
- `stmt.BinOpKind` gains `OpBitAnd`, `OpBitXor`, `OpBitOr`, `OpShl`, `OpShr` and `OpUshr`; `stmt.UnOpKind` gains `OpBitNot`.
- `internal/gen/lower/expr.go:255` maps the seven registry names (`bitwiseAnd_Int`, `bitwiseXor_Int`, `bitwiseOr_Int`, `bitwiseNot_Int`, `shiftLeft_Int`, `shiftRight_Int`, `shiftRightLogical_Int`) to those kinds before the generic `BuiltinCall` fallback. If W5 has not landed, `mod_Int` → `stmt.OpMod` goes in the same table, which closes W5's "check whether any other `_*_Int` builtin is reached the same way".
- `internal/bytecode/compiler/expr.go` `simpleBinOpcode` and `compileUnOp` emit new opcodes `OpBand`, `OpBxor`, `OpBor`, `OpBnot`, `OpShl`, `OpShr` and `OpUshr`.
- `internal/vm` executes them inline on `TagInt`. The three shifts check `amount < 0` and raise the same `RT_SHIFT` error, with the same message and the same `amount` field, as `internal/builtins/math_bitwise.go`. Shift counts ≥ 64 keep Go semantics: `<<` gives 0, `>>` sign-fills, the logical shift gives 0.
- The evaluator is untouched; it keeps calling the registry Impls. Parity is the gate.

**Verifier (Phase 2).**
- **BV64 mode is triggered by the existing skip, not by a new pass.**
  - Today a goal is skipped for a bitwise builtin at **two** sites:
    1. The body pre-check. A function whose own body (lambda bodies included) contains a bitwise builtin is rejected at `show_rejection.go:47`; the detector is `firstUnencodableBuiltin` (`internal/smt/encodable.go:602`).
    2. The contract encoder. A bitwise builtin in `requires`/`ensures` is not pre-checked. Encoding the clause fails in `codegen_apps.go:174` (`unsupported application: $builtin.bitwiseAnd_Int`), which `codegen.go:545-618` wraps as "cannot encode requires/ensures clause" (V23).
  - Phase 2 makes the second site return a typed error that names the builtin, so neither trigger parses message strings.
  - It then changes one thing at both sites: when the skip's blocker is one of the seven bitwise names, the goal is re-encoded from the start with the encoder in BV64 mode. The goal means the body, `requires`/`ensures`, and every callee `resolveCalleesFromRoots` (`callee_resolver.go:88`) inlines, unrolls or declares for it.
  - The mode is one value per encode call, not per expression, so a BV term can never meet an `Int` term inside a goal.
  - In BV64 mode, `firstUnencodableBuiltin` and `IsSMTEncodableForCallee` treat the bitwise names as encodable.
- **Consequence: the set of goals that change theory is exactly the set skipped today for a bitwise builtin, by construction.**
  - A function whose own body has no bitwise op never enters BV64 mode.
  - That holds even when it calls a bitwise helper. Today such a helper fails `IsSMTEncodableForCallee` (`callee_resolver.go:583-588`) and becomes an opaque or contract-only function for the caller (`CalleeDef.Opaque`/`IsContract`). That stays as it is (TST-BITOP-13).
  - Letting such callers use BV64 too would change decided verdicts. It is Future Work, sized by the Phase 0 count of callers with an opaque bitwise callee.
- In BV64 mode the goal is encoded as follows:
  - int literals become `#x…`;
  - `+ - *` become `bvadd`/`bvsub`/`bvmul`;
  - `/` and `%` become `bvsdiv`/`bvsrem`, which truncate as Go does. `MIN / -1 = MIN` and `MIN % -1 = 0` match both engines (V19). A zero divisor gets `bvsdiv`'s total value (−1, and `x` for `bvsrem`). That is sound for partial correctness for the reason the `Int` encoder already documents (`codegen_operators.go:129-131`): the runtime raises RT001 there and returns nothing, so any value is sound;
  - comparisons become `bvslt`/`bvsle`/`bvsgt`/`bvsge`;
  - the bitwise ops become `bvand`/`bvxor`/`bvor`/`bvnot`/`bvshl`/`bvashr`/`bvlshr`.
- Overflow obligations use the BV overflow predicates (H3), and shift obligations assert `(bvsge amount #x0…0)` (H4).
- Goals touching an ADT or record with an `int` field, or a list of `int`, stay SKIPPED in v1 with a new `unsupported_encoding` detail, "bitwise operator in a goal with int-carrying datatypes (BV64 mode is scalar-only)". That is honest, and it bounds the work (Non-Goals).
- The dead pre-lowered `bv*` entries in `codegen_operators.go` are removed, or routed through BV64 mode. They must not stay as ill-sorted output.
- Evidence: `numeric_model.int_sort` reports `"BitVec64"` for BV goals, so readers can tell which theory proved a result.

**KPI and candidate filter (Phase 3).**
- `bench/vm_chess_perft/` runs perft(4) from the start position and from Position 3 under `--strict-bytecode`. The exact counts (197,281 and 43,238) gate correctness, and the time is the measurement.
- The perf-sweep snapshot (`.ailang/state/perf/`) gains it as a workload, which answers the chess design's Future Work item "VM perft KPI in the rotation".
- The filter order for any VM or engine optimisation is: exact perft counts → replay fixtures byte-identical on both engines → `ailang verify --int-model=int64 examples/chess/board.ail` verdicts unchanged → only then timing. A candidate that fails a cheap gate is never benchmarked.

### Implementation Plan

**Phase 0: Baseline** (~2 h)
- [x] Record the opcost loops, perft(4)/perft(5) and the depth-3/4 search times, plus the pprof top-30, into the perf snapshot. Commands are in V8/V9.
- [x] Record the default-mode verify gap map (verdict per function across `examples/` and `std/`) as the no-change reference for Phase 2.

**Phase 1: VM opcodes** (~1.5 days)
- [x] `stmt` kinds plus a lowering table at `lower/expr.go:255`, with `mod_Int` included if W5 is still open.
- [x] Opcodes, compiler emission, inline VM execution, and `RT_SHIFT` parity.
- [x] `std/math.bitwiseOr` → `bitwiseOr_Int` (H5). Run `make freeze-stdlib`, which should report no interface change.
- [x] Measure H1's alternative (native `BuiltinTable` entries) on opcost; keep the faster one and record both numbers.
- [x] Parity: `tools/vm_parity_diff.sh` unchanged, plus the chess replay fixtures byte-identical.

**Phase 2: BV64 verifier mode** (~2.5 days, after F1)
- [x] Phase 0 addition: count the goals that are decided today with an opaque or contract-only bitwise callee. They must stay unchanged; the number sizes the Future Work item.
- [x] Thread an encode mode through the goal encoder and `resolveCalleesFromRoots`; re-encode on a bitwise skip; make `firstUnencodableBuiltin`/`IsSMTEncodableForCallee` mode-aware. Add the BV64 encoder for scalar `int` and the BV overflow and shift obligations.
- [x] Remove or route the ill-sorted pre-lowered `bv*` entries.
- [x] Evidence `int_sort` per goal.
- [x] Re-run the gap map: functions without bitwise ops show zero verdict changes. Bitwise functions move from SKIPPED to decided, and the doc's Implementation Report records the count.

**Phase 3: KPI, contracts, docs** (~1 day)
- [x] `bench/vm_chess_perft/` and the perf-sweep workload.
- [x] Add bitboard contracts to `examples/chess/board.ail`: `bit` is a single bit for `sq` in 0..63; `popcount` is in 0..64; and an attack-mask contract that a knight on file a never attacks file h, if it encodes as scalar.
- [x] Update `docs/LIMITATIONS.md`: change the "Bitwise ops & fn args skipped" row and its limitation probe, per the probe-gate rules. A lifted limitation means updating both pages and deleting the probe.
- [x] Add a changelog fragment and a prompt note if the prompt mentions bitwise verification.

### Files to Modify/Create

- `internal/gen/stmt/stmt.go` — seven operator kinds (~+15)
- `internal/gen/lower/expr.go` — int-operator builtin → kind table before the generic `BuiltinCall` (~+40)
- `internal/bytecode/opcode.go` — seven opcodes plus disasm names (~+20)
- `internal/bytecode/compiler/expr.go` — emission (~+25)
- `internal/vm/vm.go` (or the dispatch file holding `OpAdd`) — inline execution and `RT_SHIFT` (~+60)
- `std/math.ail` — `bitwiseOr` body (1 line)
- `internal/smt/` — new `bv64_mode.go`: sort selection plus the BV encoder (~+250); `codegen_numeric_obligations.go` — BV overflow/shift obligations (~+60); `codegen_operators.go` — remove the ill-sorted pre-lowered `bv*` entries (−10)
- `internal/verification/evidence.go` — `shift_negative` reason, `BitVec64` int sort (~+10)
- `bench/vm_chess_perft/` — new benchmark (~+40)
- `examples/chess/board.ail` — bitboard contracts (~+20)
- `docs/LIMITATIONS.md`, `docs/docs/reference/limitations.md`, `docs/limitation_probes/` — the lifted row
- Tests: `internal/vm/vm_bitwise_test.go`, `internal/smt/bv64_mode_test.go`, `internal/gen/lower/bitwise_lower_test.go` (~+300)

## Examples

### Example 1: a contract Z3 cannot see today

```ailang
module bvprobe

export func bit(sq: int) -> int ! {}
requires { sq >= 0 && sq < 64 }
ensures { result > 0 } {
  1 << sq
}
```

**Before (v1.0.0-rc.1):** `SKIPPED bit — uses an unencodable builtin: shiftLeft_Int [unsupported_encoding]`, with or without `--int-model=int64`.

**After:** `COUNTEREXAMPLE bit — sq = 63, result = -9223372036854775808`. Fixing the contract to `result != 0 && (result & (result - 1)) == 0` verifies. At `sq = 63`, `result - 1` in the contract wraps to `MAX` exactly as at runtime (BV arithmetic), and `MIN & MAX = 0`. The `%int64` overflow obligations cover the function body only (`codegen_numeric_obligations.go:14`), so contract arithmetic adds no caveat. Body arithmetic that can wrap, such as `b - 1` at `b = MIN`, does add one; see TST-BITOP-16.

### Example 2: the VM instruction stream

**Before** (`ailang disasm`, V7):
```text
0002  BUILTIN_CALL r2, builtin#718, argc=2   ; a & b
0006  BUILTIN_CALL r5, builtin#751, argc=2   ; a << 3
0024  CALL         r17, args=2               ; std/math.bitwiseOr → 4 more BUILTIN_CALLs
```
**After:**
```text
0002  BAND r2, r0, r1
0006  SHL  r5, r0, r4
0024  BOR  r17, r12, r16
```

## Conflict Surface

This touches `internal/gen/lower`, `internal/bytecode`, `internal/vm` and `internal/smt`. There is no parser, lexer or typechecker change, and no syntax.

### Positions touched
- **Lowering of `$builtin` applications** (`lower/expr.go:255`). Today every `$builtin.X` becomes `BuiltinCall{"_X"}`. After the change, seven (or eight, with `mod_Int`) names become operator nodes.
- **The VM opcode space** (`bytecode/opcode.go`). New opcodes are appended, and the image format must handle them (`bytecode/image.go`).
- **SMT goal encoding.** A goal's int sort becomes a per-goal choice.

### What else lives here
| Position | Existing forms | Why safe |
|---|---|---|
| `$builtin` lowering | ~700 other builtins, including `_show`, `_dict_*` and the adapted pure builtins | The table matches exact registry names; everything else takes the existing path unchanged |
| `_bitwise*` called by name from stdlib (`_bitwiseXor_Int` form, #1450) | The same names reached as functions, not operators | Lowering keys on the `$builtin` reference, not on how it was spelled, so both forms get opcodes. Test TST-BITOP-03 |
| Adapted-builtin table | `AdaptedBuiltinNames` is derived (`builtin_adapt.go:170`), and `validateBuiltinTables` panics on index drift | The names stay registered; they just stop being reached from lowered code. The coverage test that puts every pure builtin in one bucket must be updated, not bypassed |
| SMT `Int` goals | Every currently decided verdict | Sort selection only fires on a bitwise op, and such goals are SKIPPED today, so the decided set cannot change. TST-BITOP-08 pins the gap map |
| `stmt.BinOpKind`/`UnOpKind` consumers | Only `internal/gen/lower/expr.go` (producer) and `internal/bytecode/compiler/expr.go` (consumer). The Go emitter that also read `stmt` was removed in #2389 (V18) | Both are updated in Phase 1. An unknown kind in `simpleBinOpcode` already falls through to a loud compiler error, not a silent default |
| Bytecode images on disk | Cached or serialized images, if any are persisted | New opcodes are appended at the end; an old image never contains them |

### Programs that MUST still work
- `examples/chess/` — all module tests, the four replay fixtures (`replay.txt`, `replay-eof.txt`, `replay-play.txt`, `replay-uci.txt`) byte-identical on evaluator and strict VM, and perft counts exact
- `examples/integer_literals.ail` — full-width hex constants and min-int
- The SplitMix64 runnable added by [M-FULLWIDTH-INT-LITERALS-AND-LOGICAL-SHIFT](../../implemented/v0_52_0/m-fullwidth-int-literals-and-logical-shift.md): known-answer vectors for seeds 0 and 42
- `std/math` bitwise doc-tests: `bitwiseOr(255, 256) == 511`, `bitwiseOr(-1, 5) == -1`, `shiftRightLogical(x, 64) == 0`
- `examples/chess/board.ail` `coordToSq`/`fileOf`/`rankOf`, which verify today under `Int` and must stay `Int`-encoded with the same verdict

### What deliberately changes
- Contracts on bitwise code go from SKIPPED to decided. Some will now fail with a counterexample. That is the point, but the release note must say so.
- `ailang disasm` output shows the new opcode names.

## Success Criteria

- [x] Bitwise ops compile to opcodes on the strict VM — TST-BITOP-01, TST-BITOP-03
- [x] Evaluator and VM agree on every op, including negative and ≥ 64 shift counts — TST-BITOP-02
- [x] Opcost bitwise loop ≤ 1.5× the arithmetic loop; perft(4) ≥ 1.4× faster than the base binary in an interleaved A/B on the same host (any host; recorded in the perf snapshot)
- [x] Bitwise contracts verify or produce a counterexample in BV64 mode — TST-BITOP-05, TST-BITOP-06
- [x] Negative shift reported as `shift_negative` — TST-BITOP-07
- [x] No verdict change outside bitwise goals, including callers of bitwise helpers — TST-BITOP-08, TST-BITOP-13
- [x] Callees inside a BV goal are encoded in BV64; a zero divisor introduces no new behaviour — TST-BITOP-14, TST-BITOP-15
- [x] Bitwise contracts on arithmetic bodies verify; body wrap keeps D2 (a′) behaviour — TST-BITOP-16, TST-BITOP-17
- [x] Chess regression surface green — TST-BITOP-09, TST-BITOP-10
- [x] All tests passing; `make verify-examples`, `make check-limitation-probes`, `make freeze-stdlib` clean
- [x] Documentation updated (LIMITATIONS rows and probes, changelog fragment)

## Testing Strategy

| ID | Level | Given / When / Then |
|----|-------|---------------------|
| TST-BITOP-01 | unit | Given `f(a,b) = (a & b) ^ (a << 3)`, when compiled, then the prototype contains no `BUILTIN_CALL` for a bitwise name |
| TST-BITOP-02 | unit | Given each of the seven ops over a table including `MIN`, `MAX`, `-1`, and shift counts 0, 1, 63, 64, 65 and −1, when run on the evaluator and the strict VM, then results, or the `RT_SHIFT` error and its `amount`, are identical |
| TST-BITOP-03 | unit | Given stdlib code calling `_bitwiseXor_Int` by name, when lowered, then it becomes the opcode, not an adapted call |
| TST-BITOP-04 | unit | Given `std/math.bitwiseOr`, when disassembled, then its body is one `BOR` and its doc-tests pass |
| TST-BITOP-05 | unit | Given `bit(sq)` with `ensures { result > 0 }`, when verified, then the result is a counterexample with `sq = 63` |
| TST-BITOP-06 | unit | Given `clearLowest(b) = b & (b - 1)` with `requires { b > 0 } ensures { (result & b) == result && result != b }`, when verified in either int model, then it is VERIFIED with `int_sort = BitVec64` |
| TST-BITOP-07 | unit | Given `g(x, n) = x << n` with no `requires` on `n`, when verified, then the outcome carries reason `shift_negative` |
| TST-BITOP-08 | integration | Given the Phase 0 gap map, when Phase 2 lands, then every function without a bitwise op has an identical verdict and `int_sort = Int` |
| TST-BITOP-09 | e2e | *(regression surface)* Given the four chess replay fixtures, when run twice on the evaluator and twice under `--strict-bytecode`, then all outputs are byte-identical to the committed expectations |
| TST-BITOP-10 | e2e | *(regression surface)* Given `bench/vm_chess_perft`, when run, then counts are exactly 197,281 (start, d4) and 43,238 (Position 3, d4) |
| TST-BITOP-11 | e2e | *(regression surface)* Given the SplitMix64 runnable and `examples/integer_literals.ail`, when run on both engines, then the known-answer outputs are unchanged |
| TST-BITOP-12 | unit | Given a goal using `&` on a record's `int` field, when verified, then it is SKIPPED with the scalar-only detail, not mis-encoded |
| TST-BITOP-13 | unit | Given `c(sq)` with an `ensures` whose body calls the bitwise helper `bit(sq)` but has no bitwise op itself, when verified after Phase 2, then `c`'s verdict, reasons and `int_sort = Int` equal the Phase 0 record (`bit` stays opaque/contract-only for `c`) |
| TST-BITOP-14 | unit | Given `m(x) = inc(x) & 255` with arithmetic helper `inc(x) = x + 1` and `ensures { result >= 0 && result <= 255 }`, when verified, then it is VERIFIED with `int_sort = BitVec64` and `inc` is encoded in BV64 inside that goal |
| TST-BITOP-16 | unit | Given the same `clearLowest` with the weaker `requires { b != 0 }`, when verified, then the default model reports VERIFIED with an `int_overflow` caveat and `--int-model=int64` reports a violation at `b = MIN`. `b - 1` wraps there, and D2 (a′) treats a body wrap as overflow; this is the `Int` goals' behaviour (V24) |
| TST-BITOP-17 | unit | Given `twice(x) = x * 2` with `requires { x >= 0 && x < 1000 } ensures { (result & 1) == 0 }` (arithmetic body, bitwise contract), when verified, then it is VERIFIED with `int_sort = BitVec64`. Today it is SKIPPED via the contract-encoder path (V23) |
| TST-BITOP-15 | unit | Given `d(a, b) = (a & 255) / b` with `requires { b > 0 } ensures { result <= 255 }`, when verified, then VERIFIED; given the same function without the `requires`, then the verdict class (counterexample/unproved) equals what the `Int` encoder gives for `a / b` with the same contracts, so no new zero-divisor behaviour is introduced |

## Deferred Decisions

- H1, opcodes vs native table entries: agent chooses by measurement.
- Whether `>>>` becomes an infix operator: not here. The demand gate in M-FULLWIDTH-INT-LITERALS-AND-LOGICAL-SHIFT still applies.
- Whether BV64 mode extends to `int` inside ADTs, records and lists: Future Work, after Phase 2 data shows how many goals stay SKIPPED for that reason.

## Non-Goals

- **A global bit-vector int model.** D2 rejected that; this doc changes only goals that are SKIPPED today.
- **Proving search properties** such as "alpha-beta returns the minimax value". Bounded unrolling (depth 2, no induction) cannot. That is a differential test, which the engine's determinism makes cheap; see Future Work.
- **Other VM speed-ups** the chess profile shows, such as `releaseFrame` clearing a frame's whole register capacity (7% of search). That is M-VM-QUICK-WINS's named next candidate and stays there.
- **Chess engine strength.** Search improvements are a separate design amendment to M-CHESS-ENGINE.
- **WASM.** The browser build has no VM today. This doc speeds up native strict-VM runs only.

## Timeline

- Day 0.5: Phase 0 baselines.
- Days 1–2: Phase 1 VM opcodes plus parity.
- Days 2–4.5: Phase 2 BV64 mode (only after F1 is ruled).
- Day 5: Phase 3 KPI, contracts and docs.

**Total: ~5 days.** Phase 1 and Phase 3's benchmark can ship alone if F1 is declined.

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| An opcode diverges from the Impl on an edge (shift ≥ 64, negative count, `MIN`) | High | TST-BITOP-02 table over every edge on both engines; the parity diff tool |
| The pure-builtin bucket test or `validateBuiltinTables` is bypassed rather than updated | Med | The names stay registered and adapted; only lowering changes. The test stays as is |
| BV64 makes some bitwise goals time out | Med | Today they are SKIPPED, so a timeout is no regression. Measured BV64 queries return in < 10 ms (V10); the module budget still applies |
| A BV term meets an `Int` term inside one goal | High | There is no separate selection pass: the mode is one value for the whole encode call, and callees are encoded inside that call. A bitwise op that lives only in a callee leaves the caller in `Int` mode with the callee opaque, exactly as today (TST-BITOP-13). TST-BITOP-14 covers an arithmetic callee inside a BV goal. A mismatch would still fail loudly in Z3 (`sort mismatch`), never silently |
| W5 lands concurrently with a second routing table | Low | One table at `lower/expr.go:255`; whichever lands second adds rows, not a mechanism |

## Verification Log

| # | Claim | How checked | Result |
|---|-------|-------------|--------|
| V1 | Bitwise contracts are SKIPPED in both int models | `ailang verify [--int-model=int64] --relax-modules bvprobe.ail` with `bit`, `clearLowest`, `wrongMask` (2026-11-30, v1.0.0-rc.1) | **Confirmed**: 3/3 SKIPPED, `unencodable builtin: shiftLeft_Int` / `bitwiseAnd_Int`, both models |
| V2 | The `bv*` table only covers pre-lowered nodes and would be ill-sorted | Read `internal/smt/codegen_operators.go:10-55` (comment: "After op_lowering these should not appear"); `BuiltinToSMTOp` in `internal/smt/types.go:278-322` has no bitwise entry; the evidence block reports `int=Int` in both models | **Confirmed** |
| V3 | Operators lower to `$builtin.<op>_Int` | `internal/pipeline/op_table.go:46-51` | **Confirmed** |
| V4 | Every `$builtin` application becomes `BuiltinCall{"_X"}`; arithmetic reaches `BinOp` via `lowerDictMethod` instead | `internal/gen/lower/expr.go:252-260`, `:650-680` | **Confirmed** |
| V5 | `std/math.bitwiseOr` is `~(~a & ~b)` though `bitwiseOr_Int` is registered | `std/math.ail:131`; `internal/builtins/math_bitwise.go:18` | **Confirmed** |
| V6 | No bitwise name is a native VM builtin (negative-existence) | `grep '"_bitwise\|"_shift' internal/bytecode/builtin_names.go` is empty; `_mod_Int` is native (line 75) | **Confirmed** |
| V7 | Bitwise ops emit `BUILTIN_CALL`; `bitwiseOr` emits a `CALL` plus four more | `ailang disasm` of `bits.ail` (`f` uses `& ^ << >> ~ % bitwiseOr shiftRightLogical`); both engines print `4611686018427388004` | **Confirmed** |
| V8 | Chess profile shares | `ailang run --strict-bytecode --cpuprofile` on the depth-4 start search (22.45 s) and perft(4) (1.53 s), `go tool pprof -top` | **Confirmed**: search `adaptBuiltin` 27.06% cum, `bytecodeToEval` 9.15%, `releaseFrame` 6.92%; perft `adaptBuiltin` 36.84% |
| V9 | Bitwise vs arithmetic op cost | `opcost.ail`: tail loops of 5M iterations, three ops each, `--strict-bytecode` | **Confirmed**: arith 0.26 s, bitwise 1.06 s |
| V10 | BV64 is fast and finds the `sq = 63` counterexample; mixed `int2bv`/`bv2int` is slow | Z3 4.16.0, hand-written SMT-LIB: mixed encoding 2.49 s for one query; BV64 three queries 0.00 s (sat `sq=#x3f`, unsat, unsat) | **Confirmed** |
| V11 | Z3 4.16 supports `bvsaddo`, `bvssubo`, `bvsmulo`, `bvnego` | `z3 -in` with each asserted: `sat` | **Confirmed**, but the cloud executor's Z3 is 4.8.12, which may lack them; hence V25 |
| V25 | Sign-extension overflow checks equal the built-ins | Z3 4.16.0: `bvsaddo`/`bvssubo`/`bvnego` vs the 65-bit form, equivalence `unsat` in 0.01 s; `MIN - 1` flagged. `bvsmulo` vs the 128-bit form: `unsat` in 5 s for a constant multiplier, but the general variable × variable proof timed out at 120 s | **Confirmed**. The portable form is used everywhere. A variable × variable mul obligation may time out, and is then reported as `solver_timeout`, never as a pass |
| V12 | Runtime shift semantics: negative count → `RT_SHIFT`; ≥ 64 follows Go | Read `internal/builtins/math_bitwise.go:32-90` | **Confirmed** |
| V13 | `shift_negative` reason code and the `TST-BITOP-` tag are unallocated | `grep -rn shift_negative internal/` empty; the reason list in `internal/verification/evidence.go:15-40` has no shift code; `grep -rn TST-BITOP- design_docs internal tests` empty | **Confirmed** |
| V14 | D2 rejected a *global* BitVec mode | `m-verify-soundness-coverage-program.md:275, 299`: D2 (a′) ruled 2026-11-24 by Mark; (b) rejected as "changes the solver theory for everything" | **Confirmed** (citation) |
| V15 | Bitwise verification is already listed as Future Work | `m-verify-soundness-coverage-program.md:539`, `m-verify-coverage-tail.md:367` | **Confirmed** |
| V17 | Position 3 perft(4) = 43,238 on the strict VM | `countFen("8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1", 4)` under `--strict-bytecode` | **Confirmed**: 43238 in 0.61 s |
| V18 | `stmt` operator kinds have exactly two consumers; no Go emitter | `grep -rln -E "stmt\.(BinOpKind\|UnOpKind\|OpAdd\|OpNeg)" --include='*.go' internal cmd` (non-test) → `internal/gen/lower/expr.go`, `internal/bytecode/compiler/expr.go`; `ls internal/gen/` → `lower stmt` only | **Confirmed** |
| V19 | Runtime `MIN / -1`, `MIN % -1`, `x / 0`, and the Z3 BV equivalents | `divmin.ail` on evaluator and `--strict-bytecode`: `MIN`, `0`, RT001 on both; `z3 (simplify …)`: `bvsdiv MIN -1 = #x8000…`, `bvsrem MIN -1 = 0`, `bvsdiv 5 0 = #xfff…f`, `bvsrem 5 0 = 5` | **Confirmed**: quotient and remainder match; zero divisor is total in BV, runtime traps, so partial correctness holds (as for `Int`, `codegen_operators.go:129-131`) |
| V20 | SMT-LIB shifts match Go for counts ≥ 64 | `z3 (simplify …)`: `bvashr MIN 64 = #xfff…f` (sign fill, as Go `>>`), `bvshl 1 65 = 0` (as Go `<<`), `bvlshr MIN 64 = 0` (as `shiftRightLogical`) | **Confirmed**. A negative count is a huge unsigned count in BV (`bvashr MIN #xfff…f = #xfff…f`), while the runtime traps RT_SHIFT, which is why H4's obligation exists |
| V21 | Today's skip is decided on the function's own body; a bitwise *callee* makes the callee opaque/contract-only, not the caller skipped | `show_rejection.go:45-49` (function-level "uses an unencodable builtin"); `encodable.go:602-630` (`firstUnencodableBuiltin` walks the body and HOF lambda bodies); `callee_resolver.go:583-588` (callee-level rejection) and `CalleeInfo`/`CalleeDef.Opaque`/`IsContract` (`:20-50`) | **Confirmed** (read) |
| V22 | Callees are resolved and encoded inside one call from the goal's roots | `resolveCalleesFromRoots(funcName, roots, prog, …)` (`callee_resolver.go:88`) returns ready SMT-LIB `CalleeDef`s, so a mode set for the encode call covers every callee it emits | **Confirmed** (read); the mode must be threaded into that call, which is Phase 2's main code change |
| V23 | A bitwise builtin in a contract skips by a different path from the body pre-check | `ctrprobe.ail` `twice` (arithmetic body, `ensures { (result & 1) == 0 }`): SKIPPED, "cannot encode ensures clause: … unsupported application: $builtin.bitwiseAnd_Int" in both int models; sources `codegen.go:545-618`, `codegen_apps.go:174` | **Confirmed** |
| V24 | Body `b - 1` under `requires { b != 0 }`: default VERIFIED, `--int-model=int64` VIOLATION | `ctrprobe.ail` `dec`: `✓ VERIFIED` (default), `✗ VIOLATION` (int64); `%int64` obligations are "emitted for the verified body only" (`codegen_numeric_obligations.go:14`) | **Confirmed** |
| V16 | `IntValue` is Go `int` (64-bit on every supported target, including GOARCH=wasm) | `internal/eval/value.go:16-18` | **Confirmed** (read) |

## Related Documents

- [M-CHESS-ENGINE](../../implemented/v1_0_0/m-chess-engine.md): the motivating workload. Its Future Work "VM perft KPI in the rotation" is Phase 3 here.
- [M-VM-QUICK-WINS](../../planned/v0_55_0/m-vm-quick-wins.md): W5 shares the lowering fix site; `releaseFrame` clearing stays there.
- [M-VM-PURE-BUILTIN-COVERAGE](../../implemented/v0_51_0/m-vm-pure-builtin-coverage.md): introduced the adapter (D1 two-tier). This doc moves the hottest adapted builtins to opcodes.
- [M-VERIFY-SOUNDNESS-COVERAGE](../../planned/v0_61_0/m-verify-soundness-coverage-program.md) / [M-VERIFY-NUMERIC-MODEL](../../implemented/v0_61_0/m-verify-numeric-model.md): D2 (a′) and the `%int64` obligation channel that BV goals reuse.
- [M-VERIFY-COVERAGE-TAIL](../../planned/v0_64_0/m-verify-coverage-tail.md): lists the bit-vector model as Future Work.
- [M-INT-OVERFLOW-TRAP-AND-BIGINT](../../planned/v0_55_0/m-int-overflow-trap-and-bigint.md): D6 keeps bit ops' wrapping semantics. BV64 encodes exactly that.
- [M-BITWISE-OPS](../../implemented/v0_10_1/m-bitwise-operators.md), [M-FULLWIDTH-INT-LITERALS-AND-LOGICAL-SHIFT](../../implemented/v0_52_0/m-fullwidth-int-literals-and-logical-shift.md): where the operators and `shiftRightLogical` came from.

## Future Work

- **BV64 for callers of bitwise helpers.** Today such callers see the helper as opaque or contract-only. Encoding them in BV64 would let `ensures` reason through the helper's body, but it changes decided verdicts, so it needs its own measured gap-map diff and a D2 check.
- **BV64 for `int` inside ADTs, records and lists.** This needs BV-sorted datatype declarations; size it from Phase 2's skip count.
- **Differential search checks for the chess engine.** Fast search must equal plain minimax on a position corpus at depth ≤ 3, for every value-preserving change (move ordering, iterative deepening, a transposition table). Determinism makes this exact. It is the "verification" that prunes wrong search optimisations, and belongs in the chess search amendment.
- **Bitwise opcodes in a future WASM VM build**, if the browser build ever links the VM.

## Implementation Report

The implementation branch uses the approved source pin, `17ff1d521`. The VM lowers saturated, resolved integer builtin calls to seven new opcodes with existing bytecode IDs preserved. W5 was open, so integer modulo now also lowers to `MOD`. Generic modulo retains float remainder semantics. The VM and evaluator share the typed `RT_SHIFT` error and its full-width amount.

The verifier selects BV64 only when an existing body or contract encoding blocker identifies one of the seven operations. Arithmetic-only callers of a bitwise helper retain their Int encoding. Callees inside a BV64 goal use the same scalar integer sort as their caller. The verifier reports negative shift obligations and preserves the selected overflow policy. Division and remainder use signed BV operators for nonzero divisors. To preserve the unguarded verdict in TST-BITOP-15, a possible zero divisor uses an uninterpreted result and any model that depends on it is subject to witness replay. The published total `bvsdiv` zero value alone would prove the unguarded example, contrary to its specified verdict.

The source-built prompt is v0.16.21. The sprint updates that mutable prompt and its embedded and website copies. The scalar-only limitation probe replaces the old blanket bitwise skip probe.

### Acceptance checks

| Test | Command or evidence |
| --- | --- |
| TST-BITOP-01 | `go test ./internal/vm -run TestCompileBitwiseOperatorOpcodes -count=1` |
| TST-BITOP-02 | `go test ./internal/vm -run TestBitwiseStrictEngineParity -count=1` |
| TST-BITOP-03 | `go test ./internal/vm -run TestCompileExplicitBitwiseBuiltinOpcode -count=1` |
| TST-BITOP-04 | `go test ./internal/vm -run TestCompileStdMathBitwiseOrOpcode -count=1`, `bin/ailang test --seed 0 std/math.ail`, and `make verify-stdlib` |
| TST-BITOP-05, 06, 07, 12–17 | `go test ./internal/smt -run TestBV64 -count=1 -v` |
| TST-BITOP-08 | `tools/verify-gap-map` corpus snapshots and `tools/verify-gap-map/check_bitwise_diff.py`, using the two raw reports in `.ailang/state/perf/m-first-class-bitwise-ops/`. The board controls are recorded separately under the int64 overflow policy. |
| TST-BITOP-09, 11 | `bench/vm_chess_perft/check_replays.sh check bin/ailang .` |
| TST-BITOP-10 | `bench/vm_chess_perft/run.sh bin/ailang` |
| W5 | `go test ./internal/vm -run TestModuloOpcode -count=1` |

[VM tests](../../../internal/vm/vm_bitwise_test.go) · [BV64 tests](../../../internal/smt/bv64_mode_test.go) · [Corpus checker](../../../tools/verify-gap-map/check_bitwise_diff.py) · [Perft check](../../../bench/vm_chess_perft/run.sh) · [Replay and known-answer checks](../../../bench/vm_chess_perft/check_replays.sh)

### Pinned verifier baseline

Z3 4.8.12 checked 55 files in the examples and stdlib corpora. The 155 contracted results included 130 verified goals, 15 counterexamples, one bounded inconclusive result, three unknowns, one solver error, three skips, and two missing-postcondition skips. Of 145 decided goals, zero resolved an opaque or contract-only helper whose named rejection was a bitwise builtin. The separately measured positive control produced `c → bit` with `shiftLeft_Int` as the opaque rejection and verified in Int. Baseline reports and the resolver diagnostic are banked under `.ailang/state/perf/m-first-class-bitwise-ops/verify-baseline/`.

The integrated corpus comparison preserved all 145 previously decided verdicts, reasons, and Int sorts. The sole bitwise skip, chess `popcount`, reached BV64 and finished inconclusive at the recursion frontier. Witness replay held at runtime. The corpus had zero bitwise skip-to-decision transitions and zero residual scalar-only skips. The focused composite test confirms the residual scalar-only skip on an int-carrying datatype. The head corpus adds the new `knightMask` contract and its source file.

With the int64 overflow policy, `bit` and the file-a `knightMask` contract verify in BV64. The three board arithmetic controls still verify in Int. The inline `popcount` checks pass for zero, the sign bit, and all bits set. The solver's bounded result covers the tested unrolling depth, with no general recursion proof.

Z3 4.8.12 ran the portable bitvector predicates and skipped the standard-operator equivalence test because it lacks those operators. The full SMT suite also reproduced the pinned solver's three existing sequence and tuple errors. Two fake-solver process-reaping tests observed dead children left as zombies under PID 1.

### Performance and regression evidence

The standalone pinned run and its search and perft CPU profiles are in `.ailang/state/perf/m-first-class-bitwise-ops/baseline.json` and the accompanying top-30 files. Perft(5), Position 3, and chess search are single-run diagnostics on the shared executor. The arithmetic, bitwise, and start-position perft(4) comparison ran five samples per variant, interleaved on the same Intel Xeon host with `GOMAXPROCS=2`, tracing disabled, and separate compile caches. The first Position 3 CLI invocation failed because `ailang run` accepts at most one entrypoint argument. The zero-argument fixture now checks that position through the same counting function.

| Variant | 5M arithmetic median | 5M bitwise median | Bitwise/arithmetic | Start perft(4) median |
| --- | ---: | ---: | ---: | ---: |
| Pinned, adapted builtins | 1.202 s | 4.268 s | 3.55× | 5.303 s |
| Native `BuiltinTable` experiment | 1.230 s | 1.759 s | 1.43× | — |
| Integrated opcodes | 1.226 s | 1.277 s | 1.04× | 3.257 s |

The integrated opcodes won H1. Start perft improved 1.63× against the 1.4× gate. `adaptBuiltin` accounted for 30.24% cumulative CPU in the paired base profile and was absent from the head top 30. The native experiment replaced only the three dispatch entries exercised by the opcost driver, leaving `BUILTIN_CALL` in the pinned compiler. It was built in an isolated worktree with debug symbols stripped after the host killed concurrent CLI links.

Both pinned position counts, 197,281 and 43,238, matched on the integrated build. The four replay fixtures returned byte-identical output to the banked baseline twice per engine on both the VM-only and integrated builds. Integer literals and all SplitMix64 known answers matched on both engines. The benchmark harness emitted the `vm_chess_perft` workload row with the exact counts checked before it reported a duration.

The samples and profiles are banked alongside the runner. From the repository root, `python3 .ailang/state/perf/m-first-class-bitwise-ops/run.py --base-root <pinned-worktree> --head bin/ailang --native <native-variant> bin/ailang-base` reproduces the paired measurement. The native experiment source is `native-bitwise.go.txt` in that directory. Copy it to `internal/vm/zz_bitwise_experiment.go` in the detached pinned worktree before building that variant.

The wide VM parity comparison preserved all 488 outcomes across the bytecode and strict-bytecode runs against the pinned source. Both sides used two example workers.

### Predicate shift checks

Independent review reproduced a false proof for a shift evaluated inside a root contract. The integrated fix reports `shift_negative` for direct shifts and shifts in resolved helpers called by a predicate. Each requires query uses only preceding requires. Ensures queries also use the successful body path and preceding ensures. The same shift checks apply to specialized contract lambdas within the existing unrolling bound. Other numeric obligations retain their body-only scope. The final CLI reproduced both original traps as BV64 violations, including a false requires clause that previously made the main proof vacuous.

### Local gate results

The focused BV64 tests, strict VM opcode and engine parity tests, 488-outcome parity diff, examples, stdlib interface verification and freeze, formatting, file-size checks, architecture boundaries, changelog, prompt freeze, and all 14 limitation probes passed. In the focused BV64 suite, Z3 4.8.12 skips the optional comparison with newer native overflow predicates.

The umbrella runs are red on this executor. `make test-changed` hit the CLI package's 10-minute limit and reported inherited cloud configuration, missing `ps`, link and test process kills, older-Z3 failures, and unreaped child processes. `make test-core` hit linker or process kills in the types and pipeline packages and the same PID 1 reaping behavior in the effects package. Whole-repo lint timed out on the first attempt and exceeded the memory limit on the retry. These runs are recorded separately from the focused feature checks.

The final two-worker rerun finished two Int recursion proofs that timed out during the original shared-executor baseline. Both binaries emitted byte-identical SMT and verified `fibonacci` and `fib` when checked separately at a 20-second budget. The final paired corpus run used one worker per binary and the original per-goal solver budget. All 147 decided baseline results kept their verdicts, reasons, and Int sorts, and all other unaffected results matched. The paired raw evidence and exact timing controls are banked under `verify-baseline/recheck/` and `verify-head/` in the sprint artifact directory.

All changed Go packages passed focused lint in three groups. The SMT rerun passed after removing a redundant mode initialization. The final strict build also repeated both perft counts and every replay through the committed check scripts.

A memory-bounded retry passed all tests in the VM, bytecode, compiler, lowering, stmt, builtins, errors, and verification packages.
