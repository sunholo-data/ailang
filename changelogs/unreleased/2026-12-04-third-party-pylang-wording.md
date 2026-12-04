### Fixed — Third-party page: PyLang's published gap is per model, not "33–45 points" for frontier models

- `docs/benchmarks/third-party` and the PyLang source note said frontier models trail Python by 33–45 points in PyLang. Only the paper's two Claude Sonnets do (−44.7 and −33.4); GPT-5.4 trails by 2.1, against an unusually low Python score (45.5%). The intro, the findings and `tools/thirdparty-bench/summarize.py` now give each model's gap, and the finding says the AILANG comparison is not like-for-like (different models).
