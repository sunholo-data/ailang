---
paths:
  - "internal/**"
  - "cmd/**"
---

# Architecture Rules

Loads whenever you touch `internal/` or `cmd/`. Full rationale and the
allow/deny table: [ARCHITECTURE.md](../../ARCHITECTURE.md#architecture-boundaries).

## Layers

`internal/` is organized into logical layers. Know which one you're touching:

- **core** (compiler/runtime): `internal/{parser,types,eval,core,elaborate,effects,builtins,lexer,ast,pipeline,runtime,link,iface}`
- **bridge**: `pkg/embed` — the public Go embedding surface (used by external callers and private `sunholo-data/ailang-ops`).
- **host**: `cmd/`, `internal/apiserver`, `serveapi` — composition roots.
- *(Fleet/cloud ops services — `server`, `coordinator`, `observatory`, `messaging` — live in private `sunholo-data/ailang-ops` since M-PLATFORM-SPLIT Phase 3.)*

## Never cross these import directions

1. A **core** package must NOT import a **host** package (or reintroduce `internal/ops`).

Run before committing any cross-cutting change (CI gate):

```bash
make check-boundaries
```

## AI provider vs executor

Picking the wrong one is a recurring mistake — they are not interchangeable.

| Package | Purpose | Use for |
|---------|---------|---------|
| `pkg/ai/` | Text generation via HTTP APIs | Research, docs, Q&A, single-shot calls |
| `pkg/executor/` | Agentic coding with file editing | Bug fixes, features, refactoring |
