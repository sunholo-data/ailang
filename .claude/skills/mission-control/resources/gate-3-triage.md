## Gate 3 — TRIAGE (`MISSION_NAME=triage` only; replaces gate-3-route.md for this mission)

The triage mission ([charter](../../../../design_docs/triage-mission.md), design
[M-TRIAGE-MISSION](../../../../design_docs/planned/m-triage-mission.md)) runs **no inner loop**.
It has no designer, planner or code executor. Each iteration verifies the item list Gate 2
built (cards ↔ PRs ↔ issues), acts within the **current level**, and writes the shadow ledger.
Gate 3b does not apply: this gate lands nothing on `dev`.

**CURRENT LEVEL: 1 (Tidy, with attestations).** Read the charter's `CURRENT LEVEL` line first.
If it says anything other than 1, follow the charter and record the difference. The level changes
only by a recorded ruling, never by the loop.

### Never, at any level this file covers

- **Never approve, reject or merge.** No `ailang coordinator approve|reject`, no `gh pr merge`,
  no `gh pr close` on a coordinator PR. Approving dispatches the next chain stage and then merges.
  Hand-merging makes the landed-card sweep approve with dispatch, and remote reject is final
  (design doc "What approving and merging actually do", H1–H7). Approval is the coordinator's job
  (Part A, `design_docs/planned/m-coordinator-auto-approval-policy.md`). This loop attests.
- **Labels: only `priority:*`, `area:*`, `needs-decision`.** Never `bug`, `feature` or `from:*`.
  They are the coordinator's `watch_labels`, and adding one re-imports an old issue as a new task
  (charter clause 4).
- **Never act on** Dependabot majors or red Dependabot PRs, other missions' PRs (`fleet/*`, …),
  or prod. Report them in the digest.
- **Never fix anything.** Defects go to `design-doc-creator`, harness defects to
  `ailang mission ticket file`, language gaps to the V1 backlog. Red `dev` follows the same rule,
  below.

### 0. Moot sweep (D-TRIAGE-48) — before selecting anything

For every OPEN row in the charter's decision ledger, read the state of each PR/issue it names
(`gh api repos/sunholo-data/ailang/issues/N --jq '.state, .pull_request.merged_at'`). When
**every** subject is MERGED or CLOSED, set the row to `RESOLVED` with an answer beginning
`MOOT (loop, subject terminal):`, naming each subject's state and today's date, and leave the
original question and evidence intact. A row that names no PR/issue, names one still open, or asks
a forward-looking question about an open item (e.g. "before further planning of #1984") stays
OPEN. This is the only row change the loop may make on its own; it decides nothing. Run
`scripts/mission_decisions.sh --check design_docs/triage-mission.md` after, and list the
mooted rows in the digest. Measured 2026-11-04: 10 of 33 OPEN rows were already moot.

### 0b. Decompose sweep (D-TRIAGE-49): one row per decision

A row whose question bundles several design choices ("review D1/D3/D4/D6 before dispatch") cannot
be answered in one line, so it never gets answered. Split it:

- **Which rows**: (i) any OPEN row asking Mark to *review*, *record rulings on* or *freeze* two
  or more named choices; (ii) any RESOLVED row whose answer says "Triage opens one ledger row per
  sub-decision". Skip a row whose children already exist (search the ledger for its ID).
- **One new OPEN row per sub-decision**: read the design doc on `origin/dev` and quote its
  options. The question names the plan/PR and the sub-decision, then `A (rec.)`: **the doc's
  recommended option, stated concretely** (what the code or policy will do), `B`: the strongest
  alternative and what it costs, and `(reversible)`/`(final)`. Where the doc has no
  recommendation, triage writes one and says so (`rec. by triage`). The evidence field names the
  parent row and the doc path with its section anchor.
- Set an OPEN parent to RESOLVED with `DECOMPOSED (loop): into D-TRIAGE-NN..MM`. Dispatch stays
  held until **every** child is answered, and the digest says which children are still open.
- Run `--check` afterwards. Splitting a question decides nothing; it only makes it answerable.

### 1. Verify (read-only verifiers, executor role)

Resolve the lane with `tools/launchd/resolve-role-spawn.sh executor` and follow its output
verbatim (gate-3-route.md "Spawn pattern"). The default chain is `codex:gpt-6-luna` →
`pi:ollama/glm-5.3-flash:cloud` → `pi:openrouter/z-ai/glm-5.3-flash`, so the cross-provider recipe
applies, not the Agent tool. Give each verifier **about 20 items**, and run batches in parallel
where the lane allows.

Each verifier gets [`github-issue-triage/resources/verify_agent_prompt.md`](../../github-issue-triage/resources/verify_agent_prompt.md),
filled in with `<DEV_SHA>` = `git rev-parse origin/dev` after a fetch. Append these instructions for
PRs and cards:

- For a PR: read `gh pr view N --json headRefOid,isDraft,mergeable,mergeStateStatus,statusCheckRollup,files,body,closingIssuesReferences`
  and the diff. Ask whether it does what its issue or card asked, whether its checks are green on
  the head, and whether `dev` already contains or supersedes it.
- A **draft** PR (`isDraft: true`) is never `VERIFIED`: its author has not declared it ready, and
  `gh pr merge` refuses it. Report it as `NEEDS-DECISION` ("ready to leave draft?"). Measured
  2026-10-16: draft PR #1754 was attested ready and the merge failed.
- For a card: read the joined PR. A card with `diff_available=false`, or with no PR at all, is
  never `VERIFIED` (H4). Report it as `NEEDS-DECISION` or as an orphan.
- Return the PR's `headRefOid` for every PR verdict. An attestation is bound to that SHA.

Verifiers are **read-only**: no comments, labels, closes or pushes. Every write below is the
controller's, after the judge.

### 2. Verdicts

Exactly one per item, with evidence (SHAs, paths, check names), read against `origin/dev`:

| Verdict | Means | Level 1 action (after the judge concurs, where marked ⚖) |
|---|---|---|
| `VERIFIED` | The PR does what its issue/card asked, checks green on the head, mergeable, not superseded | ⚖ Post an **attestation** (§4). List it in the digest as "ready for Mark to approve". Never approve it. |
| `NEEDS-REBASE` | Correct, but BEHIND or conflicting with `dev` | Evidence comment on the PR. Digest. (No rebase: this loop pushes nothing to agent branches.) |
| `NEEDS-FIX` | Wrong, incomplete or failing checks | Evidence comment on the PR naming what fails. Digest. |
| `SUPERSEDED` | `dev` already contains it or a newer PR replaces it | Evidence comment citing the superseding commit/PR. Digest as a decision for Mark: closing a coordinator PR **rejects** its card, finally. |
| `CLOSE-FIXED` | The issue is fixed on `origin/dev` | ⚖ Close under T1–T4 with the fix SHA |
| `CLOSE-OBSOLETE` | The premise is moot, or the code or feature is gone | ⚖ Close under T1–T4 with the evidence |
| `CLOSE-DUPLICATE` | Same defect as #X | ⚖ Close in favour of the sharper, current one, under T1–T4 |
| `KEEP` | Real and open | Label `priority:*` / `area:*` if missing. Note a planned doc if one covers it. |
| `NEEDS-DECISION` | Needs Mark's ruling | Label `needs-decision`. One line stating the decision, in the digest's decisions section. |

**T1–T4** (charter, verbatim in force):

- **T1** The judge (a different model from the verifier; same vendor allowed, D-TRIAGE-10) concurs, and the close comment cites the
  fix commit or reason and says "verified against origin/dev <sha>". The same applies to every
  attestation.
- **T2** Never close an issue that still has a pending card or an open `coordinator/task-*` PR. The
  coordinator imports only OPEN issues (`internal/messaging/github.go:397`), and closing one cancels
  nothing, so its chain would keep running against a closed issue. Those go in the digest instead.
- **T3** Never close the current bookkeeping thread; at most 10 closes per iteration.
- **T4** `prs --landed --apply` ends a landed card's chain WITHOUT starting the next stage. Every card
  resolved that way is listed in the digest with its handoff targets, so a chain worth continuing
  is visible to Mark (who can `--fire-handoffs` attended).

Landed cards: `ailang coordinator prs --landed --remote gcp` (dry run) first; `--apply` only for
pre-cutoff landed cards; **never `--fire-handoffs`**. Under T4, every card resolved this way goes
in the digest with its `handoff_targets`.

To close, post the evidence first with `gh issue comment N --body-file <file>`, then run
`gh issue close N --reason completed|"not planned"`. `gh issue close` has no file form, and a
backtick body passed inline under zsh loses its evidence silently (gate-5-retro 4.2(c)).

### 3. Judge (different model, evaluator role) — REQUIRED

Resolve with `tools/launchd/resolve-role-spawn.sh evaluator`. The default chain is `sonnet` →
`pi:ollama/minimax-m3:cloud` → `pi:openrouter/minimax/minimax-m3`. **The judge must be a different
model from the verifier that produced the verdict; sharing a vendor is allowed (D-TRIAGE-10, Mark
2026-10-15), e.g. a haiku verifier judged by sonnet.** The resolver already reroutes a same-model
judge. If no distinct judge is reachable, take no ⚖ action this iteration and put the items in the digest. A verdict
without a judge is a report, never an action.

The judge reviews **every verdict that triggers an action** (all ⚖ rows) and **every `VERIFIED`**.
It gets the item, the verifier's verdict and evidence, and `<DEV_SHA>`. It returns
`CONCUR | DISSENT: <one line>` per item. A dissent downgrades the item to `NEEDS-DECISION` with both
opinions in the digest. The controller never breaks a tie itself.

### 4. Attestations — the contract Part A parses

**The format is defined in `design_docs/planned/m-coordinator-auto-approval-policy.md` §5
("The attestation contract").** That section, and the `docs/internal/triage-attestation-v1.md`
it names, are authoritative. This file restates only the writer's side; it does not duplicate
the parser rules. If they disagree, §5 wins and this file is stale.

One PR comment per attested PR (`gh pr comment N --body-file <file>`), containing exactly one
block, with the fields **in this order, one per line, and no extra keys**:

```
<!-- ailang-triage-attestation v1
verdict: VERIFIED
repo: sunholo-data/ailang
pr: <number>
head_sha: <40 lowercase hex: the PR head the verifier read>
dev_sha: <40 lowercase hex: the origin/dev the verifier read>
verifier: <provider:model that produced the verdict>
judge: <provider:model that concurred>
evidence: <URL of this iteration's evidence comment on the bookkeeping issue>
issued_at: <RFC3339 UTC, e.g. 2026-10-15T12:00:00Z>
-->
Triage: VERIFIED at <short head> by <verifier>, judged by <judge>. [evidence](<url>)
```

- **`sig` (`sig: hmac-sha256:<64 hex>`, after `issued_at`) is written ONLY when a signing key is
  configured** by the mechanism §5 names (Part A milestone M-signing; decision D3, HMAC key in
  Secret Manager or a separate GitHub identity, is unresolved). Until then, **omit the `sig`
  line entirely. Never invent a key, secret or placeholder signature.**
- **Unsigned attestations are informational.** Part A's parser rejects them (rule 2), so they
  feed the digest's "ready for Mark to approve" list and the shadow ledger. They are not an
  approval signal.
- `head_sha` is the head the verifier read. Re-read `headRefOid` immediately before posting. If
  it has moved, do not post; the item is re-verified next iteration (a new push invalidates the
  attestation, D-TRIAGE-9).
- Post the **evidence comment first** (the iteration's verdict table on the bookkeeping issue),
  then use its URL as `evidence`.
- Never edit an attestation comment. Part A treats an edited one as invalid (rule 4). Post a new one.
- Only `VERIFIED` is attested. Only `verifier != judge` attestations are posted.

### 5. Shadow ledger (clause 3)

Every verdict, actioned or not, is appended to
**`~/.ailang/state/mission-triage-shadow-ledger.jsonl`**, one JSON object per line, append-only.
The same rows go in the bookkeeping comment as a table. This is the evidence Part A's policy is
scored against for at least two weeks before it auto-approves anything.

```json
{"ts":"2026-10-15T12:00:00Z","iteration":1,"kind":"pr|issue|card","number":1747,"card":"apr-a4f0a81c",
 "head_sha":"<40hex or null>","dev_sha":"<40hex>","verdict":"VERIFIED","verifier":"codex:gpt-6-luna",
 "judge":"claude:claude-sonnet-5-5","judge_result":"CONCUR|DISSENT|none","action":"attested|closed|labelled|commented|none",
 "evidence":"<url>","outcome":null}
```

- `outcome` is filled in **by a later iteration** as a NEW row with the same `kind`/`number`,
  `"verdict":"OUTCOME"`, and `outcome` set to one of `merged`, `closed-unmerged`, `card-approved`,
  `card-rejected`, `reopened` or `still-open`. Never rewrite a past line.
- **Each digest scores the ledger**: of the items verdicted in the last 14 days that now have an
  outcome, how many agreed (`VERIFIED` → merged or approved; `CLOSE-*` → still closed, not
  reopened; `NEEDS-FIX` → not merged unchanged)? Report `agree/total` and list the disagreements.

### 6. Red `dev` (D-TRIAGE-2) — lead the digest, route the fix, never fix

Gate 1 reads the latest `CI` runs on `dev`. If `dev` is red while V1 is paused
(`~/.ailang/state/mission-control.disabled` present), this loop owns it:

1. The digest **leads** with it: failing run URL, first failing job, and the first red commit.
2. Route the fix. A product defect goes to `design-doc-creator` (a design-doc request naming the
   failing job and commit). A harness defect (`tools/launchd/`, CI plumbing) goes to
   `ailang mission ticket file`. Link whichever you filed.
3. **Never fix it in this loop**, and never push. Ownership returns to V1 when V1 is re-armed.
4. It triggers one Discord post. It is `[urgent]` to Daneel **only the first iteration it is
   seen** (a green→red transition, or a different failing check); after that it leads the
   `[normal]` digest (§7).

Level 1 actions merge nothing, so a red `dev` does not block them.

### 7. Communication (D-TRIAGE-3) — exact commands

Every send uses the prod store prefix. Never export it globally:

```bash
MSG="env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=ailang-multivac"
```

- **Bookkeeping issue (every iteration).** The full digest and the ledger table, via Gate 5's
  report step (`--body-file`). The digest leads with red `dev` if any, then **Decisions for Mark**,
  then **Ready for Mark to approve** (unsigned attestations, each with
  `ailang coordinator approve <task> --remote gcp`), **Orphans**, **Resolved without handoff**
  (T4), counts, and the ledger score.
- **Discord: ONLY when there is a decision for Mark, an orphan, a red `dev`, or a level change.**
  Never a routine post. One short message (Discord truncates at 2000 chars): counts, the top 3,
  and the link.
  ```bash
  $MSG ailang messages send user "<counts · top 3 · link>" --title "Triage: <headline>" --from mission-triage
  ```
- **Daneel: the digest as `[normal]` every iteration. It never carries the decisions**: no
  "DECISIONS FOR MARK" block and no D-row options. Those go only in the packet (§7a), so there is
  one place to answer and the digest stays short.
- **`[urgent]` mails: the daily decisions packet (§7a) and nothing else, except** a NEW red
  `dev` (§6) or a level change. The packet carries inherited OPEN rows **by design**; the
  "not mailed before" test applies only to the other two. A red already reported and orphans
  go in the digest; an orphan needs a card, not a ruling. Mark, 28 Oct 2026, after 13 urgent mails
  in 13 days: *"I dont know how to respond to them"*. Measured 2026-11-05..08: the older wording
  ("only for something Mark has not been mailed before") suppressed every packet, because
  every row in a packet is inherited. The decisions were folded into digests two at a time and
  no mail reached him.
- **The `[urgent]` payload is the ask, answerable from the mail.** Daneel mails the payload and
  puts its **first** `https://github.com/sunholo-data/` link at the top as the place to act, so
  that link is the **bookkeeping issue itself** (where the answer is typed), never a commit or
  a PR. Then one line per new decision with its options and the recommendation, the reply to
  copy, and what happens with no answer:
  ```text
  Answer by commenting on https://github.com/sunholo-data/ailang/issues/<N>
  Red dev (new): GO-2026-6860 in golang.org/x/net, routed to #1983. Nothing to answer; the fix is
  D-TRIAGE-55 in tonight's packet. Digest: <comment link>
  ```
  ```bash
  $MSG ailang messages send daneel-reports "<counts · link to the digest comment>" --from mission-triage --title "[normal] Triage digest: <headline>"
  $MSG ailang messages send daneel-reports "<the red/level change, as above>" --from mission-triage --title "[urgent] Triage: red dev <id>"
  ```
  The body is **positional**. `messages send` has no `--body-file` flag and would send the
  literal string (gate-5-retro step 3).

### 7a. The decisions packet (D-TRIAGE-48) — the list Mark answers in the morning

Mark, 2026-11-04: *"I'm overwhelmed and/or never see the decisions to make them."* The digest
and a link were not enough. Send **the list itself**:

- **When — a mechanical test, not a judgement**: the packet is DUE when (i) any ledger row is OPEN
  or any card is ready to approve, (ii) the iteration starts at or after 18:00 UTC or before
  05:00 UTC (Daneel's morning brief is mailed at about 05:20 UTC), and (iii) the epoch in
  `~/.ailang/state/mission-triage-last-packet` is more than 12h old, or the file is missing.
  When DUE, send it **before** the digest, then write the epoch:
  `date +%s > ~/.ailang/state/mission-triage-last-packet`. The Gate-5 report states
  `packet: sent <message id>` or `packet: not due (<which of i–iii failed>)`. A DUE packet is
  never skipped because the rows are inherited, the list is unchanged, or a lane is degraded.
  If the judge is down, send it marked `(unjudged)`.
- **What**: at most **5** numbered items, ranked: (1) security/credential incidents, (2) cards
  ready to approve (unsigned attestations), (3) design freezes blocking a planned sprint,
  (4) everything else, oldest first. Below the list: "+N more held, in the digest: <link>".
- **Each item is one line, answerable without opening anything**: what is being decided, the
  recommended answer, what the other answer costs, and `(reversible)` or `(final)`. Approvals
  name the card and what approving dispatches.
- **"yes" must change something.** Before sending, ask of each item: *if Mark replies "yes",
  what happens next?* The answer must be a concrete state change: a card is approved and
  dispatches X, a design choice is frozen as Y, an issue closes, a key is rotated. If the answer
  is "Mark reviews something" or "it stays held pending rulings", the item is **not allowed**.
  Decompose it (§0b) and send the children instead. Never phrase A as "review …", "record
  rulings on …" or "obtain a ruling …". Measured 2026-11-05: 4 of the first packet's 5 items
  were "A: review X", so "all yes" released nothing.
- **Items you cannot make one-liners** go under a separate `Needs a read (not counted):` line,
  at most 2, each with a link and the reason it will not fit on one line. They are not numbered,
  so "all yes" can never cover them.
- **The last line is the reply grammar**: `Reply e.g. "1 yes, 2 yes, 3 B" or "all yes". No answer = HOLD.`
  "yes" means the recommended answer. **Mark replies by email to Daneel**, not on GitHub: Daneel
  mails the packet as a numbered review and relays the answers here as one relay-format comment on
  the bookkeeping issue (Gate 0, THE RULING RELAY — D-TRIAGE-4, live 8 Dec 2026). So the packet
  must carry what the relay reads: **the bookkeeping issue's URL** (the `+N more held` link does),
  **every D-row's `D-TRIAGE-<n>` id**, and on an approval line **the card's `task-<8 hex>` id and the
  word "approve", with no D-TRIAGE id on that line**. Daneel approves such a card through the
  coordinator only on a yes, at most two a day; a D-row that merely names a card is a decision and
  is never approved by the relay.

```text
Triage decisions for the morning (5 of 14 open):
1. D-TRIAGE-36 credential incident: rotate the exposed key (rec.) — B defers with it still live. (final)
2. Approve task-xxxxxxxx / #2100 sprint-planner plan: dispatches sprint-executor (≤$25). Rec. yes. (final)
3. D-TRIAGE-27 SMT freeze: A (rec.) truncating Int div/rem as designed — B returns it for revision, ~1 wk. (reversible)
4. D-TRIAGE-50 #2105 D1: A (rec.) an unknown constructor is a hard error, not a warning — B warns, so typos reach runtime. (reversible)
...
Needs a read (not counted): #2073 containment model — four interlocking choices, see <link>
+9 more held: https://github.com/sunholo-data/ailang/issues/<N>#issuecomment-<id>
Reply e.g. "1 yes, 2 yes, 3 B" or "all yes". No answer = HOLD.
```

```bash
$MSG ailang messages send daneel-reports "<the packet>" --from mission-triage --title "[urgent] Triage decisions for the morning: <n> of <total>"
```

If `daneel-reports` refuses (rc1, undeclared — every iteration so far), send the same title and
body to `controlplane`, the fallback Daneel already triages. Replies come back through Daneel's
ruling relay once it exists (D-TRIAGE-4); until then Mark answers in an attended session and it is
recorded with `scripts/mission_answer.sh`. Never treat silence as an answer.

### 7b. This iteration's own record PR: one at a time, ready, and landed (D-TRIAGE-81)

A record left in a draft is invisible: the next iteration reads a stale ledger, and the decisions
it opened never reach `dev`. Measured 2026-11-04..09: 8 stacked draft record PRs
(#2114 … #2170). `dev` showed 15 OPEN rows while the digests said 44, and D50–D79 existed only on
branches. The loop merges **this PR and no other** (D-TRIAGE-81). Every other merge stays outside
Level 1.

1. **One open record PR at a time.** At Gate 1, run
   `gh pr list --state open --search "head:triage/" --json number,headRefName`. If one exists,
   check out its branch, rebase onto `origin/dev`, add this iteration's commits, and push.
   Do not open a new one while one is open.
2. **Open it ready, never draft**, from the `sunholo-voight-kampff` account, with only
   `design_docs/triage-mission*.md` in the diff and `scripts/mission_decisions.sh --check` passing.
3. **A red that is not in the record's files** (e.g. a runner cancellation, or a red inherited
   from the base; read the failing STEP) gets one `gh run rerun <run> --failed`.
4. **Land it** when all of these hold: (a) `gh pr view N --json files --jq '.files[].path'` lists only
   `design_docs/triage-mission*.md`; (b) `scripts/mission_decisions.sh --check` passes on the head;
   (c) every required check is green **now**. An armed auto-merge is a prediction, not a landing
   (gate-3b-ci-green.md). Merge with
   `gh pr merge N --squash --delete-branch --match-head-commit <head sha>`, then put
   `record: merged #N <sha>` in the digest. If any other file is in the diff, do not merge;
   it needs an attended review.
5. **If it cannot land this iteration**, make it visible: the digest and the packet's last line
   both carry `record: #N <red: step | pending> (unmerged since <date>)`, and step 1 picks it up
   next time.

### 8. Recording the queue fingerprint (the LAST step of the iteration)

The driver's TRIAGE IDLE PRE-CHECK skips a fire whose queue fingerprint equals the recorded one,
so the file must be written **only after this iteration's digest is posted** (the end of Gate 5).
A fire that dies before its digest leaves the old fingerprint, and the next fire re-runs.

```bash
/bin/bash "$MISSION_DRIVER_ROOT/tools/launchd/lib/triage-fingerprint.sh" --record
```

Run it before Gate 5's final `stamp complete`.

Run it **after** every label, comment and close, because those move issue `updatedAt`. The
bookkeeping thread is excluded, so the digest comment itself does not count. It is the same helper
the driver runs, so the reader and the writer cannot disagree. A non-zero exit means the
fingerprint was not recorded. Say so in the Gate-5 report: the next fire will run again, which
costs tokens but loses nothing.
