### Fixed — `ailang verify` is deterministic when two record types share the same fields (2026-12-24)

- Fixed nondeterministic Z3 sort-mismatch errors when two loaded record types share the same field
  names (such as `PdfTextLayer` and `PopplerTextLayer`, #2933). Demand-closure literal seeding now
  iterates record aliases in sorted order and includes reachable callees' signatures and checked
  record alias types rather than overwriting field-set maps in Go map order.
- Preserved all registered record sorts sharing a field set during SMT encoding and disambiguated
  record literals and record match patterns using their checked node types and enclosing expected
  sorts (across `if`, `let`, `match`, constructor arguments, and helper returns).
