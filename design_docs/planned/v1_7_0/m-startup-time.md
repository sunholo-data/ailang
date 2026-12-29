# M-STARTUP-TIME: from `ailang run` to the program's first instruction

**Status**: Phase 1 done (for v1.6.2). Phase 2a built (2026-12-24). Package init from Phase 4 is done (v1.9.0). **Phases 2b, 3 and the rest
of 4 are parked** (decided before Phase 1 was measured; its results are now in this document). Their open objections are [below](#parked-phases-2b-3-and-4)
**Target**: v1.6.2 for Phase 1, v1.7.0 for Phase 2a. The parked phases have none. Next step: answer the four objections and update this plan, before any code
**Priority**: P1
**Estimated**: 12 to 20 agent-days. This is a guess, not a measurement
**Dependencies**: Phases 1 and 2a, and package init in Phase 4: none. Phase 2b: Phase 2a. Phase 3: Phase 2b, [M-VM-SINGLE-ENGINE](m-vm-single-engine.md) Phase 2 and [M-VM-FULL-COVERAGE](../../implemented/v1_6_2/m-vm-full-coverage.md)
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
  (medians). The difference is compiling 6070 functions to bytecode on every run. Its `main` then ran on the evaluator anyway: 165 functions
  were evaluator-only on that commit. On `18dcf63d3` only 3 are, and `main` is not one of them.
- **`--batch` compiles the image again for every input.** Each extra file costs 437 ms on the default engine and about 9 ms with
  `--evaluator`.

## Goals

**Primary goal:** a warm start costs no more CPU than a comparable Python program.

**Success metrics** (CPU median on the machine above; the gates in CI count work, not time):

| Program, warm | Today | After Phase 1 | After Phase 2 | After Phase 3 | After Phase 4 |
|---|---|---|---|---|---|
| hello world | 20 | **20** | 20 | 14 | 12 |
| 5 `std` imports | 37 | **33** | 32 | 15 | 13 |
| `ailang_parse` | 1095 | **726** | 550 | 40 | 38 |
| each extra `--batch` file, `ailang_parse` | 437 | 15 | 15 | 15 | 15 |

"Today" and the bold numbers are measured, the bold ones with a prototype. The others are estimates from the parts below.
Phase 2 in the table means 2a and 2b together. The 40 for `ailang_parse` also needs its last 3 evaluator-only functions on the VM.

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
| **D1 (decided 2026-12-24):** images do not live in the project's `.ailang/cache`. They go to the user's cache directory, and the module artifacts move there too | An image is executable code. See "Trust" | **human**, Mark | design, Phase 2a | high |
| **D2 (open):** ship precompiled `std` in the binary? Recommended: not yet, decide after Phase 3 | Needs a two-step release build, and helps only cold starts | **human** | Phase 4 | medium |

### Design Freeze

- [x] D1 is answered (2026-12-24): the user's cache directory
- [x] The design quorum has run twice (trigger 1). It blocked only on stored images and invalidation, so 2a was built alone and the rest is parked

## Solution Design

### Options

| | Option | Gain, warm `ailang_parse` | Evidence | Verdict |
|---|---|---|---|---|
| A | Remove the repeated work listed above | 1051 to 739 ms, 940 to 775 MB | **measured** with a prototype. `disasm` output was byte-identical for chess and `ailang_parse` | Phase 1 |
| B | Compile the image once per `--batch` | about 430 ms per extra file | per-file cost measured, result estimated | Phase 1 |
| C | Store the image, keep everything before it | the whole compile phase: 447 ms, or 197 after A | cost of the replacement measured | Phase 2b |
| D | Start from the image, without parsing or Core | nearly everything except process start | parts measured, sum estimated | Phase 3 |
| E | Skip the evaluator set-up alone | at most 5 ms, and 1 ms for small programs | measured bound | No. It comes with D |
| F | Compare file times instead of hashing sources | at most 3 ms | measured: hashing 145 files (2.6 MB) takes 3.1 ms, `stat` takes 0.14 ms | No. Not worth a stale result |
| G | Less work in Go package init | 2 to 3 ms per run | our packages take about half of the 4.2 to 6.3 ms of package init | Phase 4 |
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

### Phase 2a: move the module cache out of the project (built)

Built 2026-12-24. This section says what was built. "Changed" marks what differs from the reviewed plan.

It comes before any image is written. Otherwise Phase 2b would read Core from a project's `.ailang/cache`, which anybody can have
put there, and store the result as a trusted image.

**The place.** `config.CacheRoot` returns the cache root, for modules and prompts (`internal/config/cache_root.go`):

1. `AILANG_CACHE_DIR`, if set. A relative path is an error, because it would mean a different directory inside each project.
2. `$XDG_CACHE_HOME/ailang`, if that is an absolute path. The specification says to ignore a relative one.
3. `~/.cache/ailang`.
4. No home directory: no cache. The prompt cache no longer falls back to the working directory either.

`NewCacheStore` takes no argument, so no caller can point it at a project.

**The layout.** `compile/<format>/<key>/` holds the files of one module. An entry is written under a temporary name and then renamed, so
a reader sees all of it or none. If the entry exists, the writer drops its own copy. An entry that failed to load is moved away first.
There is no manifest and no lock.

**The key** (`internal/pipeline/cache_key_inputs.go`):

| In the key | Why |
|---|---|
| Source text, format version, compiler commit, and the fingerprint of a build with local changes | as before |
| `--release` | removes `std/debug` calls |
| Module id | the artifacts carry it, and many projects have a `main` |
| Path as the loader opened it, and as shown from the working directory | positions and `std/debug` texts are compiled in |
| What each import line resolved to | depends on `ailang.toml`, not on the text alone |
| For each module in the whole import closure: SHA-256 of its stored interface, and which numeric variants its exports have | everything that an importer reads. The variants are not in the interface |
| `[effects].max` of the module's own package | a narrower limit must be checked again |
| How the module's test bodies are treated: checked, looked at for test rows, or ignored | three different compiles |
| `--no-mono`, `DisableVarResolution` and the shim flags (Phase 1) | change the code or what is accepted |
| `AILANG_RECORDS_V2` | another record type in the type table. **Found by the guard test**, not by a review |
| `AILANG_NO_PRELUDE` | see below |
| Operating system and processor | one home directory can serve two machines |

`--debug-types` and `--track-instantiations` do not use the cache, because their purpose is the output of the compile.

*Changed:* the plan put the paths of dependencies in the key as well. No artifact of an importer holds them (tested), so they are left
out, and a moved dependency does not compile its importers again. *`AILANG_NO_PRELUDE`:* both reviewers asked for it. No compile of a
module reads it today: only `ailang debug` and the REPL do, and neither uses this cache. It is in the key so that the first compile that
reads it is right.

**The guard** (`cache_key_guard_test.go`, and `TestConfigFieldsAreInTheCacheKey` from Phase 1) lists every field of `pipeline.Config`, every field of the interface, every package a compile
uses, and every place in these packages that reads a variable, a file, the working directory or the platform. Each one is marked
"in the key" or has a reason. Something new without a mark fails the test. It reads the source text, so it does not see a read through a
function value of another package, or one inside a package marked as not part of the compile.

**Who may write.** Directories have mode 0700 and files 0600. Under an explicit `AILANG_CACHE_DIR` they have 0755 and 0644, so that a
container can fill it as root and run as another user. On Unix, `compile/` is opened once with `os.OpenRoot`, and owner and mode are read from that handle.
The owner must be the current user or root, and group and others must not have write access. The same holds for every
file that is read. All access goes through that handle, so links do not lead out of it. If the check fails, there is one
line with the path and the reason, and no cache for this run. Windows relies on the access rules of the user's profile.

| Case | Behaviour |
|---|---|
| Existing `.ailang/cache/compile` in projects | Never read, moved or deleted by a run. `ailang cache compile-clear --project` deletes it, and `compile-stats` names it |
| `AILANG_NO_CACHE=1`, `pipeline.Config.NoCache` | Nothing is read or written |
| Container images and CI | Set `AILANG_CACHE_DIR` to the same absolute path when building and running, and fill it as root or as the user who runs |
| Read-only cache | Hits work, without a warning. The first refused or failed write for want of permission or space gives one `CACHE_WRITE_FAILED` line, and the run stops writing (*changed:* it was one line for each module) |
| Corrupt or incomplete entry | One `CACHE_INVALID` line. The module is compiled and the entry replaced |
| Several users | Each has a directory. To share one, set `AILANG_CACHE_DIR` to a directory that root filled |
| `sudo` that keeps `HOME` | Root neither uses the user's directory nor creates one there |
| Restricted `run --policy` | Keeps its private directory for each run. If a compile cache lies inside `fs_sandbox` (a sandbox that is a home directory), every write to it is refused. *New* |

**Removing old entries.** *Changed:* entries unused for 14 days go, and above 512 MB the least recently used ones go until 384 MB are left. The plan
said 30 days and 1 GB, but a rebuilt compiler leaves a full set of entries each time. A hit updates the entry's time if it is
older than a day. A run that wrote something cleans when a day has passed or when 64 MB were written since the last time, by all runs
together. So a cache stays under about 576 MB, plus what running programs have written. An entry is renamed away and then
removed. A reader that loses one has a miss, and a run never removes what it used itself.

**Cost.** CPU median in ms, after Phase 1 without and with this change, alternating runs on one machine:

| | hello | 5 `std` | chess | `ailang_parse` |
|---|---|---|---|---|
| Warm | 16.6 / 16.8 | 27.3 / 27.9 | 41.5 / 42.2 | 598 / 623, in another round 648 / 642 |
| Empty cache | 28.8 / 30.6 | 77.3 / 80.1 | 145.2 / 148.1 | 4476 / 4676, in another round 4715 / 4777 |
| New project (or copy), one file edited | 29.1 / 20.9 | 76.9 / 37.0 | 144.5 / 53.9 | 4646 / 678 |

A warm start of a small program costs 0.2 to 0.7 ms more, for opening one directory per module through the checked handle. An empty
cache costs 1 to 6% more, for a directory and a rename per module. That happens once for each user and compiler, no longer once
for each project. A restricted `run --policy` without `AILANG_CACHE_DIR` starts with an empty cache every time, so it pays this on each run.
The ranges of all these pairs overlap.

### Phase 2b: the image as one more artifact (parked)

The pipeline runs as today, up to the point where the image would be compiled. The key is
`SHA-256(image format, module id of the entry, sorted (module id, module cache key) of all modules)`.

After Phase 2a, module keys cover the source text, the paths, the interfaces of all dependencies, the compiler build and `--release`.
The compile reads only the Core, the types and the type declarations of these modules (`CompileBytecodeFromResult`), so there are no
new rules for invalidation. If any module has no key, no image is read or written.

**An image is stored only if** every module in it was compiled in this process or read from the directory of Phase 2a in this process.
The function that stores an image takes the open cache root from that phase, and there is no other way to call it.

This also helps programs whose `main` is evaluator-only. They stop paying for a compile they do not use.

### Phase 3: start from the image (parked)

M-VM-SINGLE-ENGINE Phase 2 defines one immutable **loaded program**: image, interfaces and top-level values, in
`internal/runtime/program.go`. This plan uses that object. That plan already moves the effect context out of the evaluator. This one
needs three more things:

1. **Two parts.** A stored part that is plain data, and a computed part (the top-level values), which every start computes again,
   eagerly and in the same order. The stored part lists the slots and their order. A failing value that nobody reads must still stop
   the program (checked: it does today).
2. **It can be built without a `pipeline.Result`**, an AST or Core. The stored part therefore also holds what `runner.Run` takes from
   the result today: the entry module's exported types and aliases, package assets, all warnings, and whether any call carries a trace
   redaction mark.
3. **It says whether an evaluator is needed.** If the entry can reach an evaluator-only function, start-up takes the Phase 2b path. A
   half-loaded program that fetches Core later is not worth its complexity.

**Finding the image before parsing.** The key of Phase 2b needs the list of modules, and that list is known only after parsing. So a
second, small file leads to the image: the **index**, at `image/<format>/index/<name>`. Its name is the SHA-256 of what start-up knows
from the command line alone:

- the index format and the compiler build, as in the module key
- the working directory, and the entry path exactly as typed
- `--package-dir` and `--stdlib-path`
- every flag that TST-STARTUP-04 marks as "changes the code", and `--relax-modules` and `--strict`, which change what is accepted
- `AILANG_NO_PRELUDE`, the only variable that the type checker reads apart from `DEBUG_*`

The index holds these inputs again in full, the **resolution record**, the Phase 2b key of the image, and the texts of the notices that
start-up printed. Start-up then does this, and any failure means "miss":

1. Compute the name, open the file, check its size limit and hash.
2. Compare the full inputs with the stored ones. A collision of names, or a damaged file, stops here.
3. Replay the record: ask each question again, in order, and compare the answers.
4. Open the image by the stored key. Check that its header holds the same key, then check its hash and `Validate` it.
5. Print the stored notices, compute the top-level values and call the entry.

A miss takes the path of Phase 2b, which may still find the image. It then writes a new record.

**The resolution record** lists each question that resolution asked, with its answer:

| Question | Answer | Asked today by |
|---|---|---|
| Contents of a file | SHA-256, or "missing" | `ReadSourceFile`; `ailang.toml`, `ailang.lock`, `std/VERSION` |
| Does a path exist? | file, directory or "missing" | import candidates, upward search for `ailang.toml` and `.git`, `std` roots |
| Real path, names in a directory | the text | module identity, spelling of names on macOS |
| A variable or the path of the binary | SHA-256 of the value | `AILANG_STDLIB_PATH`, `AILANG_PACKAGE_ROOT`, home and data directories |
| Package check of the lock | "good", or the text of the warning | `ValidateContentHashesFrom`, which reads dependencies again |

*Why this is enough.* Resolution depends only on the inputs in the name and on these answers. If all of them are equal, it would ask the
same questions, get the same answers, and end with the same files and contents. *What makes it true* is that nothing asks past the
recorder. Today about ten files in `internal/loader`, `internal/pkg`, `internal/stdlibroot` and `internal/pipeline` call `os` directly.
They move to one `Resolver` interface, which reads the disk, records or replays. A lint rule forbids `os` file calls in these files, as
`forbidigo` already does for `os.Getenv`.

| Change | Noticed by |
|---|---|
| A source file is edited, also two imports away | its content hash |
| A new file would now be found first | the "missing" answer for its path |
| A file or directory is deleted, or a link points elsewhere | the content, exists or real path answer |
| `ailang.lock` or `ailang.toml` changes, or a new `ailang.toml` appears nearer | content hash, or the "missing" answer |
| A dependency's files change under the same lock | content hash for files that are used, package check for the others |
| A locked package is gone from the disk | exists. The miss path fetches it, as today |
| Another AILANG build, another flag or another directory | another name, so both stay cached |
| A new `std` root, or other contents in it | exists, variable or content answer |

**Two writers.** The image is written before the index, both by rename. Two starts with equal inputs write copies that are
equally valid. The last rename wins, also if a file changed between them. The loser's index is still a true record of what it read: the hash comes from the same bytes
that were parsed. The next start compares it with the disk, so an old index can cause a miss, never old code. An index whose image was
removed is a miss. A file that is edited while a start reads it behaves as today.

**Cost for `ailang_parse`.** Hashing 145 sources takes 3.1 ms, the package check 2 to 3 ms, the image 4.1 ms. A package import tries at
most 5 paths, so 145 modules ask fewer than 1000 different `stat` questions (an estimate), and one takes about 1 µs. Reading directory
names was not measured. Process start takes 12 ms. That is about
23 ms, and the 40 ms target leaves a margin.

**Notices.** Some warnings are printed directly today (`std` version, changed path dependency, relaxed `MOD010`), so a hit would lose
them. They go through the recorder too. They depend on the same answers, so the stored text is still right.

**Full path, always:** `--evaluator`, `--verify-contracts`, `--no-mono`, the shim flags, `--track-instantiations`, `--debug-types`,
`--debug-compile`, any `DEBUG_*` compiler variable, files without a `module` line, traces that the VM cannot record
(`internal/runner/trace_label_guard.go`), and `run --policy`, which type-checks the program and records a digest of its sources
(`internal/loader/snapshot.go`).

### Phase 4: the floor, and cold starts (parked)

**Package init.** `internal/effects` allocates 1.4 MB and `internal/builtins` 0.6 MB, in 122 `init` functions. For `effects`, each
`init` becomes a named function in a table by effect name. `effects.Call` is the only reader of the registry outside tests. It runs the
function for its effect once, on the first call. `builtins` gets the same, one function per `std` module, with a
small fixed table from built-in name to module. An image names its built-ins, so a start runs only the functions for those modules. A
type check or a listing runs all of them. The first step is a new `GODEBUG=inittrace=1` run. If a trial of `effects` alone saves less
than 1 ms, this part stops there.

**Cold starts (D2).** A release build runs in two steps: the first binary compiles `std` into the Phase 2a format, and the second embeds
these files as a read-only layer, asked after the user's cache. They match only for the `std` inside the binary, because paths are in the
key. They never match in a build with local changes, because its key holds a fingerprint of the binary. The 26 `std` modules used here
take 1.8 MB, or 0.15 MB with gzip. All of `std` would add under 1% to the 68 MB binary.

**Done from Phase 4 (2026-12-29).** The cost of `internal/effects` was not its registry. It was regular expressions in package
variables, seven of them in `process_confined.go`. All patterns that `cmd/ailang` links are now compiled on first use
(`strutil.LazyRegexp`; `TestNoRegexpIsCompiledAtStartUp` keeps it so). Allocation in package init went from 4.3 to 2.4 MB. CPU for hello
world went from 21.4 to 17.8 ms (median of 377 runs each, in turn; Python 21.3). `ailang_parse` still needs about 700 ms of CPU, 590 ms by
the clock, on `cb8332b97`. Loading its modules in parallel was considered and not built, because Phase 3 removes that work.

### Parked: Phases 2b, 3 and 4

They wait for a decision based on the [Phase 1 results](#phase-1-results), which were not known when they were parked. The
second quorum round left these objections open. None is answered yet, and each must be before
the phase starts:

1. **Phase 3, `AILANG_NO_PRELUDE`.** The setting is only in the name of the index. A miss there falls through to Phase 2b, whose key did
   not hold it. Phase 2a now puts it in the module key, and so in the image key. A reviewer must confirm that this closes the point.
2. **Phases 2b and 3, assets and other data of a run.** The stored part would hold package assets and what `runner.Run` takes from the
   compile result, but no key hashes the asset files. The Verification Log has no entry that lists what `runner.Run` and
   `cmd/ailang/run*.go` read.
3. **Phase 3, `--entry` and `--caps auto`.** Whether an evaluator is needed depends on the entry function, and `--caps auto` reads its effects. The
   name of the index has neither.
4. **Phase 2b, `FrameMode`.** Budgets, `Rand` mode and `Net` scope must be written and read back. Where they come from was not checked, so
   "no new rules for invalidation" is not proven.

### Correctness

- **Never old code.** Hashes of contents, never times. The compiler build is in the key, and an unknown build is not cached, as today
  (`currentCompilerIdentity`). The format version is separate from it.
- **Settings are not cached.** Capabilities, policy, flag budgets, `Net` and `FS` limits, the recursion limit, environment, seeds and
  arguments are applied to each new effect context. The VM checks capabilities at the call (`internal/builtins/invoke.go`), so an image
  cannot grant one. `--caps auto` reads the entry's effects from the stored interface, as it does from the module cache today. `@limit`
  budgets are part of the code and are in the image.
- **Flags that change the code are in the key.** Until Phase 1 `--no-mono` was not in the module key, so on a warm cache it changed
  nothing (checked). A test lists every field of `pipeline.Config`, and a new field must be marked "in the
  key" or "does not change the code".
- **Concurrent writers.** Write a temporary file in the same directory, then rename. Images and modules are named by key, so either
  writer's copy is valid. Phase 3 describes the index. Phase 1 made writing `manifest.json` a rename, and Phase 2a removed the file.
- **Corrupt files.** Length and SHA-256 are checked before decoding, with a size limit. A failure is a miss with one `CACHE_INVALID`
  line. `Validate` checks only the destination register of a built-in call today. Phase 2b makes it check, for every opcode, each
  register against the function's count, and each constant, function, type and built-in index against its table.
- **Two builds, one directory.** Entries are named by key, so two AILANG builds no longer evict each other.

### Trust

A hash shows that a file is complete, not who wrote it. That is an old limit of this cache
([M-COMPILE-CACHE-UNVERIFIED-ARTIFACTS](../../implemented/v0_35_2/m-compile-cache-unverified-artifacts.md), D-55). It matters because
the cache lies **inside the project**. In a test, `prog.ail` printed "source a". After its cache was replaced with files built from
another source, and the stamp was edited, the unchanged file printed "source b". So a cloned repository or an archive that contains
`.ailang/cache` can run code that its source does not show. It gets only the capabilities the user grants.

**D1** answers this: executable files live only in the user's cache directory, never in a project. Phase 2a closes the hole for modules,
and Phase 2b starts only after that, so no image is ever made from a project's files.

What stays open: a program that runs as the same user can write that directory. This includes an AILANG program with `FS` and no
`fs_sandbox`. Such a program can also change the user's shell files, so the cache does not lower the bar. Restricted `run --policy`
does not read this directory, and cannot write it. Also, whoever sets `AILANG_CACHE_DIR` chooses whom to trust.

## Phases

- [x] **Phase 1: stop repeated work.** Options A and B, `--no-mono` in the key, manifest written by rename. *Exit:* TST-STARTUP-01 to
  -04 and -24. See [Phase 1 results](#phase-1-results).
- [x] **Phase 2a: move the module cache.** One cache root, entries named by key, paths in the key, owner check, removal of
  old entries, `ailang cache` commands. *Exit:* TST-STARTUP-15 to -19.
- [ ] **Phase 2b: store the image (parked, 3 to 4 days, after 2a).** Codec, key, store, stronger `Validate`. *Exit:* TST-STARTUP-05 to -09, -20.
- [ ] **Phase 3: start from the image (parked, 4 to 7 days, after 2b and M-VM-SINGLE-ENGINE Phase 2).** `Resolver`, index, stored part of the
  loaded program. *Exit:* TST-STARTUP-10 to -13, -21 to -23.
- [ ] **Phase 4: the floor (parked, 1 to 3 days).** Registries on first use. Precompiled `std` only if D2 says yes. *Exit:* TST-STARTUP-14.

### Phase 1 results

Measured 2026-12-24 against `18dcf63d3`. CPU time, median, arms in turn, own cache for each arm, 6 to 9 rounds (batch of 20: 2). The
load average was about 18 on 16 cores. "Bad" exits are the expected "file not found" of `ailang_parse` without a document.

| Program, warm | Default, before | Default, after | `--evaluator`, before | `--evaluator`, after |
|---|---|---|---|---|
| hello world | 17.9 | 16.8 | 17.8 | 15.7 |
| 5 `std` imports | 31.8 | 27.6 | 29.2 | 26.9 |
| `examples/chess/cli.ail` | 44.7 | 40.4 | 39.9 | 37.5 |
| `ailang_parse` | 973.6 | 605.3 | 564.5 | 492.6 |
| `ailang_parse --batch`, 1 file | 969.0 | 610.2 | 566.3 | 487.1 |
| `ailang_parse --batch`, 20 files | 9257.2 | 699.7 | 702.6 | 615.5 |
| each further file | 436 | 4.7 | 7.2 | 6.8 |

The 5-import script is a new one, not that of the first table.

Beyond options A and B, a run now compiles only what its entry function reaches (`compiler.CompileReachable`). Bytecode names another
function only through `NestedProtos`, so following those from the entry finds everything the VM can call. The rest stay as stubs.
`disasm`, `check --strict-bytecode` and `test` still compile everything. In `ailang_parse` 805 of 4668 declarations are left out: its
`main` runs on the VM since M-VM-FULL-COVERAGE, and reaches the others.

**What is left:** the default engine needs about 110 ms more than `--evaluator` for `ailang_parse`: about 45 ms to lower and 45 ms to
compile, and the rest for memory. Lowering still covers the whole program. Phase 2b removes both. For small programs the
difference is 1 to 3 ms.

**One image, many items.** Nothing writes to an image after it is compiled: a test compares it before and after 11 kinds of run, in
parallel and under `-race`. What a run computes, top-level values included, belongs to its VM.

### Files to Modify/Create

**New files:** `internal/bytecode/image_codec.go` (~300, the format), `internal/pipeline/image_store.go`
(~200, key, read, write), `internal/loader/resolver.go` (~300, disk, record and replay, Phase 3), `internal/runner/image_index.go` (~200, Phase 3).

**Modified files:** `internal/bytecode/image.go` (~100, constant index, `Validate`), `internal/bytecode/compiler/ctor_temps.go` (~20),
`internal/pkg/loader.go` (~10), `internal/pipeline/` (~250, buffers, manifest, key, store layout), `internal/prompt/fresh.go` (~10),
`cmd/ailang/cache_compile.go` (~40), `internal/runner/` (~200, one image per batch, stored images), and for Phase 3 the resolution files
of `internal/loader`, `internal/pkg` and `internal/stdlibroot` (~250).

## Conflict Surface

1. **What is extended:** the compile cache, its key, and what `run` does before the entry function.
2. **What else lives there:** the ceiling of `[effects].max`, test bodies of the root module, `MOD010`, test-row and built-in name
   checks, all of which run **before** the cache lookup today and must stay true on an image hit; replayed match warnings; the source
   snapshot of policy runs; read-only caches in containers; the prompt cache under the same root; `AILANG_CACHE_DIR` as set by motoko tasks,
   policy workers and the documentation tools; `disasm`, which must keep compiling; hot reload in `serve-api`.
3. **How they are told apart:** Phases 2a and 2b run all of these checks as today. In Phase 3 an image is stored only after they passed, and
   their inputs (sources, manifest, flags) are all in the index name or the record.
4. **Must still work:** `examples/chess/cli.ail`; `examples/runnable/adt_option.ail` (no module line);
   `internal/testing/testdata/engine_parity/mixed.ail`; `examples/runnable/contracts/quantifier_verify.ail` with `--verify-contracts`;
   a module whose unused top-level value fails; a read-only cache directory.
5. **Deliberate changes:** `--no-mono` works on a warm cache. The manifest is gone. Functions inside a
   function are numbered per function (`main$lambda1`), so that the number does not depend on what else was compiled. The module cache
   moves, so each project is cold once, and a cache baked into a project is no longer used. A relative `AILANG_CACHE_DIR`
   becomes an error. `std/debug` positions follow the working directory on a warm cache too.

## Axiom Compliance

A1 determinism +1 (`--no-mono` stops depending on cache state). A7 machines first +1 (agents run many short programs). A9 cost
visibility +1 (`--debug-compile` reports image hits, misses and the reason). All others 0. For A4, grants are never stored and checks stay
at the call. Net +3, no −1, no hard violation.

## Testing Strategy

Tests count work: files read, modules parsed, Core programs decoded, functions compiled, bytes allocated. None compares wall time. The
counters are fields on the run's state (`cacheRuntime`, which already counts hits and misses, and the runner), not globals.

| ID | Level | Given / When / Then |
|---|---|---|
| TST-STARTUP-01 | integration | Given `--batch` with four inputs, when run on the VM, then the image is compiled once |
| TST-STARTUP-02 | unit | Given a package with 50 modules that import each other, when loaded, then `ailang.toml` is parsed once |
| TST-STARTUP-03 | unit | Given a function with twice as many temporaries or constants, when compiled, then the memory for the temporaries grows at most 3 times, constants are found through an index, and the bytecode does not change |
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
| TST-STARTUP-15 | integration | Given a project whose `.ailang/cache` holds other Core with a matching key and stamp, when run, then the source's own code runs. The same files in the trusted root do run, which proves that the files are valid |
| TST-STARTUP-16 | integration | Given two projects with the same module ids, when run in turn, then the second round has only hits, and each prints its own output and paths |
| TST-STARTUP-17 | integration | Given one file, when run from two working directories, then `std/debug` positions are the same as without a cache |
| TST-STARTUP-18 | unit | Given a cache directory that another user owns or others can write, a relative `AILANG_CACHE_DIR`, or no home, then nothing is read from or written to it, or to the working directory |
| TST-STARTUP-19 | integration | Given `AILANG_NO_CACHE=1`, then no cache file is opened. Given a filled read-only cache, then all hits and no warning |
| TST-STARTUP-20 | integration | Given the project of TST-STARTUP-15, when run twice, then the stored image holds the source's own code |
| TST-STARTUP-21 | integration | Given each row of the "Noticed by" table, when that change is made to a warm program, then the output equals a run with `AILANG_NO_CACHE=1` |
| TST-STARTUP-22 | unit | Given an index with the right name and other stored inputs, or one whose image is gone or has another key, then it is a miss |
| TST-STARTUP-23 | gate | Given a file in the resolution packages that calls `os` directly, then lint fails |
| TST-STARTUP-24 | integration | Given a program with 200 functions that `main` does not reach, when started, then as many functions are compiled as with one. For every export of every runnable example, the code reached is that of a full compile |

**Regression gate.** A CI test runs hello world, the 5-import script and chess warm, and compares the counters and allocated bytes with
limits stored in the repository, 10% above the current values. The limits go down with each phase. CPU time against Python goes into
the monthly `make perf-sweep`, where it is reported on one machine class and does not block a merge.

## Success Criteria

- [x] No repeated work, and no flag ignored on a warm cache: TST-STARTUP-01 to -04
- [x] No code from a project's cache runs, and projects do not disturb each other: TST-STARTUP-15 to -19
- [ ] A stored image is exact, fresh and safe to read, and cannot widen authority: TST-STARTUP-05 to -09, -13, -20
- [ ] Warm starts neither parse nor decode Core, and notice every change: TST-STARTUP-10 to -12, -21 to -23
- [ ] Start-up cannot get worse unnoticed: TST-STARTUP-14
- [ ] `docs/docs/reference/env-vars.md` and `docs/docs/guides/bytecode-vm.md` describe the new place of the cache and the image cache

## Non-Goals

- A public bytecode file format, or `ailang build`. The image is private to one compiler build.
- Faster type checking. It is most of a cold start of `ailang_parse`, and needs its own work.

## Risks & Mitigations

| Risk | Mitigation |
|---|---|
| A resolution question is not recorded, and old code runs | One `Resolver`, and lint against the others (TST-STARTUP-23). TST-STARTUP-11 and -21 cover every rule. Phase 2b does not depend on it |
| Removing old entries deletes one that a run is reading | A missing file is a miss at every step. Open files stay readable on Unix. On Windows the removal fails and is tried the next day |
| Real packages keep an evaluator-only function, so they never take the fast path | The miss reason names the function. `ailang_parse` has 3 today: `std/ai.callMediaResult`, `std/zip.scanFold` and `scanFoldStep`. M-VM-FULL-COVERAGE plans them |

## Verification Log

Measured 2026-12-24 on `443233918`, with a `make build` binary run by path. The phase table comes from `getrusage` and
`runtime.MemStats` at ten points. The numbers were not repeated on `13c0bf448`, where the VM's capability check moved to
`internal/builtins/invoke.go`. Rows marked (r2) were checked later the same day on `18dcf63d3`, for the second version of this document.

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
| Hashing 145 sources, `stat` of the same files, image size and load | A small Go program with the prototype codec, best of repeated runs | 3.05 ms, 0.14 ms, 2.6 MB in 4.05 ms |
| Package init and registry sizes | `GODEBUG=inittrace=1`, several runs, summed by package | 4.2 to 6.3 ms in total. `effects` 1.4 MB, `builtins` 0.6 MB |
| (r2) 3 evaluator-only functions left in `ailang_parse` | `ailang check --strict-bytecode docparse/main.ail` | Three `BC001` lines, all in `std` |
| (r2) Paths are missing from the module key | Read `ModuleCacheKey`. Then `disasm` of one absolute path from two working directories, shared and fresh cache | Second run: "sub/p.ail:7". Fresh cache: "p.ail:7" |
| (r2) One entry per module id | Two projects with module `main`, one `AILANG_CACHE_DIR`, run in turn four times | `main` missed each time, the other 3 modules hit |
| (r2) Unwritable project | Ran in a directory with mode 555 | One `CACHE_WRITE_FAILED` line, correct output, exit 0 |
| (r2) A read-only filled cache gives no warning | Read `cacheRuntime.dirty` and `TestCacheWarmHit_SkipsManifestSave` | `Save` runs only after a new compile |
| (r2) Existing resolver for prompts, and its last fallback | Read `cacheBaseDir` in `internal/prompt/fresh.go` | The order above, then `.ailang-cache` in the working directory |
| (r2) `AILANG_NO_CACHE` is read in one place | Read `newPipelineModuleCache` | Without a cache object there is no read or write |
| (r2) Checks before the module cache lookup | Read `compileOneModule` | Module path, test rows, built-in names |
| (r2) Direct `os` calls during resolution | `grep` for `Stat`, `ReadFile`, `ReadDir`, `EvalSymlinks`, `Getwd`, `Executable` in the four packages | Among others `snapshot.go`, `canonical_identity.go`, `stdlib_resolver.go`, `pkg/loader.go`, `manifest.go`, `lockfile.go`, `gitcache.go`, `checkpoint_store.go`, `stdlibroot/root.go`, `mod010.go` |
| (r2) At most 5 paths per package import | Read `ResolveImport` in `internal/pkg/loader.go` | 3 candidates, 5 with `module_prefix` |
| (r2) Cost of the package check | Go program calling `ValidateContentHashesFrom` 5 times, 8 locked packages | 11.6 ms with cold files, then 1.9 to 2.7 ms |
| (r2) Size of the cache | `du` after a check of `ailang_parse` with an empty cache | 64 MB |
| (r2) The image depends only on Core, types and type declarations | Read `CompileBytecodeFromResult` in `internal/runner/vm.go` | Modules in sorted order, no other field of the result |
| Eight cold starts at once | Started together on one empty cache, compared the outputs | All correct |
| A failing top-level value that nobody reads | `let boom = 1 / 0`, unused | `RT001`, exit 1 |
| (r2) `run --policy` freezes and digests the sources | Read `internal/loader/snapshot.go` | First read of each path is the only one, `SourceSnapshotDigest` |
| (r2) `iface_json` is not read | `grep` for the field in `internal` and `cmd` | One write, no read |
| (r2) The type checker reads one variable | `grep` for `config.` in the compiler packages | `NoPrelude` in `typechecker_core.go`. It is not in the module key. One small program gave the same result with and without it |
| (r2) 122 `init` functions | `grep` in `internal/effects` and `internal/builtins`, without tests | 122 |
| (r2) `effects.Registry` has one reader | `grep` outside tests | `effects.Call`. `RegisterOp` is the only writer |

Rows for Phase 2a as built, 2026-12-24, on `ed5fc7012` plus the change:

| Claim | Check | Result |
|---|---|---|
| The cost table | 25 rounds (`ailang_parse` 3), builds in turn, `wait4` CPU time, isolated home, load average 9 to 13 | As shown |
| 5-import script with `GOGC=off` | 60 runs of each, twice | 25.2 and 26.0 before, 25.9 and 26.7 after |
| Other code from a project does not run | `TestCompileCache_ProjectFilesNeverRun`, both engines, with the same files in the user's cache as control | Passes |
| A restricted program with its home as sandbox | Nine ways to write the cache: name, other case, link, rename of a directory above | All refused, the cache is unchanged |
| The tests notice faults | 21 planted faults through `go test -overlay` | All found. The guard reads the source on disk, so a new variable read is tested with a small package of its own |
| Not checked | Windows and Linux at run time, a real second user, real `sudo`, a container image | The rules for owners are tested as functions |

## Related Documents

- [M-INCREMENTAL-TYPECHECK](../../implemented/v0_11_2/m-incremental-typecheck.md): built the module cache
- [Policy worker cache](../../implemented/v0_53_1/run-policy-worker-cache-dir.md): why restricted runs use a private cache
