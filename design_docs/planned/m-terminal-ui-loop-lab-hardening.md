# M-TERMINAL-UI-LOOP-LAB-HARDENING — terminal_ui 0.4.0: strict-bytecode interactivity, JInt-exact transcripts, app-owned line keys, terminal-true widths, structured color

**Status**: Planned (awaiting human approval — proposer output, nothing lands until approved)
**Target**: `sunholo/terminal_ui` **0.4.0** (repo [sunholo-data/ailang-packages](https://github.com/sunholo-data/ailang-packages/tree/main/packages/terminal-ui)). **No AILANG core change required** — every remedy below was verified live against the shipped v1.0.0 binary (commit `32083c8`, the reporter's exact binary).
**Priority**: P1 — the loop-lab TUI (Stapledon's Voyage, `stapledons-godot` branch `design/loop-lab`) carries four local replacement modules today; the v1.1 arc ("the bytecode VM grows up, proven by a game") needs interactive apps strict-bytecode-clean.
**Estimated**: 4–5 days in the ailang-packages repo (2× the ~2-day naive estimate: remedy prototyping is already done and green, but engine-parity CI, PTY harness and publication add a day each end)
**Dependencies**: None new. Builds on shipped [M-TERMINAL-UI-NATIVE-INPUT](../implemented/v0_54_0/m-terminal-ui-native-input.md) (v0.54.0 / terminal_ui 0.2.0). The reporter's binary metadata (v1.0.0, commit `32083c851a…`, md5 `742ab5a5…`) matches this repository's `ailang version` exactly — no stale-binary caveat this time.

## Problem Statement

Building the Stapledon's Voyage loop-lab TUI on AILANG v1.0.0 with `sunholo/terminal_ui` 0.3.0, a downstream consumer hit five defects. All five are verified here against the **actual published 0.3.0 source** (fetched from the official registry into the local cache — `ailang install sunholo/terminal_ui@0.3.0`) and, where behavior is involved, reproduced live on the v1.0.0 binary. Two are **worse than reported**.

**Current State — the five frictions, verified:**

| # | Reported | Verified status on v1.0.0 + terminal_ui 0.3.0 | Lane |
|---|---|---|---|
| F1 | `adapter.choose`, `readInput`, `writeFrame` declare `IO @limit`; every `--bytecode` run prints "1 evaluator-only function(s) … BC001"; an interactive app cannot run under `--strict-bytecode` | **Confirmed, live.** `adapter.ail:52,94,133` declare `! {IO @limit=1}` / `! {IO @limit=3}`. Live repro below. The package's own 49 tests never call these three functions under `--strict-bytecode`, which is why 0.3.0 shipped strict-broken | package |
| F2 | `transcript.ail` ~line 98: `integer()` matches `JNumber` without a `JInt` arm; TC_MATCH_005 fires on any check importing the module | **Confirmed, and worse than reported.** The warning fires (live), AND the codec is broken **at runtime on both engines**: 4 of 49 published tests fail (`codec preserves config and every event`, `codec preserves text as data…`, `all normalized keys and events roundtrip in order`, property `generated text survives the versioned codec exactly`) | package |
| F3 | `events.lineEvent` maps `q`/`0`→`Cancelled`, `n`→`Next`, `v`→`Previous`: line-mode apps cannot use those keys for themselves | **Confirmed in source.** `events.ail:16–17,21–22`. The consumer wrote their own line-event mapper as a local replacement | package |
| F4 | `ui.width` (used by `cells`) counts braille (U+2800 block) and many symbols as two cells; only code points ≤591, 8192–8303 and 9472–9631 count as one; braille charts and pips mis-measured | **Confirmed in source and live.** `ui.ail:40`. Live probe on the published package: `cells("⠁") == 2`. Geometric-shape pips (U+25A0–U+25FF = 9632–9727) fall outside every narrow range → 2 cells | package |
| F5 | `ui.safeText` strips ESC, so coloured text cannot pass through ui widgets | **Confirmed in source and live.** `safe()` at `ui.ail:13–15` excludes ESC; `safeText`'s `ensures` clause guarantees the result contains no ESC. Live probe: `"␛[31mred␛[0m"` loses its escapes | package |

**Impact:** every interactive consumer of the package. The loop-lab currently maintains local replacements (`sim/loop/draw.ail`, `sim/loop/tui.ail`) for the events/ui/widgets layers — a fork of the package's core value. F1 blocks the `--strict-bytecode` gate the Stapledon's Voyage Makefile enforces on its modules (the posture recorded in [m-game-engine-effects](v1_1_0/m-game-engine-effects.md)), so the loop-lab either fails the gate or exempts itself. F2 silently corrupts the package's versioned replay transcripts — the package's headline determinism feature — for every integer field (all sizes and counts are encoded with `J.jint`, `transcript.ail:56,63,91`).

**One core-side mechanism, recorded for routing (not fixed here):** F1 is not a package bug alone. A function whose type carries an `@limit`/`@min` budget is a *frame mode* the bytecode VM cannot push (`internal/gen/lower/program.go:322–324`, `frame_modes.go:40–45`), so it lowers to an EvalOnly stub and is rejected as BC001 under `--strict-bytecode`. That tension between A9 cost-visibility annotations and VM runnability is a **core** question (VM moded frames) that deserves its own design doc; this doc routes F1 through the package lane (D1 below) and cross-tracks the core lane as Future Work. The audit found **no `std/` module uses `@limit`** (grep over `std/*.ail`: zero hits), so the tension is today package-side only.

> **Update 2026-12-16 — the core lane landed (#2797).** The VM now pushes `@limit`/`@min`/`Rand[mode]`/`Net[scope]` frames for top-level functions, so they compile natively, their ADT-passing callers stay on the VM, and `--strict-bytecode` accepts them (budget semantics verified identical on both engines). On a binary carrying that fix, F1 needs no package change and D1's budget-removal trade is no longer needed. D1 remains a human decision: keep the budgets, or drop them for compatibility with older binaries.

## Goals

**Primary Goal:** Make `sunholo/terminal_ui` 0.4.0 the complete rendering/input layer for the loop-lab TUI — strict-bytecode-clean, replay-exact, key-sovereign and width-true — so the downstream local replacements (`sim/loop/draw.ail`, `sim/loop/tui.ail`) retire.

**Success Metrics:**
1. All package tests pass under **both** `ailang test --package` and `ailang test --package --strict-bytecode` on v1.0.0 (today: 4/49 fail on both engines; and choose/readInput/writeFrame are untested under strict).
2. `terminal-ui-demo --mode line` and `--mode plain` run under `ailang run --bytecode --strict-bytecode` with **zero** BC001 and **zero** TC_MATCH_005 output (today: BC001 error, exit before any frame).
3. A line-mode app can bind `q`, `0`, `n`, `v` to its own semantics through package API (new keymap parameter), with the published default mapping unchanged for existing callers.
4. `cells()` reports 1 for every code point in U+2800–U+28FF (braille) and U+25A0–U+25FF (geometric pips), while unknown wide-biased symbols still conservatively count 2.
5. Colored text renders through package widgets as **structured spans**; `safeText`'s sanitization contract is unchanged (raw ESC still cannot pass through).

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|----------|-----------------|-----------|----------|-------------|
| D1: Drop `@limit` from the adapter's three exported functions (`choose`, `readInput`, `writeFrame` keep plain `! {IO}`); per-call IO counts move to comments/contracts; core "VM moded frames" cross-tracked as its own future lane | This is the F1 remedy and a **public effect-row change**; the alternative (core VM budget frames) is a multi-day compiler/VM change whose value extends beyond this package. The budgets are redundant documentation here — each function is a thin wrapper over an explicit, fixed number of host calls — but their removal must be a deliberate, recorded trade (A9) | human | design | med |
| D2: `transcript.ail` `integer()` gains a `JInt(n) => Some(n)` arm ahead of the existing `JNumber` arm (exact-int policy preserved; `JNumber` float-agreement check unchanged) | Restores the replay codec on v1.0.0's `JInt`-split `std/json` (ledger D-66 ruling 4); the alternative (`asNumber`/`getInt` rewrite) changes float-truncation semantics for `JNumber` inputs | agent (remedy prototyped and verified green here) | design | low |
| D3: `events` gains an explicit line keymap parameter — additive `lineEventWith(map, line)` and `readInputWith(map, session)`; published `lineEvent`/`readInput` keep the default map and their signatures | Fixes F3 without breaking the 0.3.0 surface (AGENT.md commits to preserving prior APIs); the breaking alternative (change `lineEvent`'s signature) would force every consumer to edit for a policy they never asked the package to own | human (approval of the additive shape) | design | med |
| D4: `ui.width`'s narrow table gains exactly two ranges — U+2800–U+28FF (braille) and U+25A0–U+25FF (geometric shapes) — counted as 1 cell; the conservative unknown→2 default is kept | This **changes published `cells`/wrap behavior** (v0.1 contracts said behavior unchanged); it is the minimum that fixes braille charts and pips without a full wcwidth/EAW table or an environment-dependent width profile | human | design | med |
| D5: Colored text enters as **structured spans** (`Span` type + a mode-aware `renderSpans` that emits validated SGR sequences the renderer generates itself); `safeText` is untouched and raw ESC stays stripped | Fixes F5 without weakening the package's core safety property (display sanitization); an escape hatch like "trusted raw ANSI" would re-open the injection surface the package exists to close | human | design | high |
| D6: Accept the loop-lab's `draw.ail` contributions upstream (colored spans = D5, braille-aware width = D4, eighth-block bars + need-marker gauges, braille scatter with collision-free multi-digit keys) as new pure `widgets` | Contribution acceptance: the code exists, is battle-tested downstream, and is exactly the delta between the package and what a real TUI needs; upstreaming it is how the local fork retires. Requires the contributor's explicit offer + Apache-2.0 grant | human | design | med |

### Design Freeze

Before implementation begins, these must be resolved:

- [ ] D1 — human approval of the budget-removal trade (A9 cost-visibility vs strict-bytecode runnability) and of routing the core "VM moded frames" question to a separate future doc
- [ ] D3 — human approval of the additive `…With` keymap shape (vs a breaking signature change)
- [ ] D4 — human approval of the two new narrow ranges (braille, geometric shapes) as published-behavior change
- [ ] D5 — human approval of the structured-span approach (no raw-ANSI escape hatch)
- [ ] D6 — human confirmation that the reporter's `draw.ail` contributions are formally offered (Apache-2.0, same org) and which of the four candidates are in scope for 0.4.0

## Solution Design

### Overview

Five verified frictions, five package-side remedies, zero core changes. F1 and F2's remedies are **already prototyped and verified green** in this session (see Verification Log V8/V7): a local copy of published 0.3.0 with the `@limit` annotations removed and the `JInt` arm added passes all 49 tests on both engines and runs the demo under `--strict-bytecode`. F3–F5 need new API surface (keymap parameter, two width ranges, span type + renderer), and D6 moves the consumer's proven widget code upstream so the loop-lab fork can be deleted. One core question raised by F1 (VM moded frames) is deliberately **not** solved here and is cross-tracked.

### Architecture

**Components (all in `packages/terminal-ui` of ailang-packages):**

1. **`adapter.ail` (F1)** — remove `@limit=1` from `choose`/`readInput` and `@limit=3` from `writeFrame`; keep `! {IO}`. Per-call IO counts move to the function comments (they were already literal in the bodies: one `info()`, one `readEvent`/`readLineOpt`, one `print` + one prompt `print` + one `flush`). Add named tests that call all three under `--strict-bytecode` via the plain/line paths (supplied dimensions, piped stdin) — the coverage gap that let BC001 ship.
2. **`transcript.ail` (F2)** — `import std/json (… JInt …)`; `integer()` gains `JInt(n) => Some(n)` as the first arm. Everything else (encode with `jint`, `JNumber` float-agreement, `max_bytes` bounds) unchanged.
3. **`events.ail` (F3)** — new exported `LineKeymap` value (a record/list mapping input words to `KeyCode`) and `defaultLineKeys` reproducing today's mapping exactly; `lineEventWith(keys, line)` and, in the adapter, `readInputWith(keys, session)`; existing `lineEvent`/`readInput` delegate to the default. Apps that need `q`/`0`/`n`/`v` for themselves pass their own map; unmapped words still become `Input(Character(text))`.
4. **`ui.ail` (F4)** — `width()` predicate becomes: `… || n >= 0x2800 && n <= 0x28FF || n >= 0x25A0 && n <= 0x25FF` appended to the narrow disjunct; `cells`/wrap/pad inherit the fix. Update the width comment to name the added ranges and the kept conservative default.
5. **`ui.ail` + `widgets.ail` (F5, D6)** — new `Span` type (text + fg/bg/attrs as plain data), `renderSpans` (mode-aware: emits validated SGR only when ANSI output is resolved; the sequences are **generated**, never passed through `safeText`), span-aware frame construction so widget lines can carry color, and the two contributed widget families (eighth-block bars + need-marker gauges; braille scatter with collision-free multi-digit keys), ported from the loop-lab's `draw.ail` under the D6 grant.
6. **`demo.ail`, `AGENT.md`, `CHANGELOG.md`, `ailang.toml`** — demo gains a keymap-swapped line-mode flag demonstrating F3's sovereignty; version 0.4.0; changelog records the two deliberate behavior changes (effect rows, `cells` on the two ranges).

### Implementation Plan

**Phase 1: Strict-path repair (F1 + F2)** (~1 day — remedies already prototyped)
- [ ] Apply the verified `@limit` removal to `adapter.ail` (D1, after freeze approval)
- [ ] Apply the verified `JInt` arm to `transcript.ail` (D2)
- [ ] Add named tests covering `choose`/`readInput`/`writeFrame` under `--strict-bytecode` (plain/line paths; native stays PTY-harness territory)
- [ ] Acceptance: 49 + new tests pass under `ailang test --package --strict-bytecode`; demo line/plain modes run strict with zero BC001/TC_MATCH_005 (the exact commands from Verification Log V8)

**Phase 2: Key sovereignty (F3)** (~1 day)
- [ ] `LineKeymap` + `defaultLineKeys` + `lineEventWith`; adapter `readInputWith`; originals delegate (D3)
- [ ] Tests: default map is byte-identical in behavior to 0.3.0 (existing events tests unchanged and green); a custom map frees `q`/`0`/`n`/`v` for app semantics; unmapped words still become `Input(Character(text))`
- [ ] Demo flag exercising a custom map in line mode

**Phase 3: Width truth + color spans + contributed widgets (F4 + F5 + D6)** (~1.5 days)
- [ ] `width()` narrow-table extension (D4) + tests pinning braille (U+2800, U+28FF), pips (U+25A0, U+25FF), box drawing (already narrow, pin it), CJK still 2
- [ ] `Span` + `renderSpans` + span-aware frame path (D5); tests assert rendered ANSI is only generated SGR (no raw input ESC survives), plain mode emits no escapes, `safeText` contract tests unchanged
- [ ] Port the four `draw.ail` contributions (D6, after freeze approval): colored spans (folded into D5), eighth-block bars, need-marker gauges, braille scatter with collision-free multi-digit keys; each with the downstream's own test cases
- [ ] Update `AGENT.md`, `CHANGELOG.md`, bump `ailang.toml` to 0.4.0

**Phase 4: Publication + downstream retirement hook** (~0.5 day)
- [ ] ailang-packages PR, engine-parity CI (evaluator + strict VM) green, `ailang publish` (version 0.4.0, `release.kind = "feature"`)
- [ ] Record the downstream retirement checklist: the loop-lab deletes `sim/loop/draw.ail` + `sim/loop/tui.ail` and imports `sunholo/terminal_ui` 0.4.0; its Makefile `--strict-bytecode` gate then covers the whole TUI

### Files to Modify/Create

All paths are in the **ailang-packages repository** (`packages/terminal-ui/`); this repository (AILANG core) has **no file changes** in this design.

**Modified files:**
- `packages/terminal-ui/adapter.ail` (−3 annotations, +1 function `readInputWith`, comment updates, ~20 LOC)
- `packages/terminal-ui/transcript.ail` (+1 import symbol, +1 match arm, ~5 LOC)
- `packages/terminal-ui/events.ail` (+`LineKeymap`, `defaultLineKeys`, `lineEventWith`, ~40 LOC)
- `packages/terminal-ui/ui.ail` (+2 width ranges, +`Span`/`renderSpans`, ~80 LOC)
- `packages/terminal-ui/widgets.ail` (+contributed bars/gauges/scatter, ~120 LOC)
- `packages/terminal-ui/demo.ail` (+keymap flag, ~15 LOC)
- `packages/terminal-ui/AGENT.md`, `CHANGELOG.md`, `ailang.toml` (docs + 0.4.0)

**New/updated tests:** `adapter_test.ail`, `events_test.ail`, `ui_test.ail`, `widgets_test.ail` (+~120 LOC total)

## Examples

### Example 1: F1 — the loop-lab's strict gate (live, unmodified 0.3.0)

**Before (live, v1.0.0):**
```
$ printf 'down\nenter\nq\n' | ailang run --bytecode --strict-bytecode --caps IO,Env \
    --entry main demo.ail --mode line
Error: bytecode execution failed: 1 evaluator-only function(s) reachable from main; --strict-bytecode wires no evaluator bridge:
  BC001: function demo.main is evaluator-only under --strict-bytecode (references
  evaluator-only demo.loop, …; demo.loop is evaluator-only because: references
  evaluator-only sunholo/terminal_ui/adapter.readInput …; sunholo/terminal_ui/adapter.readInput
  is evaluator-only because: IO @limit=1 frame needs the evaluator (the bytecode VM cannot push it)) at demo.ail:146
```
A non-strict `--bytecode` run works but prints the warning the reporter quoted ("1 evaluator-only function(s) reachable from main run on the evaluator via the bridge").

**After (prototyped here, same binary, `@limit` removed):**
```
$ printf 'down\nenter\nq\n' | ailang run --bytecode --strict-bytecode --caps IO,Env \
    --entry main demo.ail --mode line
terminal-ui-demo: selected mode line (60x24)
[2J[H[94mTerminal UI / selection[0m
> Read the ship journal
…                                  (frames render; exit clean, zero BC001, zero TC_MATCH_005)
```

### Example 2: F2 — transcript roundtrip (live, unmodified 0.3.0)

**Before:** 4 of 49 published tests fail on **both** engines, e.g. `codec preserves config and every event` → `expected true, got false` — the transcript's own `BadFormat("configuration fields are missing or have invalid types")` path, because `encode` writes `J.jint(columns)` and `decode`'s `integer()` (transcript.ail:99) matches only `JNumber`, so on v1.0.0 every integer field decodes to `None`.

**After (prototyped here):** `JInt(n) => Some(n)` arm added; all 49 pass on both engines.

### Example 3: F3 — an app that wants `n` for "new run" (today vs 0.4.0)

**Today:** `lineEvent(Some("n"))` is hardwired to `Input(Next)`; the app must rename its command or fork the mapper (the loop-lab forked).

**0.4.0:**
```ailang
import pkg/sunholo/terminal_ui/events (lineEventWith, defaultLineKeys, Input, Character)
-- the app owns its keys; navigation keeps arrows/pgup/pgdn, q is freed for "quit run":
let keys = replaceKey(defaultLineKeys, "n", Input(Character("new-run-marker")))
match lineEventWith(keys, line) { … }
```

### Example 4: F4/F5 — braille scatter with colored spans

**Today:** `cells("⠁") == 2` (live probe), so an 8-dot-per-cell braille chart overflows its frame; colored text cannot reach widgets because `safeText` strips ESC (by design).

**0.4.0:** `cells("⠁") == 1`; the contributed braille scatter places points with collision-free multi-digit keys, and colors arrive as data — `renderSpans(mode, [{ text: "need", fg: Yellow }, …])` — with the renderer generating the SGR itself; raw ESC in app text is still stripped by `safeText`.

## Success Criteria

- [ ] All package tests (49 existing + new) pass under **both** `ailang test --package` and `ailang test --package --strict-bytecode` on AILANG v1.0.0
- [ ] `terminal-ui-demo` line and plain modes run clean under `ailang run --bytecode --strict-bytecode --caps IO,Env` — zero BC001, zero TC_MATCH_005 in output (acceptance: the exact commands from the Verification Log)
- [ ] No existing 0.3.0 exported symbol, test, or the published default `lineEvent` mapping changed in behavior (only additive surface, plus the two documented deliberate changes: adapter effect rows, `cells` on U+2800–U+28FF/U+25A0–U+25FF)
- [ ] `safeText`'s `ensures` contract tests unchanged and green (raw ESC still cannot pass through); rendered color comes only from generated SGR
- [ ] `sunholo/terminal_ui` 0.4.0 published to the registry; `AGENT.md`/`CHANGELOG.md` document the effect-row and width changes
- [ ] Downstream hook recorded: loop-lab retirement of `sim/loop/draw.ail` + `sim/loop/tui.ail` tracked as the consuming proof (their repo's action, verified by their tests)
- [ ] Docs updated; engine-parity CI green in ailang-packages

## Testing Strategy

**Unit tests (package `*_test.ail`, all run in both engine modes):**
- `adapter_test.ail`: `choose` (explicit Plain/Line with supplied dimensions — no TTY needed), `readInput`/`readInputWith` over piped line input, `writeFrame` output shape — each also under `--strict-bytecode` named-test bodies (the F1 coverage gap)
- `transcript_test.ail`: the 4 currently-failing codec tests become the regression pins for the `JInt` arm; add a `JNumber` float-disagreement case to pin the kept exactness policy
- `events_test.ail`: default-map behavior byte-identical to 0.3.0 (existing tests untouched); custom map frees `q`/`0`/`n`/`v`; unmapped word → `Input(Character(word))`
- `ui_test.ail`: width table pins (U+2800/U+28FF = 1, U+25A0/U+25FF = 1, U+2500 box = 1 unchanged, U+4E00 CJK = 2 unchanged, unknown U+1F600 = 2 unchanged); `safeText` contract unchanged; `renderSpans` output contains only generated SGR (assert: strip `␛[0-9;]*m` → result equals the plain concatenation; plain mode emits zero ESC)
- `widgets_test.ail`: contributed bars/gauges/scatter with the downstream's own cases, including scatter key collision-freedom properties

**Integration tests:**
- The demo under `--bytecode --strict-bytecode` in line and plain modes with scripted stdin (the Example-1 command) in ailang-packages CI, both engines, stdout diffed against evaluator output
- The existing PTY harness (0.2.1 lineage) still passes for native mode

**Manual testing:**
- `terminal-ui-demo --mode native` on a real terminal (resize, immediate quit) — unchanged behavior
- A loop-lab smoke: import 0.4.0, bind `n`/`v`/`q` to app semantics, render a braille chart with colored need-markers, run under the Makefile `--strict-bytecode` gate

## Verification Log

Every claim in this doc was checked live (v1.0.0 binary at commit `32083c851a…` — the reporter's exact binary, md5 `742ab5a5…`) or against the published 0.3.0 source fetched from the official registry (`ailang install sunholo/terminal_ui@0.3.0`; cache copy verified unmodified after probing: 3 `@limit` occurrences, 0 `JInt` arms). Remedies were prototyped on a **copy**; the registry cache and this repository were not modified.

| ID | Claim | Evidence | Verdict |
|----|-------|----------|---------|
| V1 | An `IO @limit`-declared function is rejected under `--strict-bytecode` as BC001 | Live: minimal module `func main() -> () ! {IO @limit=1} = print("hello")` → `ailang check --strict-bytecode` → `Error: BC001: … (IO @limit=1 frame needs the evaluator (the bytecode VM cannot push it))`, rc=1; `ailang run --bytecode --strict-bytecode --caps IO --entry main` → `Error: bytecode execution failed: 1 evaluator-only function(s) reachable from main` (reporter's exact wording) | Confirmed |
| V2 | Mechanism: frame modes lower to EvalOnly stubs | `internal/gen/lower/program.go:322–324` ("a function declaring … an @limit/@min budget runs on the evaluator") + `internal/gen/lower/frame_modes.go:40–45` (the exact reason string V1 printed); `internal/bytecode/evalonly_report.go` + `internal/runner/strict_report.go` turn the tag into BC001 | Confirmed (code read, not inferred from output) |
| V3 | terminal_ui 0.3.0 declares the budgets on exactly those three functions | `adapter.ail:52` `choose … ! {IO @limit=1}`, `:94` `readInput … ! {IO @limit=1}`, `:133` `writeFrame … ! {IO @limit=3}`; grep over the package: no other `@limit` | Confirmed |
| V4 | An interactive app calling the adapter cannot run under `--strict-bytecode` | Live: published demo, line mode, piped stdin → the BC001 error chain quoted in Example 1 (names `adapter.readInput` → `IO @limit=1` as the root reason) | Confirmed |
| V5 | TC_MATCH_005 fires on any module matching `JNumber` without `JInt` | Live: minimal module with `match j { JNumber(n) => n, _ => 0.0 }` → `ailang check` prints the TC_MATCH_005 warning (non-blocking, rc=0); the published demo run also prints it at `transcript.ail:98:49` | Confirmed |
| V6 | The transcript codec is broken at runtime on v1.0.0 (worse than reported) | Source: `transcript.ail:99` `integer()` matches only `JNumber` (with catch-all), while encode writes `J.jint` for every int field (`:56,:63,:91`); Live: unmodified 0.3.0 `ailang test --package` → 4 of 49 fail (the codec roundtrip tests), **identically under `--strict-bytecode`** → engine-independent runtime regression | Confirmed |
| V7 | D2 remedy works | Prototyped on a copy: `JInt` imported, `JInt(n) => Some(n)` arm added → `ailang test --package`: 49/49 pass; `--strict-bytecode`: 49/49 pass; TC_MATCH_005 gone | Confirmed |
| V8 | D1 remedy works and nothing else on the app path is evaluator-only | Prototyped on the same copy: `@limit` removed from the three functions → demo line/plain run under `--bytecode --strict-bytecode` rc clean, frames render, zero BC001/TC_MATCH_005 (Example 1 "After"); 49/49 pass both engines. Supporting negative-existence check: all host calls on the path are VM-native (`internal/bytecode/effect_names.go` lists `__terminal_info`, `__terminal_withTerminal`, `__terminal_readEvent`, `__io_readLineOpt`, `__io_print`, `__io_flush`; `internal/vm/effects.go:47–66` bridges the `withTerminal` callback as a VM closure) | Confirmed |
| V9 | `lineEvent` hardcodes q/0/n/v | `events.ail:16–17` `"q" => Cancelled, "0" => Cancelled`; `:21–22` `"n" => Input(Next), "v" => Input(Previous)`; `lineEvent` is `pure` and takes only the line — no keymap exists (negative-existence: no `keymap`/`keys` symbol anywhere in the package) | Confirmed |
| V10 | `ui.width` mis-measures braille; only ≤591, 8192–8303, 9472–9631 are narrow | `ui.ail:40` predicate (exact ranges as reported); live probe through the published package: `cells("⠁") == 2`; pips U+25A0–U+25FF (9632–9727) are outside every narrow range → 2 | Confirmed |
| V11 | `safeText` strips ESC | `ui.ail:13–15` `safe()` admits only `\n`, 32–126, ≥160 minus bidi marks; `ensures { not contains(result, "\u{1B}") … }`; live probe through the published package: ESC stripped from `"␛[31mred␛[0m"` | Confirmed |
| V12 | The budget-vs-VM tension is package-side only; `JInt` handling is the outlier | Negative-existence greps: `@limit|@min` over `std/*.ail` → 0 hits; `JNumber` matches in `std/` all carry `JInt` arms (`std/jwt.ail:181` next to `JInt` import, `std/sem.ail:267–272` documents exact-JInt policy) | Confirmed |
| V13 | The package's own tests never exercise the budgeted functions under strict | Live: unmodified 0.3.0 `ailang test --package --strict-bytecode` → the 8 tests at `adapter_test.ail:12–53` all pass (they cover resolve/normalize/frameText, not choose/readInput/writeFrame); only the 4 transcript failures appear — the strict-broken trio shipped unseen | Confirmed |

## Conflict Surface

This design changes **no AILANG core package** (`internal/`, `cmd/`, `std/` untouched; the Conflict Surface mandate for parser/typechecker/codegen does not apply). But it changes a published package's public surface, so the equivalent positions are enumerated:

**Positions touched:** (a) the effect rows of three exported adapter functions; (b) `lineEvent`'s total string→`Event` policy (additive parameterization); (c) `ui.cells`/wrap/pad measurement semantics for two code-point ranges; (d) the frame-render pipeline (span-aware lines); (e) the widget inventory.

**What else lives in those positions / must keep working:**
- (a) `run[resolved, body]` declares `! {IO, e}` — **no budget** (source), so it is untouched; callers that re-declared tighter budgets around adapter calls keep compiling (a caller's own `@limit` remains its own evaluator-only choice, not the package's).
- (b) The published default mapping is load-bearing for the demo, the 49 tests, and any 0.3.0 consumer's muscle memory — `defaultLineKeys` must reproduce it exactly (test-pinned); `text_field` explicitly interprets no hotkeys (`AGENT.md`), and must stay that way.
- (c) Box drawing (U+2500–U+257F) and block elements incl. eighth blocks (U+2580–U+259F) are **already** narrow (9472–9631) — the D4 ranges must not disturb them; CJK, emoji and unknowns must stay 2 (conservative overflow-safety is the documented design of `width`).
- (d) `frameText`'s Native CRLF projection and `writeFrame`'s precondition — `requires { resolved.mode != Auto && (resolved.mode != Plain || not contains(screen.text, "\u{1B}")) }` (`adapter.ail:134`): Plain-mode frames must contain no ESC. Span rendering must respect this by emitting no SGR when mode == Plain, or the precondition becomes unsatisfiable for span-built screens.
- (e) Menu/Confirmation/Pager contracts (0.2.0) and ui's v0.1 contracts: behavior preserved except the two documented deliberate changes.

**Programs that MUST still work (regression fixtures):** the published 49-test suite (evaluator + strict VM); the `terminal-ui-demo` in all four modes; the M-TERMINAL-UI-NATIVE-INPUT acceptance flows (arrow keys/paging/immediate quit, resize, PTY restoration); any published 0.3.0 consumer (registry).

**What deliberately changes (intentional incompatibilities, 0.4.0 changelog):**
1. `choose`/`readInput`/`writeFrame` effect rows lose `@limit` (callers' effect rows referencing the functions still unify — `{IO}` subsumes; only consumers that *pattern-matched the budget text* or re-exported it would notice).
2. `cells()`/wrap results change for U+2800–U+28FF and U+25A0–U+25FF: frames using those glyphs get narrower (the fix); frames that previously over-padded them shift.
3. New additive surface (`LineKeymap`, `lineEventWith`, `readInputWith`, `Span`, `renderSpans`, new widgets) — no removals.

### Engine parity note

Engine parity means evaluator + strict VM (the only two engines since #2389). This doc's success criteria deliberately run the **entire package suite in both engine modes**, because F1's root cause was a test-coverage shape that never ran the affected functions under strict.

## Deferred Decisions

- Exact `LineKeymap` shape (record-of-lists vs list-of-pairs) and `replaceKey` helper naming — agent may choose, pinned by the default-map-equality test
- `Span` field inventory beyond fg/bg/bold (underline? reverse?) — agent may choose the minimal set the contributed widgets need
- Whether `renderSpans` takes a resolved `Mode` or an `ansi: bool` — agent may choose (must keep the Plain-mode ESC precondition satisfiable)
- Braille-scatter key-encoding details (digit alphabet, collision bounds) — agent may choose, following the contributed implementation's tested behavior
- Whether a width *profile* parameter (environment-dependent ambiguous-width policy) is ever added — deliberately out of scope now; revisit only if an East-Asian-terminal consumer reports overflow
- Demo flag spelling for the custom keymap — agent may choose

## Non-Goals

- **VM moded frames** (making `@limit`/`@min`/Net-scope/Rand-mode functions VM-runnable) — a core-lane design of its own; cross-tracked in Future Work, not solved by making one package drop its budgets
- **A full wcwidth/EAW implementation or grapheme segmentation** — two named ranges fix the reported defect; the conservative default stays
- **Re-opening `safeText` to raw ANSI** — rejected on the package's core safety property; structured spans are the only color path
- **Native-mode key remapping** — native events arrive as structured keys already; only the line adapter needed policy ownership
- **Changing `std/json`'s `JInt` split or the TC_MATCH_005 warning** — the warning is doing its job; the package was the outlier (V12)
- **Stability commitments beyond "experimental"** for the package's 0.x surface
- **Migrating the loop-lab itself** — downstream repo's own action; this doc records the retirement hook only

## Timeline

**Week 1** (~4–5 days):
- Day 1: Phase 1 (F1+F2 — prototype already green; land + strict-coverage tests)
- Day 2: Phase 2 (F3 keymap)
- Days 3–4: Phase 3 (F4 widths, F5 spans, D6 contributed widgets)
- Day 5: Phase 4 (docs, version bump, PR, engine-parity CI, publish 0.4.0)

**Total: ~4–5 days in ailang-packages** (0 AILANG-core days).

## Risks & Mitigations

| Risk | Impact | Mitigation |
|------|--------|-----------|
| Removing `@limit` reads as an A9 cost-visibility regression | Med | The removed budgets were per-call counts already literal in each body; comments/contracts keep the information; apps retain the power to declare their own budgets around package calls; the core VM-moded-frames lane (Future Work) is the systemic answer if in-VM enforcement is wanted |
| East-Asian terminals render braille/geometric shapes 2 cells wide (EAW Ambiguous) → frames could overflow there | Med | Conservative unknown→2 default kept; the two ranges are narrow in the package's documented macOS/Linux targets; width-profile parameter deferred with a recorded revisit trigger |
| Additive `…With` surface doubles the line-event API | Low | Default functions delegate (single source of truth); breaking change rejected to preserve 0.3.0 consumers |
| Span renderer accidentally admits app-supplied ESC (re-opening the injection surface) | High | Contract test: `strip(renderSpans(…))` of generated SGR must equal plain concatenation, and any ESC in span *text* is stripped by the same `safeText` pass before wrapping; `safeText` tests unchanged |
| Contributed `draw.ail` code doesn't pass package style/contract bar | Med | Port with the downstream's tests attached; each widget gets its own named tests; human picks which of the four candidates ship in 0.4.0 (D6 freeze) |
| A future `std/` or core change re-introduces evaluator-only helpers on the adapter path | Low | The new strict-mode named tests (Phase 1) fail loudly in package CI on any engine regression |

## Axiom Compliance

**Canonical reference:** [Design Axioms](/docs/references/axioms)

| Axiom | Score | Justification |
|-------|-------|---------------|
| A1: Determinism | +1 | Replay codec returns to byte-exact roundtrip on both engines (4 failing tests → 0); strict/evaluator engine-conditional program shapes disappear from consumers |
| A2: Replayability | +1 | `transcript`'s versioned event transcripts — the package's replay feature — are restored to exactness; integer events (resize sizes) stop corrupting |
| A3: Effect Legibility | 0 | `IO` stays explicitly declared on every adapter function; the removed `@limit` counts move to contracts/comments (the information was redundant with the bodies) |
| A4: Explicit Authority | 0 | Capability ceiling (IO, Env) unchanged; no new ambient access |
| A5: Bounded Verification | +1 | The consumer's `--strict-bytecode` Makefile gate now covers the whole TUI; the package suite gains both-engine coverage of the previously untested trio |
| A6: Safe Concurrency | 0 | No concurrency changes |
| A7: Machines First | +1 | BC001/TC_MATCH_005 noise that gated nothing but confused every CI run is gone; line-key policy becomes an explicit parameter a machine can see instead of hidden hardcoded strings |
| A8: Minimal Syntax | +1 | No language-surface change; package API grows only where ownership was genuinely wrong (keymap, spans) |
| A9: Cost Visibility | 0 | See A3: the per-call IO counts remain documented; total IO visibility unchanged for apps (they see `IO` on the same calls). No budget enforcement is silently lost that the body didn't already make literal |
| A10: Composability | +1 | Keymaps and spans are data; widgets compose with spans; contributed widgets are pure functions over the same Event/Screen vocabulary |
| A11: Structured Failure | 0 | Error surfaces unchanged (`AdapterError`, `TranscriptError` shapes preserved) |
| A12: System Boundary | 0 | Host boundary unchanged (std/terminal lease, std/io endpoints); no new host capability |

**Net Score: +5** → **Decision: Move forward (pending the human approvals in Design Freeze)**

### Hard Violation Check

- [x] A1 (Determinism): no implicit nondeterminism introduced (width-table change is a deterministic table edit)
- [x] A3 (Effects): no hidden side effects (`IO` declarations kept; nothing becomes silent)
- [x] A4 (Authority): no ambient access granted
- [x] A7 (Machines First): keymap/span surface exists to make policy machine-visible, not for human convenience; conservative widths kept over pretty rendering

## Related Documents

Manually curated (the create-script's auto-search returned keyword noise with no topical overlap — the genuinely related set below):

- [m-terminal-ui-native-input.md](../implemented/v0_54_0/m-terminal-ui-native-input.md) — implemented v0.54.0: the package's origin, host API and ownership split this doc evolves (no overlap: it designed the native adapter; this repairs five defects found by its first real consumer)
- [native-terminal-tui-input.md](ailang-core-triage/native-terminal-tui-input.md) — the triage lineage and raw-input scope ruling
- [stapledon-v0-54-6-workarounds.md](../implemented/v0_54_7/stapledon-v0-54-6-workarounds.md) — the genre precedent: a downstream Stapledon friction report turned into an upstream remedy register with a verification log
- [m-bytecode-vm-parity-bugs.md](v1_0_0/m-bytecode-vm-parity-bugs.md) — BC001/strict-VM context and the unported-builtin lineage
- [m-game-engine-effects.md](v1_1_0/m-game-engine-effects.md) — the v1.1 arc the loop-lab belongs to; records that the game's Makefile gates modules under `--strict-bytecode`
- [m-v1-stdlib-surface-polish.md](v1_0_0/m-v1-stdlib-surface-polish.md) §7 / ledger D-66 ruling 4 — the `JInt` split and the TC_MATCH_005 transitional window this doc's F2 falls inside
- [m-bytecode-strict-256-reg-ceiling.md](v0_53_1/m-bytecode-strict-256-reg-ceiling.md) — where the BC001 strict report gate came from

## References

- Reporter: `stapledons_godot` (Stapledon's Voyage loop-lab, `stapledons-godot` branch `design/loop-lab`), friction report on AILANG v1.0.0 + `sunholo/terminal_ui` 0.3.0, binary md5 `742ab5a52c43d5d1be4b7d9afbf1f15a`, commit `32083c851a…` (matches this repo's binary)
- Package source: [ailang-packages/packages/terminal-ui](https://github.com/sunholo-data/ailang-packages/tree/main/packages/terminal-ui) at 0.3.0 (verified via official registry fetch)
- Core mechanism: `internal/gen/lower/program.go` + `frame_modes.go` (frame modes → EvalOnly), `internal/bytecode/evalonly_report.go` / `internal/runner/strict_report.go` (BC001), `internal/pipeline/warn_json_jint.go` (TC_MATCH_005), `internal/bytecode/effect_names.go` (VM-native terminal/io builtins)
- [Design Axioms](/docs/references/axioms)
- Quorum note: the optional `ailang design-quorum` pre-sprint step was **not** run for this doc (unattended proposer run, budget prudence); every premise here carries live evidence instead (Verification Log V1–V13). A human reviewer may run quorum before approving the sprint.

## Future Work

- **VM moded frames (core lane)**: a design for pushing `@limit`/`@min`/Net-scope/Rand-mode frames in the bytecode VM so budget-declaring functions lower to VM code instead of EvalOnly stubs — the systemic answer to the F1 tension; would let packages keep budgets *and* strict-runnability. Trigger: any second package hits the same wall, or std adopts budgets.
- **Width profile parameter** (environment-dependent ambiguous-width policy) — only if an East-Asian-terminal consumer reports overflow with the extended narrow table.
- **Grapheme-segmentation-aware `cells`** — the package's documented non-goal since v0.1; unchanged.
- Loop-lab retirement of `sim/loop/draw.ail` + `sim/loop/tui.ail` (downstream) once 0.4.0 ships — the D6 acceptance proof.

---

**Document created**: 2026-12-13
**Last updated**: 2026-12-13
