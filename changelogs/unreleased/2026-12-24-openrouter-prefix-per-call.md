### Fixed — `openrouter:` works in a per-call model name

`--ai openrouter:z-ai/glm-5.3` worked, but the same name passed to `step`, its variants or an image call went to OpenRouter with the
prefix and was refused as an invalid model ID. The bound provider's `<provider>:` prefix is now removed there too.
`openrouter/auto` is a model's real name and stays as it is.
