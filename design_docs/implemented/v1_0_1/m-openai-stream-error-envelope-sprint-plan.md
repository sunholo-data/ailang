# Sprint plan for provider errors in SSE streams

**Status**: Implementation complete  
**Scope**: [Approved design](m-openai-stream-error-envelope.md) · [Issue #2663](https://github.com/sunholo-data/ailang/issues/2663)  
**Estimate**: Half a day. The reporter's patch includes about 50 lines each of implementation and tests. Budget another 40 lines for callback ordering, client integration and the release note.

## M1 — Shared parser and fixtures (2 hours)

Start with the type-only omlx fixture and the OpenRouter numeric error. Demonstrate their current successful return, then introduce the envelope check ahead of choices and usage. Test typed errors, retryability and message retention for both fixtures and for named request, rate-limit and authentication errors. Use the existing HTTP classifier. Verify that partial content emitted before the failure is delivered once, with a nil final response and no subsequent callbacks.

## M2 — Client propagation and release note (1–2 hours)

After M1, exercise HTTP-200 failures through the public StreamStep client paths using local HTTP fixtures. Verify the success fixtures, tool calls and usage. Run both provider suites and repository formatting checks. Write the unreleased changelog entry and report test results against the acceptance criteria.

Both milestones apply to the existing Go provider adapter. It already parses the transport for both clients and classifies HTTP failures, so neither milestone needs a registry package.

## Verification

- [x] Both clients returned successful responses on the failing fixtures before the parser change.
- [x] Both provider suites pass after the change, including the success controls. The failure cases verify error messages, retryability and callback order.
- [x] Repository formatting passes, and the unreleased changelog records the behavior.
