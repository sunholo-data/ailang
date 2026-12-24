### Fixed — Anthropic's "prompt is too long" is reported as `ContextLength`

A 400 with that message, or with OpenAI's "exceeds the context window", came back as `ProtocolError`, so a program that
shortens its conversation on `ContextLength` never did so on Claude models. (#2963)
