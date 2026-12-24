### Fixed — an unsupported HTTP method gave an error no program could match (2026-12-24)

`httpRequest`, `httpRequestBytes`, `httpRequestWith` and `httpRequestBytesWith` in `std/net` returned
`Err(InvalidMethod(...))` for a method such as `OPTIONS`, but `NetError` has no such constructor. They
now return `Err(Transport("unsupported HTTP method: ..."))`, with the same message as before and still
without touching the network.

- **v1.6.0:** `httpRequest` and `httpRequestBytes` stopped the program with a "bridge" error, even
  when it handled every `Err`.
- **Earlier releases, `--evaluator`, and the two `...With` functions on v1.6.0:** a `match` that names every `NetError` constructor failed
  with "no arm matched" (`RT002`). An `Err(_)` arm worked.
