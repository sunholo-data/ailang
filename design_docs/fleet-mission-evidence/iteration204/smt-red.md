# Dev CI red at 110ca8211, fleet iteration 204 (2026-12-17) — recorded and handed off, not a fleet pick

- CI run 50115968102, `test` job attempt 1 (job 154525088159): `--- FAIL: TestStringAxioms_AlgebraicAndPointwiseVerify (7.88s)`,
  `codegen_string_axioms_test.go:254: crossIdemLowerUpperUnsound: status "skipped" (reason: ... (solver timeout)), want "inconclusive"`.
  `FAIL github.com/sunholo-data/ailang/internal/smt 49.320s`. Steps 14-20 (binary-gated assert, coverage, golden drift, Sonar) read `skipped` in the job's step list (`gh api .../actions/jobs/154525088159`).
- Not from the head commit: `110ca8211` touches only symbiosis docs and `tools/finetune/*.py`. The test arrived in `d80232125` (#2818, v1.1.0 Wave 4), whose own CI and the two later dev heads passed.
- Attempt 2 (job 154578737656): died at `go mod download all` on a proxy.golang.org stream error before any test ran. Environmental, not a verdict.
- Attempt 3 (job 154580126153): **success**; `ok internal/smt 35.350s`, z3 `4.13.3` (pinned by `tools/ci/install_z3.sh`). Dev CI green at 110ca8211.
- Rig control (z3 4.16.0, Homebrew): `go test ./internal/smt/ -run TestStringAxioms_AlgebraicAndPointwiseVerify -count=5`, twice: **10 of 10 FAIL**, both cross-idempotence contracts `skipped (solver timeout)` in every run.
- Load correlation: the failing attempt ran slow throughout (smt 49.3 s vs 35.4 s on attempt 3; internal/pipeline 614.6 s vs 413.8 s on the same tree).
- Reading: in every observed run the two `*Unsound` contracts were NOT reported verified; the test fails because the status was `skipped` (solver timeout) instead of `inconclusive`. Intermittent on CI (z3 4.13.3: 1 fail in at least 5 runs since d80232125, on a slow runner); 10 of 10 fails on the rig (z3 4.16.0, one machine). Cause (timeout budget vs status mapping vs z3 version) is UNMEASURED.
- Disposition: `internal/smt/**` is outside fleet Authority (charter § Authority), and the repo's owning mission (V1) is disabled. No ticket exists for it, so it is not a fleet pick. Recorded here, in the log and in the report; the triage mission leads its digest with any dev red.
- Post-judge reading: this fire's own docs-only record PR #2824 (CI run 50135698355, job 154594529628, attempt 1) failed the same test (`crossIdemLowerUpperUnsound` `skipped`, solver timeout), `FAIL internal/smt 54.922s`, again on a slow runner (internal/pipeline timed out at 660.097 s in the same job). CI tally since d80232125: 2 fails.
