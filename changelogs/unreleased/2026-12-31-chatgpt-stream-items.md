### Fixed

- The ChatGPT provider now reports a non-retryable protocol error when a completed stream item is missing, lacks a type, or has an invalid wire shape for a known type. It also reads SSE events with or without a space after `data:`, preserving tool calls and encrypted reasoning across turns.
