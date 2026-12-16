# Iteration 199 — controller gates

- Plan patch (sha256 `f40bd3c8…33cbb0f1`) applied by the executor; `git apply -R --check /tmp/fleet_i199/plan/full.patch` on the staged tree → reverse-applies cleanly, i.e. the committed tree `622e105b5` is byte-identical to the planner's prototype patch.
- Commit `622e105b5` (fix). Commit-message closing-keyword scan: 0 hits; control `this fixes #1` → 1.
- `make test-launchd-drivers` under `env -i` (TMPDIR off /tmp) on `622e105b5`: rc 0; `run-suites: all 67 suites passed`; `launchd drivers: tests + bash 3.2 syntax OK`; `mission fire env: 42 passed, 0 failed`. The 4 lines matching `FAIL` are PASS lines that contain the word (`PASS=25 FAIL=0`, `22 PASS, 0 FAIL`, …); 0 `──── FAIL` lines.
- Judge (opus, own slot `judge-1` at `622e105b5`): PASS 92, 0 blocking, 8 non-blocking ([judge](judge.md)).
- Follow-up `bf0607aca` closes NB-2/J13 and NB-3:
  - New arm: `[ ! -s "$O/stderr" ]` after the no-marker prune run.
  - J13 mutant (`if [ "${#marked[@]}" -gt 0 ]` → `if true`) on a scratch driver via `MISSION_CONTROL_UNDER_TEST`, suite run DIRECTLY under `env -i`: rc 1, `42 passed, 1 failed`, the only FAIL `no-marker stderr — … marked[@]: unbound variable`. Unmutated control, same command: rc 0, `43 passed, 0 failed`.
  - **Instrument note:** the same mutant run through `tools/launchd/lib/suite-env.sh` read `43 passed, 0 failed` — vacuous, because suite-env re-execs under `env -i` with its own clean env and drops `MISSION_CONTROL_UNDER_TEST`, so the suite tested the real driver. Mutation drills through suite-env do not reach the mutant.
  - Skill text (both copies, `sync-agents-skills.sh --check` rc 0): "modified" = the dir's own mtime; lapsed/future/over-cap markers do not save the dir; the prune runs before the controller, so a pause past 72 h loses the scratch.
  - `make check-skills`, `check-context-docs`, `check-changelog`: rc 0 each. `bash -n` ok.
- Pushed `fleet/i199-prune-keep-marker` (pre-push scope guard passed); PR #2758 at head `bf0607aca`; PR body closing-keyword scan 0, secret scan clean.
