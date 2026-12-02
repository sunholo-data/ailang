### Fixed — `for` / `while` loops get one no-loops diagnostic (PAR022), not a PAR020 cascade (2026-12-02)

AILANG has no loops, but `for`, `while`, `loop` and `do` are ordinary identifiers, so
`for x in xs { println(x) }` was read as the name `for` followed by stray tokens:
`PAR020 missing ';' between block statements (found 'x' …)`, then `PAR_NO_PREFIX_PARSE` on
`in` and on the closing brace. None of the three said the construct does not exist.

The parser now recognises loop-shaped statements and expressions and reports exactly one
`PAR022 … AILANG has no loops (found 'for' starting one)`, with `forEachE` / `map` / `foldl` /
`range` / recursive-func replacements and a link to
https://ailang.sunholo.com/docs/reference/no-loops. The rest of the loop (header and balanced
`{ … }` body, or a Python-style header line) is skipped, so nothing cascades. Shapes covered:
`for x in xs {`, `for (x in xs) {`, `for (const x of xs) {`, `while cond {`, `while !done {`,
`while true {` (any expression position, top level included), and in statement position
`while (cond) {`, `loop {` and `do { … } while (c)`. Detection is shape-based and same-line
only, so the words still work as variable, parameter, function and record-field names
(`let for = 1`, `while(n)`, `match loop {`, `r.while`). PAR022 is registered in
`internal/errors/codes.go`; the case is a footgun fixture and an `examples/expected_fail/`
example pinned by `TestExpectedFail_ForLoop`.

### Changed — the PAR020 hint leads with newline separation

PAR020 (two block statements on one line with no separator) now says
`missing separator … where a newline, ';' or '}' was expected`, and its first suggestion is one
statement per line, the canonical form `ailang fmt` writes and `ailang prompt` teaches. The
one-line `;` form is offered second.
