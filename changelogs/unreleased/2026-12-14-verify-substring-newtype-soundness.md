### Fixed — `substring` with a negative end no longer panics (#2745)

`substring(s, a, b)` with `b < 0` panicked with `slice bounds out of range [:-1]` in both
the evaluator (`internal/builtins/string.go`) and the VM (`internal/vm/builtins_string.go`),
on the ASCII and the Unicode path. Meanwhile `ailang verify` proved such a call returns `""`,
so a VERIFIED function could crash the process. It also made `verify` exit 2 with a Go stack
trace when it replayed such a witness, and made `ailang test` abort the whole run. A negative
end is now clamped to 0, so the call returns `""`, as the builtin's "indices are clamped"
contract and the verifier's model both say.

### Fixed — `verify` no longer proves `substring` contracts the runtime breaks (#2741)

The verifier encoded `substring(s, a, b)` as SMT-LIB `(str.substr s a (- b a))`, which
returns `""` for a negative start. The runtime clamps the start to 0 instead, so
`substring("abc", -1, 1)` is `"a"`. That divergence let `verify` report VERIFIED for
`ensures { result == "" }` on a function that returns `"a"`. The encoding now clamps the
start the same way. A literal start (`substring(s, 0, n)`, the common case) is folded rather
than clamped, because the clamp's case split made a `find`/`substring` proof in ailang-parse
time out. Across the 296 downstream files `make verify-gap-map` measures, no verdict was
lost: one function went from skipped to verified, and one non-proof went from inconclusive
to skipped. A test asks Z3 to prove that the encoded term equals the runtime's full
clamp (start, end, both out of range) for every string and index pair, with the old
encoding as the control that must fail.

### Fixed — `verify` handles field access on a newtype record (#2743)

`b.quote` on `type Box = Box({ quote: string })` type-checks as a field read through the
constructor, but the verifier applied the record's field accessor to the `Box` sort and Z3
rejected the program with a sort mismatch. The function was reported as `error`, so nothing
was proved. This blocked contracts on smart constructors whose constructor is not exported.
For each single-constructor ADT that wraps a record, the encoder now also declares each field
accessor on the newtype itself, `(define-fun quote (($ail_newtype Box)) String (quote (Box_0
$ail_newtype)))`, and Z3 picks the right one by argument sort. `Box` stays its own sort:
nothing equates it with the record. Works across modules; true contracts verify and false
ones are refuted.
