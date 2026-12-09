### Changed — Third-party benchmark docs: one explainer page per benchmark

- The Third-Party Benchmarks page is now a hub with a sidebar category: EsoLang-Bench, PyLang, Tessera and
  PLE-Bench each have their own page (`/docs/benchmarks/esolang-bench`, `/pylang`, `/tessera`; `/ple` unchanged),
  in the PLE-Bench page's visual style — a hero, a "what the benchmark asks" diagram, the results, the caveats.
- New diagrams (`docs/src/components/ThirdPartyBenchmarks/Explainers.jsx`): benchmark cards with each one's
  pipeline and headline, a side-by-side comparison matrix, an interactive tour of EsoLang-Bench's five esoteric
  languages, the PyLang-vs-AILANG language contrast, the standard-mode run pipeline, and Tessera's two-phase-commit
  system, its 8 blind tapes, and the four arms.
- New data-driven charts from `third_party.json`: EsoLang-Bench "same problems, three languages" (Python, the
  paper's best esoteric language, AILANG) for the paper's own models, and a first-try-vs-one-repair chart for
  EsoLang-Bench and PyLang.
- The Benchmarks & Evals sidebar groups the eval-harness guides under a collapsed "Running Evals" category.
