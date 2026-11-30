verify-gap-map — AILANG d0443e6f-dirty — 2026-11-30T18:37:45Z

Corpora
  ailang-examples  d0443e6fb9ac   53 files   252 results (uncommitted changes)
  stdlib           d0443e6fb9ac    3 files    77 results (uncommitted changes)

Status (157 contracted results; uncontracted exports listed separately)
  verified          132  (+2)
  counterexample     15
  inconclusive        2  (+1)
  unknown             3
  error               1
  skipped             2  (-1)
  skip_mp             2
  uncontracted      172  (+13)
  counterexamples confirmed by witness replay: 0 of 15

Skip reasons (normalised)
      1  Function "_" calls "_" whose signature uses an unencodable type "_"
      1  Function "_" uses an unencodable builtin: std/string.padLeft; Function "_" calls std/string.length, but another loaded module (std/list) als

Inconclusive reasons (normalised)
      3  solver timeout
      1  bounded unrolling exhausted at depth N: the solver's candidate model may depend on the unrolling frontier (popcount_N), so it is neither a p
      1  bounded unrolling exhausted at depth N: the solver's candidate model may depend on the unrolling frontier (sumTo_N), so it is neither a proo

Error reasons (normalised)
      1  ZN error (exit exit status N): (error "_")

Skips by root blocker (any = skips it appears in, sole = skips it alone blocks)
    any  sole
      1     0  Function "_" calls std/string.length, but another loaded module (std/list) also defines "_" and the verifier resolves callees by bare name
      1     1  callee signature uses an unencodable type: type variable
      1     0  unencodable builtin: std/string.padLeft

Skips blamed on a callee signature: callee
      1  firstOr

Skips blamed on a callee signature: type
      1  a

Verified results with caveats (kind)
     23  int_overflow
      2  int_overflow_undecided

Call-site requires (D1): 8 results reach a callee with a requires
                    all  unchecked
  verified            6          0
  inconclusive        1          1
  unknown             1          1
  (unchecked: reached only through a helper body, HOF lambda, recursion or contract)

Against /workspace/task-c6648b9f/.ailang/state/perf/m-first-class-bitwise-ops/verify-baseline/2026-11-30T182652Z.json (AILANG dev)
  results added 15, removed 0, changed 2
  skipped → inconclusive (source changed)          1
  uncontracted → verified (source changed)         1

banked /tmp/ailang-bitops-gap-final.rue6hT/2026-11-30T183824Z.json
