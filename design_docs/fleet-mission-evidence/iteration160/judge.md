# Fleet iteration 160 — independent judge

Role `MISSION-ROLE: evaluator`, `sonnet` via the Agent tool (path `agent-tool`), foreground, read-only, one round, 62,992 tok, 5 tool calls, 25 s. Generator ≠ judge holds trivially: no generator ran.

## Verdicts

- **A (pick NONE): SUSTAIN 80%.**
- **B (sixth hold of D-FLEET-50): HOLD + ESCALATE 60%** (against BUILD-DRAFT).

## Strongest objection (judge's words, condensed)

The charter's idle guardrail (`fleet-mission.md`, "Screen by step, not by row") is written for exactly this state: when every ticket is ruling-gated, build the in-scope OPEN row whose recommendation is code and has no diff as an unmerged draft. D-FLEET-50 option A is that row (recommended, code, `tools/launchd/**`, no diff). A draft costs only a diff, while each NONE fire burns an opus controller and a judge. Drafts were built before rulings at iterations 82–90 (#2141, #2143, #2150). "The ticket is already in the queue" can be read as a rationale that holds equally when a ledger row is queued. The hazard is real: the `mktemp` fall-through corrupted a shared checkout at iteration 155.

Why it sustains anyway: the row's own question is "May the fleet fix a harness defect it found first-hand, with no product-mission ticket?" Building the draft answers that by acting. `gate-2-pick.md` makes the fleet queue open tickets only and forbids self-sourcing; the step-screen precedents all began from a ticket; `ailang mission ticket file` refuses the fleet mission. The draft-without-ticket reading is the weaker one, but it is a reading, not a certainty — hence 60%.

## First-party checks

- `ailang mission ticket open --json` vs `iteration159/tickets.json` (signature, slots_lost, last_seen, blocking): 21 and 21, identical; none routable as a mechanical in-scope fix.
- `scripts/mission_decisions.sh --check`: valid, 50 rows; `--open`: D-FLEET-44, 45, 46, 48, 49, 50, 51.
- `tools/launchd/test_mission_base.sh:16`: still the unguarded `mktemp -d`; the file's only `mktemp`; last commit `fcc3d3481`.
- `git log f2173a3ae..origin/dev -- tools/launchd scripts/hooks`: empty.
- Check runs on `55ed656ff`: only in-progress or queued, none failed; no harness-scope red.

## Evidence errors

None material. gates.md names origin/dev `f45ac8d50` at Gate 1; the tree is at `55ed656ff` after the 159 merge, which gates.md itself records. Not re-verified by the judge: the "10 pending" count at `f45ac8d50`.
