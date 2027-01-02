### Fixed

- Interrupting an in-flight `std/ai.step` or streaming step now cancels the provider request and returns a non-retryable `Cancelled` error. The CLI allows up to two seconds for cleanup before exiting with the signal status (#231).
