# Fleet 212 verification

The [interrupted run](https://github.com/sunholo-data/ailang/issues/2759#issuecomment-7895978858) left [PR 2857](https://github.com/sunholo-data/ailang/pull/2857) at `452588225` on parent `530b763f0`. The pull request test merge had base `e0c33572a`. The recovery tested a scratch merge with `6b4639ef1`. Its tree and the [actual squash](https://github.com/sunholo-data/ailang/commit/d59fb4db2fcfeb245f905586af96839ebec5fb01) both read `7f071753a4ad2fa6b823facf85b250a081a968aa`. Only the five reviewed files differ from that dev parent.

## Local checks

Darwin arm64, Bash 3.2, outside the evaluator sandbox. The scratch PATH binary was built from `6b4639ef1` with version and commit flags. No shared binary was installed. The five-file change contains no Go.

| Check | Pristine dev | Combined tree |
|---|---|---|
| test_agy_directive.sh | 23 passed | 26 passed |
| test_agy_lane.sh | PASS | PASS |
| test_agents_skills_sync.sh | 7 passed | 7 passed |
| make check-changelog | 0 fragments, pass | 1 fragment, pass |
| make test-launchd-drivers | Not repeated on base | 68 suites and syntax passed |
| lint exact executable path | Covered by suite | rc 0 with allowance, rc 3 without |

The release folded prior fragments between planning and recovery. The judge's fragment count applies to the earlier PR head. The lane test blocked by mktemp inside the judge sandbox passed here. The pure shell syntax checks, diff whitespace and direct recipe mirror comparison also passed.

## Controller checks on disposable copies

| Change | Result |
|---|---|
| Original helper and recipe under new tests | rc 1, D08 D24 D25 D26 |
| Helper minutes 10 → 11 | rc 1, D08 D24 D25 |
| Go fixture minutes 10 → 11 | rc 1, D08 D24 D25 D26 |
| Seconds expression or duplicate default assignment | Each rc 2, D24 instrument failure |
| Reverse heartbeat advice, change handoff or increase helper budget | Each rc 1, D08 D25 |
| Increase recipe budget, replace idle error text or duplicate item heading | Each rc 1, D26 alone |
| Pristine and restored copies | Both rc 0 |

The Go reader is a structural check of a source fixture. The tests do not run a ten-minute agy stall. The helper, recipe and tests share an operational seven-minute budget. They do not predict command duration.

## GitHub evidence

[PR CI](https://github.com/sunholo-data/ailang/actions/runs/50687947836) passed, as did all six required PR checks including docs-gate. Dependabot auto-merge had a startup failure with zero jobs on this and four adjacent runs. It is separate from required CI.

| Tree and workflow | First attempt | Second attempt |
|---|---|---|
| [Dev parent Build and Release](https://github.com/sunholo-data/ailang/actions/runs/50695887818) | macOS nested cleanup | Cleanup passed. concat_1000 took 2.346 s against 2 s, up from 0.796 s |
| [PR Build and Release](https://github.com/sunholo-data/ailang/actions/runs/50687947964) | Ubuntu strict/sigint_double exited 130 | Strict passed. LSP string_concat_plus_plus failed after 5.01 s |
| [Merge CI](https://github.com/sunholo-data/ailang/actions/runs/50731038395) | Linux eval/sigint_double exited 130. Windows first line took 268 ms against 200 ms | Both passed on the unchanged commit |
| [Merge Build and Release](https://github.com/sunholo-data/ailang/actions/runs/50731038348) | All platforms passed, including those same Linux and Windows cases | Not needed |

Each failed Build job skipped eight steps. The CI failures skipped nine and three respectively. The final SHA lookup returned 19 successful checks including Sonar and launchd. The documentation push workflow was outside the path filter. V1 received the out-of-scope findings.

## Driver preflight

The installed Stapledon, World and Fleet launchers use pin-root.sh. The idle armed triage profile ran in the probe slot at the squash with MISSION_DRY_RUN=1, AILANG_WORKTREE_SWEEP=0 and the full SHA in AILANG_DRIVER_PINNED. No pidfile remained and no service was reloaded.

The first pair returned rc 0 with DEGRADED(3) in both cases because the quota reader refused Codex. For a discriminating pair, the dry runs used temporary pi cloud pins for designer, planner, executor and evaluator (GLM 5.4, Kimi K3.1 Pro, GLM 5.3 Flash and MiniMax M3). Both reported DRY RUN ok. No config file changed.

| Executor input | Exit | Lanes | Effective executor |
|---|---|---|---|
| pi:ollama/glm-5.3-flash:cloud | 0 | ok | pi:ollama/glm-5.3-flash:cloud |
| codex:bogus | 0 | DEGRADED(1), rc 75 at ration check | pi:ollama/glm-5.3-flash:cloud |

The second arm exercises ration refusal before the provider probe. It does not demonstrate a provider rejecting an unknown model.
