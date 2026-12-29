### Fixed — `substring` panic at the end of some non-ASCII strings (2026-12-29)

In v1.9.0, taking more than 64 characters through to the end of a repeatedly sliced string crashed with `index out of range` when the string contained multi-byte characters and its length was a multiple of 64. Such slices now return the expected text. [#3132](https://github.com/sunholo-data/ailang/issues/3132)
