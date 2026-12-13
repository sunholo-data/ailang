# M-FLEET-IDLE-PRECHECK-COST — the fleet idle record survives an absent required context; expiry, dev-red input and re-screen cap park for Mark

**Status**: Implemented — D-FLEET-54 = A ruled build (M1 + M2, iteration 197). Cause 3 dropped by the ruling.
**Target**: v1.0.1
**Priority**: P2. Avoidable fleet NONE fires cost 12,389 s of opus controller time over the arm's 9 live days (measured below).
**Estimated**: 0.5 day for the build scope (cause 3). The decision rows cost nothing to file.
**Dependencies**: None for the build. Causes 1 and 2 and the re-screen cap wait on Mark's rulings (proposed D-FLEET-54/55/56).
**Planner-Lane**: codex:gpt-6.2-sol
**Ticket**: fleet queue, signature `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` (attended, for Mark, 2026-12-11)
**Governing ruling**: D-FLEET-49 = A (Mark, attended 2026-12-01), `design_docs/fleet-mission.md:203`

## Ruled build (D-FLEET-54 = A, Mark, attended 2026-12-13)

Built as ruled, in two milestones. (1) Fleet idle records expire after 7 days (`604800` s); product missions keep 24 h. (2) The fleet fingerprint hashes dev's required-check rows only while an open PR with head `fleet/*` exists. The fire's own record PR cannot appear at any call site: the pre-check runs before the fire, `--snapshot` before the controller, and `--record` reads no PRs. Otherwise it writes the one row `required-gated no-open-fleet-pr`, reads no protection or check-runs, and shows `required=gated`. A failed, empty or truncated PR list refuses, and the fire runs in full. (3) An expired fleet record whose inputs still match makes the fire a sonnet re-screen (`claude:claude-sonnet-5-5`, 1200 s, one attempt, read-only, prompt in the driver). The driver records a single exact NO through `--record`. YES or unclear records nothing, and the next scheduled fire runs in full. **Cause 3 (the 40-commit lookback and `absent` token) was dropped by the ruling and not built**; the "Build scope (cause 3 only)" section below is historical. The accepted blind spot: with no fleet PR open, a new required red on dev no longer wakes the fleet; it waits for another input or the 7-day expiry. Interpretations of the ruling's words are listed in the [iteration-197 plan](../../fleet-mission-evidence/iteration197/plan.md) §1.

**When it takes effect (judge finding, iteration 197).** Every path above starts from an existing fleet idle record, and Gate 5 still writes one only after a full fire with no failed probe, controller or role fallback (D-FLEET-45 = B kept that rule). While the codex lanes are over their daily ration, every full fleet fire hands its planner and executor to Anthropic lanes and cannot record, so none of the three paths is reached (measured: iterations 194–197, no record file on disk). The change starts working at the first judged-NONE fire after codex is back in ration. Once a record exists, re-screens keep it alive on their own, because the driver writes their record and the fallback rule does not apply to them.

**Re-screens chain (judge finding, iteration 197).** A re-screen NO refreshes the record, so while every input stays unchanged the fleet runs one sonnet re-screen a week and no full fire. Full-fire-only duties (the weekly external-issue sweep, the bookkeeping-issue rotation) then wait for the next input change. The ruling accepts this bound ("a misjudged sonnet NO is bounded by the next input change").

**Revision 1 (round-1 quorum BLOCKED, astra and neon).** Draft 1 folded "only pending runs"
into `absent`, which turned a fail-open refusal into a stable token. Pending is now a
separate refusal (Build scope item 2), with its own tests (T-pending rows) and an explicit
answer on authorization (*Is `absent` within D-FLEET-49?*).

Every fact here was re-derived at `origin/dev` = `4c791a908` on 2026-12-12. The command and
output behind each one are in the [Verification Log](#verification-log), cited as **V*n***.

## Problem

D-FLEET-49 = A defined the fleet idle arm. Its inputs are *"the open-ticket set (signature,
slots_lost, last_seen), ledger statuses, allowlisted directives and dev's required-check
verdict, promoted only after a judged NONE, with the product missions' 24-h expiry forcing a
full fire"*. It landed in `6b460bdfd` on 2026-12-02 (**V1**). Mark's ask on 2026-12-11 was "if
nothing to do, it shouldn't spend so long deciding". Three defects in the idle pre-check
defeat that.

### Cause 1: the 24-h expiry forces a full fire on unchanged inputs

`tools/launchd/mission-control.sh:1838-1840` deletes the record once `_mi_age -gt 86400` and
logs `no-pick idle record expired — proceeding with a full fire`. It never computes the
fingerprint, so an unchanged input set still pays for a full iteration. The block serves
product missions and the fleet alike (the guard at `:1826` excludes only `triage`). Measured:
`[2026-12-11 10:53:53] fleet: no-pick idle record expired` (**V2**). The record it expired
was the 12-10 10:04 snapshot `525e96af…`. That record had just matched three times in a row
(12-10 16:53, 22:53 and 12-11 04:53, all `nothing changed … idle, nothing spent`). Iteration
190 then spent 2,643 s to reach NONE (**V3**, **V4**). The expiry is part of D-FLEET-49's text.

### Cause 2: dev's required-check verdict wakes the fleet on unrelated CI churn

`fleet_required()` (`tools/launchd/lib/idle-fingerprint.sh:215-272`) emits one
`required ["<context>","green|red"]` row per required context into the hash (`:350`). Any
required-context flip on dev therefore changes the fingerprint, whether or not the flip
touches fleet work. Measured wakes where the only change in the logged summary was `red=`
(**V2**):

- 12-06 00:29, `red=1 → 0`. Iteration 175 recorded "only dev's docs-gate went green".
- 12-10 03:12, `red=0 → 1`. Iteration 188.
- 12-10 10:03, `red=1 → 0`. Iteration 189. The hash returned to exactly `525e96af…`, the
  12-09 20:27 record, so every other row was byte-identical.

All three were judged NONE (**V4**). dev's required-check verdict is part of D-FLEET-49's text.

### Cause 3: the snapshot dies when a required context has no run in the 8-commit lookback

`fleet_required()` walks `git rev-list --first-parent --max-count=8` (`:227`). A context with
no completed run in those 8 commits stays `null`, and `:267-271` dies with `required contexts
unresolved after dev lookback`. The snapshot fails, so the fire cannot record a NONE, and the
next fire runs in full because no record exists. Measured:

- 12-11 10:54:48, iteration 190: `no idle snapshot this fire (rc=1: … unresolved: docs-gate)`.
  Iteration 190 then committed an addendum, "idle fingerprint NOT recorded". At 17:38,
  iteration 191 logged no pre-check line and ran a full fire (1,968 s) (**V2**, **V5**).
- 12-06 14:22 (`unresolved: test, lint, build, docs-gate, checks`) and 12-06 21:18
  (`unresolved: docs-gate`) failed the same way (**V2**).

**Why docs-gate goes missing.** The docs workflow's `push` trigger is path-filtered
(`.github/workflows/docusaurus-deploy.yml:4-20`: `docs/**`, `prompts/**`, `llms.txt`,
`CHANGELOG.md`, the workflow file, `internal/**`, `cmd/**`, `go.mod`, `go.sum`, `web/**`).
The fleet's record commits (`design_docs/**`, `.ailang/**`) match none of these. The only
other dev run is the daily `schedule` (`:27-29`; dev is the default branch, **V6**), which
lands on whichever commit is the tip when it fires. At the 10:54 fire, the newest 18
first-parent commits had no docs-gate run. The 19th, `2da4e5644`, had one, from a `schedule`
event (**V7**). Why the 12-06 14:22 case failed was not measured. Five contexts were
unresolved, including `ci.yml` jobs, which are not path-filtered; the likely cause is a
burst push with an in-progress head. Under this design that case stays a pending refusal
unless a completed run lies within 40 commits.

**The product-mission arm does not have this defect.** `fleet_required` has one call site,
inside `if [ "$fleet" -eq 1 ]` (`:274-276`). The product arm reads only the tip's check-runs
and emits `red <name>:<conclusion>` rows for red conclusions (`:283-294`). It has no lookback
and no unresolved state (**V8**).

### What the three causes cost

With 0 open tickets the fleet already exits before any probe (`mission-control.sh:1779-1781`;
seen 12-11 22:03:59, **V2**), so the cost arises only when tickets are open but unworkable.
The ticket asked for 14 days, but only 9 exist: the arm landed 12-02 21:25 (`6b460bdfd`), and
the log starts 12-03 14:08. Each NONE fire is joined to its wake line and elapsed time
(**V2**–**V4**):

| Iter | Fire start (local) | Why the fire ran | elapsed_s | Avoidable by |
|---|---|---|---|---|
| 173 | 12-05 04:56 | no record (172 was a pick): first NONE | 1911 | (none, by design) |
| 174 | 12-05 17:27 | `inputs changed`, tickets 12→13 | 3701 | (none, real change) |
| 175 | 12-06 00:29 | `inputs changed`, only `red` 1→0 | 1700 | **cause 2** |
| 177 | 12-06 14:21 | no record (176 landed) | 3411 | (none) |
| 179 | 12-07 04:58 | no record (178 landed) | 1479 | (none) |
| 185 | 12-09 00:58 | no record (184 built #2689) | 454 | (none) |
| 188 | 12-10 03:12 | `inputs changed`, only `red` 0→1 | 3071 | **cause 2** |
| 189 | 12-10 10:03 | `inputs changed`, only `red` 1→0 | 3007 | **cause 2** |
| 190 | 12-11 10:53 | `record expired` | 2643 | **cause 1** |
| 191 | 12-11 17:38 | no record: 190's snapshot died | 1968 | **cause 3 + 2** |

That is 10 NONE fires, 5 of them avoidable: 12,389 s, about 3.4 h of `claude-opus-5-5`
controller time plus a judge each. Five fires were skipped as IDLE in the same window. Cause 2
accounts for 7,778 s and cause 1 for 2,643 s. Fixing cause 3 alone would not have saved 191,
because its `red=1` differed from 190's `red=0` anyway. Today all six required contexts on that
tip (`b9da179b6`) read `success` (**V9**), which suggests the red was transient; that was not
measured further. Cause 3's value is that it lets the idle record work at all on days with a
design_docs burst: two of the ten NONE fires (177 and 190) could not record.

## Routing

- **Cause 3: build now** (fleet Authority, `tools/launchd/**`). It is mechanical, and the
  case that it stays within D-FLEET-49 is argued in its own subsection below.
- **Cause 1 (expiry) → D-FLEET-54, and cause 2 (dev required-check input) → D-FLEET-55.**
  Each changes a clause of the attended D-FLEET-49 ruling, which the loop may not overrule.
- **Re-screen cap → D-FLEET-56.** Model choice and budget are policy class (HD-2a,
  `fleet-mission.md:99`).

## Build scope (cause 3 only)

### Behaviour change, in `fleet_required()` only

1. **Lookback 8 → 40.** Set `FLEET_REQUIRED_LOOKBACK=40` as a constant in the helper, not an
   env var. Use it in the `rev-list --max-count` and in the history-shape guard (`NR>8` →
   `NR>40`). The walk still stops at the first commit where every context has a verdict, so a
   normal fire reads 1–2 commits. Over the last 120 first-parent dev commits, the longest run
   with no docs-gate was 21 (positions 5→26, **V10**). One check-runs read takes about 0.6 s
   (**V10**), so the 40-commit worst case is about 25 s, inside the driver's 180-s
   `_mc_bounded` (`mission-control.sh:1844`, `:2595`).
2. **Absent and pending are two different states. Only absent becomes a verdict.** Each
   entry in `verdicts.json` gains a `seen` flag. The per-SHA jq sets `seen=true` whenever that
   commit has at least one run whose `name` equals the context, whatever its `status`. The
   verdict rule itself is unchanged: a verdict is set only when every matching run on that
   SHA is `completed` (`:260-262`, **V17**). After the walk, a context whose verdict is
   still `null` is handled like this:
   - **`absent`**: no matching run of any status in the whole walked window, and the walk
     covered the full lookback (`seen=false`). The context gets the verdict `"absent"`, and
     its row is `required ["docs-gate","absent"]`. This is a third token. It is not
     `green`, so the `red` count (`grep -c ',"red"\]$'`) does not include it.
   - **pending**: at least one matching run was seen in the window, but none ever resolved
     to a completed verdict (`seen=true`). The helper refuses, exactly as it does today, with
     a new and distinct message: `required context pending after dev lookback: <ctx>`. The
     snapshot or pre-check fails, and the fire runs in full.

   Fail-open is the right side for pending. A run in progress is a verdict that is about to
   exist, and its result may differ from the last record. Hashing it as a stable token would
   let a newly started red run match yesterday's record and skip a fire. That is the defect
   the round-1 quorum found in the first draft, which folded pending into absent. An absent
   context has no such run: nothing is about to report, and the first run that does appear
   is a transition out of `absent`, which wakes the next fire.
3. **The summary line gains ` absent=N`**, appended after `red=`. A log line that reads
   `required=6 red=0` must not look like all-green while one context has no verdict. Nothing
   parses these fields: the driver reads only the hash (`${…%% *}`) and the trailing `at=`
   (**V11**), and `--record` rewrites only `inbox=` (`:88`).
4. **Anti-vacuity: refuse rather than fabricate absence.** These cases are read failures.
   They exit 1, the driver runs a full fire, and fail-OPEN holds:
   - Zero required contexts. Already refused: `invalid required contexts` at `:221-223`,
     test `'{"contexts":[]}'`.
   - **New:** zero check-runs across every commit walked → die `no check runs on dev in the
     last N first-parent commits`. An auth or scope regression that returns empty pages must
     not make every context `absent` and hash identically forever.
   - **New:** every required context `absent` → die `no required context resolved in the
     lookback`. A renamed workflow or a protection-roster typo is not an idle state.
   - **New:** the walk ended short of the lookback (history shorter than 40, as in a shallow
     clone) with a context still unresolved → die `dev history shorter than lookback`.
     Absence may be claimed only over a full window. A shorter history that resolves every
     context stays valid; the existing test `dev SHA alone` keeps its 1-commit history.

   The checks run in this order, so the most specific message wins: short history → pending
   → zero check-runs → assign `absent` → all absent.

**Interaction with the pending-sibling / busy-tip machinery.** The comment at `:234-235`
states the existing rule: "A completed sibling cannot settle a context while any matching run
on the same tip is still pending". In code, a pending match leaves the verdict `null` at that
SHA, and the walk moves to the next older commit (**V17**). `busy_tip` in
`tools/launchd/test_mission_fleet_idle.sh` (`:277-316`, run at `:610`) asserts five things
today (**V18**):
1. In-progress `checks` beside a completed one, plus a failed `test (extra)`, on the two
   newest of three commits, hashes like the standing-red base and reads all three tips in
   order.
2. A non-required red `SonarCloud Code Analysis` changes nothing.
3. A completed-only tip reads one commit.
4. A `timed_out` test plus a queued `checks` gives `required=2 red=2`: each context resolves
   on its own.
5. A pending run over a green older tip does not read as red.

None of this changes. Verdicts still come only from all-completed SHAs, and the walk still
descends past a pending SHA. The pending sighting now also sets `seen=true`, which matters
only if the context never resolves in the window. Every `busy_tip` case resolves within 3
commits, so the arm stays green; its only edit is the ` absent=0` suffix. With a lookback of
40, the same rule can also reach a completed run at commits 9–40 behind pending commits 1–8.
That is today's rule with a longer reach, and it applies only to states in which today's
helper dies (next subsection).

### Is `absent` within D-FLEET-49, or a change to it?

D-FLEET-49 = A lists the input as **"dev's required-check verdict"**. The ruling's text says
nothing about a context that did not run. Today's die-on-unresolved is an implementation
choice from `6b460bdfd`, not a clause of the ruling.

**Judgement: this is a representation of the input, not a change to it.** The argument rests
on one invariant, and every part of it is checkable:

1. **The output does not change wherever today's helper produces one.** The new walk reads
   the same first 8 commits in the same order, because the 8-commit list is a prefix of the
   40-commit list (**V19**). It applies the same per-SHA rule with the same early exit. So
   any input on which today's helper resolves every context within 8 commits yields
   byte-identical rows, and therefore the same hash. The ` absent=N` suffix sits outside the
   hash, because the driver compares only `${…%% *}` (**V20**).
2. **The only states that map to `absent` are states in which today's helper dies on every
   fire.** A context with zero matching runs in 40 commits has zero in the first 8, so
   today it stays `null` and `:267-271` refuses. The `read_refusals` arm asserts exactly that
   (`required contexts unresolved`, **V18**). In those states the fleet cannot idle at all
   today. No fire that idles today is newly skipped, and no verdict that idles today is
   reinterpreted.
3. **Every transition into or out of `absent` changes the hash.** Absent↔green and
   absent↔red change the token in a row that is part of the hash input, so the next fire
   wakes.
4. **Pending stays a refusal** (item 2). A run about to report can never be hashed as a
   stable state.

The concession: the change does newly skip fires. That is its purpose. Each one is a fire
where every input, including "no run of this check in 40 commits", equals the judged-NONE
record. If Mark or the final quorum read a never-run check as outside "dev's required-check
verdict", the fallback is to move cause 3 into a fourth decision ask. The build would then
shrink to the pending/absent message split and the tests; the doc names no default beyond
today's behaviour.

**Determinism.** A row holds the verdict token, never its SHA. Equal per-context conclusions
give identical rows whatever the tip, so a daily schedule run that repeats `success` changes
nothing. **Residual risk.** A red docs-gate run that appears and then leaves the 40-commit
window between two fires that both read `absent` would be masked. That needs at least 40
first-parent commits with no docs-gate run inside one 6-h fire interval. The measured maximum
gap is 21, and the expiry (or whatever D-FLEET-54 sets) still bounds it.

**Alternatives rejected.** (a) A longer lookback with no absent token: it still dies on a
longer burst. (b) The newest run per context via the Actions API: protection gives only
context names, so mapping them to jobs couples the helper to the workflow layout and misses
non-Actions checks. (c) Absent as green: the confusion the constraint forbids.

### Files

| File | Change |
|---|---|
| `tools/launchd/lib/idle-fingerprint.sh` | `fleet_required()`: lookback constant, per-context `seen` flag, absent verdict, four new refusals (short history, pending, zero runs, all absent), ` absent=N` in the fleet summary line. Header comment updated. |
| `tools/launchd/test_mission_fleet_idle.sh` | git shim argv `--max-count=8` → `40`. Replace the `required context unresolved after eight tips` row (`:356-363`). Add arm `absent_context`. Update the 6 `red=N'` summary patterns for ` absent=N`. |
| `tools/launchd/testdata/idle-fingerprint-fleet/` (new) | Real API fixtures: `checks-b9da179b6.json`, `checks-62f080718.json`, `checks-empty.json`, `protection.json`, plus `PROVENANCE` (commands, date, SHAs). |
| `tools/launchd/test_mission_idle_fingerprint.sh` | Product arm. **No change expected.** It must stay green unmodified (regression guard). |
| `changelogs/unreleased/2026-12-12-fleet-idle-absent-required-context.md` | `### Fixed` fragment. |
| `design_docs/planned/v1_0_1/m-fleet-idle-precheck-cost.md` | This doc. Move to `implemented/` at landing. |

Not touched: `tools/launchd/mission-control.sh` (expiry and routing wait on rulings),
`.github/workflows/**` (a `design_docs/**` push path would hide the symptom, is out of fleet
scope, and spends CI), `go.mod`, and the language core.

### Fixtures: generated by the real API, checked in as produced

```bash
# The exact call the helper makes. Output saved byte-for-byte.
gh api --paginate 'repos/sunholo-data/ailang/commits/b9da179b694284c906d87506cbb132b42ba5b2aa/check-runs?filter=latest&per_page=100' > checks-b9da179b6.json   # docs-gate ran: success
gh api --paginate 'repos/sunholo-data/ailang/commits/62f080718f2f0cf4400a71adb5e2f461cdc059f6/check-runs?filter=latest&per_page=100' > checks-62f080718.json   # docs-gate did NOT run (19 other runs)
gh api 'repos/sunholo-data/ailang/commits/62f080718f2f0cf4400a71adb5e2f461cdc059f6/check-runs?filter=latest&per_page=100&check_name=no-such-check' > checks-empty.json  # the API's own empty page
gh api repos/sunholo-data/ailang/branches/dev/protection/required_status_checks > protection.json   # contexts: test lint build docs-gate checks race-core
```

`checks-empty.json` is the real API's empty-page bytes, `{"total_count":0,"check_runs":[]}`
(**V12**). It is not hand-typed. The red variant for T5 comes from a `jq` transform applied in
the test to the checked-in `checks-b9da179b6.json`. So does the in-progress variant `PEND`
for the T-pending rows. This follows the existing `sed 's/"failure"/"success"/'` rows, and the
transforms live in the test where a reader can see them. Before commit, scan each fixture for
token-shaped strings (URLs and output summaries are the only free text).

### Test plan (new arm `absent_context` plus edits; each row names the mutation it kills)

The shim serves `$FIX/checks.<sha>`. Real fixtures are copied in under their real 40-hex SHAs,
and the 38 synthetic history SHAs (`printf '%040d'`) are served copies of a real fixture.

| # | Setup | Assertion | Kills mutation |
|---|---|---|---|
| T1 | real protection; history = [b9da…] | `required=6 red=0 absent=0`; exactly 1 check read | name matching that reads another field (`.app.slug`, `check_suite`) on real shapes; walk that does not stop when all resolve |
| T2 | history = [62f0…, b9da…] | docs-gate row `green`, `absent=0`, 2 reads in order | walk that stops after the tip; missing treated as absent before the window is exhausted |
| T3 | history = 62f0… plus 39 copies of it (40 total) | rc 0; row `required ["docs-gate","absent"]`; `absent=1 red=0`; 40 reads | lookback left at 8 (shim argv refuses `--max-count=8`); the `die` kept; absent written as `green`; absent counted as `red` |
| T4 | T3 twice, then commit 40 served `checks-b9da…` | the first two are `assert_unchanged`; the third is `assert_changed` (absent→green) | hash that omits the verdict token; absent and green collapsed to one row |
| T5 | T3, then commit 40 served the jq-red transform of `checks-b9da…` | `assert_changed`; `red=1 absent=0` | absent→red unseen; red summary miscounted |
| T6 | 40 commits all served `checks-empty.json` | refused, `no check runs on dev` | anti-vacuity guard removed (all six would read `absent` and hash stably) |
| T7 | protection rewritten to `["docs-gate"]`, 40 × `checks-62f0…` | refused, `no required context resolved` | all-absent guard removed |
| T8 | history = [62f0…] only (shallow) | refused, `dev history shorter than lookback` | absence claimed on a truncated walk |
| T9 | history of 41 lines | refused, `dev history malformed` | upper bound on history shape left at 8 or removed |
| T-pending | all 40 commits served `PEND` = `jq '(.check_runs[] \| select(.name=="docs-gate")) \|= (.status="in_progress" \| .conclusion=null) \| .'` of `checks-b9da…` (transform written in the test) | refused, `required context pending after dev lookback: docs-gate`; stderr has NO `absent`; no pending file in snapshot mode | pending folded into absent (the round-1 defect); pending verdict taken from a null conclusion; pending refusal message merged with the absent/unresolved path |
| T-pending-then-absent | tip served `PEND`, the other 39 served `checks-62f0…` (zero docs-gate runs) | refused with the same pending message, not `absent=1` | `seen` reset per commit or taken from the oldest commit only (any pending sighting anywhere in the window must block `absent`) |
| T10 | existing `busy_tip`, `required_transitions`, `read_refusals`, `snapshot_promotion` | stay green with the ` absent=0` suffix the only edit | regressions in pending-sibling, roster and refusal handling; `seen` leaking into the verdict rule |
| T11 | `--driver snapshot` with the T3 fixtures | log `fleet: idle snapshot taken … absent=1` and a pending file present | snapshot block still treating absent as a failure |

Mutation-test the new rows (memory: *mutation-test your own tests*). Copy the helper to a
scratch path, apply each mutation in the "Kills" column there, and point the test at it.
Each listed row must go red. Never use `git checkout <file>` to revert.

### Done-gate

1. `make test-launchd-drivers` green. It runs both idle suites under `/bin/bash` 3.2
   (**V13**). Bash 3.2 only: no `declare -A`, no `${v,,}`, no `mapfile`.
2. Mission-loop-change pre-flight: `MISSION_DRY_RUN=1` for the fleet profile, healthy and
   degraded (with a bogus executor model, `mission-control.sh:2155-2156`). The dry run exits
   at `:2164`, before both the pre-check and the snapshot (**V15**). It proves the wiring,
   not this change, which is why step 3 exists.
3. Live read-only smoke. Run the bare helper (read mode writes no state) against a scratch
   clone, with `MISSION_NAME=fleet`, `MISSION_REPO`, `MISSION_WORKDIR`, `MISSION_DOC` and
   `MISSION_GH_ISSUE` set. Expect a 64-hex line ending in `absent=N`. If a required run is
   in progress, the only acceptable refusal is the pending message; re-run once after it
   completes. Record the line in the iteration evidence.
4. The first live fleet fire after landing (bounded: one fire, about 6 h) logs no
   `unresolved after dev lookback` in `/tmp/ailang-mission-fleet.log`.

## Decision asks for Mark (proposed ledger rows)

Each row can be ruled on its own. If D-FLEET-56 = A, keeping the 24-h expiry becomes cheap.
The IDs are proposals; the controller files the next free ones.

**D-FLEET-54 (proposed): Does the fleet idle record still expire after 24 h?** Evidence:
iteration 190 (2,643 s, NONE) woke only on `record expired`, after three straight matches.
Mark asked on 12-11 for an unchanged set to "idle for free regardless of age". D-FLEET-49
made the expiry the bound on "a missed wake if an input is left out", for example a dev
landing that makes a ticket workable without changing any of its fields.
- **A:** no expiry for the fleet. The record lives until an input changes. Product missions
  keep 24 h. Consequence: zero expiry fires. The left-out-input risk becomes unbounded, and
  an input missed from the fingerprint stays missed until some other input moves.
- **B (recommended):** fleet expiry of 7 days (`604800`); product missions keep 24 h.
  Consequence: expiry fires drop about 7×, to one a week, and the D-FLEET-49 safety bound
  survives, longer.
- **C:** keep 24 h, but an expired fire only re-screens under the D-FLEET-56 cap. The driver
  computes the fingerprint first and flags the fire `rescreen` when it equals the expired
  record. Requires D-FLEET-56 = A or B.
- **D:** no change.
- **Default if unanswered:** D. The loop keeps one full opus fire per 24 h of unchanged inputs.

**D-FLEET-55 (proposed): Should dev's required-check verdict stay a fleet idle input?**
Evidence: wakes 175, 188 and 189 changed only `red=`, were all NONE, and cost 7,778 s. No
fleet PR was open when any of them started (**V14**). The one red change that preceded
productive work (12-09 13:04, then 186 landed #2689) came while #2689 was open. Dev red
matters to the fleet when it blocks a fleet PR (Gate 1, D-FLEET-52).
- **A:** drop the input from the fleet fingerprint. Consequence: cause 2 is gone. A new dev
  red inside fleet scope (D-FLEET-52 work) is seen only when another input moves or the
  record expires.
- **B (recommended):** hash the `required` rows only while a fleet PR (head `fleet/*`, not
  this fire's own record PR) is open. Otherwise write one constant row,
  `required-gated no-open-fleet-pr`. Consequence: on the measured data, 175, 188 and 189
  idle, and the 12-09 13:04 wake still fires. It costs one `gh pr list` read, which fails
  open. With no PR open it also skips the lookback walk, so cause 3 cannot bite then.
- **C:** keep the input but debounce it: a context counts red only if its newest two
  completed runs on dev are red. Consequence: filters single-run flakes. Still wakes on real
  unrelated reds.
- **D:** no change.
- **Default if unanswered:** D. Every required-context flip on dev keeps waking a full fire.

**D-FLEET-56 (proposed, HD-2a policy class): Cap a fire whose only purpose is a re-screen?**
Evidence: the re-screen NONE fires above ran 1,700–3,071 s on `claude-opus-5-5`. The NONE
judge already runs on sonnet (iteration 173: "judge sonnet NONE 80%").
- **A (recommended):** when the pre-check flags `rescreen` (inputs equal to the expired or
  last record), run the controller on the sonnet lane with a 20-min budget, scoped to "is any
  open ticket now workable?". A YES writes no record and leaves the next scheduled fire to run
  in full on the normal opus lane. Consequence: a rescreen costs about a third of a full fire.
  The risk is a misjudged NO, bounded by the next input change.
- **B:** keep opus but cap the budget at 20 min for `rescreen` fires.
- **C:** no change.
- **Default if unanswered:** C.

## Conflict surface and risks

- **Shared helper.** The product arm shares the file but not `fleet_required()`. The summary
  change touches only the fleet `line=` branch (`:355`), not the product line (`:358`).
  `test_mission_idle_fingerprint.sh` must pass unmodified.
- **Records already on disk.** The fleet record holds hash + summary only. After the build,
  the first fire hashes new rows (an absent token is possible, and the summary format
  changes), so it wakes once. That one fire is expected; do not chase it.
- **Concurrent edits.** Fleet iterations 176 and 178 both edited this helper (`e83605d21`,
  `5179f651a`, **V1**). Rebase onto origin/dev before building, and check
  `gh pr list --search 'head:fleet/ idle'` for an open sibling.
- **Pending-sibling / `busy_tip` machinery** (`idle-fingerprint.sh:234-264`, test `:277-316`). The
  verdict rule and the walk past a pending SHA are untouched; `seen` is a side flag read only
  after the walk. `busy_tip` must stay green with the ` absent=0` suffix as its only edit
  (T10). If the build needs any other change to `busy_tip`, the pending semantics moved: stop
  and re-review.
- **API budget.** A worst-case walk is 40 calls per snapshot or pre-check, about 4 fires a
  day. Negligible against the 5,000/h REST quota.
- **Unchanged for product missions:** expiry (24 h), the tip-only red rows, the nightly-rig
  rows, `head` row exclusions, the inbox and record semantics, and the snapshot placement.

## Verification Log

| # | Claim | Command (run 2026-12-12 at `4c791a908` unless noted) | Observed |
|---|---|---|---|
| V1 | Fleet arm landed 12-02; later helper edits | `git log origin/dev --format='%h %ad %s' -- tools/launchd/lib/idle-fingerprint.sh \| head -8` | `6b460bdfd 2026-12-02 21:25 fleet i162: idle fingerprint for the fleet mission (D-FLEET-49)`; later `e83605d21` (12-06), `5179f651a` (12-06) |
| V2 | Driver wake/skip lines | `grep -nE 'no-pick idle record expired\|inputs changed since\|nothing changed since\|no idle snapshot this fire\|idle snapshot taken\|no open tickets' /tmp/ailang-mission-fleet.log` | 40 matching lines, 12-03 14:38 → 12-12 00:10. Includes `1246:[2026-12-11 10:53:53] … record expired`, `1255:[… 10:54:48] … unresolved: docs-gate`, `558:[12-06 14:22:04] … unresolved: test, lint, build, docs-gate, checks`, `610:[12-06 21:18:59] … unresolved: docs-gate`, `1341:[12-11 22:03:59] fleet: no open tickets`. Positive control for "191 had no pre-check line": `sed -n 1300,1309p` shows `17:38:05 fleet: 12 open ticket signature(s)` followed directly by quota/gate lines and `17:38:56 idle snapshot taken`, with no expired/changed/nothing line between. |
| V3 | Elapsed per fire | `grep -E '2026-12-(0[3-9]\|1[0-2])' ~/.ailang/state/mission-fleet-slot-verdicts.log` | e.g. `2026-12-11T10:37:54Z verdict=COMPLETED … elapsed_s=2643`, `2026-12-11T17:10:51Z … elapsed_s=1968`; 5 `verdict=IDLE` rows (12-05, 12-09, 12-10 ×2, 12-11). Times are UTC; driver log is local (UTC+1). |
| V4 | Which fires were NONE | `git log origin/dev --since=2026-12-03 --format='%ad %s' --date=format-local:'%Y-%m-%d %H:%M' \| grep -E 'fleet-mission\): iteration'` | NONE: 173, 174, 175 ("only dev's docs-gate went green"), 177, 179, 185, 188, 189, 190, 191. Positive control: picks in the same output (176, 178, 180, 182, 184, 186 LANDED/built). |
| V5 | 190 addendum | same output as V4 | `2026-12-11 11:19 … iteration 190 addendum — idle fingerprint NOT recorded (docs-gate unresolved over 8-commit dev lookback)` |
| V6 | dev is the default branch; workflow triggers | `gh api repos/sunholo-data/ailang --jq .default_branch`; `sed -n 1,40p .github/workflows/docusaurus-deploy.yml`; `grep -n docs-gate` same file | `dev`; push `paths:` list at lines 7-20; `schedule: cron '0 6 * * *'` at 27-29; job `docs-gate:` at line 309 |
| V7 | docs-gate absent from 18 commits before the 10:54 fire | loop over `git rev-list --first-parent --max-count=40 --before='2026-12-11 10:54' origin/dev`, `gh api …/check-runs?filter=latest&per_page=100 --jq '[.check_runs[]\|select(.name=="docs-gate")\|.conclusion]'`, stop at first hit | positions 1-18 (`62f080718` … `0b83b0a5d`) `[]`; position 19 `2da4e5644` `["success"]` (positive control). `gh api …/actions/runs?head_sha=<2da4e5644>` → `Deploy Documentation to GitHub Pages/schedule, Build and Release/push, CI/push` |
| V8 | Product arm never calls `fleet_required` | `grep -rn fleet_required tools/launchd scripts` | exactly `idle-fingerprint.sh:215` (definition, the positive control) and `:276` (inside `if [ "$fleet" -eq 1 ]`, `:274`) |
| V9 | Required roster; tip `b9da179b6` all green today | `gh api repos/sunholo-data/ailang/branches/dev/protection/required_status_checks --jq .contexts`; check-runs for `b9da179b6` filtered to those names | `["test","lint","build","docs-gate","checks","race-core"]`; all six `success` |
| V10 | Gap length and call latency | 10 timed `gh api --paginate …/check-runs` calls; positions of docs-gate in the newest 120 first-parent commits via `…&check_name=docs-gate --jq .total_count` | `10 calls: 6s`; positions `1 3 5 26 27 29 … 116`, so the largest gap is 5→26 (21 commits) |
| V11 | No consumer parses summary fields | `grep -rn -e ' red=' -e ' required=' tools/launchd/mission-control.sh tools/launchd/lib/idle-fingerprint.sh .claude/skills/mission-control scripts/mission_*.sh` | only `idle-fingerprint.sh:355` and `:358`, the writers and the positive control |
| V12 | Real empty page | `gh api 'repos/sunholo-data/ailang/commits/62f080718/check-runs?filter=latest&per_page=100&check_name=no-such-check'` | `{"total_count":0,"check_runs":[]}` |
| V13 | Which tests the done-gate runs | `grep -o 'test_mission_fleet_idle.sh\|test_mission_idle_fingerprint.sh' make/test.mk \| sort \| uniq -c`; `sed -n 144,170p make/test.mk` | each present once in `LAUNCHD_SUITES`; target runs `tools/launchd/lib/run-suites.sh` under `/bin/bash` |
| V14 | Open fleet PRs around the red wakes | `gh pr list --repo sunholo-data/ailang --state all --search 'head:fleet/ created:2026-12-04..2026-12-12' --json number,headRefName,createdAt,closedAt` | #2689 open 12-08T16:58Z → 12-09T12:54Z (spans the 12-09 12:04Z wake). Before 175 (12-05 23:29Z): #2645 closed 17:16Z, #2646 created 23:35Z. Before 188 (12-10 02:12Z): #2697 closed 12-09 19:51Z, #2699 created 02:18Z. Before 189 (09:03Z): #2699 closed 02:39Z, #2701 created 09:08Z. |
| V15 | Dry run exits before pre-check and snapshot | `grep -n MISSION_DRY_RUN tools/launchd/mission-control.sh` | `:1827` pre-check guard `!= 1`; `:2164` dry-run exit; snapshot block starts `:2582` |
| V16 | Commits per day on dev (why 8 is too small) | `git rev-list --first-parent --count --since/--until` per day, 12-03..12-11 | 48, 13, 36, 63, 23, 18, 30, 10, 25 |
| V17 | Per-SHA verdict stays `null` while any matching run is non-completed; the walk then continues | `sed -n 234,237p` and `sed -n 257,262p tools/launchd/lib/idle-fingerprint.sh` | `# A completed sibling cannot settle a context while any matching run on the same tip is still pending.`; `if jq -e 'all(.[]; .verdict!=null)' … then break; fi`; `if ($matches\|length)>0 and all($matches[]; .status=="completed") then .verdict = … else . end` |
| V18 | `busy_tip`, `read_refusals`, `required_transitions` pass today; what they assert | `for a in busy_tip read_refusals required_transitions; do /bin/bash tools/launchd/test_mission_fleet_idle.sh --helper $a; done`; `grep -n 'assert_\|case "$now"\|case "$good"\|cmp -s'` over lines 277-316 | `PASS Fleet helper — busy tip and non-required red`, `PASS … read refusals / empty ticket array`, `PASS … required red / green / roster` (5 s total). Assertions at `:287` (busy tip with standing red), `:288` (reads all three tips in order), `:292` (non-required red), `:296-297` (dev SHA alone, one read), `:303` (`required=2 red=2` per context), `:309` (all-green tip), `:315` (busy tip over a green older tip). `read_refusals` `:362` asserts `required contexts unresolved` after eight empty tips |
| V19 | The 8-commit walk is a prefix of the 40-commit walk | `diff <(git rev-list --first-parent --max-count=8 origin/dev) <(git rev-list --first-parent --max-count=40 origin/dev \| head -8) && echo PREFIX-IDENTICAL`; control: same diff against `origin/dev~1` | `PREFIX-IDENTICAL`; control prints `CONTROL-DIFFERS` (the diff sees a real difference) |
| V20 | The driver compares only the hash field, not the summary | `sed -n 1846,1851p tools/launchd/mission-control.sh` | `_mi_hash=${_mi_now%% *}` … `elif [ "${_mi_last%% *}" = "$_mi_hash" ]; then … nothing changed since the last no-pick fire` |
