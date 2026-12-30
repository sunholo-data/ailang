### Fixed — a cut-off Ollama reply was returned as a complete answer (2026-12-29)

When a native Ollama reply (`/api/generate`, `/api/chat`) ended before its final `done` chunk, for example because the model runner died, the partial text came back as a finished answer with zero tokens. The call now fails with `ConnectionFailed`, which is retryable. Refs [#2215](https://github.com/sunholo-data/ailang/issues/2215)
