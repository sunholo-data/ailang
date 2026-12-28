# Stream event loops cannot run under --strict-bytecode

- **Date**: 2026-12-23
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `strict-bytecode`, `stream_close`/`__stream_close`, `stream.disconnect`, `opaque`/`evaluator bridge` across `design_docs/`; checked `std/stream.ail`, `internal/bytecode/compiler/builtins.go`, `internal/builtins/stream.go`
- **Verified**: reproduced locally (`ailang check std/stream.ail --strict-bytecode` fails with BC001 on every exported stream function, including `disconnect` at `std/stream.ail:122`); reporter verified on v1.5.0 (7e86a51) and origin/dev d53e0d05c

m-vm-default.md (`design_docs/implemented/v1_6_0/m-vm-default.md`) ruled that "Stream, tar, zip and HTML can keep crossing; they are correct today and do little work per call." That reasoning holds only for leaf calls. `std/stream`'s exported lifecycle (`connect` → `onEvent` → `runEventLoop` → `disconnect`) is exactly the shape of an interactive program: the event-loop callback lives in user code, and because `StreamConn` cannot cross the VM/evaluator bridge (`internal/types/nominal.go` registers it as an opaque type from `std/stream`; the compiler refuses opaque ADTs — verified error: "ADT StreamConn cannot cross the VM/evaluator bridge") and the stream effect builtins are unwired (`internal/bytecode/compiler/builtins.go`, `compiledEffectBuiltin` returns "effectful builtin %q not yet wired (Phase 2E)"), every function holding a `StreamConn` is evaluator-only, up to `main`. Under `--strict-bytecode` the whole program falls off the VM; without the flag it silently does (the default-to-evaluator fallback hides this from users until Phase 3 flips the default).

This is not covered by an existing doc: `m-vm-default.md` made the opposite carve-out and no planned doc addresses the opaque-handle bridge or stream VM wiring. It is also not `duplicate-of m-vm-default.md` — that doc's Stream exemption is precisely what the report shows is too broad for event-loop-shaped code, so it needs a revision, not a reference.

Two acceptable remedies, so design-doc (row 3), and it changes the VM's public surface either way (row 4):

1. **Let opaque handle ADTs cross the VM/evaluator bridge** — `StreamConn`, `TerminalSession` (and audit siblings: any capability-gated handle). Broader: fixes tar/zip-style follow-ons in one ruling, but touches the bridge's invariant that opaque values never cross, which is a semantics decision.
2. **Wire the stream builtins** (`__stream_connect`, `__stream_send`, `__stream_send_binary`, `__stream_onEvent`, `__stream_runEventLoop`, `__stream_close`, `__stream_status` and the select variants) through `callEffectBuiltin` like `httpRequest`/`getEnv` in m-vm-default Phase 2. The handlers live in `internal/effects/stream.go`; the wiring path exists, but `onEvent`/`runEventLoop` carry user callbacks across the bridge, so the callback-crossing rule needs a ruling too (m-vm-default Phase 2 already handles callback recursion depth, so there is precedent).

Low urgency today: programs run correctly without `--strict-bytecode`; this only blocks Phase 3 (flipping the default to VM) for any stream-using program, and m-vm-default Phase 3 is the next planned step. Suggest folding this into the Phase 3 gate work rather than a separate doc.
