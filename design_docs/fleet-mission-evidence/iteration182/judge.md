# Iteration 182 — independent judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground)

Judge slot `judge-1` detached at `993b21ae5`. 61,043 tok, 8 tool calls, about 91 s. The brief held the ticket text verbatim (marked as claims), the commit and five questions. It did not hold the controller's gate results or verdict.

**VERDICT: PASS, 92/100, confidence about 85%. 0 blocking findings.**

## Scope
- `scripts/mission_scoped_run.sh` (codex-role) calls `mc_codex_env_args` and appends the args. With both vars exported to temp dirs it emitted `.set.GOCACHE` and `.set.GOMODCACHE` (2 matches).
- The codex controller block (`mission-control.sh` about line 2744) uses the same helper, after `export GOCACHE` at line 2505. The dry-run preview (line 2176) uses it too.
- Paths that bypass the helper: `ailang mission codex-exec`, `design_quorum_codex_seat.go`, `lane-probe.sh` and `codex-auth-profile.sh`. None is the ticket's path (the role wrapper). The design-quorum seat is read-only.

## Forwarding hygiene
- Exactly two names were added, with no wildcard and no invented default. Unset vars are skipped (an arm pins this).
- The existing deny filter still applies. `GOFLAGS`, `GOPROXY` and `GOTOOLCHAIN` stay out of argv.

## Recipe
- `export GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)"` is valid bash. The old line was non-exported, so the wrapper process never saw it.
- The prose is accurate. The `.agents` mirror is byte-identical.

## Mutations (judge's own, in its slot)
| Mutant | Red arms |
|---|---|
| drop `\|GOCACHE` | argv, go-cache-e2e forwarding, mutation-drop-gocache (3) |
| drop `\|GOMODCACHE` | argv, mutation-drop-gocache (2); the e2e arm checks GOCACHE only |
| `GO*` wildcard | other-Go-vars, mutation-drop-gocache (2) |
| base helper `376c6b7b0` | same 3 as drop-GOCACHE |
| drop `export` in the recipe (prose) | survives; nothing tests markdown |

## Gates
- `test_codex_controller_env.sh` with codex: `passed=24 failed=0 skipped=0`.
- Without codex: `passed=18 failed=0 skipped=4`. The judge piped both runs, so it lost their exit codes; the pass lines are its evidence. The controller's unpiped runs read rc 0 for both.
- `shellcheck -x` rc 0, `bash -n` rc 0, `make check-changelog` rc 0.

## Item 6 (Go inside `codex sandbox`)
- With the helper's args, `go env` failed on `mkdir <tmp>/gm/cache: operation not permitted`. That is the judge's own temp GOMODCACHE, so Go honoured the forwarded var. The judge passed no `--add-dir` grant, and Go tried to fetch a toolchain into that empty cache.
- The no-args control printed `~/Library/Caches/go-build`, the ticket's path.
- The controller's run with the real caches printed `inside-go-env-GOCACHE=~/.cache/ailang-mission-go`, rc 0.

## Non-blocking findings
- No end-to-end arm covers GOMODCACHE.
- The e2e arms read the env var, not a real Go command's cache.
- The recipe's `export` has no automated check.

## Strongest objection
The fix also depends on the `--add-dir` grant, and only recipe prose guards that. A directive that drops `--add-dir` now fails loudly ("operation not permitted" on the mission cache), not silently on the default path. Not blocking.
