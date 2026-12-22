## Gate 2 — PICK + REALITY-CHECK

### ADMISSIBILITY — harness work is NOT loop work

**Harness work happens in the FLEET loop or an attended session — never in a product loop. It is outside this loop's authority** (unless you ARE the fleet mission; see below).
Mark, attended 2026-09-21 (tightened the same day from an earlier "only when it blocks" draft,
which still left the loop deciding — and the deciding is the part that fails).

This is the Daneel rung model applied to the fleet: **no capability without its authority row**,
and **down is a normal move**. The loop's authority row covers work on its mission's own clauses.
Repairing the harness it runs on is not in that row, so the correct response to a harness defect
is **escalation, not a fix** — and escalation is a SUCCESSFUL iteration outcome, not a failure.

**Why the earlier, softer rule was not enough.** "Admissible when it blocks the rung" still asked
the loop to judge whether something blocks it, and a harness defect always argues well: it is
real, it is in the way, and fixing it feels like progress. Measured 2026-09-21: an attended
session went looking for harness defects, found six genuine ones in a day without trying hard, and
**never ran out**. A harness of ~6,000 lines of shell, five executors and four missions will
always yield them. That is how 55% of iterations 309–348 came to be tagged `[HARNESS]` while the
compiler and stdlib got 16 lines in two weeks — the loop was not malfunctioning, it was doing what
it was permitted to do. The cap has to sit OUTSIDE the judgement it constrains.

**What to do when a harness defect blocks you — FILE A TICKET (M-HARNESS-MISSION-LOOP, 2026-09-26):**

1. **Stop working it.** Do not fix, do not work around, do not "just quickly". A push that touches
   a loop-harness path is refused anyway: the driver enables a per-fire pre-push scope guard
   (`tools/launchd/githooks/pre-push`).
2. **File a ticket** to the fleet loop's inbox, one per occurrence, with what you measured:
   ```bash
   ailang mission ticket file --iteration <N> --signature <stable-key> \
     --blocking none|item|all --evidence-file <excerpt> \
     --slot-verdict "<line from mission-<name>-slot-verdicts.log>" --workaround none
   ```
   `--mission` defaults to `$MISSION_NAME`. **The signature is the dedupe key** — reuse the same
   one for the same defect (e.g. `stall:gate-3:pi-openrouter-executor`, `probe-timeout:codex`), so
   repeats add up as slots lost instead of scattering. Check the open list first:
   `ailang mission ticket open`.
3. **Record the row** in your mission's queue tagged `[HARNESS] ticket:<signature>`, and say it is
   blocking in the Gate-5 digest if it is.
4. **Pick the next admissible item.** If nothing is admissible (`--blocking all`), **end the
   iteration with the escalation as the outcome.** A loop that stops and says *"I am blocked by X"*
   is worth far more than one that silently spends its iteration on X.
5. **When the fix lands** the fleet loop replies to your `mission-<name>` inbox with a
   `harness-resolved` message naming the signature and the commit. Gate 0 unparks the row.

Attended maintenance sessions still happen, and they drain the same queue. Tickets replace the old "route it upstream as an issue". Everything goes to one queue, and a
dedicated loop works it — see `design_docs/planned/m-harness-mission-loop.md`.

### THE FLEET MISSION — admissibility is INVERTED (`MISSION_NAME=fleet`)

The fleet loop exists to do exactly the work above, so for it:

- **Its queue is the open tickets and nothing else**, ranked by slots lost:
  `ailang mission ticket open --json`. Plus directives from Mark. **Never self-source work**: no
  audits, no "while I'm here". The attended hunt of 2026-09-21 found harness defects faster than
  anyone could fix them and never ran out — a loop that finds its own work becomes the new sink.
- **Harness paths are admissible; language-core paths are not** (the scope guard refuses them).
- **Policy class parks for Mark (HD-2a).** A ticket whose fix changes routing, lane order, quota or
  ration thresholds, or a billing guard goes to the decision ledger as a question with a
  recommendation, and the fleet moves to the next ticket. Mechanical fixes (a log-order bug, a
  probe timeout, a wrong path) land autonomously.
- **Never `ailang messages read` on `mission-fleet`.** Unread means open; only
  `ailang mission ticket resolve <signature> --resolution … --sha …` closes a ticket, and it replies
  to every filing mission first.
- **Done-gate = the mission-loop-change pre-flight**: the right surface edited, reach confirmed
  (pushed, since every mission runs the pinned `origin/dev`), dry-run healthy **and** degraded,
  `make test-launchd-drivers` green. Resolve only after the fix is on `origin/dev`.

### THE TRIAGE MISSION — the pick is an ITEM LIST, not one backlog row (`MISSION_NAME=triage`)

The triage loop ([charter](../../../../design_docs/triage-mission.md)) works the fleet's output
queue: approval cards, agent PRs and bot-filed issues on `sunholo-data/ailang`. Standing rule 1
("one backlog item") does not apply. Its Gate 2 builds the **item list** that
[`gate-3-triage.md`](gate-3-triage.md) verifies, and it never self-sources code work (the
admissibility rule above still binds: it routes, never fixes).

1. **Read the three queues** (bounded, `--limit 1000`; `gh` truncates silently at the limit):
   ```bash
   ailang coordinator approvals --remote gcp --json        # .pending[]: id, task_id, created_at, age_hours,
                                                           #   diff_available, agent_actionable, handoff_targets
   gh pr list -R "$MISSION_REPO" --state open --limit 1000 \
     --json number,title,author,headRefName,headRefOid,isDraft,mergeable,mergeStateStatus,updatedAt,labels,closingIssuesReferences
   gh issue list -R "$MISSION_REPO" --state open --limit 1000 --json number,title,author,labels,createdAt,updatedAt
   ```
   A failed read is not an empty queue. Stop and report it.
2. **Join them into items.** A card, its PR and its issue are **one item**, not three. Card ↔ PR
   via `task_id` = the PR's `coordinator/task-<id>` head branch. PR ↔ issue via
   `closingIssuesReferences` (or a `Closes #N` in the body). Two kinds of item matter most:
   - **Orphans**: a `coordinator/task-*` PR with no pending card (H2, approved-but-unmerged or
     never-carded), or a card with no PR. Orphans always go in the digest.
   - **Stalled chains**: a green, mergeable, `diff_available` card older than 48h (clause 2).
3. **Exclude, but report**: the current bookkeeping thread (`~/.ailang/state/mission-triage-gh-issue`),
   Dependabot PRs (majors and red ones are Mark's), and other missions' PRs (`fleet/*`, …).
4. **Select** (the cap keeps one iteration to about three verifier batches):
   - **every item that changed since the last digest**: a new PR head, a new card, an issue whose
     `updatedAt` is after the last digest. Compare against the newest rows in
     `~/.ailang/state/mission-triage-shadow-ledger.jsonl`;
   - **every held verdict**: an item whose newest ledger row is a ⚖ verdict (`VERIFIED`,
     `CLOSE-*`) with `"action":"none"`, i.e. one an earlier iteration found actionable but did
     not act on (no judge, a guard such as T2, or a rule since amended). Re-verify it against the
     current `origin/dev`; the old verdict is never acted on as is. Without this bucket a held item
     is skipped forever unless it happens to change (D-TRIAGE-11);
   - **then the oldest N never-verified or stale items** (no ledger verdict in 7 days, clause 1),
     N = 20 by default, until the list holds about 60.
   Record the selection rule and the counts (changed / stale / skipped) in the Gate-4 row.
5. Gate 1 already read `dev` CI. If it is red, the item list still runs: Level 1 merges nothing.
   Red `dev` leads the digest (gate-3-triage.md §6).

**The one carve-out**: bookkeeping the gates themselves mandate (Gate 4's log/index/dashboard
writes) is not "harness work" — it is the iteration's own record-keeping.

**⚠ BEFORE PICKING, GREP THE ITERATION INDEX. This is how the loop avoids redoing work.**

```bash
grep -i '<keyword>' design_docs/${MISSION_NAME}-mission-index.md
```

`design_docs/<name>-mission-index.md` is ONE LINE PER ITERATION covering the entire
history — live log and archive together — and it is small enough (~13k tokens for 331
iterations) to read whole. The live log holds only the newest 20 entries; the rest are in
`<name>-mission-log-archive.md`, retrievable but never loaded.

Why this rule exists: the v1 log reached 2.86 MB / ~715k tokens / 334 entries with no
rotation anywhere in this protocol, so "has this been tried?" had no cheap answer — the
only complete record was a file too big to read. Rotation without an index would have made
that worse, not better: it would have moved the history out of reach entirely. Grep the
index first; open the archive only when the index says something relevant happened.

First action: `case "${MISSION_DRIVER_ROOT:-}" in /*) bash "$MISSION_DRIVER_ROOT/tools/launchd/mission-heartbeat.sh" stamp gate-2 ;; *) echo "MISSION_DRIVER_ROOT must be absolute (got: ${MISSION_DRIVER_ROOT:-})" >&2; false ;; esac`.
Attended setup: export MISSION_DRIVER_ROOT="$(cd /path/to/driver-checkout && pwd)" before the first stamp; the stamp refuses an unset, empty or relative root.

### CRITICAL-PATH CHECK — does the pick move an UNMET clause of the bar? (Mark, attended 2026-09-26)

**Every row can be real and well-executed, and together they can still stop moving the bar.**
Measured on `mission-world` 2026-09-26: iterations 189, 193 and 194 each landed a clause-2
robustness row, judged 97–98. Each landing filed successor rows (22 → 111; 24 → 112, 113). Clause
2 was already MET. Meanwhile the two ungated rows on the path to the UNMET clauses 4 and 6 (106,
107) had no position in the attended groom table. They had been split out of a groomed row at
iter-187 and never inherited its place. The loop followed the table correctly, and the table had
fallen behind the queue. An attended review saw this in minutes because it started from the bar
and worked down to the rows. Every rule in this gate starts from a single row and works up, and
that is the blind spot. Local correctness does not aggregate.

**Rules, before taking the queue head:**

**(a) Write the clause map.** One line per clause of the charter's bar (the finish line: 1.0
clauses, a sweep's site count, whatever unit the charter counts in): `MET` / `UNMET`, and for each
UNMET clause, the open row(s) that move it and whether each is routable now (blocker named and
re-measured per the blocker rules below). This goes in the STATUS stamp, and it is short: a
7-clause bar is 7 lines.

**(b) If a routable row moves an UNMET clause and your pick does not, the pick is wrong** unless
the stamp names a measured reason (the row's premise failed, its blocker re-measured true, an
attended ruling parks it). "It is lower in the groom table" is NOT a reason. It is the drift signal
in (d).

**(c) A row split out of a groomed row INHERITS the parent's groom position**, with the children
in dependency order, unless the split record says otherwise. When you split a row, write the
children into the groom table in the same commit. Filing a row and ranking it are separate steps,
and the second one is the one that goes missing.

**(d) The loop may not reorder an attended groom, and it must not silently route around one.**
When (a) shows a routable critical-path row that the groom table ranks below non-critical-path
rows, or gives no rank at all, file a `DECISIONS FOR MARK` ask proposing its position. The ask
carries the clause map, the proposed order, a recommendation, and the default: until answered,
pick the critical-path row. An attended groom ORDERS work toward the bar; it never licenses
ignoring the bar. Then pick per (b).

**(e) A MET clause stays met.** Polish on a met clause (robustness, a successor row, hygiene) is
real work, but it goes BELOW every routable UNMET-clause row, whatever its class tag. PRODUCT is
a tag about who experiences the change. It says nothing about whether the change moves the bar.

Take the top `[NEXT]` queue item. **Before any work, verify the doc's claimed status against repo
reality**: `git log --grep`, does the code/test already exist, does `make test` already cover it.

**QUORUM-AT-PICK (Mark 2026-07-16 — "old docs may not be up to new standards"):** the creation-time
quorum hook only covers NEW/REVISED docs, so most of the backlog is pre-quorum (iteration 32's
auto_caps doc, Oct 2025, reached the planner with zero multi-provider eyes). At pick time, if the
picked doc has NO quorum artifact (use the checked reader below), run the text
quorum BEFORE routing: `ailang design-quorum <doc.md> --controller-verdict <your own pass|reject>`
(cents, budget-capped, N−1 degrade). Any-reject → the objections go to the designer role for a
revision pass first (Gate 3's design-doc-creator lane), then re-quorum ONCE; still-rejected →
`needs-human-review`, park, next item. Skip only for: bookkeeping-only picks, ghost-closes, and
mission-infra docs the quorum already reviewed. This is a pick-time gate, not a re-litigation —
one round, bounded.
Use this executable reader with the existing `<doc-id>` filename slug. It returns 0
(REVIEWED), 1 (UNREVIEWED), or 2 (ERROR: stop and repair wiring/configuration).
An active mission requires the exported absolute directory and driver helper. An
attended reader enters its current git repo root; a standalone policy reader stays
in sandbox CWD without git ascent. A supplied driver root must be valid in every mode.
Both directories are consulted, export first then current reader repo local fallback;
an error in either dominates any match. No other checkout or legacy evidence is scanned.

```bash
# --- QUORUM READER START ---
mc_quorum_gate2() {
  local root helper driver="${MISSION_DRIVER_ROOT:-}"
  if [ "${MISSION_CONTROL_ACTIVE:-0}" = 1 ]; then
    if [ -n "${AILANG_AGENT_POLICY:-}" ]; then
      echo "quorum ERROR: policy marker present; local confinement: $(pwd -P)/.ailang/state/mission-quorum" >&2; return 2
    fi
    if [ -z "${MISSION_QUORUM_ARTIFACT_DIR:-}" ] || [ -z "$driver" ]; then
      echo 'quorum ERROR: active reader requires artifact export and driver root' >&2; return 2
    fi
  fi
  if [ -n "${AILANG_AGENT_POLICY:-}" ]; then
    root=$(pwd -P) || return 2
  else
    root=$(git rev-parse --show-toplevel) || { echo 'quorum ERROR: cannot resolve reader repo root' >&2; return 2; }
  fi
  case "$root" in /*) ;; *) echo 'quorum ERROR: reader root must be absolute' >&2; return 2 ;; esac
  if [ -n "$driver" ]; then
    case "$driver" in /*) ;; *) echo 'quorum ERROR: driver root must be absolute' >&2; return 2 ;; esac
    helper="$driver/tools/launchd/lib/quorum-artifacts.sh"
  else
    helper="$root/tools/launchd/lib/quorum-artifacts.sh"
  fi
  if [ ! -r "$helper" ]; then echo 'quorum ERROR: unreadable artifact helper' >&2; return 2; fi
  if ! . "$helper"; then echo 'quorum ERROR: cannot source artifact helper' >&2; return 2; fi
  cd "$root" || { echo 'quorum ERROR: cannot enter reader repo root' >&2; return 2; }
  mc_quorum_reader_dirs "$root" || return 2
  mc_quorum_lookup "$1"
}
# --- QUORUM READER END ---
```

Call `mc_quorum_gate2 "<doc-id>"` in a checked conditional. Only rc 1 means no
artifact and triggers the text quorum; rc 2 stops the pick. On rc 0,
`MC_QUORUM_MATCHES` holds quoted absolute paths: read each with `jq ... "$artifact"`
using the nested schema below and apply the existing verdict/remedy policy.
Run `ailang design-quorum <doc.md> ...` from that same resolved CWD and environment,
with `--artifact-dir` omitted, so reader and writer use the same resolution.
No-export attended readers stay local; reverse cross-mode visibility requires the
attended reader to share the mission writer's explicit export.

**NARROW-REFINEMENT CARVE-OUT (added iter-95, 2nd instance — iter-93 `m-pure-prng` `split` was the
1st):** twice now the one-revision-one-requorum→park gate parked a doc whose design DIRECTION both
reviewers accepted, blocking SOLELY on narrow, obviously-resolvable defects the reviewers themselves
fully specified (iter-93: defer a non-core `split` helper; iter-95 `m-budget-scoping-bug`: a
deterministic frame-selection tie-break + a Conflict-Surface inventory bullet — both quoted verbatim
in the reject's `proposed_fix`). Parking these for a human wastes an iteration on a non-judgment
call. So, AFTER the one re-quorum, IF **every** remaining blocking objection (a) carries a concrete
reviewer-authored `proposed_fix` AND (b) does NOT dispute the design DIRECTION (only
completeness / determinism / attribution / a scope-cut of a non-core helper), the controller MAY
make a **bounded 2nd revision that applies the reviewers' VERBATIM fixes** (their own text — never a
controller-invented resolution, never overriding an objection) and route straight to sprint-planner,
recording the applied fixes in the doc's Quorum verification log and the Gate-4 routing-evidence row.
This SATISFIES the objections; it is NOT force-passing (Standing rule 2 still forbids proceeding over
a contested design DIRECTION — that still parks). If ANY remaining objection disputes the direction,
or lacks a concrete fix, or would need controller judgment to resolve → park `needs-human-review` as
before. **Ratification of first use (iter-95):** because this is a controller-authored gate change,
the FIRST doc to use the carve-out is surfaced to Mark for a one-time OK before its sprint runs (a
`--from mission` report line + a parked `(0)` bookkeeping row); once ratified, later iterations
apply it without re-asking. Record which path was taken in the log's Ruled-out/routing rows.
**A QUORUM THAT PRINTS `proceed` WITH A NON-EMPTY `absent_reviewers` IS NOT A PASS — IT IS A PASS
WITH A NAMED HOLE, AND THE EYE THAT CLOSED IS SYSTEMATICALLY THE ONE YOU MOST NEEDED** (added
2026-08-11 iteration 175; proposed by `mission-world` iter-70, which shares this skill but cannot
edit it, and corroborated first-party in V1's own artifacts before adoption — sibling-claim ghost
discipline). The degrade itself is documented and correct: an unreachable/over-budget reviewer is
recorded by name with its reason and the quorum drops to N−1, never a silent pass. That is true and
it is not enough, because the synthesis still emits `verdict: proceed`, and a controller reading a
green verdict has no prompt to notice the gate just halved. Same family as Gate 3b's "an aggregate
over an incomplete check set is vacuously green", aimed at the quorum instead of at `check-runs`.
**The trigger is self-selecting, which is what makes this worth a rule rather than a caution.** A
reviewer drops out on `budget` when the DOC GREW — i.e. immediately after a substantial revision,
which is exactly when its opinion is most load-bearing, and the revision was usually driven by *its*
objection. World's instance: round 1 both reviewers reject → one revision → round 2 `gemini-3-1-pro`
PASS, `gpt5-6-sol` absent on budget → synthesis **proceed**; re-running that one reviewer alone for
**$0.08** returned **REJECT**, and the objection was real (the doc claimed an *enforced* authority
boundary its milestones only supplied as an optional helper). V1's instance is the same shape and
sharper on cost: `m-named-test-body-check-semantics-2026-08-07T04-40-40Z` printed `proceed` with
`gpt5-6-sol` absent for *"estimated cost $0.1048 (doc ~14818 input tok) exceeds cap $0.1000"* —
refused over **$0.0048** — on a doc `blocked` in the immediately preceding round at `04:26:48Z`
where `gpt5-6-sol` was the substantive rejecter.
**Rule.** Before acting on any synthesis, read `.synthesis.absent_reviewers` and apply the
remedy by reason:
- `budget`: re-run that reviewer alone with a raised cap
  (`ailang design-review --reviewer <m> --max-cost-usd <raised>`) and fold its verdict in.
- `invalid` with `salvaged_verdict: reject`: synthesis is already blocked. Treat the recovered
  objection as real and revise the doc; do not re-run the reviewer.
- `invalid` with no `salvaged_verdict`: never raise the cap. At most one solo re-run at the
  same cap; a second `invalid` is a durable named absence.
- For `content_free`, a seated run already retried once when budget allowed and used the reserve if available. Quote `<model> absent (content_free)` and do not re-run.
- `salvaged_verdict: pass`: audit only, never a vote, external signal or present seat.

Wherever synthesis allows a degraded proceed and a reviewer cannot be restored, quote it
downstream as "PROCEED at N-1, `<model>` absent (`<reason>`)" (a second invalid:
"PROCEED at N-1, `<model>` absent (invalid)") — never a bare "quorum passed".
**The author's vendor sits out (Mark, attended 2026-09-25).** Always pass the designer lane that
wrote the doc: `ailang design-quorum <doc> --author "<designer lane>" ...` (e.g.
`claude:claude-opus-5-6`, `codex:gpt-6.2-sol`). Reviewers come from a POOL — `codex:gpt-6.3-astra` (OpenAI, ChatGPT subscription),
`gemini-4-carbon` (Google seat since 2026-11-25), `oc-glm-5-3`, `oc-kimi-k3`, `claude-fable-5-2@claude-p` (Anthropic, subscription) —
three seats per doc, the same three on every round of that doc, an absent seat replaced from the pool,
and the author's vendor is benched: opus designs → Claude does not review; astra designs → OpenAI is
not on the quorum. Omitting `--author` assumes a Claude author. A benched seat comes back only when
every other reviewer is absent, labelled `"tier": "author-vendor-fallback"`; quote such a verdict as
"on the author's own vendor only, `<models>` absent" and try the re-run rule above first.
**⚠ BUT THE PATH THIS RULE NAMES IS WRONG, AND THE WRONG PATH FAILS IN THE EXACT DIRECTION THE
RULE EXISTS TO PREVENT — `jq '.absent_reviewers'` RETURNS `null`, WHICH READS AS "NOBODY WAS
ABSENT"** (fixed 2026-08-31 V1 iteration 311; instance 1 is iteration 309, instance 2 is iteration
310, both of which recorded the friction as a queue row and could not spend their one Gate-5 skill
edit on it, and this iteration measured the writer). The rule above says *"read `absent_reviewers`"*
and the neighbouring rule says the verdicts are the reviewers'. **Both are one level off**, and a
controller who types the documented path gets a confident `null` — the vacuous pass this whole rule
was written to close, reached by following the rule.
Historical local-path measurement: across **22 of 22** artifacts in `.ailang/state/mission-quorum/` (complete enumeration, not
a sample; control — `has("synthesis")` = **22**): top-level `has("absent_reviewers")` = **0**, and
`[.reviewers[] | select(has("verdict"))] | length` > 0 in **0**. The keys DO exist, one level down
— `Synthesis.AbsentReviewers` at `internal/ops/mission/quorum/quorum.go:51` and the reviewer verdict
under `.result`, the reviewer object's keys being `cost_usd, landed, model, present, result,
tokens_in, tokens_out`. **This CORRECTS instances 1 and 2**, which both concluded *"there is no
`absent_reviewers` key at all"*: there is, it is populated correctly, and it is `.synthesis`-nested
— so the writer was never at fault and no code fix is owed.
**The correct reads, all three verified first-party on live artifacts:**
```bash
jq -r '.synthesis.absent_reviewers'                        # absence, authoritative
jq -r '[.reviewers[] | select(.present==false) | .model]'  # the same fact, cross-checked
jq -r '[.reviewers[].result.verdict]'                      # per-reviewer verdicts
```
Cross-check confirms they agree: the one artifact on disk with a real absentee
(`m-cohort-manifest-build-provenance-2026-08-23T04-06-…`) names `gpt5-6-sol` in BOTH.
Mission-independent — every mission on this rig reads the same artifact schema — and the
generalisation is this file's own recurring shape aimed at itself: **a rule that prescribes a
QUERY is only as good as the query's path, and a wrong path returns `null` rather than an error.**
Pair any documented `jq` read with a known-present sibling key in the same call (rule 3a aimed at a
JSON path), so a `null` proves the key is absent rather than that you spelled it wrong.
**The zero-signal guard is landed (#1767, `a5f9af982`).** Historical artifacts included
three syntheses reading `proceed` with zero model reviewers present
(`m-check-strict-fallbacks-2026-07-17T07-58-22Z`, `m-gemini-evaluator-diff-bridge-2026-07-16T23-03-39Z`,
`m-gemini-exec-project-plumbing-2026-07-16T17-44-15Z`), even though the absent reviewers had said
reject in the retained raw text. `synthesize` in `internal/ops/mission/quorum/quorum.go` now counts
present EXTERNAL reviewers only: the controller's `--controller-verdict` cannot satisfy the guard,
and zero external verdicts blocks. A salvaged reviewer is never counted as present: a recovered
reject still vetoes, while a recovered pass contributes no signal. Read `.synthesis.absent_reviewers` before routing, and
keep every named hole visible even when a reserve reviewer fills its seat.
**AND WHEN A DOC BLOCKS ROUND AFTER ROUND, TRACK *WHICH SURFACE* EACH ROUND'S OBJECTIONS LAND ON —
BECAUSE EVERY RULE ABOVE TELLS YOU HOW TO ANSWER A BLOCKED QUORUM AND NONE TELLS YOU WHEN TO STOP
ANSWERING IT** (added 2026-08-23 V1 iteration 257; instance 1 is iteration 256, whose rounds 2 and 3
each blocked on a defect introduced by the previous round's fix, instance 2 is this iteration's
rounds 4 and 5 on the same doc, which did it twice more). The quorum machinery above is complete on
the question *"is this round's verdict trustworthy?"* — `absent_reviewers`, the external-present
count, the narrow-refinement carve-out, force-passing. All of it is scoped to ONE round, and each
round's disposition is *revise and re-quorum*. So a doc that blocks repeatedly has a rule for every
individual round and no rule for the sequence, and the loop's own discipline — every objection is
real, so answer it — is what keeps it revising. Note the trap is made of good behaviour: refusing to
force-pass is correct, and it is also what makes the loop unable to stop.
**The discriminating signal is not the round COUNT, it is where the objections LAND.** Objections
spread across surfaces mean the doc is immature — keep revising. Objections that **localise onto one
surface while another reviewer starts passing** mean the doc's *scope* is wrong: it bundles surfaces
with different correctness bars, and the hardest one is holding the others hostage. That is a
**decomposition** signal, and decomposition is a lane this skill already names ("the iteration's
deliverable is DECOMPOSITION into sprint-sized design docs") — filed under multi-week strategic
items, where a controller working a quorum will never look.
Measured on V1's `m-cohort-manifest-build-provenance`, five rounds, every objection real: R1 three
rejects across three surfaces; R2 and R3 on the controller's own cache predicate; **R4 on the freeze
gate and an acceptance assertion — neither of which R4 had touched**; R5 `gemini-3-1-pro` **PASS**
(first pass in five rounds) with `gpt5-6-sol` rejecting on the module-cache consumer alone. The doc
bundles three consumers — release evidence, compiler-cache identity, banking bucket — under one
shared cause, and *"what identifies compiler bytes"* is a strictly harder question than *"what
identifies release evidence"*. Note also what the round-5 objection turned out to be: a
**pre-existing** property of HEAD (`ModuleCacheKey` hashes a hand-bumped format constant, the commit,
the source hash and dep digests — `runtime.Version()` **0** in `internal/pipeline` against **4**
repo-wide, control firing), i.e. the doc was being blocked for not fixing something it never
introduced. **A pre-existing defect surfaced by a reviewer is a QUEUE ROW, not a revision** — file it
on its own first-party evidence and say so, rather than growing the doc until it can absorb it.
**Rules. (a)** From round 3 on, record per round which surface/consumer each objection names — one
line, in the doc's quorum log. **(b)** If the objections localise while any reviewer flips to pass,
the disposition is **SPLIT**, not revise: carry the surviving objection verbatim into the new doc's
opening problem statement, leave the reviewer-clean remainder in the parent, and re-quorum the
reduced doc once. **(c)** Before answering any objection, ask whether the defect is one the doc
INTRODUCES or one it merely fails to fix; measure it at HEAD (rule 3f) and route the second kind to
the queue. **(d)** A split is a controller routing call — it is **not** `needs-human-review`, and
filing it as one manufactures a decision the human does not have (standing rule 8). **(e)** Say the
round count in the report: a doc past round 4 is data about this loop's scoping, not about that doc,
and only the human can act on the pattern. Mission-independent — every mission on this rig runs the
same quorum. The tell: you are about to write "apply the fix and re-quorum" for the third time, and
each round's objections have been about a different part of the same document.

A design doc's status header is a claim, not a fact (M-EVAL-BENCH-UI shipped fully while its doc
said Planned for a month). **Also confirm the item is not ALREADY LANDED on origin** — check the
`origin/dev` queue tag (`git show origin/dev:design_docs/v1-mission.md | grep`) and any merged PR
(`gh pr list --search "<item> in:title" --state merged`) BEFORE starting a "resume" — iteration 12
ran a full redundant re-evaluation of an item that had already merged, because it trusted the stale
local queue/sprint-JSON (Gate 1's origin-sync now front-runs this, but re-check per item too). If
already done → the iteration's deliverable is the bookkeeping (move doc to implemented/ —
WITH its `*-sprint-plan.md` companions, Mark 2026-07-29: plans travel with their doc —
update queue, log it) and you pick the NEXT item too.
**The already-landed check must run against a FRESH origin, at pick time** (sharpened 2026-07-14
iteration 28; second instance of the landed-but-invisible class after iteration 12): re-run
`git fetch origin` immediately before the item-level check and grep `git log origin/dev --grep`
— NOT the local ref, which goes minutes-stale whenever a concurrent interactive session is
committing. And a PR search alone is NOT sufficient: direct-to-dev commits have no PR (iteration
28's Phase A landed mid-session as a direct commit `3bee6b6df`, invisible to both the stale
local log and the PR search; only the planner's own fetch caught it — the sprint was then
re-scoped in flight rather than pre-pick). When a sibling session is active (dirty shared tree,
fresh commits appearing), also send a controlplane CLAIM message naming the item before routing.

**AND CHECK FOR AN ITERATION THAT DIED MID-FLIGHT — ITS WORK IS INVISIBLE TO EVERY CHECK
ABOVE, IN EXACTLY THE WINDOW WHERE IT IS MOST NEARLY DONE** (added 2026-08-06 iteration 149;
2nd instance after iteration 121). Every check above looks for work that FINISHED: a merged
PR, a direct-to-dev commit, an origin queue tag. None of them sees an iteration that was
killed BETWEEN doing the work and landing it — and that is not a rare case, because the loop
runs headless on a timer under a 6h watchdog, so a slot can expire at any point. The traces
it leaves all sit outside the surfaces the checks search. Iteration 121's attempt died
leaving a 453-line design doc on an **unmerged branch**, invisible to a `design_docs/` grep
and to the origin/merged-PR checks. Iteration 149 found the sharper form: iteration 148 had
completed the ENTIRE inner loop for the queue head — executor, evaluator **PASS 88/100 r1
zero blocking**, a full out-of-sandbox acceptance sweep — opened PR **#600**, watched it go
green and MERGEABLE, then died before Gate 3b. It left **zero** charter rows, **zero** log
entries and **zero** STATUS stamps (`grep -c 'ITERATION 148'` = 0 in both files), so the
charter still read `[NEXT]` for a milestone that was finished, reviewed and ready. Acting on
that tag would have re-run a completed milestone and opened a duplicate PR against a green
one. Concretely, add two cheap searches to the ones above, at pick time: **(a)** open PRs
authored by this loop — `gh pr list --repo "$MISSION_REPO" --state open --author
sunholo-voight-kampff --json number,title,headRefName,mergeable` — matched against the item
you are about to pick; an open PR from your OWN account is either mid-flight work or
abandoned work, and both change the pick. **(b)** stale sprint worktrees — `git worktree
list`, which includes this mission's slots under `~/.ailang-slots/<repo>/<mission>/` — whose branch
names encode the item and the iteration (a slot keeps the last fire's branch and uncommitted state
until this fire's Gate 3 acquires it; after that reset the state is under
`~/.ailang/state/slots/<slot>/salvage-*/` and the branch is still in `git branch`) (`.wt-iter148-ci-flake` on
`sprint/m-ci-flake-m5` was the corroborating trace here, and it is what upgraded "an open PR
exists" into "iteration 148 ran"). When you find one, the iteration's deliverable is to
VERIFY AND LAND it, not to redo it — but verify it exactly as any other inherited claim
(rule 3b(v)): re-derive its load-bearing counts and confirm its claimed edits actually landed,
because nobody has reviewed that work since the agent which wrote it stopped existing.
Iteration 149 did precisely that and the PR held up, but the check is what made merging it a
measurement rather than a hope. **(c) UNCOMMITTED WORKING-TREE STATE — in the stale worktree
AND in the MAIN CHECKOUT — because that is where a dying iteration's most recent work
necessarily sits, and (a) and (b) are both blind to it** (added 2026-08-07 iteration 161; two
frictions, both first-party in one iteration, and the rule's own trace list is what missed
them). (a) and (b) find *the existence of* an attempt: a PR record, a worktree directory.
Neither says anything about **content**, so both come back looking identical whether the
worktree is pristine or holds the milestone. Note the asymmetry that makes this the likelier
half: an iteration dies at its LAST step, and the last step before landing is always
"uncommitted edits exist". Iteration 161 found iteration 160 had left **two** residues, and
`git worktree list` showed only that a worktree existed: two untracked source files
implementing a whole milestone, and — the one no rule anywhere covers — a Gate-5 **skill edit
saved in the main checkout and never committed**, which the `~/.claude` symlink made LIVE for
every mission on the rig while it was absent from origin. That is the Repo Profile's one-way
divergence arriving by a mechanism note (c) there does not list: it covers an edit *committed
from a worktree*, not one *never committed at all*. Two commands, both cheap:
`git -C <each worktree> status --porcelain` and `git status --porcelain` in the main checkout,
read for files your predecessor would plausibly have written rather than for a clean/dirty
verdict. Gate 1's `cmp` against origin catches the skill case specifically — **so when it
fires, do not stop at "read the delta": ask WHY the running copy diverged**, because an
uncommitted edit means an author who never finished, and that author had other work too.
And verify what you find rather than adopting it: iteration 161's inherited milestone had
**2 of its 9 tests RED as delivered**, plus a third that passed locally and was vacuous on
another platform — an executor's unfinished output has been reviewed by nobody, not even by
the executor, which is exactly why the VERIFY-AND-LAND instruction above is worth more than
the traces that lead you to it. Finally, **record the orphaned iteration inside your own log
entry and credit it** — otherwise the log silently skips a number and no later reader can
tell whether that iteration ran, crashed, or never fired at all. When you find **two in a
row**, say so in the report as a pattern rather than as two incidents: the loop cannot
diagnose why its own slots are dying, but it can make the frequency visible to someone who
can.

**AND ON A SHARED REPO `--author` IS A *FLEET* FILTER, NOT A MISSION FILTER — SO TRACE (a)
RETURNS YOUR SIBLING'S PRs UNDER THE HEADING "YOUR OWN ACCOUNT", AND THE ONE IT WILL EVENTUALLY
HAND YOU IS THE SIBLING'S *LIVE, MID-FLIGHT* WORK** (added 2026-08-21 motoko iteration 17; the
frictions are 5+ consecutive motoko iterations each hand-disambiguating the same PRs, and this
iteration is the first where the filter returned a genuinely-mine PR *beside* a sibling's live
one). Trace (a) says *"an open PR from your OWN account is either mid-flight work or abandoned
work, and both change the pick"* — and every mission on this rig pushes as the SAME bot account,
so "your own account" is the fleet's account. Gate 1 already scopes a RED to the owning mission;
nothing scopes a **PR trace**, though it is the trace that tells you to go and *land something*.
Note the asymmetry that makes this worth a rule: the trace exists to find work you should ADOPT,
so its failure mode is not missing a signal, it is **acting on someone else's**. Rebasing,
force-pushing or merging a sibling's PR collides with a loop that is still running, and the two
missions cannot see each other — the overlap guard is a per-mission pidfile by construction.
Measured here: `--author sunholo-voight-kampff --state open` returned **three** PRs — `#813`
(mine, iteration 16's orphan, the correct pick), `#818` (V1's iteration 246, opened **20 minutes
earlier and live**) and `#695` (a stale coordinator PR, V1's). The motoko charter and log carry
**20** occurrences of *"is V1's"/"are V1's"*, i.e. this adjudication has been redone by hand every
iteration with no rule to do it by.
**The instrument is already in trace (b) and is clean by construction: `git worktree list` is
scoped to YOUR clone.** Measured, and the control is what makes it usable: the motoko clone lists
**8** worktrees, all `motoko`; V1's clone lists **12**, none of them motoko's — the two sets are
**disjoint**, because the missions are deliberately separate checkouts (the Repo Profile says so).
So a PR whose `headRefName` has a worktree in your list is *definitely yours*.
**Rules. (a)** Treat `--author` as necessary and never sufficient; attribute every hit before
acting. **(b)** Cross-reference `headRefName` against `git worktree list` in your own checkout —
a hit is proof of ownership. **(c)** A *miss* is NOT proof it is a sibling's (worktrees get
pruned, and a merged branch's may be gone), so fall back to a second reading — a `MISSION_NAME`
token in the branch, your own iteration numbering, or your charter — and where none resolves,
**leave it alone and say so in the report**: the safe default is that an unattributable PR is not
yours. **(d)** Never rebase, force-push, comment on or merge a PR you have not attributed to this
mission; if it looks like it needs attention, hand it over on the cross-mission channel exactly as
Gate 1 requires for a red you do not own. Mission-independent wherever two missions share a
`MISSION_REPO` and a push identity, which on this rig is V1 and motoko by design. The tell: you
are reading a PR list you filtered by author, and the word "own" in the rule is doing work the
filter cannot.

**AND THE ITEM'S DECLARED BLOCKERS ARE CLAIMS TOO — RE-VERIFY THE BLOCKER, NOT JUST THE ITEM,
AND CHECK WHETHER ITS *PURPOSE* WAS SOLVED UPSTREAM RATHER THAN WHETHER IT IS STILL OPEN** (added
2026-08-05 iteration 145; second instance of the solved-upstream class after the 2026-08-04
motoko_agent batch, where 1 of 3 "new" reports was already fixed and a 2nd was superseded). Every
rule above points the freshness check at *the thing you are picking*. Nothing pointed it at the
**collisions, blocking PRs and external dependencies that the doc or plan declares** — and those
are the claims most likely to rot, because they describe *someone else's* work, which moves without
telling you. They also feel pre-verified: a planner wrote them down, a quorum read them, and they
carry a PR number, which reads like a citation. Iteration 142 confirmed PR `#532` first-party as a
live collision blocking M2 — and it *was* `CONFLICTING`, which is what got checked. What was never
checked is whether `#532` was still **needed**: its entire purpose (one shared binary build instead
of fourteen, to escape a Windows timeout) had landed independently on `dev` as `#564`/`3c28cc322`
two days earlier. So iterations 142, 143 and 144 each carried "resolve `#532` before M2" in the
charter, and iteration 145 spent a real controller decision (plan §6.1: land-first vs rebase-after)
choosing between two options for a blocker that no longer existed. Worse, the same iteration then
posted a comment on `#532` asserting its fix was "still wanted" — inheriting the plan's description
of the PR instead of measuring HEAD, which is rule 3b(v)(b) exactly. The tell that a blocker is
dead is never its own state: `#532` sat `OPEN`/`CONFLICTING` for a week *because* it was superseded
— nobody rebases a PR whose reason is gone, so **staleness looks identical to importance**.
Concretely, at pick time, for each declared blocker/collision: **(a)** ask what problem it exists to
solve, then check whether that problem is still present at HEAD — `git log -S '<the symbol it
introduces>'`, or run the failing scenario — rather than reading its `state`/`mergeable`;
**(b)** treat `OPEN` + long-untouched as *evidence toward* superseded, not evidence of blocking;
**(c)** when it is dead, close it with the measurement and say so in the charter, so the next three
iterations do not re-plan around it; **(d)** never quote a PR's or issue's *purpose* from a doc that
merely cites it — re-derive it from the diff or the commit that superseded it. Cheap, and the whole
check is two commands.

**AND THE RULE ABOVE FIRES ONLY ON THE ITEM YOU PICK, WHICH IS NEVER THE BLOCKED ONE — SO A ROW
WAITING ON AN EXTERNAL PREDICATE IS RE-CHECKED ONLY BY THE ITERATION THAT WOULD ALREADY HAVE
UNBLOCKED IT** (added 2026-08-18 motoko iteration 11; instance 1 is motoko iteration 3, instance 2 is
this iteration, and the second happened *inside the remedy written for the first*). Everything above
is scoped "at pick time, for each declared blocker" — correct, and it leaves a circular hole: a row
you do not pick is never re-verified, and you do not pick it **because** it is blocked. Meanwhile the
predicate is what decides the row's ORDERING, so when it flips, the queue is silently wrong about
what comes next and no gate in this file looks. The tell is grammatical: a row that says **"still"**
— *still open*, *still zero events*, *still no reply* — where "still" reads as a re-check and is in
fact a transcription (rule 3b(v)(b)) of a measurement taken by an earlier iteration.
**A TIMEBOX MAKES THIS WORSE, NOT BETTER, WHICH IS THE PART WORTH THE RULE.** The natural fix for an
unbounded external wait is a deadline — and a deadline invites you to check the CLOCK instead of the
PREDICATE, so it converts "nobody knows when this unblocks" into "nothing to do until <date>", which
reads like coverage. Measured on motoko: iteration 3 found item 5 waiting unbounded on an upstream
maintainer's reply, correctly called that the same defect a reviewer had blocked Phase 0 for, and
replaced it with *"if no response by 2026-08-27, file anyway"*. He replied **2026-08-13T18:45:54Z**
— agreeing on all four points and **explicitly inviting** the issue the row existed to file.
Iteration 4 then wrote *"still zero `arniwesth` events on #97; 2026-08-27 stands"* on **08-14**,
after the comment, and iterations 5–10 each carried the sentence forward. Five days of a nine-day
window, on a row sitting above two ungated items, and the deadline was still fourteen days out when
it was found — i.e. the timebox would eventually have caught it, at maximum cost, and by then the
invitation would have been the *last* thing anyone learned rather than the first.
**Rule.** At Gate 1, when reading the queue, re-evaluate the PREDICATE of every row blocked on an
**external** party (an upstream reply, a third-party PR, a release, a person) — not the rows you are
picking, and not the deadline. It is one API read per row and the queue has a handful of them.
**(a)** Run the predicate as a command with rule 3a's control, exactly as if you were picking it —
the reply that unblocks you does not announce itself, and the flip is invisible in the row's text.
**(b)** Where the row's prose says "still", require the word to carry the date and command of THIS
iteration's measurement, or delete the word — an undated "still" is the whole defect.
**(c)** A timebox is a floor on when you act, never a ceiling on when you look; a row with a future
deadline gets the same predicate read as one without.
**(d)** When it has flipped, the row is this iteration's pick regardless of position, because the
ordering it was competing under was computed from a fact that is no longer true.
Mission-independent, and it generalises past queues: **a blocked thing is exactly the thing nobody
re-measures, so the freshness of a blocker is inversely proportional to how confidently it is
stated.** The tell: you are reading past a queue row because it is blocked, and you have not run the
one command that would tell you whether it still is.

**A queue row sourced from a survey/strategy review inherits that survey's verification debt —
live-repro the claimed bug BEFORE any routing** (added 2026-07-13 iteration 25; second instance
of the ghost class): a 10-minute `ailang check`/run probe at HEAD beats a design-doc sprint on a
phantom. Iteration 18's two "VERIFY-then-route" items were both ghosts (that tag saved them);
iteration 25's R4a/R4b were tagged as 2–3d NEW-DOC sprints yet were ALSO ghosts — R4a's design
doc had been archived Not-Applicable two months earlier, R4b was fixed in v0.7.0, and the
sourcing review's own Verification Log admitted "footgun list … not re-verified individually"
(4 of 7 survey-sourced rows so far were ghosts or mislabeled — a third, m-lambda-open-record-
pattern, was tagged NEW-DOC while a full design doc existed). Ghost → close with a CI-enforced
regression guard (example or test), never bare bookkeeping — that's what makes the close durable.

**A finding you did not verify YOURSELF is a claim, however authoritative its author — never
launder it into an "established fact" for a downstream role** (added 2026-07-27 iteration 105;
second instance of the inherited-verification-debt class after iteration 25's survey rows). The
class is the same — a claim from another author, propagated without the controller's own live
re-check — but the surface is new and more dangerous: it is the controller's OWN reality-check
sub-agent, whose output feels like first-party evidence. Iteration 105's Gate-2 Explore agent
reported "verification is already wired for agent mode (`agent_runner.go:316`)" with a plausible
file:line; the controller handed it to the planner under the heading TREAT AS ESTABLISHED FACT.
It was FALSE — that call sits in `RunAgentBenchmark`, a function whose only repo reference is a
comment saying it must NOT be used, while the live path had zero verification. Had the planner
not re-checked on its own initiative, the sprint would have shipped a cohort-freeze mechanism for
a headline KPI that could never produce a number, and the next iteration would have spent real
metered dollars on a cohort run guaranteed to bank a zero denominator. Rules: (a) label every
handed-down fact with its provenance — `VERIFIED BY ME (<command/file:line>)` vs `UNVERIFIED,
inherited from <role> — re-check before relying`; (b) any claim that a capability EXISTS, that
code is REACHABLE, or that a bug is ALREADY FIXED is load-bearing enough to warrant the
controller's own 2-minute probe (`grep` for callers, not just for the call) before it is routed;
(c) the cheap probe for "is this code live?" is a CALLER search — a `RunAICheck(` hit proves a
call site exists, never that anything reaches it; (d) when a sub-agent contradicts a fact you
handed it, that is a SUCCESS of the loop — record it in Ruled out and fix the provenance habit,
never wave it through.

**This applies to the EVALUATOR/JUDGE too, and a judge's finding may be UNDER-stated as easily as
over-stated** (added 2026-07-28 iteration 111; the gap iteration 110 recorded as "watch-item,
instance 1", now at its second instance). The rule above is written for sub-agents feeding the
controller *facts*; a judge instead feeds you *findings*, which feel like conclusions rather than
claims and so slip past the provenance habit. Iteration 110's evaluator reported a mutation that
survived both suites (true — but reproduced first-party before being acted on). Iteration 111's
evaluator reported that the public guide taught a function name absent from the example file; that
was true AND worse than reported — the judge filed it as a maintenance nit, while the guide in fact
hands the user copy-pasteable commands against the very file lacking the name. Rules: (a) reproduce
a judge's finding before acting on it, exactly as for any other sub-agent claim; (b) reproduce it
before DISMISSING it too — a NON-BLOCKING label is the judge's opinion of severity, not a
measurement, and re-checking is how you discover the finding was bigger than filed; (c) when you
close a judge's finding by changing code, prove the new guard actually catches the defect (add the
assertion while the mutation is still applied), then revert and confirm byte-identity; (d) a PASS
with zero blocking findings is not a reason to skip this — both instances of this class arrived
inside passing evaluations.

**⚠ AND WHEN YOU HAND THE JUDGE A CANDIDATE FINDING TOGETHER WITH THE INSTRUMENT THAT PRODUCED IT,
ITS AGREEMENT IS NOT A SECOND MEASUREMENT — INDEPENDENCE OF *AGENT* IS NOT INDEPENDENCE OF
*METHOD*, AND A NUMBER WRITTEN IN A DOC CARRIES AN INSTRUMENT THE WAY A PROBE CARRIES AN ENDPOINT**
(added 2026-09-07 V1 iteration 346; two frictions, both first-party in one iteration — instance 1 is
the controller's own reality-check, instance 2 is the independent judge "confirming" it). Everything
above is written for the case where the judge tells you something you did not already believe:
reproduce it before acting, reproduce it before dismissing, a NON-BLOCKING label is an opinion. All
correct, and all silent on the commonest shape of all — the judge **agreeing** with a finding the
controller put in its directive. Agreement feels like corroboration, so it is the one judge output
nobody re-derives; and if the controller supplied the *method* along with the claim, the judge has
re-run your instrument, not checked your conclusion. Note this is generator≠judge holding at the
level of agents while failing at the level of evidence: two independent minds, one shared error.
Measured here, at the gate that decides evidence integrity. The controller measured
`gocognit` = **106** for `runModuleWithCacheDependencies`, saw the design doc say **103**, and wrote
into the evaluator directive: *"gocognit … = 106 (NOT the 103 the PR body claims — flag this if you
agree)"*. The judge installed `gocognit` from scratch, re-derived 106, and scored an
evidence-integrity ding for a "number wrong by 3" that had been "carried through four dead
iterations without ever being checked". Both were wrong. The doc attributes 103 to **SonarCloud**,
with its issue key (`AaBzgnbFBD7wArG_Hhqs`) and the exact `curl` that produced it — a different
implementation of `go:S3776`. The discriminating test is the other four targets of the same sprint,
and it is unambiguous: Sonar 29/19/24/16/103 against gocognit 47/21/38/20/106, **every one
different**, with the live API returning `from 103` for that key. The doc was right and correctly
sourced; two agents agreed it was wrong because one of them chose the ruler.
**Rules. (a) A quantity is a reading, so cite its instrument inline** — `103 [sonar]`,
`106 [gocognit]` — in docs, plans, log entries and directives alike. This is verification rule 3c
(*"a probe identifies the endpoint you REACHED, never the service you NAMED"*) aimed at a **metric**
instead of a service, and it bites harder, because an endpoint at least announces itself in a URL
while a bare integer announces nothing. **(b) Before calling a written-down number wrong, find out
which instrument produced it** — a nearby issue key, a recorded command, the doc's own verification
log — and re-measure with *that* one. **(c) Do NOT put your candidate finding and your method in the
same directive.** Ask the judge to derive the quantity from the artifact's own stated source and
report what it gets; supplying "I measured X, confirm" converts an independent gate into an echo.
**(d) When the judge agrees with something you supplied, treat the agreement as UNVERIFIED and
re-derive it by a second route** — the concordance of two runs of one instrument is exactly as
strong as one run. **(e) A local gate is not evidence for a criterion phrased in another
instrument's terms:** this sprint's acceptance criterion was a Sonar re-analysis while every gate the
loop actually runs is `gocognit`, so a green local reading was being quoted for a claim it cannot
support. Mission-independent, and it generalises past complexity metrics to coverage percentages,
token counts, benchmark pass rates and timing numbers — anywhere two tools implement "the same"
measure. The tell: you are about to call a number in someone else's document wrong, and the only
thing you compared it against is a tool *you* chose.

**Verification protocol** (added iteration 1 after three same-class frictions; now 18
rules, each one an epistemics failure this loop committed and paid for). Steps 1–3 are the
`go-compiler` verify profile (V1); under `ailang-code` the shipped binary IS the gate — skip
the compile/staleness steps and run `ailang check`/`ailang test`/`ailang ai-check` instead
(see the Repo Profile above).

**Read [`resources/verification-protocol.md`](resources/verification-protocol.md) in full
before you verify anything at this gate.** The list below is a recall aid for rules you have
already read — it carries each rule's claim but none of its discriminating commands, and a
rule you can name but cannot run is one you will violate. The rules are cited by number
throughout the later gates and in the mission log; the numbering is stable.

- **1.** Rebuild before any live check
- **2.** A parked test is a claim, not evidence
- **3.** Exit codes through pipes lie
- **3a.** A SEARCH THAT FOUND NOTHING IS A CLAIM, NOT A FACT — and so is any probe that came back empty
- **3b.** A PASSING check is a claim too — match its SCOPE and its VERSION to the sentence you cite it for
- **3c.** "THE SERVICE" IS AN ASSUMPTION — a probe identifies the endpoint you REACHED, never the service you NAMED
- **3d.** A RESULT THAT CAME BACK RED IN THE DIRECTION YOU PREDICTED IS THE MOST SEDUCTIVE CLAIM OF ALL — IT NEEDS A NEGATIVE CONTROL EXACTLY AS MUCH AS AN EMPTY RESULT NEEDS A POSITIVE ONE
- **3e.** BASELINE EVERY ACCEPTANCE COMMAND ON A PRISTINE TREE — A GATE ALREADY RED AT BASE MEASURES THE REPO, NOT YOUR CHANGE, AND A CONTROL RUN AFTER AN EARLIER STEP HAS MUTATED SHARED STATE IS NOT A CONTROL
- **3f.** A REVIEWER'S OBJECTION IS A CLAIM TOO — WHEN A QUORUM BLOCKS ON AN "UNVERIFIED PREMISE", THE CONTROLLER'S JOB IS TO *MEASURE* IT, NOT TO FORWARD IT
- **3g.** YOUR LOCAL GATE SWEEP IS A HAND-PICKED SUBSET; THE CI JOB'S OWN COMMAND LIST IS KNOWABLE, SO DERIVE IT INSTEAD OF REMEMBERING IT
- **3h.** AN EXECUTOR'S DEVIATION FROM THE PLAN IS A CLAIM IN *BOTH* DIRECTIONS — ADJUDICATE IT BY MEASUREMENT, AND NEVER BY A "DEVIATIONS ARE SUSPECT" PRIOR, WHICH GETS MOST OF THEM BACKWARDS
- **3i.** A TEST-PLAN ROW'S "KILLS WHICH MUTATION" COLUMN IS A CLAIM, AND IT IS THE ONE CLAIM IN THE WHOLE SPRINT NOBODY EVER CHECKS — RUN THE NAMED MUTATION AGAINST THE ROW THAT NAMES IT, NOT AGAINST THE SUITE
- **3j.** WHEN A MILESTONE'S DELIVERABLE IS A REFUSAL, THE UNIT OF MUTATION IS THE *BRANCH*, NOT THE MILESTONE — AND A ONE-SHOT ACCEPTANCE COMMAND IS NOT A GUARD
- **3k.** IF THE PRODUCT HANDS A HUMAN SOMETHING TO RUN, A TEST MUST RUN EXACTLY THAT — A TEST THAT REBUILDS THE SAME COMMAND BY A SECOND ROUTE VERIFIES YOUR ARITHMETIC, NEVER YOUR ARTIFACT
- **3l.** "ENVIRONMENTAL" IS A CLAIM, AND THE FLEET IS ITS CONTROL GROUP — THREE MISSIONS RUN ON THIS RIG, SO ANY "IT'S THE MACHINE, NOT US" DIAGNOSIS HAS A READY-MADE THIRD ARM, AND SKIPPING IT COSTS MONTHS
- **3m.** A STRESS OR LOAD CONTROL ONLY CERTIFIES THE AXIS YOU VARIED — AND WHERE A BOUND AND ITS STIMULUS BOTH SCALE WITH THE MACHINE, THE BOUND MUST BE *DERIVED* FROM THE MEASURED STIMULUS
- **3n.** YOUR MUTATION SET IS DERIVED FROM WHAT THE MILESTONE *FIXES*, SO IT SYSTEMATICALLY MISSES WHAT THE MILESTONE *SHIPS* — ANCHOR THE ENUMERATION TO THE DIFF, WHICH IS COMPLETE BY CONSTRUCTION
- **3o.** A BASH TOOL THAT DOES NOT PERSIST CWD BETWEEN CALLS MAKES EVERY MULTI-DIRECTORY COMMAND A CLAIM ABOUT WHERE YOU STOOD — pin `cd <abs-path>` or absolute paths in the SAME call; assert `pwd` when a verdict's scope depends on it; a "nothing staged" from an unpinned `git add` is INSTRUMENT FAILURE, not a clean tree
- **4.** The shared main checkout is mutable mid-iteration
