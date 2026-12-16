# Fleet i201 evaluator report — D-FLEET-55 A (mission GOCACHE age-trim)

Judged: worktree judge-1 @ 4484e5eca (base 0113d79f8). Evaluator: independent, all numbers below reproduced by me.

## Verdict: PASS — 89/100

| Rubric line | Score |
|---|---|
| 1. Correctness vs design/ruling | 33/35 |
| 2. Test non-vacuity | 26/30 |
| 3. Harness safety | 14/15 |
| 4. Done-gate / docs | 8/10 |
| 5. Operational risk | 8/10 |

## Measured
- `/bin/bash tools/launchd/test_mission_fire_env.sh` unmutated: **73 passed, 0 failed**, rc=0 (~18 s).
- `make test-launchd-drivers` in my worktree: rc=0, "all 67 suites passed", bash 3.2 syntax OK. `bash -n mission-control.sh` OK.
- `scripts/changelog_fold.sh --check`: 9 fragments valid.
- Diff touches only `tools/launchd/**`, `design_docs/**`, `changelogs/**` (4 files) — within fleet Authority.
- Real cache layout checked read-only (stat/ls only, no du, no sourcing): `~/.cache` and `ailang-mission-go` are real dirs, same device as `00`; 2 non-bucket entries at root (trim.txt/README) which the glob ignores. Physical HOME = /Users/voightkampff, so the physical-path guard will pass on the rig.

## Code review (production block, mission-control.sh ~2554-2712)
Verified by reading, and by mutation where noted: cap-only raw-KiB `-ge` (m09, m24, m29); invalid cap/du/df -> skip with no delete (m14, bad_cap/bad_du arms); bucket scope = real, non-symlink, same-device `[0-9a-f][0-9a-f]`, depth 1, `-type f`, `*-a`/`*-d`, `-mmin +4320`, `-xdev`, one `find -P` (m01-03, m10, m12, m16, m27, m30); root/parent symlink refusal (m07, m17); lock taken in a `$(...)` subshell so it is released on subshell exit before `_mc_notify` runs in the parent; fd 9 closed on every bounded child (m11, m25); busy -> skip (m15, m23); rc 124 -> failed/timeout + exactly one post du (m04); notices after release (m08). bash 3.2 / `set -uo pipefail`: empty `buckets` array is guarded by the `${#buckets[@]}` test before expansion; every `local x` without value is assigned before read; `local rc value=""` has no `local`+`$?` trap; `export LC_ALL=C` is confined to the subshell. No wrong-delete or driver-wedge path found. Worst-case pre-controller wall time with all probes timing out: du 120 + df 5 + find 60 + ~4 grace + du 120 + df 5 ≈ 315 s (+ notify retries) — bounded, and du's 120 s was already pre-existing.

## Mutation drill (my own; copies in judge-1/.judge/, suite run with MISSION_CONTROL_UNDER_TEST)
All mutations edit one expression of a COPY; none touch HOME/GOCACHE paths.

| # | Mutation | rc | pass/fail | Red arms |
|---|---|---|---|---|
| m01 | drop `-mmin +4320` | 1 | 61/12 | cap_equal bsd_boundary warm_refresh bucket_scope fd_closed hung_find two_missions daily_hot pass_errors[df,find_rc,find_output,post_du] |
| m02 | `-maxdepth 2` | 1 | 61/12 | same 12 |
| m03 | drop `-xdev` | 1 | 61/12 | same 12 |
| m04 | rc 124 treated ok | 1 | 72/1 | hung_find |
| m05 | cap compare via truncated GiB | 0 | 73/0 | none — EQUIVALENT mutant (cap is always a whole GiB) |
| m06 | skip post-pass du | 1 | 61/12 | same 12 |
| m07 | remove `[ -L "$GOCACHE" ]` | 1 | 71/2 | root_refusal[root], root_refusal[dangling] |
| m08 | notify while holding lock | 1 | 65/8 | hung_find daily_hot empty_buckets pass_errors[find_rc,find_output,post_du] bad_cap-decimal x2 |
| m09 | `-gt` instead of `-ge` | 1 | 58/15 | 15 arms incl. cap_equal, notice |
| m10 | drop `-type f` | 1 | 61/12 | same 12 |
| m11 | find without `9>&-` | 1 | 61/12 | same 12 (fd_closed among them) |
| m12 | symlinked bucket accepted | 1 | 72/1 | bucket_scope |
| m13 | drop same-device bucket filter | 0 | 73/0 | **SURVIVES** (needs a 2nd device; `-xdev` is the redundant guard) |
| m14 | invalid cap falls back to 40 | 1 | 67/6 | all bad_cap arms |
| m15 | busy lockf rc proceeds | 1 | 72/1 | two_missions |
| m16 | `-mmin +4319` | 1 | 61/12 | same 12 |
| m17 | drop parent-physical check | 1 | 72/1 | root_refusal[parent] |
| m18 | no remaining-breach notice | 1 | 70/3 | notice daily_hot empty_buckets |
| m19 | drop pre-find `_mc_gocache_path check` | 0 | 73/0 | **SURVIVES** (TOCTOU re-check untested) |
| m20 | find rc!=0 ignored | 1 | 72/1 | pass_errors[find_rc] |
| m21 | post-du failure ignored | 1 | 72/1 | pass_errors[post_du] |
| m22 | find budget 60 -> 600 | 1 | 61/12 | same 12 (stand-in pins `find:60`) |
| m23 | no lockf | 1 | 72/1 | two_missions |
| m24 | cap in 1000000 not 1048576 | 1 | 70/3 | cap_equal below_low_space bad_cap-decimal[0008] |
| m25 | du without `9>&-` | 1 | 53/20 | 20 arms |
| m26 | drop control-char/`|` sanitiser on find detail | 0 | 73/0 | **SURVIVES** |
| m27 | `-delete` -> `-print` | 1 | 61/12 | same 12 (via vet) |
| m28 | no failed-pass notice | 1 | 69/4 | hung_find pass_errors[find_rc,find_output,post_du] |
| m29 | legacy GB uses /1000000 | 1 | 71/2 | below_low_space cap_equal |
| m30 | bucket glob `*` | 1 | 69/4 | bucket_scope empty_buckets bad_cap-decimal x2 |
| m31 | df-before failure skips the pass | 1 | 72/1 | pass_errors[df] |
| m32 | notice also when remaining=no | 1 | 69/4 | cap_equal hung_find pass_errors[df] two_missions |

32 mutations: 28 killed, 1 equivalent (m05), 3 survivors (m13, m19, m26). The M2-only arms (bucket_scope, root_refusal x3, fd_closed, hung_find, two_missions, lock_error, pass_errors x4, daily_hot) each redden on at least one production mutation: bucket_scope (m12, m30, m01), root_refusal (m07, m17), fd_closed (m11, m25), hung_find (m04, m08, m22), two_missions (m15, m23), pass_errors (m20, m21, m31, m28), daily_hot (m08, m18), lock_error: **not killed by any mutation I ran** (I did not write a lock-error-specific mutant; UNMEASURED for that one arm).

Caveat on non-vacuity: many kills (m01-03, m10, m16, m22, m27) are caught by the stand-in `_mc_bounded` vetting the literal find argv, not by observed file survival; the semantic arms (warm_refresh, bsd_boundary, bucket_scope) only run if that vet passes. Strong against edits, but it pins text rather than behaviour (equivalent re-spellings of the find line would redden the suite).

## Harness safety
Stand-in `_mc_bounded` accepts only: `du -sk`/`df -k` on exactly `$HOME/.cache/ailang-mission-go` (scratch HOME), `find` with roots exactly `$cache/00|ff` that must be non-symlink and physically under the scratch cache, with the exact predicate list, and one fixed `env:30` notify shape; everything else is `reject_probe` (rc 125). The driver stand-in exits unless physical HOME is under `$FIRE_SCRATCH/home`; the suite exports scratch HOME before any scenario and a pre-source `grep -Fx` pins the `export GOCACHE=` line. Under my 32 mutations (none changed paths) no write left the scratch tree. A mutation that alters the GOCACHE export or HOME derivation is stopped by those guards. No hole found; -1 only because the `du`/`df` non-fixture branch runs real binaries on whatever `$cache` equals (guarded, but only by string equality with scratch HOME).

## Findings
BLOCKING: none.

Non-blocking:
1. `docs/internal/runbooks/mission-worktree-slots.md:92-93` still says "Nothing cleans the mission cache automatically; Go's own trim drops entries unused for 5 days" and recommends `go clean -cache`. Now untrue after this change. Outside fleet Authority, so the executor could not fix it; needs a hand-off ticket / attended edit. (Also the `design_docs/planned/v0_64_2/m-mission-worktree-slots.md` D3 text "never auto-cleaned" is only annotated by D-FLEET-55.)
2. Surviving mutants m13, m19, m26: no test for the same-device bucket filter (needs a second device; UNMEASURED), the pre-find root re-check, or the record sanitiser. m26 matters most: a multi-line `find` diagnostic that reached the record unsanitised would become `class=invalid` and produce NO failure notice (only a log line `skip reason=invalid-result`). Suggest one arm with `find-result` = `0\nline1\nline2|x`.
3. Busy loser logs `mission GOCACHE: ... = ? GB` (record `skip|?|-|reason=busy`) so concurrent missions lose their size line, and every fire (even under cap) holds the exclusive lock across a du of up to 120 s. Accepted by design; observability only.
4. Design doc Done-gate: `make test-launchd-drivers` and dry-run `lanes=ok` remain unchecked ("controller gate, pending"). I ran the first (rc 0, 67 suites); the dry-run wiring check I did not run (UNMEASURED).
5. `elapsed_s` floors around 8-10 s even on a tiny cache (smoke.log: 9 s for 660 deletions) because each `_mc_bounded` poll sleeps 2 s; fine, but do not read it as find cost.

## Operational risk
First real fire meets ~61k aged entries: the rig-measured 42.5k-file trim took ~10 s, so 60 s has ~6x margin; a timeout degrades to partial + one post du + a "trim failed" notice and the next fire retries. Failure handling is bounded and non-wedging (all probes bounded, lock subshell-scoped, notices after release). Residual risk is the design-accepted one: an old entry refreshed between find's age check and unlink, or a build losing a file between lookup and open. The executors' smoke ran only 2 concurrent builds against 1,321 entries; concurrency at rig scale (4 missions building against a ~70 GiB cache) is **UNMEASURED**. I did not run `du` on the real cache (instruction), so the real current size/entry count is UNMEASURED by me. Recommend watching the first real fire's log lines (`trigger=cap ...` / `result=...`) and the next 24 h of mission build failures.
