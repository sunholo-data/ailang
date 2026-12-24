# M-STARTUP-TIME: from `ailang run` to the program's first instruction

**Status**: Planned
**Target**: v1.7.0 for Phases 1 and 2. Phase 3 follows Phase 2 of M-VM-SINGLE-ENGINE
**Priority**: P1. The `--batch` cost in Phase 1 is a regression in v1.6.0 and should ship first
**Estimated**: 9 to 15 agent-days. This is a guess, not a measurement
**Dependencies**: Phases 1, 2 and 4: none. Phase 3: [M-VM-SINGLE-ENGINE](m-vm-single-engine.md) Phase 2 and [M-VM-FULL-COVERAGE](m-vm-full-coverage.md)
**Planner-Lane**: opus-required for Phases 2 and 3, codex-ok for Phase 1

## Problem Statement

Start-up is paid on every run. The aim is that nobody can say AILANG is slower than Python. Issue
[#2935](https://github.com/sunholo-data/ailang/issues/2935) (triage in PR #2937) reports 0.5 s for a warm start of `ailang_parse` on
v1.5.0 and asks for a cached, linked program image. It wants under 150 ms.

Measured on `443233918` (after v1.6.0), Apple M4 Max. CPU time is user plus system, in ms:

| Program, warm cache | Modules | CPU min / median | Python for comparison | CPU min / median |
|---|---|---|---|---|
| hello world | 4 | 17.5 / 19.7 | `python3 -c pass` | 17.3 / 20.0 |
| script with 5 `std` imports | 9 | 34.7 / 37.3 | the same script | 18.6 / 21.1 |
| `examples/chess/cli.ail` | 13 | 46.2 / 49.2 | - | |
| `ailang_parse` | 145 | 1015.8 / 1095.4 | 17 library modules (zip, XML, mail, HTML, HTTP) | 61.2 / 65.9 |

- Hello world already equals Python. A small script costs twice as much, and a large package about 17 times.
- **v1.6.0 made large programs slower to start.** `ailang_parse` needs 1006 ms on the default engine and 575 ms with `--evaluator`
  (medians). The difference is compiling 6070 functions to bytecode on every run. Its `main` then runs on the evaluator anyway, because
  it is evaluator-only today.
- **`--batch` compiles the image again for every input.** Each extra file costs 437 ms on the default engine and about 9 ms with
  `--evaluator`.

## Goals

**Primary goal:** a warm start costs no more CPU than a comparable Python program.

**Success metrics** (CPU median on the machine above; the gates in CI count work, not time):

| Program, warm | Today | After Phase 1 | After Phase 2 | After Phase 3 | After Phase 4 |
|---|---|---|---|---|---|
| hello world | 20 | **20** | 20 | 14 | 10 |
| 5 `std` imports | 37 | **33** | 32 | 15 | 11 |
| `ailang_parse` | 1095 | **726** | 550 | 40 | 35 |
| each extra `--batch` file, `ailang_parse` | 437 | 15 | 15 | 15 | 15 |

"Today" and the bold numbers are measured, the bold ones with a prototype. The others are estimates from the parts below.

## Where the time goes

Median CPU ms / allocated MB per phase, warm, one cache per program, from temporary probes (25 runs, `ailang_parse` 12).

| Phase | hello | 5 `std` | chess | `ailang_parse` |
|---|---|---|---|---|
| Process start and Go package init | 13.1 / 4.4 | 13.1 / 4.4 | 12.7 / 4.4 | 11.5 / 4.4 |
| Flags, telemetry set-up, built-in registry | 0.5 / 0.5 | 0.5 / 0.5 | 0.5 / 0.5 | 0.5 / 0.7 |
| Find, read and **parse** every source | 1.6 / 1.5 | 3.1 / 2.4 | 5.2 / 3.5 | **221.6 / 137.1** |
| Topological sort, linker, built-in module | 1.0 / 1.2 | 1.1 / 1.3 | 1.2 / 1.3 | 4.7 / 2.7 |
| Check keys, read and decode the module cache | 3.0 / 1.6 | 13.3 / 11.1 | 22.9 / 17.8 | **330.8 / 519.3** |
| Warnings | 0.1 / 0.0 | 0.3 / 0.1 | 0.5 / 0.1 | 12.9 / 5.0 |
| Effect context, second evaluator, handlers | 0.7 / 0.6 | 0.6 / 0.6 | 0.7 / 0.6 | 1.3 / 0.9 |
| **Load modules on the evaluator** | 0.1 / 0.0 | 0.3 / 0.2 | 0.4 / 0.3 | 3.5 / 3.7 |
| Lower and compile to bytecode, validate | 0.3 / 0.2 | 5.2 / 1.6 | 4.9 / 5.4 | **448.8 / 266.2** |
| **Total to first instruction** | 20.8 / 10.0 | 38.0 / 22.2 | 49.1 / 33.9 | 1051.2 / 940.2 |

Cold, with an empty cache, the totals are 44, 102, 171 and 5099 ms. The "module cache" row then holds elaboration and type checking,
and grows to 23, 75, 137 and 4397 ms. A restricted `run --policy` is cold every time unless the operator sets `AILANG_CACHE_DIR`
(`cmd/ailang/run_policy_cache.go`).

1. **Setting up the evaluator is cheap.** Loading 145 modules on it costs 3.5 ms, because a function only becomes a closure. It is
   expensive only when a top-level value is: `let table = fib(24)` costs 93 ms there, and the VM computes it again. The real cost of
   keeping the evaluator is indirect: it needs the Core of every module, so every start parses and decodes it.
2. **Go start-up is the floor for small programs.** A minimal Go program costs 2 ms, `ailang --version` 11 ms. Package init functions
   take 4.2 to 6.3 ms of that, about half of it in our packages. The rest was not broken down.
3. **Much of the cost of `ailang_parse` is waste.** `ailang.toml` is parsed again for every import of the package's own modules
   (`isSelfReference`). `inlineCtorTemps` is quadratic in the length of a run of temporaries. `AddConstant` searches the whole constant
   pool each time. `io.ReadAll` grows its buffer although the size is known. `manifest.json` (2 MB) holds every interface a second
   time, in a field that nothing reads.

**Noise.** The load average was 14 to 52 on 16 cores. Median and minimum differ by about 10%. A phase under 5 ms can triple when a
garbage collection falls into it (the 5.1 ms above was 1.6 in another run). Allocations repeat to within 0.1%. The `ailang_parse` run
stops at "file not found", so it has no document work. Telemetry had no exporter.

## High-Impact Decisions

| Decision | Why High Impact | Chosen By | Deadline | Change Cost |
|---|---|---|---|---|
| **D1 (open):** may images live in the project's `.ailang/cache`, like module artifacts? Recommended: no, use the user's cache directory | An image is executable code. See "Trust" | **human** | design, Phase 2 | high |
| **D2 (open):** ship precompiled `std` in the binary? Recommended: not yet, decide after Phase 3 | Needs a two-step release build, and helps only cold starts | **human** | Phase 4 | medium |

### Design Freeze

- [ ] Before Phase 2 (Phase 1 needs no decision): D1 is answered, and the design quorum has run (trigger 1). It was not run here

## Solution Design

### Options

| | Option | Gain, warm `ailang_parse` | Evidence | Verdict |
|---|---|---|---|---|
| A | Remove the repeated work listed above | 1051 to 739 ms, 940 to 775 MB | **measured** with a prototype. `disasm` output was byte-identical for chess and `ailang_parse` | Phase 1 |
| B | Compile the image once per `--batch` | about 430 ms per extra file | per-file cost measured, result estimated | Phase 1 |
| C | Store the image, keep everything before it | the whole compile phase: 447 ms, or 197 after A | cost of the replacement measured | Phase 2 |
| D | Start from the image, without parsing or Core | nearly everything except process start | parts measured, sum estimated | Phase 3 |
| E | Skip the evaluator set-up alone | at most 5 ms, and 1 ms for small programs | measured bound | No. It comes with D |
| F | Compare file times instead of hashing sources | at most 3 ms | measured: hashing 145 files (2.6 MB) takes 3.1 ms, `stat` takes 0.14 ms | No. Not worth a stale result |
| G | Less work in Go package init | at most 9 ms per run | bound: 11 ms against 2 ms for a minimal Go program | Phase 4 |
| H | Ship precompiled `std` | cold starts only. The 5-import script would go from 102 towards 38 ms | bound measured | Phase 4, D2 |

**Recommendation:** A and B now, then C, then D. C is small and proves the format while the old path still checks it. D gives the large
gain, but needs programs that run fully on the VM.

### The image is small and quick to load

A prototype wrote the real `BytecodeImage` in a flat binary format and read it back:

| | hello | chess | `ailang_parse` |
|---|---|---|---|
| Size | 8 KB | 79 KB | 2.6 MB (0.7 MB with gzip) |
| Functions / of those evaluator-only | 29 / 0 | 347 / 2 | 6070 / 165 |
| Read, hash, decode, validate (sources not included) | 0.03 ms | 0.15 ms | 4.1 ms, 9.8 MB |

The constant pool holds only integers, floats, booleans, unit and strings. The format is written by hand, not with `gob`: bounded
lengths, no types chosen by the input, one version number. The prototype did not carry `FrameMode` (budgets, `Rand` mode, `Net` scope).
None of these programs has one. The real codec must carry it or refuse to store, because losing it would remove a budget.

### Phase 2: the image as one more artifact

The pipeline runs as today, up to the point where the image would be compiled. The key is
`SHA-256(image format, absolute entry path, sorted (module id, module cache key) of all modules)`.

Module keys already cover the source text, the interfaces of all dependencies, the compiler build and `--release`. The image is a
function of the same inputs, so there are no new rules for invalidation. The path is there because error positions hold paths. If any module has no key, no image is read or written.

This also helps programs whose `main` is evaluator-only. They stop paying for a compile they do not use.

### Phase 3: start from the image

M-VM-SINGLE-ENGINE Phase 2 defines one immutable **loaded program**: image, interfaces and top-level values, in
`internal/runtime/program.go`. This plan uses that object. That plan already moves the effect context out of the evaluator. This one
needs three more things:

1. **Two parts.** A stored part that is plain data, and a computed part (the top-level values), which every start computes again,
   eagerly and in the same order. The stored part lists the slots and their order. A failing value that nobody reads must still stop
   the program (checked: it does today).
2. **It can be built without a `pipeline.Result`**, an AST or Core. The stored part therefore also holds what `runner.Run` takes from
   the result today: the entry module's exported types and aliases, package assets, all warnings, and whether any call carries a trace
   redaction mark.
3. **It says whether an evaluator is needed.** If the entry can reach an evaluator-only function, start-up takes the Phase 2 path. A
   half-loaded program that fetches Core later is not worth its complexity.

**The resolution record.** Without parsing, start-up must prove that every import still means the same file. The image stores what the
loader asked: each file it read, with a content hash; each path it found missing; the chosen `std` root; `ailang.toml`, `ailang.lock`
and the results of package checks. A hit replays these questions and compares all answers. A new file that would shadow an old one
changes a "missing" answer, so it is a miss. This needs all file questions to go through one function in `internal/loader`. Today they
do not. The number of questions was not counted, so the 40 ms target includes a margin for them.

**Full path, always:** `--evaluator`, `--verify-contracts`, `--no-mono`, the shim flags, `--track-instantiations`, `--debug-types`,
`--debug-compile`, files without a `module` line, and traces that the VM cannot record (`internal/runner/trace_label_guard.go`).

### Phase 4: the floor, and cold starts

Build registries on first use, not in `init`, starting with `internal/effects` (1.4 MB) and `internal/builtins` (0.6 MB). For cold starts,
the 26 `std` modules used here take 1.8 MB, or 0.15 MB with gzip. All of `std` would add under 1% to the 68 MB binary.

### Correctness

- **Never old code.** Hashes of contents, never times. The compiler build is in the key, and an unknown build is not cached, as today
  (`currentCompilerIdentity`). The format version is separate from it.
- **Settings are not cached.** Capabilities, policy, flag budgets, `Net` and `FS` limits, the recursion limit, environment, seeds and
  arguments are applied to each new effect context. The VM checks capabilities at the call (`internal/builtins/invoke.go`), so an image
  cannot grant one. `--caps auto` reads the entry's effects from the stored interface, as it does from the module cache today. `@limit`
  budgets are part of the code and are in the image.
- **Flags that change the code are in the key.** This is not true today: `--no-mono` is not in the module key, so on a warm cache it
  changes nothing (checked). Phase 1 fixes that. A test lists every field of `pipeline.Config`, and a new field must be marked "in the
  key" or "does not change the code".
- **Concurrent writers.** Write a temporary file in the same directory, then rename. The file name is the key, so two writers write the
  same bytes. `manifest.json` is written in place today. Eight cold starts at once gave correct results, but the last writer wins and
  entries can be lost. Phase 1 makes it a rename too.
- **Corrupt files.** Length and SHA-256 are checked before decoding, with a size limit. A failure is a miss with one `CACHE_INVALID`
  line. `Validate` must also check built-in indices and every argument register, which it does not today.
- **Two builds, one directory.** The module cache has one entry per module, so alternating two AILANG builds makes every run cold.
  Images are named by key and do not collide. Old ones are removed by age and total size.

### Trust

A hash shows that a file is complete, not who wrote it. That is an old limit of this cache
([M-COMPILE-CACHE-UNVERIFIED-ARTIFACTS](../../implemented/v0_35_2/m-compile-cache-unverified-artifacts.md), D-55). It matters because
the cache lies **inside the project**. In a test, `prog.ail` printed "source a". After its cache was replaced with files built from
another source, and the stamp was edited, the unchanged file printed "source b". So a cloned repository or an archive that contains
`.ailang/cache` can run code that its source does not show. It gets only the capabilities the user grants.

**Recommendation (D1):** store images in the user's cache directory (`$XDG_CACHE_HOME/ailang/image`, else `~/.cache/ailang/image`) with
mode 0700, never in a project, and on Unix refuse files that another user owns or can write. `AILANG_CACHE_DIR` is still honoured, and
restricted `run --policy` keeps its private cache. Moving the module cache there closes the hole above, as its own change.

## Phases

- [ ] **Phase 1: stop repeated work (2 to 3 days).** Options A and B, `--no-mono` in the key, manifest written by rename. *Exit:*
  TST-STARTUP-01 to -04.
- [ ] **Phase 2: store the image (3 to 4 days, after D1).** Codec, key, store, stronger `Validate`, `ailang cache` commands. *Exit:*
  TST-STARTUP-05 to -09.
- [ ] **Phase 3: start from the image (3 to 5 days, after M-VM-SINGLE-ENGINE Phase 2).** Resolution record, stored part of the loaded
  program. *Exit:* TST-STARTUP-10 to -13.
- [ ] **Phase 4: the floor (1 to 3 days).** Lazy registries. Precompiled `std` only if D2 says yes. *Exit:* TST-STARTUP-14.

### Files to Modify/Create

**New files:** `internal/bytecode/image_codec.go` (~300 LOC, the format), `internal/pipeline/image_store.go` (~250, key, read, write, removal
of old images), `internal/loader/resolution_record.go` (~250, Phase 3).

**Modified files:** `internal/bytecode/image.go` (~60, constant index, `Validate`), `internal/bytecode/compiler/ctor_temps.go` (~20),
`internal/pkg/loader.go` (~10), `internal/pipeline/` (~50, buffers, manifest, key), `internal/runner/` (~200, one image per batch, stored images).

## Conflict Surface

1. **What is extended:** the compile cache, its key, and what `run` does before the entry function.
2. **What else lives there:** the ceiling of `[effects].max`, test bodies of the root module, `MOD010`, test-row and built-in name
   checks, all of which run **before** the cache lookup today and must stay true on an image hit; replayed match warnings; the source
   snapshot of policy runs; read-only caches in containers; `disasm`, which must keep compiling; hot reload in `serve-api`.
3. **How they are told apart:** Phase 2 runs all of these checks as today. In Phase 3 an image is stored only after they passed, and
   their inputs (sources, manifest, flags) are all in the key or the record.
4. **Must still work:** `examples/chess/cli.ail`; `examples/runnable/adt_option.ail` (no module line);
   `internal/testing/testdata/engine_parity/mixed.ail`; `examples/runnable/contracts/quantifier_verify.ail` with `--verify-contracts`;
   a module whose unused top-level value fails; a read-only cache directory.
5. **Deliberate changes:** `--no-mono` works on a warm cache. The manifest loses a field, so the cache version goes up once. Nothing
   else changes.

## Axiom Compliance

A1 determinism +1 (`--no-mono` stops depending on cache state). A7 machines first +1 (agents run many short programs). A9 cost
visibility +1 (`--debug-compile` reports image hits, misses and the reason). All others 0. For A4, grants are never stored and checks stay
at the call. Net +3, no −1, no hard violation.

## Testing Strategy

Tests count work: files read, modules parsed, Core programs decoded, functions compiled, bytes allocated. None compares wall time. The
counters are fields on the run's state, not globals.

| ID | Level | Given / When / Then |
|---|---|---|
| TST-STARTUP-01 | integration | Given `--batch` with four inputs, when run on the VM, then the image is compiled once |
| TST-STARTUP-02 | unit | Given a package with 50 modules that import each other, when loaded, then `ailang.toml` is parsed once |
| TST-STARTUP-03 | unit | Given a function with twice as many temporaries or constants, when compiled, then allocations grow at most 2.2 times, and the bytecode of the examples does not change |
| TST-STARTUP-04 | unit | Given each `pipeline.Config` field, when it can change the code, then changing it changes the key. A field without a mark fails the test |
| TST-STARTUP-05 | property | Given every image of the parity programs, when encoded and decoded, then it is equal, also with budgets, `Rand` modes and scopes |
| TST-STARTUP-06 | integration | Given a warm run, when nothing changed, then no function is lowered or compiled |
| TST-STARTUP-07 | integration | Given a warm image, when a source, a dependency two imports away, the lock, the manifest or the compiler build changes, then the new code runs |
| TST-STARTUP-08 | fuzz | Given a truncated or altered image, when loaded, then it is a miss or runs without a Go panic, and never reads past the input |
| TST-STARTUP-09 | integration | Given an image made with `--caps IO,FS`, when run with `--caps IO`, then `FS` is refused with the same text as without a cache |
| TST-STARTUP-10 | integration | Given a warm run of a program fully on the VM, then zero modules are parsed and zero Core programs decoded |
| TST-STARTUP-11 | integration | Given each import rule, when a file is added that would now be found first, then the image is a miss |
| TST-STARTUP-12 | gate | Given `make vm-parity`, when each program runs cold and then warm, then output, errors, warnings and exit code are the same |
| TST-STARTUP-13 | integration | Given 16 cold starts at once, under `-race`, then all are correct and the next start is a hit |
| TST-STARTUP-14 | gate | Given a warm hello world, then total allocation stays under a fixed limit |

**Regression gate.** A CI test runs hello world, the 5-import script and chess warm, and compares the counters and allocated bytes with
limits stored in the repository, 10% above the current values. The limits go down with each phase. CPU time against Python goes into
the monthly `make perf-sweep`, where it is reported on one machine class and does not block a merge.

## Success Criteria

- [ ] No repeated work, and no flag ignored on a warm cache: TST-STARTUP-01 to -04
- [ ] A stored image is exact, fresh and safe to read, and cannot widen authority: TST-STARTUP-05 to -09, -13
- [ ] Warm starts neither parse nor decode Core: TST-STARTUP-10 to -12
- [ ] Start-up cannot get worse unnoticed: TST-STARTUP-14
- [ ] `docs/docs/reference/env-vars.md` and `docs/docs/guides/bytecode-vm.md` describe the image cache

## Non-Goals

- A public bytecode file format, or `ailang build`. The image is private to one compiler build.
- Faster type checking. It is most of a cold start of `ailang_parse`, and needs its own work.

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A resolution rule is missing from the record, and old code runs | Phase 3 ships after TST-STARTUP-11 covers every rule. Phase 2 does not depend on it |
| Real packages keep an evaluator-only function, so they never take the fast path | The miss reason names the function. `ailang_parse` has 165 today |

## Verification Log

Measured 2026-12-24 on `443233918`, with a `make build` binary run by path. The phase table comes from `getrusage` and
`runtime.MemStats` at ten points. The numbers were not repeated on `13c0bf448`, where the VM's capability check moved to
`internal/builtins/invoke.go`.

| Claim | Check | Result |
|---|---|---|
| Times in the first table | 25 rounds, all arms in turn, `wait4` CPU time, own cache for each program, Python 3.14.5 | As shown |
| Default against `--evaluator`, and batch | 8 rounds, same binary: default, `--evaluator`, batch of 1 and 4 | 1006 and 575 ms. Batch on the VM: 1071 and 2381 ms. Batch of 4 with `--evaluator`: 603 ms, so (603 − 575) / 3 per file |
| Two builds evict each other | Same test: the first run after a change of binary (these runs are excluded above) | 4.4 to 4.6 s |
| Option A | Five small changes, same rounds; `go test` for `internal/bytecode/...` and `internal/pkg` | 1051 to 739 ms by phase, 1095 to 726 ms for the process. Tests pass, `disasm` identical |
| `--no-mono` is ignored on a warm cache | Ran a script, then again with `--no-mono --debug-compile` | 9 hits, 0 misses |
| Evaluator load with a costly value | `let table = fib(24)`, `--strict-bytecode`, 3 runs | 92 to 94 ms, against 0.1 ms with the call in `main` |
| A project cache can run other code | Replaced one module's artifacts and edited its stamp in a scratch project | The unchanged source ran the other program |
| Built-in indices are not checked by `Validate` | Read `validateInstruction` in `image.go`, and `vm.go:714-735` | Only the destination register. The VM checks the index |

## Related Documents

- [M-INCREMENTAL-TYPECHECK](../../implemented/v0_11_2/m-incremental-typecheck.md): built the module cache
- [Policy worker cache](../../implemented/v0_53_1/run-policy-worker-cache-dir.md): why restricted runs use a private cache
