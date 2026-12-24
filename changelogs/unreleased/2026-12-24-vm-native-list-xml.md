### Added — list, XML, HTML and header functions run on the default engine (2026-12-24)

These functions made a program, or part of it, move to the slower evaluator. They now run on the
bytecode VM: `takeMap` and `takeFlatMap` in `std/list`; `mapChildren`, `flatMapChildren`,
`foldChildren`, `foldChildrenStep`, `getAttrMap` and `parseFoldStep` in `std/xml`; `parse` and
`parseFragment` in `std/html`; and the header look-ups `_get_header` and `_has_header`. No pure
built-in is missing from the VM any more
([M-VM-FULL-COVERAGE](../../design_docs/planned/v1_7_0/m-vm-full-coverage.md), package C).

### Changed — error text of `_get_header` and `_has_header` (2026-12-24)

For a first argument that is not a record, the text no longer names a Go type:
`_has_header: the first argument must be a record of headers`.
