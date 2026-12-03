### Added — `or-glm-5-4` in the model registry (registered, not yet run)

GLM-5.4 (z.ai, released 2026-12-02; OpenRouter `z-ai/glm-5.4`, $1.40/$4.40 per 1M, 1M context, natively
multimodal) is registered as an opt-in row in `internal/modelreg/models.yml`. No inference call was made: the
default-thinking probe, smoke gate and anchored placement are pending, and the row is in no suite and no
CURATION.md band. Output headroom (65,536) follows `or-glm-5-3`, within every upstream's declared ceiling.

### Added — `oc-glm-5-4`: GLM-5.4 on the Ollama Cloud flat-rate route (registered, not yet run)

Same weights as `or-glm-5-4`, served through Ollama Cloud (`glm-5.4:cloud`) so GLM 5.4 can be measured without
metered OpenRouter spend. Pricing is imputed from the OpenRouter twin for caps and the cost ledger only.

### Added — Kimi K3.1 Pro registered (`or-kimi-k3-1-pro`, `oc-kimi-k3-1-pro`); open-weight band seats

Moonshot's open-weight successor to Kimi K3 (2026-10-23) is registered on both routes, not yet run. It takes the
open-weight seat of the mid band in `benchmarks/CURATION.md` (replacing GLM 5.3); GLM 5.4 (`oc-glm-5-4`) joins the
flagship band. Both band seats use the Ollama Cloud flat-rate route.

### Changed — Open-weight band seats: Kimi K3.1 Pro flagship, GLM 5.4 mid

Measured on the rc.4 binary, Kimi K3.1 Pro (`oc-kimi-k3-1-pro`) scored 56/57 AILANG and 52/53 Python on the
v1.0.0 set and 2/3 AILANG on the frontier tier, level with the closed flagships, so it moves to the flagship band.
GLM 5.4 (`oc-glm-5-4`, frontier tier 1/3) takes the mid seat; its full-set run is pending Ollama Cloud quota.
