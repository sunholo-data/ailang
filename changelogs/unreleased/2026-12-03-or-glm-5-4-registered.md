### Added — `or-glm-5-4` in the model registry (registered, not yet run)

GLM-5.4 (z.ai, released 2026-12-02; OpenRouter `z-ai/glm-5.4`, $1.40/$4.40 per 1M, 1M context, natively
multimodal) is registered as an opt-in row in `internal/modelreg/models.yml`. No inference call was made: the
default-thinking probe, smoke gate and anchored placement are pending, and the row is in no suite and no
CURATION.md band. Output headroom (65,536) follows `or-glm-5-3`, within every upstream's declared ceiling.

### Added — `oc-glm-5-4`: GLM-5.4 on the Ollama Cloud flat-rate route (registered, not yet run)

Same weights as `or-glm-5-4`, served through Ollama Cloud (`glm-5.4:cloud`) so GLM 5.4 can be measured without
metered OpenRouter spend. Pricing is imputed from the OpenRouter twin for caps and the cost ledger only.
