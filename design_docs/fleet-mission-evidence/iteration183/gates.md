# Iteration 183 — gates and first-party measurements

## Gate 0
- Kill switch `~/.ailang/state/mission-fleet.disabled` absent (armed). gh `sunholo-voight-kampff` active. Billing tripwire CLEAN.
- Directives: #2670 0 allowlisted of 5 comments; #2504 0 of 38. No watermark files (both read whole).
- Self-notices rc 1 on two crash notices, both already credited (12-05 rc=143 at iteration 175; 12-07 04:21Z rc=1 at iteration 180). Control 852:10 ok. 0 transcript notices.

## Gate 1
- Pin `~/.ailang-driver-pin/fleet` = origin/dev `6868b3ece` (drift 0). Gate-1 base `6868b3ece1ed853fa59c148b59198a6401cd1b23` @ 2026-12-08T09:44:23Z.
- Skill drift: SKILL.md + 13 resources/*.md, resolved symlink target and CWD copy, all `cmp`-identical to origin/dev.
- No open fleet PR. Fleet slots: none newer than iteration 182.
- Dev CI at `6868b3ece`: 17 check-runs; NOT-GREEN: `launchd drivers (bash 3.2)`, `test`, `test-windows`, `Build macos-latest` x2, `Build ubuntu-latest`, `Build windows-latest`.
- Walk-back: `6868b3ece` red, `887c86fd3` red, `4a0668a1e` red (same set), `96283538f` 18 checks 0 red, `1a1fd6fc0` only `Build windows-latest`, `3b4dcbe44` 0 red. First red = attended `4a0668a1e`.
- Two distinct failures (job logs fetched with --allow-escape-sequences, ANSI stripped):
  1. `launchd drivers`: `run-suites: 1 of 65 suites FAILED: tools/launchd/test_codex_quota_admission.sh` — `FAIL opus-before-pi positive: opus claude:claude-sonnet-5-5 probes=2`.
  2. `test` / `test-windows` / `Build *`: `--- FAIL: TestDriverPiOpenRouterRungsAreHeld` — rungs `pi:openrouter/z-ai/glm-5.4` and `moonshotai/kimi-k3.1-pro` lack a pi registry row and a canonical `maxTokens`.
- Both reproduced first-party at `6868b3ece` (pin, outside any sandbox).
- Installed rig pi config `~/.pi/agent/models.json` (ids/maxTokens only read): no entry for either new rung; control: `z-ai/glm-5.3` and `moonshotai/kimi-k3` read `maxTokens=32000`. Still absent at Gate 4.
- V1 (owner of repo reds) disabled (`mission-control.disabled`). Half 1 is in fleet Authority (`tools/launchd/**`, D-FLEET-50 = A, precedent row 38); half 2 is outside Authority (`internal/modelreg/**`, `tools/pi-extensions/models.mission.json`) and billing-guard class.
- CLAIM sent to controlplane `inbox_1796723263317_709fb4dd` naming both halves.

## Gate 3 (build)
- codex probe rc 0. Planner codex `gpt-6.2-sol` in plan slot at `6868b3ece`: 116,550 tok. Executor codex `gpt-6.2-sol` in exec slot on `fleet/i183-executor-rung-test`: 108,848 tok.
- Base gates (plan slot, outside sandbox): `test_mission_routing.sh` in the mission session env rc 1 (2 FAIL: planner Anthropic-fallback arm and D2 — env leakage); under `env -i` rc 0, 146/0. shellcheck headers test 21, driver 23, triage.env 3, world.env 3. `make check-changelog` rc 0.
- Patched (controller, outside sandbox): admission test rc 0; clean-env routing 146/0; `bash -n` rc 0 x4; shellcheck headers 20/23/3/3 (0 new); check-changelog rc 0; `git diff --check` rc 0; driver/env diff has 0 non-comment changed lines.
- Mutation M1 (scratch copy, driver default -> haiku): rc 1, `FAIL opus-before-pi positive: opus claude:claude-haiku-5-5 probes=2`.
- `make test-launchd-drivers` (env -i): `run-suites: all 65 suites passed`, rc 0.
- Dry-runs under idle armed stapledon, `AILANG_DRIVER_PINNED=94df7983c…`: healthy rc 0 `lanes=ok`; degraded (`MISSION_EXECUTOR_MODEL=codex:bogus`) rc 0 `lanes=DEGRADED(1)` handed to `claude:claude-sonnet-5-5`. No stapledon pidfile; stapledon state listing unchanged.
- Judge sonnet (Agent tool, own slot judge-1 at `94df7983c`): PASS 92, 0 blocking, 9/9 mutations killed.
- Commit `94df7983c`, PR #2682 opened.

## Supersession
- While the PR's CI ran, attended `edea2df77` (2026-12-08 10:59 CET) landed on dev fixing BOTH halves: the same test edit (sonnet literal) plus `pi-or-glm-5-4` / `pi-or-kimi-k3-1-pro` registry rows and canonical entries at `maxTokens 65536`.
- Dev `edea2df77` at Gate 4: `launchd drivers (bash 3.2)` success, `lint`/`build` success; `test`, `checks`, `Build *` still in progress at that read.
- PR #2682 closed as superseded (comment count 0 -> 1 asserted), branch deleted. PR poller for `94df7983c` stopped (superseded subject).
