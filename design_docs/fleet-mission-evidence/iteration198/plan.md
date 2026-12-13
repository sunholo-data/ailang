# Fleet iteration 198 plan — `probe-false-green:pi-ollama-429-rc0` (queue row 90)

Planner: opus (Agent tool, `MISSION-ROLE: planner`, foreground, read-only; prototypes under /tmp/fleet_i198_plan/).
Patch: `full.patch` (planner-reported sha256 `ec37bbd5…7bac5`; `git apply --check` clean against 5f934fb1b).

**Verdict: mechanical classification fix, not policy (no HD-2a).**

## 1. Root cause
- `tools/launchd/lib/lane-probe.sh:149-160`: `_mc_probe_pi`'s last statement is `_mc_bounded … pi --mode json …` (line 159), so it returns pi's exit code only.
- pi exits 0 on a provider refusal, reporting it as an assistant `message_end` with `stopReason:"error"` + `errorMessage`.
- `_mc_bounded` (lane-probe.sh:26) already captures stdout+stderr into `MC_BOUNDED_OUT`; nobody read it.
- The reader already exists inline in `scripts/mission_pi_run.sh:498-516` (`PROVIDER_CAPACITY_RE` :501, anti-vacuity count :512), tested by `test_mission_pi_run_provider_quota.sh`; Go `internal/executor/pi` is unreachable from the driver.
- `testdata/pi-ndjson/quota-429-ollama-session-limit.ndjson` already has the stapledon shape (3× `auto_retry_start`, `auto_retry_end success:false`, final assistant `message_end` stopReason error, `429 … usage limit`) — a real capture; no new fixture needed. The 401 and 423 fixtures are real probe-command captures that also exit 0 (also false greens).

## 2. Decisions
- **D1 rc 2, not 75.** Callers: mission-control.sh:1107/:1157 (controller loops) fall through on any non-zero; :2114 (role loop) advances the chain on any non-zero (only 124 changes the notice wording); mission-lane-check.sh:112 is the only branch on 75 (`skip:over ration`). 75 would misreport a provider refusal as a ration skip. 2 already means unusable in `_mc_probe` and `_mc_probe_agy` (agy: rc 0 soft denial read from JSON — same shape). No threshold/ration/chain change.
- **D2 the final assistant `message_end` decides.** `auto_retry_end` exists only after retries (401/423 never retry); `agent_end` repeats the messages. A recovered retry ends `stopReason:"stop"` → usable (arm P5, spliced fixture).
- **D3 evidence.** Appends `pi probe: rc 0 but the final assistant message is a provider error: <errorMessage head, 200 chars>` to the capture, and logs `pi:<model> probe: pi exited 0 but the provider refused — lane unusable (rc=2): <head>`. No new secret exposure (the role loop already logs the same errorMessage).
- **D4 anti-vacuity.** Error lines that grep but do not parse → unusable. rc 0 with no assistant message → still usable (today's verdict; a pi wire change must not darken every lane at once) but always logs `probe WARNING: rc 0 but no assistant message_end parsed …`. A merged pi stderr warning line does not hide either verdict (P9a/P9b).
- **One parser.** Runner's inline jq moves into new `tools/launchd/lib/pi-provider-error.sh` (`mc_pi_provider_errors`, `mc_pi_error_lines`; same program plus `assistant`, `final_error`, `final_message`), sourced by both `mission_pi_run.sh` and `lane-probe.sh`. Runner behaviour unchanged (29/29; `scripts/test_mission_pi_run.sh` passes).

## 3. Files
- new `tools/launchd/lib/pi-provider-error.sh`
- `tools/launchd/lib/lane-probe.sh` (source the lib; rc/verdict logic after `_mc_bounded`)
- `scripts/mission_pi_run.sh` (refactor to the lib, same behaviour)
- `tools/launchd/test_ollama_quota_admission.sh` (source lib; new caller-level arm: rc-0 Ollama Cloud 429 advances planner/executor to their metered twins, `probe rc=\`2\`` in `_lane_degraded`)
- new `tools/launchd/test_pi_probe_provider_error.sh` (100755; real `lane-probe.sh`, stub `pi` cats real fixtures; arms P1–P11 incl. P9a/P9b; derived inputs made by jq/awk from real captures at test time, same recipes as `test_mission_pi_run_provider_quota.sh:85-89`)
- `make/test.mk` (add suite to `LAUNCHD_SUITES`)
- `.claude/skills/mission-control/resources/gate-3-route.md:388` + `.agents` mirror ("rc=0 is not enough …")
- `changelogs/unreleased/2026-12-13-pi-probe-provider-refusal.md`

## 4. Measured (planner, scratch copy; `env -i … /bin/bash tools/launchd/lib/suite-env.sh <suite>`)
| Suite | Unpatched 5f934fb1b | Patched |
|---|---|---|
| test_pi_probe_provider_error.sh | rc 1, 13 pass / 10 FAIL | rc 0, 23/23 |
| test_ollama_quota_admission.sh (new arm) | FAIL rc-0 provider refusal did not advance the chain | 4 PASS |
| test_mission_pi_run_provider_quota.sh | 29/29 | 29/29 |

Unpatched failures: P1×3, P2, P3, P4, P7, P8, P9b, P10-WARNING. Controls passing both: P5, P6, P9a, P10-usable, P11.

Mutants (scratch copies): M1 drop rc guard→P11; M2 disable final_error→P1–P4,P8,P9b,admission arm; M3 any-error→P5; M4 drop anti-vacuity→P7; M5 fromjson?→fromjson→runner suite H (probe suite does not catch; verdict still unusable via anti-vacuity); M6 drop WARNING→P10; M7 return 75→P1–P4,P7,P8,P9b,admission; M8 drop evidence append→P1-evidence; M9 probe doesn't source lib→P1–P5…; M10 runner doesn't source→runner A–I; M11 regex w/o 429/usage limit→runner A,B,G,H; M12 drop log→P1-log,P2,P3,P4,P7. 12/12 killed.

`make test-launchd-drivers` on patched copy: all 67 suites passed (also passed under this session's exported env; iteration 196's env issue did not reproduce).

## 5. Gates for the executor
1. `git apply /tmp/fleet_i198/full.patch`
2. (controller runs `make test-launchd-drivers`)
3. `make check-changelog check-skills check-context-docs check-referenced-paths check-file-sizes check-tmpfile-hygiene` under `env -i`
4. Revert check on a scratch copy (never `git checkout <file>`): unpatched lane-probe.sh → new suite FAILs 10 arms.
shellcheck: only new finding SC1091 (same class as the existing codex-auth-profile.sh source line).

## 6. Risks
- Exhausted Ollama Cloud now advances to the OpenRouter twin (designed chain; OpenRouter ration gate still applies).
- Silently broken lanes (401 bad key, 423 rig lease) now probe dead → new `unusable (probe rc=\`2\`)` notice lines (intended).
- jq dependency in the driver (`/usr/bin/jq`, already a runner dependency). jq missing → error streams read unusable (anti-vacuity), clean success usable + WARNING.
- pi format drift → falls back to rc-only verdict, but WARNING on every probe makes it visible.
- Only `test_ollama_quota_admission.sh` awk-extracts `_mc_probe_pi`; patched.
- Effective only after merge to origin/dev (pin). Out of scope: Go `internal/executor/pi`, `_mc_probe_codex`, `_mc_probe`.
