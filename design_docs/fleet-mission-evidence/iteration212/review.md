# Fleet i212 · Independent evaluator review

Commit `452588225` (`fix(mission): agy directives state the 10-min stream-silence ceiling; long gates stay with the controller`) against parent `530b763f0`. Ticket `stall:gate-3:agy-executor-no-output-watchdog` (stapledon 198, 195). Plan `.i212/plan.md`, executor report `.i212/executor-report.md`, prior judge `.i212/judge.md` (Sonnet PASS 88 — context only).

**VERDICT: PASS 90/100 · 0 blocking · RESOLVE ≈ 70%**

## Scoring
Correctness vs ticket 25/30 · Tests 24/25 · Scope/regressions 19/20 · Accuracy of claims 14/15 · Code quality / Bash 3.2 9/10

## Scope of the diff
5 files, +150/−11:
- `tools/launchd/lib/agy-directive.sh`
- `tools/launchd/test_agy_directive.sh`
- `.claude/skills/mission-control/resources/gate-3-route.md`
- `.agents/skills/mission-control/resources/gate-3-route.md`
- `changelogs/unreleased/2026-12-20-agy-idle-ceiling.md`

`internal/executor/agy/agy.go` and `cmd/ailang/exec.go` untouched, as the plan required (the watchdog is out of fleet Authority and explicitly residual).

## Gates (worktree root, foreground, /bin/bash 3.2.57)

| Command | rc | Result |
|---|---:|---|
| `/bin/bash -n tools/launchd/lib/agy-directive.sh` | 0 | silent |
| `/bin/bash -n tools/launchd/test_agy_directive.sh` | 0 | silent |
| `/bin/bash tools/launchd/test_agy_directive.sh` | 0 | `agy directive: 26 passed, 0 failed` |
| `/bin/bash tools/launchd/test_agy_lane.sh` | n/a | sandbox: `mktemp` blocked on `/var/folders/.../T/`. The lane test is unchanged by the diff; only the helper/recipe changed, and the lane test's only consumer of those is an awk ordering check, which I re-ran standalone and it returns 0. UNINFORMATIVE UNDER SANDBOX (matches plan). |
| `/bin/bash scripts/check_changelog.sh` | 0 | `✓ 10 changelog fragment(s) valid` |
| `/bin/bash tools/launchd/test_agents_skills_sync.sh` | 0 | `==== 7 passed, 0 failed ====` |
| `git --no-optional-locks diff --check HEAD~1 HEAD` | 0 | silent |

`test_agy_lane.sh` ordering check (the only piece that reads the recipe) — re-run with awk only against `.claude/skills/mission-control/resources/gate-3-route.md` returns 0. Production reach: the recipe's `helper < lint < preamble < PROMPT < body < launch < --json` order is preserved across the inserted paragraphs.

## Mirror equality

`diff .claude/skills/mission-control/resources/gate-3-route.md .agents/skills/mission-control/resources/gate-3-route.md` → no diff. `test_agents_skills_sync.sh` confirms byte-identical, and the suite will fail if drift is introduced.

## Reach vs wording

- Watchdog reality (agy.go:261–335): `lastActivity` is touched only on `lr.Scan()` over `executor.NewLineReader(stdout)`; stderr is drained without updating; the ticker is `idleTimeout/4`; idle kill uses strict `since > idleTimeout`; the error string is `"agy produced no output for %v"`. The helper text "Shell output and heartbeats do not count" matches the code path. The recipe text "About 10 minutes without agy stream output can fail the run even with `--timeout 30m`" matches the `30m` hard timer and the watchdog defaults.
- Go reader (`read_idle_minutes`) parses agy.go with regex requiring exactly one `if idleTimeout == 0 {` after `idleTimeout := task.IdleTimeout`, the next line full-matching `idleTimeout = ([1-9][0-9]*) * time.Minute`, and the closing `}` — and exactly two `idleTimeout` assignments total (the `:=` and the `=`). The instrument refuses duplicates, renames, and seconds expressions with rc 2 before D08 runs. Verified.
- Helper's `idle_minutes=10` is the only Bash copy of the Go default; argv is unpacked as `file, idle_minutes, *allowed`. Verified by mutation: setting helper to 11 fails D24 (go_minutes=10 from Go > 7 still passes; the ceiling check reads `$go_minutes minutes` and the helper renders 11, mismatch).
- Recipe's prelaunch budget paragraph appears once, between the workspace sentence and the staging sentence; idle-kill disposition appears once, after the soft-denial paragraph. D26's `normalized.count(...) == 1` check rejects duplication.
- D08's golden is rendered with `$go_minutes` (parsed from the Go file, not a literal), so it tracks the Go default.
- Lint path preserved: `lint --workspace --model [opts] [file]` signature unchanged; the argv shift is internal to the Python heredoc. Smoke test: `lint --allow-exec $D/bin/tool` on a directive naming that binary rc=0; without allow rc=3; with allowance, a directive mentioning `/etc/passwd` still rc=3. `idle_minutes` dropping from argv (mutant 2 in prior judge) fails 21 arms — argv drift is loud, not silent.

## Mutation results (disposable copies in `.i212/mut/<name>/`; production tree untouched)

All 10 plan mutations + the 1 additional mutation from the executor report.

| # | Mutation | Required arms | Observed rc | Observed failed arms | OK |
|---:|---|---|---:|---|---|
| 1 | Remove first added prompt line | D08, D24, D25 | 1 | D08, D24, D25 | ✓ |
| 2 | Helper `idle_minutes=11` | D08, D24, D25 | 1 | D08, D24, D25 | ✓ |
| 3 | Go fixture default 10→11 | D24 detects drift; D08 also fails (golden uses go_minutes) | 1 | D08, D24, D25, D26 | ✓ |
| 4 | Rename Go `idleTimeout =` → `renamedTimeout =` | D24 instrument failure (rc 2) before D08 | 2 | D24 INSTRUMENT FAILURE on stderr; output ends at `PASS D07` | ✓ |
| 5 | Duplicate Go fixture default assignment | D24 instrument failure | 2 | D24 INSTRUMENT FAILURE | ✓ |
| 6 | Express Go default as `600 * time.Second` | D24 instrument failure | 2 | D24 INSTRUMENT FAILURE | ✓ |
| 7 | Remove shell heartbeat warning | D08, D25 | 1 | D08, D25 | ✓ |
| 8 | Remove final handoff line (preserving `""")` close) | D08, D25 | 1 | D08, D25 | ✓ |
| 9 | Remove prelaunch exclusion sentence from recipe | D26 | 1 | D26 | ✓ |
| 10 | Remove idle error-string criterion from recipe | D26 | 1 | D26 | ✓ |
| 11 | Helper=11 + edit D08 golden to literal 11 (Go still 10) | D24, D25 (D08 passes by agreement) | 1 | D24, D25 | ✓ |

No whole-suite survivors. The plan's mutation table matches observed behaviour to the arm.

Notes:
- Mutation 8 (remove-handoff) is sensitive: the handoff text and `""")` close live on the same line. A naive sed removing just the text also drops the triple-quote close and cascades into Python syntax error (rc 1 on every arm). The plan's mutation targets the text removal only; the test still kills the right arms when the heredoc is preserved. (An actual developer mistake would still get caught — by rc=1 on the whole suite — just with a louder signal.)
- Mutation 3 (fixture-11) also kills D26 because D26's `About {sys.argv[2]} minutes` interpolates the parsed Go value; mismatch with the recipe's `About 10 minutes` is the killer. Mutation-table spec is "D24 detects drift" — D26 also detects it, which is fine.

## Findings (inherited F1–F5, plus F6)

- F1 (non-blocking, inherited). The prompt says "List them in your final message for the controller to run" and the recipe says "Leave any gate that may take 7 minutes or more out of the agy directive" — but neither names which gates are known to breach the budget. `make play-quick` (~8 min under load) is referenced in the plan's evidence appendix but never in the prompt or recipe. A model given "keep shell calls under 7 minutes" with no duration list cannot apply the rule to gates it doesn't know are long. The controller-side rule has the same gap. Largest reason RESOLVE is capped at ~70%.
- F2 (non-blocking, inherited). "no agy stream output for about 10 minutes" is precise for the watchdog's actual trigger (agy stdout lines only) but the recipe's "10 minutes without agy stream output" doesn't spell that out for a model that has only read the recipe. The helper prompt does say "Shell output and heartbeats do not count" — accurate.
- F3 (non-blocking, inherited). 7 minutes is empirical: 3-min margin on the 10-min nominal / 12.5-min max detection window vs the ~8-min observed `make play-quick`. Conservative; a tighter 5 would not change ticket outcome.
- F4 (non-blocking, inherited). Residual — watchdog should count child output, or `ailang exec --idle-timeout` should exist — is stated in the commit message and the plan ("Residual for the language-core owner") but not in the changelog fragment, the recipe, or a filed message/ticket. Correctly marked out of Authority; unrouted. Recommendation: file a `mission-core` inbox note so the next core iteration picks it up. Not a blocker for this slice, but the chain is weak.
- F5 (nit, inherited). D08's failure suppresses the got/expected diff (intentional per plan to avoid dumping the prompt) — golden regression debugging is harder. The recipe line "Read `.success`, `.error` and `.cost_usd`, plus `.finish_reason` and `.cost_provenance` when present." is 124 cols. Cosmetic.
- F6 (new, non-blocking). The "7 minutes" budget lives in three places: helper preamble ("Keep each shell call under 7 minutes"), recipe prelaunch ("Keep each shell call under 7 minutes, including chained commands"), and (implicitly) the D24 test check (`go_minutes > 7`). The first two are coupled by hand; the third is a sanity check that the Go default (10) is greater than the controller-side heuristic (7). If the heuristic ever changes, three files must move in lockstep. The plan chose hand-coupling because Bash 3.2 has no clean shared-constant pattern here; acceptable, but worth noting.

## Limitations and sandbox notes

- The judge sandbox blocks `mktemp -d` on `/var/folders/.../T/...` and `/tmp`. Both `/bin/bash tools/launchd/test_agy_lane.sh` and any standalone probe of the helper crashed for that reason. The lane test is unchanged by the diff; the helper's logic was tested independently via `test_agy_directive.sh` (full 26/0 pass) and via the recipe's awk ordering check (passes).
- `mktemp`/`/tmp` blocks also affected process-substitution diffs; I used `.i212/mut-tmp` and `.i212/mut/` (worktree paths) for diff and mutation work. No git write, no tracked file modified.
- Mirror equality confirmed by direct `diff`; `test_agents_skills_sync.sh` reconfirms byte-identical and would catch drift on the next sync.
- No `make`, no CI, no network, no other agents. Controller owns full make and CI.

## RESOLVE estimate

~70%. The documentation half is accurate, tested, and mirrored; the controller now defers long gates and treats the idle-kill signal correctly; the watchdog unchanged but the rule works for the documented incident. The cap is set by F1 (the 7-min heuristic is operational lore without an enumerated gate list), reinforced by F4 (the residual is in the commit message, not the changelog or a filed note).

## Strongest objection

F1 — the model is given a rule ("under 7 minutes") but not the means to apply it. The slice is documentation; the rule is necessary but not sufficient. A controller that already knows which gates are long does fine; a model running a directive that asks for `make play-quick` may still do so. The slice can only mitigate by listing long gates inside the recipe or the prompt; that list was not produced and is the natural follow-up if the 11m19s pattern recurs.

## Bottom line

PASS. 0 blocking findings. The fix does exactly what the plan prescribed, all 11 mutations are caught by the right arms, mirror equality holds, lint is preserved, and the watchdog limitation is correctly marked out of fleet Authority. The model-side and controller-side rules are sound but incomplete (F1) and the residual is unfiled (F4); both are out-of-scope improvements, not blockers.
