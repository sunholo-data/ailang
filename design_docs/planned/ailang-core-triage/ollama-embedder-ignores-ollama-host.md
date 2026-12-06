# Ollama embedder ignores OLLAMA_HOST while the registry says it wins, and NewOllamaEmbedder Setenvs OLLAMA_HOST process-wide

- **Date**: 2026-12-06
- **Class**: bug
- **Recommend**: design-doc
- **Searched**: `OLLAMA_HOST`, `ollama.host`, `embedder`, `embed-provider`, `embed_provider` across `design_docs/`; read `internal/config/ollama.go`, `internal/messaging/embedder.go`, `internal/messaging/embedder_runtime.go`, `internal/ai/ollama/client.go`, `internal/runner/handlers_embed.go`
- **Estimate**: —

## Why

Both claims verified in the tree, and the report's two unverified follow-ups are answerable from source:

1. **OLLAMA_HOST is never consulted for embeddings.** `mergeEmbedConfig` (`internal/messaging/embedder.go`) fills `cfg.Ollama.Endpoint` from the config file, then `AILANG_OLLAMA_ENDPOINT` — never `OLLAMA_HOST`. `DefaultEmbedConfig` ships a **non-empty** endpoint (`http://localhost:11434`), so even with no config file the endpoint is set, and `newOllamaEmbedder` prefers `cfg.Endpoint` over `wire.HostFromEnvironment()`. This contradicts the registry text at `internal/config/ollama.go` (`ollamaVars`, the `EnvOllamaHost` entry: "Ollama server every client in the process talks to; set, it wins even over an explicit endpoint option"). The chat path honours that contract (`ollama.NewClient` in `internal/ai/ollama/client.go` reads `config.OllamaHost()` and lets it override even `WithEndpoint` unless `WithFrozenEndpoint`); the embedder is the outlier.

2. **The `os.Setenv` side effect is real and not on the `ailang run` path.** `NewOllamaEmbedder` (`internal/messaging/embedder.go`) does `os.Setenv(EnvOllamaHost, cfg.Endpoint)` and clears `cfg.Endpoint` — the exact pattern M-V1-SIMPLIFY-S4 removed from `internal/ai/ollama/client.go` (sprint plan: "`ollama.NewClient`'s `os.Setenv(\"OLLAMA_HOST\")` side effect → explicit plumbing"), knowingly preserved here ("Preserve the environment behavior of the messaging and brain constructor"). But `ailang run`'s `ConfigureEmbedder` → `NewRuntimeEmbedder` → `newEmbedderFromConfig(cfg, runtime=true)` → `newOllamaEmbedder` **skips** the Setenv; `NewOllamaEmbedder` (and thus the Setenv) is used by `cmd/ailang/messages_send.go` (`messages_send.go:~225`), `cmd/ailang/cache.go`, `internal/messaging/search_neural.go`, and `internal/coordinator/daemon_tasks_exec_run.go` — the messages/brain/daemon paths.

3. **Order-dependent routing is real, from source.** `ollama.NewClient` resolves OLLAMA_HOST at construction; a chat client built via `factory.New` (`cmd/ailang/ai_handlers.go`) *after* `NewOllamaEmbedder` in the same process reads the embedder's endpoint back out of OLLAMA_HOST. Worse than the report suspected: since `DefaultEmbedConfig.Endpoint` is always non-empty, the Setenv fires **unconditionally**, so `ailang messages send` with an envelope clobbers an operator's OLLAMA_HOST for the rest of the process regardless of config. One concept ("which ollama server does this process talk to") has two settings with opposite precedence depending on which constructor ran first.

## Why design-doc, not direct-fix

More than one acceptable resolution, and the choice changes documented semantics:

- **(a)** Make OLLAMA_HOST rule the embedder too (the report's suggestion: one resolution function for both clients, no `os.Setenv`) — but this deletes the ability to point embeddings at a different host than chat, which the non-empty default endpoint and the separate `embeddings.ollama.endpoint` config section exist to support.
- **(b)** Keep endpoint precedence for the embedder, rewrite the `EnvOllamaHost` registry text to scope it to the chat client, and remove the Setenv — smaller, but leaves two resolution rules for one concept.
- **(c)** Full precedence unification (flag > `AILANG_OLLAMA_ENDPOINT` > `OLLAMA_HOST` > file > default) shared by both constructors — matches the S4 "precedence written once in doc.go" intent but is the largest change.

Any of these is a precedence/semantics decision someone could disagree with (rubric row 3; also rows 4–6: semantics, multiple files, well over 2 lines). The design doc must also decide the migration story: operators whose config file endpoint currently wins over OLLAMA_HOST will silently change routing under (a) or (c), and the ple-harness stub-server measurement path (chat hits the stub, embeds don't) is the regression test to keep.

No existing design doc rules on the embedder's OLLAMA_HOST precedence; M-V1-SIMPLIFY-S4 ruled on the Setenv pattern for `internal/ai/ollama` only. Terms searched: `OLLAMA_HOST`, `ollama.host`, `embedder`, `embed-provider`, `embed_provider` — closest hits (`m-ollama-embed-result-ai-effect.md`, `m-v1-public-surface-hygiene.md`, `m-v1-simplification-s4-sprint-plan.md`) cover the embed effect and the chat client, not this conflict.
