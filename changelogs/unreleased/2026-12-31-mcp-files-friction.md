### Fixed — multiline strings in `ailang fmt`, interpolation in contract clauses, and CORS host-suffix origins (#1618)

- **`ailang fmt`**: Preserves as-written multi-line layout for plain and interpolated string literals whose original source bytes contain raw newlines (verified fail-closed by re-lexing), while keeping single-line `\n`-escaped literals canonical.
- **`ailang verify` / `ShowNormalizer`**: Normalizes `$builtin.show` calls inside contract clauses (`requires`/`ensures`) so `"${x}"` string/bool/int interpolations verify with Z3, and reports unencodable contract calls (`show` residue or `std/string.concat`) as clean `SKIPPED` diagnostics with actionable hints.
- **`originpolicy` (`--cors-origin`)**: Supports single-leading-label host-suffix patterns (`https://*.domain.tld[:port]`) across REST CORS and WebSocket checks (echoing the concrete request origin) and rejects malformed or overly broad wildcard origins at startup.
