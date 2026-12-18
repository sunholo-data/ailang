### Wave 5 Bugfixes & Runtime Performance (v1.1.0)

- **O(1) amortized persistent list cons (`#2029`)**: Added backward-growing prepend buffers (`listPrependBuf`) with atomic CAS slot ownership to `eval.ListValue.Cons` and `bytecode.ListObj.Cons`, fixing quadratic `foldl` consing (50k conses in ~50 ms vs multi-second quadratic blowup).
- **O(log n) persistent ordered map (`std/map.insert` / `remove`)**: Backed `eval.MapValue` and `bytecode.MapObj` by a persistent AVL tree (`internal/pcoll`), cutting 20k `std/map.insert` folds from ~5 s to ~70 ms with ~149× lower allocations.
- **VM builtin function values (`#2311`)**: Bytecode compiler now lazily synthesizes wrapper prototypes for `$builtin.*` global references, allowing stdlib builtins (e.g., `map(intToFloat, xs)`) to run under `--bytecode --strict-bytecode`.
- **VM wide record-update register pressure (`BC001`)**: Lowered statically-typed record updates via `OpUpdateRecord` (O(updated fields) registers instead of O(total fields)) and added deterministic dead-local register reclamation in `internal/bytecode/compiler/liveness.go`, resolving 256-register overflows on 38-field record updates with 100+ `let`s.

### Verification, Stdlib & CI Stability
- **`ailang verify --mutants` fail-loud test inputs**: Upfront readability and parseability validation of manifest `tests` entries plus structural separation of input errors from real test failures (`M-VERIFY-MUTANTS-UNREADABLE-TEST-INPUTS`).
- **`ailang verify` SMT-LIB reserved field mangling**: Mangle SMT-LIB 2.6 / Z3 reserved record field names (such as `lambda`, `let`, `forall`, `exists`) to `$fld_<name>` in datatype declarations, record accessors, record updates, and newtype accessors.
- **`std/fs.readFile` UTF-8 consistency**: Normalized invalid UTF-8 bytes in `readFile` / `readFileResult` to `U+FFFD` (`strings.ToValidUTF8`) so `contains(s, "\u{fffd}")`, `chars`/`charCode`, and `toUpper` agree on one consistent string representation; callers needing raw bytes use `readFileRaw`.
- **CI stability (`D-FLEET-57`)**: Redesigned `TestClockSleep_RealDelay` to use a min-of-10 ratio upper bound + hang guard (`M-Clock-Sleep-Timing-Arm-Flaky-On-Runners`) and bumped CI/release `go test` timeouts for `internal/pipeline` headroom.
