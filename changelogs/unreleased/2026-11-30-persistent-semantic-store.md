### Added

- `ailang run` can persist SharedMem and SharedIndex across processes using SQLite. The stores default to process-local memory.
- `std/ai.embed` returns typed embedding results using Ollama, direct OpenAI, or direct Gemini. Runtimes can opt into a persistent embedding cache with a TTL. Policy runs refuse the six new flags and skip inherited semantic-store configuration.
