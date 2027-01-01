### Fixed — Motoko warns about mismatched Ollama compaction models (2027-01-01)

A copied profile could point to an unavailable summarizer and fail only when
a long session needed compaction. Before launching an Ollama task, the executor
now warns if the checkout profile's `compaction_ai.json` pins a different
model from the agent. It names both models so operators can check availability.
Intentional overrides still work. See [#3012](https://github.com/sunholo-data/ailang/issues/3012).
