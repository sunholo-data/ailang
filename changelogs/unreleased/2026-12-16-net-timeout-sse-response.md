### Added — Per-request HTTP timeout (`std/net`) and SSE response head + ungated POST stream (`std/stream`) (#2650, #2651)

- **`std/net.httpRequestWith` and `std/net.httpRequestBytesWith`**: Additive twins of `httpRequest`/`httpRequestBytes` accepting `{timeoutMs: int}` to bound individual requests in milliseconds, clamped to the process-wide `--net-timeout` ceiling. Non-positive `timeoutMs` returns `Err(Transport(...))`.
- **`std/stream.sseResponse` and `StreamResponse`**: Accessor returning `Result[{status: int, headers: List[StreamHeader]}, StreamErrorKind]` for any live HTTP-backed stream (`sseConnect`, `ssePost`, `ndjsonPost`, `httpStreamPost`), charging no Stream budget unit. Returns `Err(ProtocolError(...))` for WebSocket or closed/unknown handles.
- **`std/stream.httpStreamPost`**: Ungated streaming HTTP POST (default `Accept: text/event-stream, application/json`) that returns `Ok(StreamConn)` for any completed HTTP response so callers can inspect 4xx/5xx status codes and headers structurally via `sseResponse` and consume SSE or line-delimited JSON bodies through the standard event loop.

