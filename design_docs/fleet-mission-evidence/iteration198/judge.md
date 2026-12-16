# Iteration 198 — independent judge

Evaluator: opus (Agent tool, `MISSION-ROLE: evaluator`, foreground), resolver `reroute opus generator-equals-judge`; own judge slot `judge-1` detached at `49e76ec62`. Not given the controller's verdict.

**VERDICT: PASS, 91/100, 0 BLOCKING findings** (`EVALUATION_VERDICT: PASS score=91`).

## Mechanical or policy: mechanical
Probe classification only; no routing table, chain order, lane list, ration/quota threshold or billing guard touched. `_mc_probe_pi` now reads the same signal `scripts/mission_pi_run.sh` already reads (typed `provider_quota` rc 19 since #1424), through the same jq program. rc 2 is right: controller loops (mission-control.sh:1107, :1157) and the dry run (:2227) fall through on any non-zero; the role loop (:2114) advances on any non-zero (only 124 changes notice wording); `mission-lane-check.sh:112` is the only reader of 75 (`skip:over ration`). `_mc_probe_pi` is never called inside a `$(...)` capture; mission-lane-check sends stdout/stderr to /dev/null, so the tee'd log cannot corrupt a value.

## Suites (judge tree, env -i, suite-env.sh, /bin/bash 3.2.57)
| Suite | rc | Result |
|---|---|---|
| test_pi_probe_provider_error.sh | 0 | passed=23 failed=0 |
| test_ollama_quota_admission.sh | 0 | 4 PASS incl. the new rc-0 429 caller arm |
| test_mission_pi_run_provider_quota.sh | 0 | passed=29 failed=0 |
| scripts/test_mission_pi_run.sh | 0 | passed=36 failed=0 |
| test_pi_ext_args.sh | 0 | 17 passed |
| test_agy_lane / test_controller_capacity / test_mission_lane_check | 0/0/0 | 7 / 21 / 42 pass |
| make check-referenced-paths, check-changelog, check-skills, check-file-sizes | 0 each | |

`.agents` mirror byte-identical. shellcheck: only SC1091 notes and SC2034 false positives (variables read inside eval strings).

## Refactor of mission_pi_run.sh: behaviour preserved
Same jq program plus three output fields; `quota` logically identical; same input; same anti-vacuity pipeline; runner suites 29/29 and 36/36; mutants R and J show they still bind to the shared lib.

## Own mutation drills (scratch copies)
| Mutant | Killing arm | Killed? |
|---|---|---|
| A lib `($a\|last)`→`first` | P1×3, P5×2, P8, P9b, admission arm, runner A/B/C/H | yes |
| B drop `.role=="assistant"` | — | survived (harmless: `--no-tools`) |
| C drop `tr '\n' ' '` in reason | — | survived (real code flattens; unpinned) |
| D message_end grep spacing drift | P1 evidence/log, P2–P6, P9a, runner A–H | yes |
| E anti-vacuity `-eq 0`→`-ge 0` | P5×2 | yes |
| F reason cut 20 not 200 | P1 evidence, P2 | yes |
| H drop `\|\| [ -z "$perr" ]` | — | survived (jq failure → usable without WARNING) |
| N `.final_error`→`.quota` | P3 (401), P4 (423) | yes |
| T `return "$rc"`→`return 1` | — | survived (strongest objection) |
| K replace MC_BOUNDED_OUT not append | P1 raw capture kept | yes |
| R runner `_err_lines=0` | runner I×2 | yes |
| J lib last takes first error | runner A | yes |
8/12 killed; no survivor makes the shipped code wrong.

## Fixtures and edge drills
No new fixtures; all five are pre-existing real captures (4/5 sha256 match the provenance header). P1 uses the 429 capture byte for byte (rc 0, 3 auto_retry_start, auto_retry_end success:false, final assistant stopReason error, plus an earlier successful toolUse message). Edge drills: quota 429 → rc 2; newline errorMessage flattened; 20 KB errorMessage truncated to 200; stderr mid-stream → rc 2 / rc 0; timeout → 124; pi rc 1 with quota output → 1; no jq: quota → rc 2 (unparsed), success → rc 0 + WARNING, recovered retry → rc 2 (false red, fails closed and loud).

## Findings (all NON-BLOCKING)
1. lane-probe.sh:164 early return now carries the 124 timeout contract; only P11 (rc 1) tests it → mutant T survives. Fix: arm with rc 124.
2. lane-probe.sh:173 newline flattening untested (C); errorMessage logged up to 200 chars unredacted — same exposure as the runner (300 chars), not new.
3. lane-probe.sh:184 jq-missing WARNING branch untested (H).
4. pi-provider-error.sh:30 assistant-role filter unpinned (B). Low impact.
5. Behaviour consequence, not policy: 423 rig lease and 401 now probe dead → a role can advance to a metered rung that fire (designed chain; ration gate applies).
6. test_pi_probe_provider_error.sh:58 P2 swaps a hand-typed ticket errorMessage into a real capture (same recipe as the runner suite); P1's real bytes say "session usage limit", not stapledon's "weekly"; same shape.
7. mission-control.sh:2121 role loop logs `tail -3` of output on a refusal → multi-KB agent_end JSON for 401/423. Noise only.
8. Pre-existing: provenance header sha for quota-then-success-spliced (test_mission_pi_run_provider_quota.sh:10) does not match the file. Not touched.

## Score
Tests 20/20 · Lint 9/10 · Acceptance 30/30 · Code quality 13/15 · Docs 14/15 · Design fidelity 5/10 → **91/100**.

## Strongest objection
The early return `[ "$rc" -eq 0 ] || return "$rc"` now carries the rc 124 timeout contract (previously free because `_mc_bounded` was the last statement). No arm pinned it; collapsing every non-zero rc to 1 passed all 23+4+29 arms. A P11b arm with rc 124 closes it.

## Controller follow-up
`1c76f75a0` (test-only): P11b — rc 124 with a refusal in the output passes through as 124; a real `_mc_bounded` expiry (PROBE_TIMEOUT=1, stub sleeps 5) returns 124. Suite 25/25. Mutant T on a scratch copy now fails both P11b arms (23 pass / 2 fail).
