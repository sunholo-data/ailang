### Changed — eval self-repair fires on any compiler/runtime error

- Standard-mode self-repair used to run only when the error text matched one of ~11 regex rules in `internal/eval_harness/errors.go`, so precise diagnostics ("undefined variable: length … add the matching import", "`++` is for lists only") never reached the model. A failed attempt whose compiler or runtime reported an error now gets one repair turn quoting that message verbatim (`err_code: TOOLCHAIN_ERROR`; long messages keep head and tail, 4,000 bytes). Applies to both languages. A program that ran cleanly but printed the wrong output is still not repaired. Rule-matched errors keep their specific hints. Recorded in `benchmarks/events.yml`; pass rates after this are not comparable with earlier rows.

### Fixed — seven benchmark task prompts were not self-contained

- All six `contract_*` benchmarks told the model to match "the contract signatures above", but `contract_spec` only reaches the prompt in agent mode, so standard-mode models could not tell which functions return a proof boolean. Each `task_prompt` now lists its functions and return types. `typed_refusal` said "print exactly these 4 lines, formatted as shown" next to annotated lines, but expected bare `Some(6)`; it now shows the exact output. Recorded in `benchmarks/events.yml`.
