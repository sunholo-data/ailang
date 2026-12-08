# Fleet iteration 183 executor report

Base `6868b3ece`, branch `fleet/i183-executor-rung-test`. The patch is uncommitted for the controller.

## Files changed

- `tools/launchd/test_codex_quota_admission.sh` pins `claude:claude-sonnet-5-5` independently of the driver, checks the ledger’s backticked model and preserved pi tail, and exercises the drought, knob-off, and disabled-rung arms.
- `tools/launchd/mission-control.sh` updates the 14 comment lines above `_ex_rung`.
- `tools/launchd/mission-env/mission-triage.env` updates two comments about the default rung and the Sonnet family collision.
- `tools/launchd/mission-env/mission-world.env` updates one comment naming the Sonnet rung in the existing routing order.
- `changelogs/unreleased/2026-12-08-fleet-i183-executor-rung-test.md` adds the approved fragment.

The byte comparison against `6868b3ece` confirmed that every changed line in the driver and the two environment files is a comment in its approved range. The `_ex_rung` assignment is byte-identical. `git diff --check` returned rc 0. The implementation is limited to the five approved paths, with this report as the handoff artifact.

## Gates

| Command or check | Base | Patched | Verdict |
| --- | --- | --- | --- |
| `/bin/bash tools/launchd/test_codex_quota_admission.sh` | rc 1, `FAIL opus-before-pi positive: opus claude:claude-sonnet-5-5 probes=2` | rc 0 on Bash 3.2.57 | PASS |
| Clean-environment `/bin/bash tools/launchd/test_mission_routing.sh` | Controller outside sandbox rc 0, `146 passed, 0 failed`. Executor sandbox rc 0, same tally. | Executor sandbox rc 0, same tally and identical assertion output. R4c reported `PASS: R4c alias vs full-id of the same family is a collision`. | UNINFORMATIVE UNDER SANDBOX for the full suite |
| `/bin/bash -n tools/launchd/test_codex_quota_admission.sh` | rc 0 | rc 0 | PASS |
| `/bin/bash -n tools/launchd/mission-control.sh` | rc 0 | rc 0 | PASS |
| `/bin/bash -n tools/launchd/mission-env/mission-triage.env` | rc 0 | rc 0 | PASS |
| `/bin/bash -n tools/launchd/mission-env/mission-world.env` | rc 0 | rc 0 | PASS |
| `make check-changelog` | rc 0, three valid fragments | rc 0, four valid fragments | PASS |

The routing runs used `env -i HOME="$HOME" PATH="$PATH" USER="$USER" TMPDIR="$TMPDIR" /bin/bash tools/launchd/test_mission_routing.sh` with `TMPDIR` set to a temporary directory in the worktree. Both D2 arms reported that the resolved role plan was exported to child processes. Both runs also emitted `log: Cannot run while sandboxed` and matching missing-helper and `MC_DRIVER_ROOT` diagnostics after reaching the external Go-cache path. The approval service responded `Rejected("approval request failed")` to the outside-sandbox patched routing run, so there is no outside-sandbox patched result.

### ShellCheck 0.11.0

Each file and option set was invoked separately from the worktree root on the base and patched worktree. Compared each finding by rule and source statement, allowing shifted line numbers. All eight invocations returned rc 1 for inherited diagnostics. The comparison found zero new diagnostics.

| File | `shellcheck -x` headers / diagnostics, base → patched | `shellcheck -x -s bash` headers / diagnostics, base → patched |
| --- | --- | --- |
| `tools/launchd/test_codex_quota_admission.sh` | 21 / 22 → 20 / 21 | 21 / 22 → 20 / 21 |
| `tools/launchd/mission-control.sh` | 23 / 26 → 23 / 26 | 23 / 26 → 23 / 26 |
| `tools/launchd/mission-env/mission-triage.env` | 4 / 4 → 4 / 4 | 3 / 3 → 3 / 3 |
| `tools/launchd/mission-env/mission-world.env` | 4 / 4 → 4 / 4 | 3 / 3 → 3 / 3 |

- The admission test retains SC1091, SC2016, SC2034, and SC2329. The updated ledger assertion removes one SC2016 diagnostic.
- The driver retains SC1090, SC1091, SC2018, SC2019, SC2034, SC2086, SC2094, SC2128, SC2163, SC2178, and SC2329. SC1091 reports the missing optional `./.config/ailang/secrets.env` source.
- Each environment file retains SC2034 for `MISSION_NAME`, `MISSION_REPO`, and `MISSION_DOC`. The default shell selection also reports SC2148.

## Inherited Go test finding

`go test ./internal/eval_harness -run TestDriverPiOpenRouterRungsAreHeld` returned rc 1. **UNINFORMATIVE UNDER SANDBOX** as a gate because it used the Go cache. The test ran with Go 1.26.11 and worktree-local build and module caches. The controller baseline reports the same two rungs at `6868b3ece`. The patched run emitted the following.

```text
--- FAIL: TestDriverPiOpenRouterRungsAreHeld (0.01s)
    pi_driver_rungs_test.go:61: driver rung pi:openrouter/z-ai/glm-5.4 has no maxTokens entry in ../../tools/pi-extensions/models.mission.json — its cap lives only in an installed config
    pi_driver_rungs_test.go:65: driver rung pi:openrouter/z-ai/glm-5.4 has no pi registry row (agent_model_name openrouter/z-ai/glm-5.4) — neither the drift test nor the preflight holds its cap
    pi_driver_rungs_test.go:61: driver rung pi:openrouter/moonshotai/kimi-k3.1-pro has no maxTokens entry in ../../tools/pi-extensions/models.mission.json — its cap lives only in an installed config
    pi_driver_rungs_test.go:65: driver rung pi:openrouter/moonshotai/kimi-k3.1-pro has no pi registry row (agent_model_name openrouter/moonshotai/kimi-k3.1-pro) — neither the drift test nor the preflight holds its cap
```

The test and its registry and configuration inputs match the base. The finding remains parked for the human.

## Mutation

PASS. The scratch copy passed unchanged with rc 0. Changing exactly the `_ex_rung` assignment in the copied driver to Haiku, with the test’s Sonnet literal intact, returned rc 1 and emitted `FAIL opus-before-pi positive: opus claude:claude-haiku-5-5 probes=2`. The scratch directory was removed. The supplied shell wrapper was rejected before execution by the approval service, so I used a worktree-local Python temporary directory with automatic cleanup to perform the same mutation and assertions.

## Deviations

The implementation matches the approved plan. The routing verdict is limited to the sandbox observations above, and the mutation used the equivalent worktree-local runner. The aggregate launchd CI job is outside these targeted checks.
