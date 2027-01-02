### Changed — the rig's scheduled evals run Qwen4 35B-A3B

- The nightly regression check, the language sweep and the OS rotation use the `*-qwen4-35b-a3b*` rows instead of Qwen 3.8
  27B. Ollama on the rig went from 0.40.19 to 0.40.25 the same day, so local results must not be pooled across 2026-12-29.
- `ailang-eval`'s local harness KPI preset is now `local-qwen4`.
- The job scripts pass this repository's `models.yml` to `eval-suite`, so a newly registered model works before the next
  release.
