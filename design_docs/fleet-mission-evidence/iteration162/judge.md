# Iteration 162 — independent judge (Agent tool, model=sonnet, MISSION-ROLE: evaluator)

Generator: codex gpt-6.2-sol (planner + executor) plus controller (claude opus 5.5) hunks.
Judge independence: cross-vendor (sonnet ≠ codex ≠ opus controller). Own judge slots
(judge-1 at 7055e0034 round 1; judge-2 at d245bc3b2 round 2).

## Round 1 — PASS 82 (candidate 7055e0034)
Categories: correctness 32/40, tests 14/20, design + wake coverage 13/20, docs/skill 8/10, process 10/10
(77 by rubric, +5 judgement credit for clean reconstruction and green gates).

Strongest objection: the fleet's own record PR is covered by neither the hash nor the Gate 5 bar.
A NONE fire that records while its record PR is open makes the next fire exit IDLE before it could
merge that PR, which then strands until the 24 h expiry. The Gate 5 text was ambiguous either way.

Findings:
1. should-fix — gate-5-retro.md: make the fleet-PR rule explicit.
2. should-fix — test_mission_fleet_idle.sh busy_tip: two SURVIVING mutants (`all(...completed)`→`any`, and
   dropping the completed requirement) because the older verdict in the fixture is already red.
3. nit — fleet_required matches by exact context name only; the plan asked for app_id/app.slug binding.
4. nit — the product paragraph rewrite dropped "loop-routable", "OPEN decision" and "(standing rule 8)";
   no constraint lost.
5. nit — runtime (alone: 12.4 s fleet suite, 22.0 s product suite) and the new shellcheck infos are noise.

Own drills: 13 mutants red (max-count, filter=latest, -prev issue, case-insensitive login, last_seen,
stale/cancelled as green, ledger block required, inbox project pin, expiry, IDLE row text, fetch refspec,
unique contexts, slots_lost validation); 2 survived (above); 1 equivalent.
Clean: product arm hash stream unchanged; live read-only smoke identical; driver ordering and exclusions
intact; every die path rc≠0 with empty stdout; no fail-closed path found; controller-hunk list complete.

## Controller fixes (d245bc3b2)
- New busy-tip case over an all-green older tip; both survivors now rc 1 on it.
- Gate 5: merging an earlier record PR is bookkeeping; record only if this fire leaves no fleet PR open
  (merge its own record PR first), except a PR blocked only on dev's required red.

## Round 2 — PASS 86 (candidate d245bc3b2)
Categories: correctness 34/40, tests 17/20, design 15/20, docs 9/10, process 10/10 (+1 credit).
(a) both survivors dead (re-run by the judge); (b) new case non-vacuous; (c) Gate 5 text resolves the
objection without making recording unreachable and agrees with gate-3b rule (a) at :357; (d) findings 3
and 4 stay nits, non-blocking.
Strongest objection: the "blocked only on dev's required red" exception rests on controller judgement;
a fleet PR's own CI turning green does not wake the next fire, so a mis-judged exception strands that PR
until the 24 h expiry — within the accepted risk.
Process slip disclosed by the judge: its first three round-2 mutants ran in judge-1 by mistake (BSD
`sed -i`); restored, both slots clean; re-ran against judge-2.
