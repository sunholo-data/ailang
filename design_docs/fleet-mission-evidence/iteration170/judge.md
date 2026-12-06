# Fleet iteration 170 — independent judge

Sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only. 54,340 tok, 10 tool calls, 318 s.
Question: resolve `ci:modelreg-qwen-slug-pricing-mismatch` now, citing `cb6bb75be`, under D-FLEET-46 = A?

**Verdict: RESOLVE, 90%.**

| # | Check | Judge's method | Result |
|---|---|---|---|
| 1 | Fix on origin/dev and on target | `git merge-base --is-ancestor`; `git show cb6bb75be -- internal/modelreg/models.yml` | On dev (`b63f78721`). `or-qwen3-8-27b` $0.425/$2.55 → $0.035/$1.50 per 1M, matching `pi-or-qwen3-8-27b`. A bundled 13-file release-gate commit; 4 `models.yml` lines are this ticket's. |
| 2a | Repro at the filed commit | `git archive c6b634d55` → `go test -run 'TestModels_PricingIsSlugConsistent$'` | FAIL with the ticket's message (`or-qwen3-8-27b` vs `pi-or-qwen3-8-27b`). |
| 2b | Absent at HEAD | same, on an origin/dev archive | `ok`; the test file is unchanged since the filed commit. |
| 2c | Filed job log | `gh api --allow-escape-sequences …/jobs/138560725486/logs` | 162,843 B; same failure line at `models_pricing_consistency_test.go:133`. |
| 3 | Guard still catches it | origin/dev archive copy, the two `or-qwen3-8-27b` rate lines rewritten (a first BSD `sed -i` attempt was a no-op; contents checked before the run) | FAIL, identical message. Repo checkout untouched. |
| 4 | No recurrence | `gh run list --workflow CI --branch dev --created '>=2026-11-25T07:15:00Z' --limit 1000` | 226 runs, earliest 2026-11-25T07:16:00Z, latest 2026-12-04T08:25:06Z, not truncated. 82 failed runs, 124 failed jobs, all 124 logs fetched (none under 2 KB). 0 matches; positive control 2 hits in the filed log. |
| 5 | Does the rate choice matter? | Test source and `models.yml` | No for this ticket: the repro is an offline internal-consistency check, so aligning the rows resolves it whichever rate is right. |

**Strongest objection:** the ticket says the correct vendor rate "needs independent evidence from the owner". The fix chose the `pi-or-` rate, citing OpenRouter `/api/v1/models` verified 2026-11-24; the judge did not check it (no external fetches, per the brief). If that rate is wrong, both rows are wrong together, the consistency test stays green, and cost accounting for these runs is off.

**Residuals named in the resolution:** vendor rate not owner-verified (internal consistency only); `make verify-model-pricing` is the networked drift check and is not a CI gate; `cb6bb75be`'s other changes (agy tests, golden, skills) are out of scope.

**Controller re-checks of judge claims:** dev `b63f78721` differs from the Gate-1 base only in docs and `tools/thirdparty-bench/`; the qwen rows and test file are unchanged. `make verify-model-pricing` exists (`Makefile:315`).
