verify-gap-map — AILANG 6fcac5ec — 2026-11-30T19:13:34Z

Corpora
  ailang-examples  b12507e903b9   53 files   248 results
  stdlib           b12507e903b9    3 files    77 results

Status (157 contracted results; uncontracted exports listed separately)
  verified          134  (+2)
  counterexample     15
  inconclusive        2  (+1)
  unknown             1
  error               1
  skipped             2  (-1)
  skip_mp             2
  uncontracted      168  (+13)
  counterexamples confirmed by witness replay: 0 of 15

Skip reasons (normalised)
      1  Function "_" calls "_" whose signature uses an unencodable type "_"
      1  Function "_" uses an unencodable builtin: std/string.padLeft; Function "_" calls std/string.length, but another loaded module (std/list) als

Inconclusive reasons (normalised)
      1  bounded unrolling exhausted at depth N: the solver's candidate model may depend on the unrolling frontier (popcount_N), so it is neither a p
      1  bounded unrolling exhausted at depth N: the solver's candidate model may depend on the unrolling frontier (sumTo_N), so it is neither a proo
      1  solver timeout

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

Against /tmp/ailang-bitops-corpus-control.abp4QG/base/2026-11-30T191334Z.json (AILANG 17ff1d52)
  results added 15, removed 0, changed 2
  skipped → inconclusive (source changed)          1
  uncontracted → verified (source changed)         1

banked /tmp/ailang-bitops-corpus-control.abp4QG/head/2026-11-30T191424Z.json
