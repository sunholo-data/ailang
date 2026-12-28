### Added
- **OpenAI `/v1/responses` tool-step routing & reasoning carry-over** (`M-AI-PACKAGE-BACKED-PROVIDERS` M4, #2996): `detectAPIType` now parses `gptGenerationRe` (`gen >= 5`), routing `gpt-5*`, `gpt-6*`, `gpt-N*`, `o1*`, `o3*`, and `codex` to `/v1/responses` across `Generate`, `Step`, and `StreamStep` with `store: false`, `include: ["reasoning.encrypted_content"]`, and opaque `ReasoningItems` carry-over on `ai.Message` / `ai.Response`. Ollama's `/v1` delegation explicitly pins `WithAPIType(APIChatCompletions)`.
- **Schema v2 package-backed `[[ai_provider]]` manifest fields** (`M-AI-PACKAGE-BACKED-PROVIDERS` M4): adds `AIProviderSchemaV2 = 2` (`AIProviderSchemaMax = 2`), `request_shape = "package"`, `allowed_paths`, `codec_package`, and `codec_module`, plus `configdriven.Provider.TransportTarget()` enforcing `allowed_paths` on `std/ai/transport`.

### Fixed
- **Disjoint `OutputTokens` / `ReasonTokens` on `pkg/ai/chatgpt`**: subtracts `reasoning_tokens` from `OutputTokens` (and `StreamUsage.OutputTokens`) to honor `pkg/ai/provider.go`'s disjoint token accounting contract, and carries `reasoning.encrypted_content` items across turns.
