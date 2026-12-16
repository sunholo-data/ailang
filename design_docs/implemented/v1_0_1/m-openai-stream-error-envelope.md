# Surface provider errors in Chat Completions streams

**Status**: Implemented locally, pending integration  
**Target**: v1.0.1 (proposed)  
**Priority**: P1  
**Estimate**: Half a day including regression tests  
**Issue**: [#2663](https://github.com/sunholo-data/ailang/issues/2663)

## Problem

After a server sends HTTP 200, it can report a failed generation in a subsequent SSE data event. On dev at `689615226`, `ChatStepStreamChunk` has fields for choices and usage only alongside its identifying metadata. Go's JSON decoder ignores the error object. The parser reaches the end of the stream and returns a successful response. A caller can mistake a failed generation for an empty answer. Both OpenAI-compatible and OpenRouter streaming clients use this parser. [Shared parser](https://github.com/sunholo-data/ailang/blob/689615226/internal/ai/openai/streamstep.go#L217) · [OpenRouter caller](https://github.com/sunholo-data/ailang/blob/689615226/internal/ai/openrouter/streamstep.go#L164)

The reporter supplied fixtures for an OpenRouter overload and an omlx error with a message and type only. The existing refusal design identifies these error envelopes as a separate prerequisite. [Issue and patch](https://github.com/sunholo-data/ailang/issues/2663) · [Refusal and content-filter design](../../planned/v0_57_2/m-openai-step-refusal-content-filter.md)

## Proposed behavior

Decode the optional top-level error object in the shared parser. On the first such object, return a nil response and a typed AI error before delivering any choice or usage from that event. A consumer may already have seen earlier text deltas. The caller owns retry decisions because replay can repeat visible output.

Use a numeric HTTP error code in the envelope when available. For named codes, map rate limits, authentication failures and invalid requests to their HTTP equivalents and use the existing AI classifier. Include the provider's error message and machine-readable code in classification so a context-length code survives a terse message. Consult the type when the code is absent. Treat an unrecognized provider failure, including a generic server_error, as an internal provider failure with the existing server-error retry policy. Keep the provider's explanation available to the caller. A generic server_error alone cannot establish whether a retry will succeed.

## Implementation and verification

1. Extend the wire type and error handling in `internal/ai/openai/streamstep.go`. Use the reporter's fixtures, and reconcile the proposed status mappings with `ai.ClassifyHTTPError` in `internal/ai/errors.go`.
2. Add table-driven cases to `internal/ai/openai/streamstep_test.go`. Cover numeric 503, named rate-limit and context-length codes, the type-only omlx case, and an error after partial content. Assert error code, retryability, provider message, nil response and callback ordering.
3. Exercise an HTTP-200 error stream through the OpenRouter client. Run both provider package suites, including the existing successful Ollama fixture. Record the observable behavior change in the unreleased changelog.

## Acceptance

- [x] Both clients propagate a typed failure for the two reported envelopes, including an envelope with no choices.
- [x] A terminal error after partial content yields a failed step. Later events produce no callbacks.
- [x] A successful stream still returns its content, tool calls and usage.
- [x] `go test ./internal/ai/openai ./internal/ai/openrouter` passes.

The companion work in [#2123](https://github.com/sunholo-data/ailang/issues/2123) handles refusal deltas and content-filter finish reasons independently.
