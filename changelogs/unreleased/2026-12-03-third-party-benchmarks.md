### Added — Third-party benchmarks page: AILANG on EsoLang-Bench and PyLang

A new docs page, Benchmarks → Third-Party Benchmarks, runs two published benchmarks for programming in an
unfamiliar language in AILANG and in Python: EsoLang-Bench (80 problems, MIT) and PyLang's 251 Codeforces
problems (CC BY-NC 4.0, evaluation only, kept out of the repository and out of training data). Six models,
4,292 runs. The paper's own models solve 95% of EsoLang-Bench in AILANG on the first try, against at most
5% in the esoteric languages. A probe with no teaching prompt shows AILANG is almost absent from the models'
training data. The page carries the authors' published tables, a gap-to-Python chart per benchmark, the
documentation size each language got, and full references. Converter, reference-solution check, probe and
summariser: `tools/thirdparty-bench/`.
