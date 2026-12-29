### Fixed — OpenAI Responses tool steps report malformed output items (2026-12-29)

`Step` and `StreamStep` could report success after silently dropping a tool call or
encrypted reasoning needed for the next turn. Both now return a non-retryable
protocol error when an output item lacks a type or a known item fails to decode.
Unrecognized item types remain compatible with future API extensions.

See [M-AI-PACKAGE-BACKED-PROVIDERS, M4](../../design_docs/planned/v1_7_0/m-ai-package-backed-providers.md).
