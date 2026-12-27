### Fixed — `ailang verify` proved false string lengths (2026-12-27)

A string literal containing a non-ASCII character or a backslash reached Z3 with the wrong length, so
`verify` reported VERIFIED for `length("éa") == 3` (the program returns 2) and for `length("a\\b") == 4`
(it returns 3). `substring` and `find` on such text were affected too. Literals are now sent as
SMT-LIB `\u{...}` escapes and agree with the runtime. A contract that only verified because of the wrong
length is now a violation. A function using a character above U+2FFFF, the largest Z3 represents, is
skipped with the reason.

Found while comparing verified results with the VM:
[M-VERIFY-RUNTIME-AGREEMENT](https://github.com/sunholo-data/ailang/blob/dev/design_docs/planned/v1_7_0/m-verify-runtime-agreement.md), milestone M1.
