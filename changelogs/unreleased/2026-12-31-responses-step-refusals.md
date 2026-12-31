### Fixed

- OpenAI and ChatGPT Responses tool steps now return a non-retryable `ContentFilter` error when a refusal appears only in the final stream event or an incomplete response reports `content_filter`. Previously these could look like successful empty replies.
