### Changed — `TC_MATCH_002` suggests the missing arms before `_` (M-EXPLICIT-STATE)

With two or more missing patterns, the suggestion now lists the explicit arms first, then
`<pattern> => unreachable("<why>")` for a case that cannot happen, and only then a final
`_ => ...`, noting that a catch-all also hides any constructor added later. It used to end with
"(or end with _ => ...)", pointing at the escape hatch. The message (`no arm matches: …`), which
`ailang check --fix` and the LSP quick fix parse, is unchanged, and so is the single-missing-arm
suggestion.
