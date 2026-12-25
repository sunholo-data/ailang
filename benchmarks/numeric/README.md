# Numeric programs

Five programs people would want to write and would hesitate to write in AILANG, each with a plain Python version that
uses the same method and prints the same answer. They test whether compiling number code is worth it:
[M-NUMERIC-WORKLOADS](../../design_docs/planned/v1_7_0/m-numeric-workloads.md).

They are written the way the AILANG prompt teaches and are **frozen**: a benchmark whose program changes measures the
program, not the engine. Do not rewrite one to suit an engine.

    python3 benchmarks/numeric/run.py
