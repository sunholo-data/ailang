### Fixed — provider failures during streaming

OpenAI-compatible and OpenRouter streaming steps now return a typed AI error when a provider sends an error event after HTTP 200. The error carries the provider message and code. Callers that received partial text before the failure can handle it explicitly. [#2663](https://github.com/sunholo-data/ailang/issues/2663)
