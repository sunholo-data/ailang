### Added — `pi-cloud-glm-5-3-flash`: weak-band GLM 5.3 Flash agent route on Ollama Cloud

GLM 5.3 Flash is registered on the `pi` harness over Ollama Cloud (flat rate), matching `pi-cloud-deepseek-v4-1-flash`
so the two open-weight weak seats run on one harness and route in v1.0.0 agent mode. The existing `pi-or-glm-5-3-flash`
row bills OpenRouter. Agent smoke is pending.

### Fixed — pi's config now carries an output cap for `glm-5.3-flash:cloud`

`tools/pi-extensions/models.mission.json` had no entry for the Ollama Cloud GLM 5.3 Flash tag, and the installed copy
had one with no `maxTokens`, so pi fell back to 16,384 output tokens for an always-thinking model. The entry now
declares 65,536 like the registry; pi-ai still clamps the wire to 32,000.
