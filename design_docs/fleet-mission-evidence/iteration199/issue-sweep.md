# Iteration 199 — weekly external-issue sweep (2026-12-14, first fleet fire after the 12-14 07:00 rotation)

Enumerated: 157 open issues (`gh issue list --state open --limit 400`); search API total_count 157; table rows 157.
Counts are `grep -cE '#<n>\b'` in: charter, log, status archive, dashboard, log archive, index. Positive control: a known-tracked bookkeeping issue reads 33 in the log; a fresh negative literal reads 0.
Zero mentions across all six files: 137 of 157.
Filed since the 2026-12-07 sweep (number > 2675): 16. Harness-shaped by title: #2720 (cloud coordinator/executor defects, moved OUT of the fleet queue by an attended session on 12-11 because they sit outside fleet Authority, `internal/coordinator`), #2686 (observatory.db WAL growth under `ailang serve` — outside). The rest are language core, stdlib, verifier, CLI, package and publish reports. None is in fleet Authority; 0 new queue items.

| issue | charter | log | statusarch | dashboard | logarch | index | author | created | title |
|---|---|---|---|---|---|---|---|---|---|
| #2752 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-14 | [cli] `ailang run --args-json`: an entry parameter of type `Json` cann |
| #2751 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-14 | [cli] Parser: a reserved keyword inside a let tuple pattern gives a mi |
| #2750 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-14 | [cli] Verifier: `all` / `any` over a list with a lambda is unencodable |
| #2749 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-14 | [cli] Verifier: string builtins are uninterpreted, so contracts over c |
| #2748 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-14 | [cli] Feature request: a built-in mutation gate for contracts (`ailang |
| #2734 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-13 | [stapledons_godot] v1.0.0 bytecode VM: std/terminal Ctrl-C gives no In |
| #2733 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-13 | [stapledons_godot] sunholo/terminal_ui 0.3.0 on v1.0.0: five problems  |
| #2720 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-11 | Cloud plane: three coordinator/executor defects moved out of the fleet |
| #2715 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-11 | [ailang-parse] std/xml: xmlns:p namespace declarations reported as att |
| #2710 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-10 | [ailang-parse] Type-check cost: annotated recursive cycles are checked |
| #2707 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-10 | [cli] Effect checker accepts an effectful function pa... |
| #2705 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-10 | [cli] std/ai: transport failures lose their cause — e... |
| #2688 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-08 | [stapledons_godot] verify: sunholo/observe@0.2.0 reports verifier_erro |
| #2687 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-08 | [stapledons_godot] lock: semver-compatible resolution or [overrides] f |
| #2686 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-08 | [stapledons_godot] observatory.db grows past 3 GB while ailang serve h |
| #2685 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-08 | publish: validate stdlib imports against the package's declared ailang |
| #2675 | 1 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-07 | Triage mission bookkeeping — week of 2026-12-07 |
| #2670 | 4 | 36 | 12 | 1 | 0 | 0 | sunholo-voight-kampff | 2026-12-07 | Fleet mission bookkeeping — week of 2026-12-07 |
| #2663 | 0 | 0 | 0 | 0 | 0 | 0 | motoko-agent | 2026-12-06 | [motoko_agent] Bug: in-band SSE stream errors return Ok with an empty  |
| #2660 | 0 | 0 | 0 | 0 | 0 | 0 | motoko-agent | 2026-12-06 | Linux x64 release binary is marked as needing x86-64-v3, so it does no |
| #2655 | 0 | 0 | 0 | 0 | 0 | 0 | motoko-agent | 2026-12-06 | Per-call model name is refused when the registry lists it under anothe |
| #2651 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-06 | [ple-pilot] std/stream ssePost exposes no HTTP status or response head |
| #2650 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-06 | [ple-pilot] std/net httpRequest has no per-request timeout — long MCP  |
| #2649 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-06 | [ple-pilot] std/env getEnv results are traced verbatim — secrets read  |
| #2628 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | IFC: a {not ℓ} refinement on a field of an imported type does not bind |
| #2627 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | IFC: labels on fields of a type declaration don't change a package's i |
| #2618 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | Type errors are terse: internal 'decl N' index, no source excerpt, zer |
| #2617 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | ailang prompt header names v0.16.21 on a v1.0.0-rc.3 binary |
| #2616 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | Runtime contract checks on the bytecode VM (--bytecode --verify-contra |
| #2615 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | check/inspect reject a correctly named module given by absolute path ( |
| #2614 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] A test module's ./ import of a private package help |
| #2613 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] std/math: hyperbolic functions (sinh, cosh, tanh, a |
| #2612 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] run uses --package-dir, check/test use --package (b |
| #2610 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] AILANG_HOME: the registry cache is fixed at $HOME/. |
| #2609 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [daneel] Chains: record attended Claude Code sessions, link chains to  |
| #2608 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [ailang-parse] std/xml: namespace prefixes are not resolved (undeclare |
| #2607 | 1 | 1 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [daneel] Coordinator: per-dispatch model choice, bounded by an agent's |
| #2606 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [docparse] serve-api MCP: legacy {args:[...]} tools/call does not bind |
| #2605 | 1 | 1 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [daneel] os-rotation-filler holds the rig lock ~14 h/day: its eval-sui |
| #2604 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] Google provider: gcloud ADC still wins over an expl |
| #2603 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] std/ai.callSpeech: expose token usage |
| #2602 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] install --path writes a bin shim whose '# regenerat |
| #2601 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] std/ai: per-call reasoning effort and max output to |
| #2600 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] brain: short duplicate frames score 0.62-0.70 on an |
| #2599 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [email-parse] ailang install inside a package adds that package as a d |
| #2598 | 1 | 1 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [docparse] Coordinator records an environment failure as no_changes, w |
| #2597 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | WASM ModuleRegistry does not resolve package-relative imports (./foo): |
| #2596 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] Strict VM: std/fs builtins (readFile, mkdirAllResul |
| #2595 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] check time and RSS grow about quadratically with th |
| #2594 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] ailang fmt takes exponential time on a right-associ |
| #2593 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] Teaching prompt: the mapAccumL example returns the  |
| #2592 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] std/array: no int64/u32 or strided binary decode (o |
| #2591 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [docparse] IFC: opt-in egress policy so stdlib sinks (writeFile, httpR |
| #2590 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [docparse] Effects: a read-only filesystem mode (FS[mode=read]) |
| #2589 | 1 | 1 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [daneel] std/ai ollama lane: carry a rig lease token so step/runTools  |
| #2588 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] ailang test: generated properties for effectful con |
| #2587 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [stapledons_godot] check --package rejects the auto-imported prelude p |
| #2586 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-02 | [daneel] std/ai Gemini lane cannot answer parallel tool calls: one fun |
| #2569 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-01 | [docparse] Net[scope=public]: operator allowlist for private hosts/CID |
| #2568 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-01 | [docparse] [[ai_provider]]: SigV4 (Bedrock) and token-source (managed  |
| #2567 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-12-01 | [docparse] std/crypto: byte-oriented HMAC-SHA256 (needed for AWS SigV4 |
| #2563 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | Contract hand-off walker: pin or simplify four untested dedup/growth b |
| #2562 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | Nested test checks follow-ups: discarded log() hint, check/test agree  |
| #2561 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | Effects: passing a literal for a callee-supplied ! {IO} callback is re |
| #2560 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | REPL/wasm registry rejects field access on parametric record aliases ( |
| #2559 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | Registry: exported module-level lets carry an empty/over-general type  |
| #2558 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | Interactive REPL accepts an applier given an ! {e} literal that CLI an |
| #2557 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | Effects: a function returned by an unannotated callback parameter is c |
| #2552 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | Builtins with an unquantified effect variable e in the global environm |
| #2551 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | Effects: a function literal that hands its own ! {e} parameter on insi |
| #2550 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | ailang fmt takes exponential time on strings with many interpolation h |
| #2549 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | REPL/wasm module registry does not support export import facades ('mod |
| #2547 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | Effects: a function-type alias shares one compatibility tail across al |
| #2545 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | Effects: a returned literal that calls its own ! {IO} contract paramet |
| #2544 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | Effects: callback taken out of an Option/tuple by pattern and applied  |
| #2543 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | ailang test passes a test whose body ailang check rejects (harness com |
| #2541 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | ailang fmt refuses 34 tracked files: 'comment could not be attached to |
| #2539 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | ailang verify skips contracts over a record alias of an alias (undecla |
| #2538 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | A top-level func named like a builtin (show, intToFloat) silently lose |
| #2535 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | REPL: native :import of stdlib modules fails ('Unknown module std/list |
| #2534 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | deriving (Json) on a type whose field type has no codec says 'undefine |
| #2532 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | stdlibindex module regex skips nested std modules (std/stream/bridge): |
| #2531 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | ailang run on a top-level-expression module says 'no entrypoint main'  |
| #2530 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | REPL/wasm registry type checker skips three setters the CLI pipeline c |
| #2528 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-30 | verify: `map(f, getOrElse(getArray(j, k), []))` encodes `[]` with the  |
| #2522 | 2 | 0 | 0 | 0 | 1 | 0 | sunholo-voight-kampff | 2026-11-30 | check --verify --json lists functions in a different order on each run |
| #2521 | 1 | 0 | 0 | 0 | 1 | 0 | sunholo-voight-kampff | 2026-11-30 | pure body accepts a let/letrec alias of an ! {e} callback parameter (d |
| #2519 | 1 | 0 | 0 | 0 | 1 | 0 | sunholo-voight-kampff | 2026-11-30 | Builtin type rows declare effects the runtime never enforces (Net on A |
| #2518 | 1 | 0 | 0 | 0 | 1 | 0 | sunholo-voight-kampff | 2026-11-30 | run --batch: a parameterised entry fails with ARG_DECODE_MISMATCH 'got |
| #2512 | 1 | 0 | 0 | 0 | 1 | 0 | sunholo-voight-kampff | 2026-11-30 | [ailang-world] Feature: AI host-handler for ailang run (--ai-host) — A |
| #2442 | 0 | 0 | 0 | 0 | 1 | 0 | sunholo-voight-kampff | 2026-11-21 | [stapledons_godot] v0.56.1: direct path dependency silently replaced b |
| #2404 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-17 | A generalised let-bound pure lambda cannot be unified with an effectfu |
| #2392 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-17 | `ailang test` runs an inline test row of a generic function at the int |
| #2379 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-16 | Constructor factory name make_<T>_<C> is ambiguous with _ in names: tw |
| #2377 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-16 | Missing-instance diagnostics: a let-bound alias of an imported functio |
| #2376 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-16 | std/set and std/map accept function keys at check, then fail at run ti |
| #2361 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-16 | check is polynomial in expression nesting depth: a 2,000-term ++ chain |
| #2355 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-16 | Debug.log lines are lost when an entrypoint's DebugContext has no sink |
| #2354 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-16 | VM lowering of a record literal follows Go map order: bytecode differs |
| #2337 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-13 | A contract clause can require a class (Eq/Ord) on a type variable that |
| #2334 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-13 | Contract on an open-record parameter (requires { p.n >= 0 } with p: {n |
| #2324 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | Internal invariant "missing or malformed ApplicationEffects (LatentPar |
| #2322 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | Effect collector charges a nested lambda's body to the enclosing scope |
| #2315 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | [stapledons_godot] v0.56.1 strict VM: 40 lets plus one 40-part interpo |
| #2314 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | [stapledons_godot] v0.56.1 effect checker: 'internal invariant: missin |
| #2311 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | [stapledons_godot] Strict VM: a stdlib builtin passed as a function va |
| #2310 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | [stapledons_godot] Strict VM: a 60-element list literal of nested call |
| #2302 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | Diagnostics: an int literal where a non-numeric type is expected repor |
| #2301 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | Diagnostics: backwards arity message for a partially applied type alia |
| #2300 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | Keep the executor privacy policy and terms from going stale: source me |
| #2298 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | `invariant` is a reserved contract keyword but is never parsed into a  |
| #2294 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | Newtype-record ADTs run only on the evaluator: strict VM and Go emitte |
| #2278 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | [stapledons_godot] ailang lock leaves an older lock's ailang_version u |
| #2260 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-12 | VM: two modules each declaring a same-named ADT fail under --strict-by |
| #2215 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-10 | v1 wave 1: review follow-ups for #2203, #2206, #2207 |
| #2196 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-09 | IFC: function-typed parameters' return labels and position-precise str |
| #2187 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-09 | IFC: inferred parameter rules (#1719) do not cross module boundaries |
| #2154 | 1 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-06 | [cli] pi agent evals carry a 3.6k-token skills catalog + 1.7k tokens o |
| #2151 | 1 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-06 | [cli] Eval tool results polluted: OTel deprecation line on every ailan |
| #2146 | 1 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-06 | [cli] Gaps: non-exhaustive match passes check; no int max/min; yaml do |
| #2131 | 1 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-11-05 | IFC DX follow-ups from specstore: label-join syntax, if vs filterE imp |
| #2123 | 1 | 0 | 0 | 0 | 0 | 0 | motoko-agent | 2026-11-04 | Bug: OpenAI-compat paths drop delta.refusal and map content_filter to  |
| #2037 | 1 | 0 | 0 | 0 | 1 | 0 | motoko-agent | 2026-10-31 | [motoko_agent] std/process: containment for descendants that leave the |
| #2036 | 0 | 0 | 0 | 0 | 0 | 0 | motoko-agent | 2026-10-31 | [motoko_agent] std/process: expose the process limit that applied to a |
| #2035 | 0 | 0 | 0 | 0 | 0 | 0 | motoko-agent | 2026-10-31 | [motoko_agent] std/process: per-call timeout for exec |
| #2034 | 1 | 0 | 0 | 0 | 1 | 0 | motoko-agent | 2026-10-31 | [motoko_agent] std/process.exec: a killed runtime leaves the command r |
| #2029 | 1 | 0 | 0 | 0 | 1 | 0 | sunholo-voight-kampff | 2026-10-30 | [stapledons_godot] v0.54.18: foldl that conses onto its accumulator is |
| #1955 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-10-26 | [ailang-explainers] runtime contracts: a bounded forall in ensures is  |
| #1921 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-10-21 | [stapledons_godot] ailang test: out-of-contract property skips after 1 |
| #1888 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-10-19 | [cli] DX: std/jsonschema — validate a Json against a JSON Schema (2020 |
| #1880 | 0 | 0 | 0 | 0 | 0 | 0 | motoko-agent | 2026-10-17 | [motoko_agent] std/process: state (and enforce) which ProcessError arm |
| #1879 | 0 | 0 | 0 | 0 | 0 | 0 | motoko-agent | 2026-10-17 | [motoko_agent] std/process.exec returns SpawnFailed for a command that |
| #1878 | 0 | 0 | 0 | 0 | 0 | 0 | motoko-agent | 2026-10-17 | [motoko_agent] std/process.exec: Timeout and OutputLimitExceeded drop  |
| #1798 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-10-13 | [stapledons_godot] DX (v0.54.5): _ollama_embed has no Result varia... |
| #1714 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-10-09 | Inline tests: rows calling an imported function pass check but fail at |
| #1618 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-10-07 | [cli] AILANG friction from sunholo/mcp_files: test extraction on brace |
| #1536 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-10-02 | [stapledons_godot] std/ai: one process cannot route text to OpenRouter |
| #1307 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-09-25 | [daneel] Feature: task attachments + image-returning read so a plane a |
| #1276 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-09-23 | [ailang-parse] messages send: unknown --body-file flag silently become |
| #1267 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-09-21 | [daneel] Feature: the executor holds sunholo/gemini_agents (Deep Resea |
| #1262 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-09-18 | [user] Feedback gate -> sunholo/decisions (shadow first, with fallback |
| #1259 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-09-18 | [sprint-executor] std/ai has no HTTP deadline: provider calls use http |
| #1132 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-09-10 | [daneel] Daneel's concrete asks on IFC Phase 2 and label-aware tracing |
| #1130 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-09-10 | [daneel] std/cognition Msg effect has no CLI handler — messaging canno |
| #959 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-08-28 | [dx] test --package should also run inline test blocks (two test conve |
| #934 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-08-27 | [model-manager-session] Parser: one bad token emits a 342-error cascad |
| #905 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-08-26 | [motoko_agent] Optional / defaultable record fields, so an extension A |
| #903 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-08-26 | AI effect cannot bill an OpenAI ChatGPT subscription — and the `codex` |
| #800 | 0 | 0 | 0 | 0 | 0 | 0 | motoko-agent | 2026-08-20 | generate-extension-registry emits [effects] max as the dispatch row, o |
| #715 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-08-14 | [world] v0.30.0 inline tests: a multi-argument row does not parse, and |
| #662 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-08-12 | [ailang-parse] WASM type-checker budget is wall-clock, making module l |
| #612 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-08-06 | Replace the textual proxy-boundary completeness gate with a go/package |
| #584 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-08-04 | Repo size + boundary gates are blind to first-party Go dirs outside in |
| #578 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-08-03 | Cancellable provider context across the AI surface (AIHandler v2) |
| #539 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-07-30 | Wrong-dialect keywords (case/switch/return/data/enum/struct) produce m |
| #534 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-07-29 | CLI: flags after the positional path are silently ignored (--allow-ski |
| #231 | 0 | 0 | 0 | 0 | 0 | 0 | sunholo-voight-kampff | 2026-05-10 | [motoko_explore] std/ai.step should support cancellation via stdin or  |
