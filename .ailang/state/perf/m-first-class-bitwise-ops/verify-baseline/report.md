verify-gap-map — AILANG dev — 2026-11-30T18:26:01Z

Corpora
  ailang-examples  17ff1d521f56   52 files   237 results (uncommitted changes)
  stdlib           17ff1d521f56    3 files    77 results (uncommitted changes)

Status (155 contracted results; uncontracted exports listed separately)
  verified          130
  counterexample     15
  inconclusive        1
  unknown             3
  error               1
  skipped             3
  skip_mp             2
  uncontracted      159
  counterexamples confirmed by witness replay: 0 of 15

Skip reasons (normalised)
      1  Function "_" calls "_" whose signature uses an unencodable type "_"
      1  Function "_" uses an unencodable builtin: bitwiseXor_Int
      1  Function "_" uses an unencodable builtin: std/string.padLeft; Function "_" calls std/string.length, but another loaded module (std/list) als

Inconclusive reasons (normalised)
      3  solver timeout
      1  bounded unrolling exhausted at depth N: the solver's candidate model may depend on the unrolling frontier (sumTo_N), so it is neither a proo

Error reasons (normalised)
      1  ZN error (exit exit status N): (error "_")

Skips by root blocker (any = skips it appears in, sole = skips it alone blocks)
    any  sole
      1     0  Function "_" calls std/string.length, but another loaded module (std/list) also defines "_" and the verifier resolves callees by bare name
      1     1  callee signature uses an unencodable type: type variable
      1     1  unencodable builtin: bitwiseXor_Int
      1     0  unencodable builtin: std/string.padLeft

Skips blamed on a callee signature: callee
      1  firstOr

Skips blamed on a callee signature: type
      1  a

Verified results with caveats (kind)
     23  int_overflow
      2  int_overflow_undecided

Call-site requires (D1): 7 results reach a callee with a requires
                    all  unchecked
  verified            6          0
  unknown             1          1
  (unchecked: reached only through a helper body, HOF lambda, recursion or contract)

No previous snapshot: this run is the baseline.

banked /workspace/task-c6648b9f/.ailang/state/perf/m-first-class-bitwise-ops/verify-baseline/2026-11-30T182652Z.json
