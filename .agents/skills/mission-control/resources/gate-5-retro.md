## Gate 5 — RETRO + REPORT

First action: `case "${MISSION_DRIVER_ROOT:-}" in /*) bash "$MISSION_DRIVER_ROOT/tools/launchd/mission-heartbeat.sh" stamp gate-5 ;; *) echo "MISSION_DRIVER_ROOT must be absolute (got: ${MISSION_DRIVER_ROOT:-})" >&2; false ;; esac`.
After every Gate-5 report has been sent and this iteration is fully complete, run
`case "${MISSION_DRIVER_ROOT:-}" in /*) bash "$MISSION_DRIVER_ROOT/tools/launchd/mission-heartbeat.sh" stamp complete ;; *) echo "MISSION_DRIVER_ROOT must be absolute (got: ${MISSION_DRIVER_ROOT:-})" >&2; false ;; esac` as the final gate action.
**Triage (`MISSION_NAME=triage`)**: the report also follows `gate-3-triage.md` §7 (digest shape,
and Discord/Daneel only on its stated triggers). Its §8 fingerprint `--record` runs after every
report has been sent and before `stamp complete`.
Attended setup: export MISSION_DRIVER_ROOT="$(cd /path/to/driver-checkout && pwd)" before the first stamp; the stamp refuses an unset, empty or relative root.

### IDLE RECORD — product and fleet no-pick fires

For product missions, record only a NONE pick because all candidates need a human.
For fleet, record only a NONE pick sustained by the independent judge with verdict NONE.
Record only when no item was picked, built or landed, no item is parked on a lane or clock,
and the fire completed without a failed probe, controller or role fallback, or gate you
could not run. (This rule governs full fires; a re-screen fire is recorded by the driver, see below.) For fleet, merging an earlier fire's record PR is bookkeeping, not a landing.
But record only if this fire leaves no fleet PR open that a later fire must merge: merge this
fire's own record PR first (Gate 3b's bounded poll), or do not record. A matching next fire exits
before it could merge one. The exception is a PR blocked only on a required red on dev, because
dev turning green changes the fleet fingerprint.
After every report has been sent and before `stamp complete`, run:

```bash
bash "$MISSION_DRIVER_ROOT/tools/launchd/lib/idle-fingerprint.sh" --record
```

It records the snapshot the driver took before you started (keyed by `MISSION_FIRE_ID`), dropping only saved inbox IDs that are no longer unread. New unread IDs and other mid-fire changes, including attended rulings, still wake the next fire. If the inbox read fails or the snapshot predates row storage, it warns and promotes the original line.
rc≠0: say so in the report; do not retry or hand-write the fingerprint file.
The next product fire exits before any probe while {head outside record paths, ledger statuses,
allowlisted directives, unread mission inbox, red checks on the branch tip, open nightly-rig issues
and the latest failure per report kind (failing target set, or report identity when the target list
is missing or invalid)} stays unchanged. The next fleet fire exits before any probe while
{open-ticket set (signature, slots_lost, last_seen), ledger statuses, allowlisted directives on the
current and previous bookkeeping issue, unread `mission-fleet` inbox, dev's required-check verdicts **while an open `fleet/*` PR exists (otherwise one constant row)**}
stays unchanged. A product record older than 24 h forces a full fire. A fleet record lives 7 days (D-FLEET-54 = A). When it has expired and the inputs still equal it, the driver runs a **re-screen fire** instead of an iteration. The re-screen uses controller `claude:claude-sonnet-5-6`, 1200 s, one attempt, and a short read-only prompt that never loads this skill. If sonnet is unavailable, the fire is a normal full fire. The driver parses the reply's single `RESCREEN-VERDICT:` line. On an exact NO it runs `--record` itself (this fire's start snapshot). Anything else records nothing, and the next scheduled fire runs in full. A re-screen's sonnet controller is the ruled lane, not a fallback, and it spawns no roles, so the no-fallback rule above does not apply to it. Slot rows read `verdict=RESCREEN-*`. A charter edit that flips no ledger row is NOT an
input: an attended change of direction should flip or add a ledger row. Ticket:
`driver:idle-fire-writes-full-block-report`.

1. Scan this iteration's friction (evaluator feedback, executor corrections, your own dead ends)
   plus unread `docs/sprint-retros/` material. Route each item to exactly ONE lane:
   - **skill fix** — edit the offending SKILL.md. Max ONE skill edit per iteration; requires ≥2
     recorded frictions pointing at the same gap; state both in the commit message.
   - **process fix** — edit the mission doc (guardrails/ordering/routing policy per its rules).
   - **backlog** — new design doc via design-doc-creator, or re-prioritize the queue.
2. Routing-policy change? Only with ≥3 evidence rows; stamp it in the mission doc.
2b. **COUNT THE HARNESS SHARE — the Gate-2 admissibility cap is only real if something reads it.**

    ```bash
    # Count LOG headlines, never the index: the regenerated index truncates long headlines
    # before the trailing [CLASS] tag, and its HARNESS grep spanned the whole file.
    HS="/tmp/harness-share-${MISSION_NAME}.txt"
    cat "design_docs/${MISSION_NAME}-mission-log-archive.md" "design_docs/${MISSION_NAME}-mission-log.md" 2>/dev/null \
      | grep -E '^## [0-9]+ — ' | sort -t' ' -k2,2n | tail -20 > "$HS"
    wc -l < "$HS"                                                       # rows; the control, expect 20
    grep -c '\[HARNESS\]' "$HS"                                         # harness rows
    grep -cE '\[(PRODUCT|HARNESS|ADMIN|REFUTATION)\]' "$HS"             # tagged rows
    ```

    Report the share over the last 20 iterations in the digest, one figure, every time, as
    `harness/tagged` (e.g. `6/20`). An untagged row is unmeasured, not ADMIN: if tagged is below
    rows, say how many rows are untagged. Rows below 20 means the log is younger than 20
    iterations or the headline pattern missed; check the log before quoting the figure.
    **Why not the index** (fleet iterations 110 and 111): the prescribed
    `grep -c '\[HARNESS\]' <index>` counted the whole file, not the last 20, and inside the last
    20 index rows it found 1 HARNESS row where the log headlines carried 6. The five it missed
    (93, 96, 97, 105, 109) are truncated to `...` before the tag (`indexLine` cuts titles over
    150 runes), and the index is newest-first, so its `tail -20` row count took the OLDEST rows.
    So the one-third alarm below could not fire from it.
    Under the attended-only rule (Gate 2) this share should now trend to ZERO for loop-authored
    work — a non-zero figure means either an escalation was recorded (correct) or the rule was
    breached (report it as a breach, by row).
    **A rising share is a signal to STOP AND ASK MARK, never to work harder** — it means the
    mission is repairing itself instead of working, which is the condition that took the fleet
    to 55% and cost it two weeks (iterations 309–348: 16 lines of compiler and stdlib).
    If the share exceeds one third over 20 iterations, say so in the digest under its own
    heading and name the harness rows responsible.
2c. **COUNT BAR-MOVING LANDINGS — the drift alarm (Mark, attended 2026-09-26).** 2b catches the
    loop repairing itself. This check catches the quieter failure: well-executed PRODUCT work
    that no longer moves the bar (Gate 2's CRITICAL-PATH CHECK, with the `mission-world` 189/193/194
    instance). For each of the last 3 landings, record which UNMET clause it moved, or "none".
    **If all 3 read "none" while Gate 2's clause map shows a routable UNMET-clause row, the digest
    LEADS with a `DRIFT` line** naming the three landings and the idle critical-path rows, and
    `DECISIONS FOR MARK` carries a proposed regroom (a complete ask: order, recommendation,
    default). As with 2b, a drift alarm is a signal to STOP AND ASK MARK, never to work harder.
3. Morning report, TWO channels (both required); the controlplane title carries a severity word (3d). **DIGEST FORMAT, HARD-CAPPED (Mark directive
   2026-07-31: "the github progress issues are very verbose … we could work on more conciseness").**
   The issue thread is a COMMUNICATION channel, not loop memory — the loop never re-reads its own
   reports (Gate 0 filters for Mark's comments only); the full record lives in the charter STATUS
   + mission log, which Gate 4 already wrote. Do NOT mirror the STATUS entry into the issue.
   Every `ailang messages` command in this step runs with `env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=ailang-multivac` inline (as the driver's own sends do); on the local store the inbox guard refuses `controlplane` and the 3(c) read cannot see the message.
   - `env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=ailang-multivac ailang messages send controlplane "<digest>" --title "Mission iteration N: <headline>"
     --from "mission-${MISSION_NAME:-control}"`
     **⚠ THE BODY IS A POSITIONAL ARGUMENT, AND `ailang messages send` HAS NO `--body-file` FLAG —
     IT SILENTLY ACCEPTS THE LITERAL STRING `--body-file /path` AS THE MESSAGE BODY, EXITS 0, AND
     PUBLISHES A PUB/SUB NOTIFICATION FOR A MESSAGE WHOSE CONTENT IS GONE** (added 2026-08-22 V1
     iteration 252; instance 1 is `mission-world` iter-110, whose cross-mission message arrived at
     V1 with a body reading exactly `--body-file /tmp/w110_xmsg.txt` — recoverable only because
     the file happened to still exist on the shared rig; instance 2 is V1 iteration 252's own
     reply, which failed identically **in the same iteration that had just read World's**). The
     form above is CORRECT — the trap is that this very gate prescribes `--body-file` for the
     `gh` channel one line below, and the rotation step at 4.2 emphasises it hard ("`--body-file`,
     never an inline `--body`") for good reason. So the reader learns "always `--body-file`" from
     the loud rule and carries it to the adjacent command, where it is not a flag at all. Two
     missions made the identical substitution; that is a property of this file's layout, not of
     either controller.
     Note which half of the channel survives, because it is what conceals the loss: the **title**
     parses fine, so the message appears in `ailang messages list` looking entirely normal, and
     the sender sees `✓ Message sent` plus `✓ Pub/Sub notification published`. Gate 0's own
     mechanism-B rule already names this class — **a reporting command's exit code describes the
     request, not the delivery** — and it is worse here than for `gh issue close --comment`,
     because there is no `! already closed` warning of any kind. The recipient gets a title and a
     path that means nothing on their machine.
     **Rules. (a)** Pass the body POSITIONALLY, and pass flags with the single-dash Go form this
     CLI actually parses (`-title`, `-from`); read `ailang messages send --help` rather than
     assuming the `gh` flag vocabulary transfers. **(b)** For a long body, use a quoted command
     substitution — `env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=ailang-multivac ailang messages send controlplane "$(cat /tmp/body.txt)" -title "…" -from "…"`
     — which is safe for markdown: substituted output is not re-scanned, so backticks inside the
     file stay data. **(c)** ASSERT THE ARTIFACT after sending: `env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT=ailang-multivac ailang messages read --peek --json <id>` and
     confirm the body is your text, exactly as Gate 0 requires a comment count to grow. `--peek`
     keeps the message unread so Daneel's hourly unread triage still sees it. Every flag must
     come BEFORE the id because the CLI's Go flag parser stops at the first positional argument:
     a trailing `--peek` is silently ignored and the message is marked read. **(d)** A
     re-send of the same title is refused as a duplicate — change the title or pass `-force`, and
     say in the re-send why. **(e)** When a message ARRIVES looking like this, the sender's content
     may still be on the rig at the named path; read it before replying, and tell the sender their
     body was lost, or the same silent failure recurs in both directions forever.
     Mission-independent, and the generalisation is this file's own recurring shape: **a flag
     vocabulary is per-tool, and an emphatic rule about one tool becomes a bug in the tool beside
     it.** The tell: you are about to write `--body-file` on a command that is not `gh`.
   - `gh issue comment "$MISSION_GH_ISSUE" --repo "${MISSION_REPO:-sunholo-data/ailang}" --body "<digest>"`
     — the human-facing bookkeeping thread (Mark reads by email; number comes from the driver env /
     `~/.ailang/state/mission-${MISSION_NAME}-gh-issue`, NOT hardcoded and NOT the bare,
     fleet-shared `mission-gh-issue` — see the Repo Profile).
   - **3d. THE `controlplane` TITLE CARRIES A SEVERITY WORD, SO DANEEL TRIAGES IT (Mark, attended
     2026-09-28: decisions should reach him through Daneel, "with correct triage").** Daneel
     (Mark's PA) reads `controlplane` hourly and routes each message by the FIRST word of its
     title. Untagged reads as `fyi`: measured 2026-09-28, all 150 digests in Daneel's ledger were
     `fyi · NOTE`, so decision asks were counted and never shown. Prefix the controlplane title
     (the `gh` comment is unchanged):
     | Title starts | When | Daneel does |
     |---|---|---|
     | `[urgent]` | a NEW ask blocks the critical path: this iteration's Gate 2 took off-critical-path work or idled because of it | one email to Mark within the hour |
     | `[normal]` | `DECISIONS FOR MARK` holds an ask that is NEW this iteration (first filed, or its options or recommendation changed), or the digest leads with a `DRIFT` line | a line in Mark's next morning brief |
     | `[fyi]` | everything else, including asks that are already pending and unchanged | a count in the evening summary |
     Example: `-title "[normal] Mission world iteration 203: row 23 parked — D-WORLD-42 needs Mark"`.
     Name the decision id in the title when it is `[normal]` or `[urgent]`, because the brief shows
     the title first. Do not raise an unchanged pending ask to `[normal]` again: that repeats it in
     every brief, and Daneel escalates at most five a day (over the cap an urgent becomes a
     brief line, not silence). The ruling still comes back the usual way (issue comment or
     attended session). Daneel is a messenger; it never replies, marks read or dispatches work.
   **The digest — ≤26 lines / ≤2,200 chars, exactly these sections, nothing else (Mark directive
   2026-08-31: the report exists so Mark can PRIORITIZE — goal distance, the banked queue and
   complete decision asks go IN; narrative goes OUT):**
   ```
   **Iteration N — <one-line headline>**
   - **Pick**: <item> (<why in ≤1 clause, only if not the queue head>)
   - **Outcome**: LANDED/PARKED/none · [PRODUCT|HARNESS|ADMIN|REFUTATION] · evaluator <score> · <commit SHAs as links>
   - **Progress**: <distance to the charter's finish line, in the charter's own countable unit —
     e.g. "sweep 7/93 sites converted (M1 of 4 milestones)" or "1.0: clauses 4, 5, 6 unmet" —
     then what THIS iteration moved. A HARNESS/ADMIN iteration, OR a PRODUCT iteration on an
     already-MET clause, writes "goal unmoved" in those words.>
   - **Up next (banked)**: <top 2-3 READY queue items, each "<item> — <why it ranks>" on one line>
   - **Key find**: <≤2 sentences, ONLY if it should change Mark's priorities — else omit the row>
   - **Cost**: metered $<x> · quota buckets <list> · routing: <`$MISSION_ROUTING_NOTE` verbatim,
     or "as configured" when it is empty — the driver no longer comments model up/downgrades on
     the thread (Mark 2026-10-01: comment spam); this clause is where they surface now>
   - **DECISIONS FOR MARK**: "none", or one bullet per ask. A complete ask carries INLINE: the
     question in one sentence · each option with a one-line consequence · the loop's own
     recommendation · the default if unanswered (and when it triggers). Model on
     D-MOTOKO-WORKDIR-2, answered in 21 characters BECAUSE the ask was complete. An ask Mark
     must research before answering is not an ask; it is homework, and it will sit unanswered.
   Full record: <link to the charter STATUS entry / log>
   ```
   Work-class tags (tag honestly — the weekly report aggregates the mix, and "everything is
   HARNESS" is itself the signal Mark is watching for): PRODUCT = an AILANG user or eval model
   experiences the change (language, stdlib, prompts, examples, published docs, registry, eval
   benchmarks as a surface); HARNESS = loop/CI/routing/observability/git-hygiene machinery;
   ADMIN = bookkeeping only; REFUTATION = a premise died, nothing shipped.
   Mirror the class tag into the Gate-4 log headline (trailing `[CLASS]`) and repeat the same
   `**Progress**:` line inside the log entry — `tools/mission-weekly-report.py` parses both the
   way it already parses `**Next**` (the log keeps its `**Next**` field; only the digest replaces
   Next with the banked list). If the charter defines no measurable finish line, write
   "Progress: charter has no finish line" — and that sentence is a standing Gate-5 process-fix
   trigger to add one (a goal block with a countable unit), outranking other retro lanes.
   The DECISIONS row is first-class — it is the one section Mark acts on; never bury an ask in
   prose. No gate-by-gate narration, no routing-evidence dump, no war stories (those belong in
   Gate 4's charter/log record). End the body with:
     `🤖 Generated with [Claude Code](https://claude.com/claude-code)`

4. **WEEKLY THREAD ROTATION (Mark 2026-07-16 — do this BEFORE posting the report):** the
   bookkeeping thread rolls weekly so neither GitHub's UI nor Gate-0's comment fetch grows without
   bound (#329 hit 120KB/53 comments in 6 days). **Rotate when** (either): the current time is past
   the most recent **Monday 07:00 LOCAL time** (the quota-reset boundary, in the rig's own
   timezone — NOT UTC; compare with `date` output, not `date -u`) AND the current issue was created
   before that boundary; OR the current issue has >80 comments. **The timezone is load-bearing, not
   pedantry** (stamped iteration 114 after iterations 111/112/113 each flagged the omission, the
   third time verdict-relevantly): `#484` was created `2026-07-27T05:27:49Z`, so read as UTC (07:00Z)
   the boundary sits BEFORE creation and the issue spuriously rotates at one day old, while read as
   local CEST (= 05:00Z) it correctly does not. Issue `createdAt` comes back from `gh` in UTC, so
   convert one side explicitly rather than comparing the two strings as-is. To rotate:
   1. `gh issue create --repo "${MISSION_REPO:-sunholo-data/ailang}" --title "<mission> bookkeeping — week of <this
      Monday's date>" --body "<5-line state snapshot: queue head · fleet state · parked-for-human
      list · link to predecessor issue #N · directive convention: comments from
      @MarkEdmondson1234 on THIS issue steer the loop>"` — the mention auto-subscribes Mark.
   2. **Open the new thread with last week in one screen (Mark 2026-08-12) — FAIL-SOFT.**
      ```bash
      # --- WEEKLY OPENER START ---
      WK="${TMPDIR:-/tmp}/wk-$MISSION_NAME.md"
      RPT=""
      tried=""
      for c in "${MISSION_DRIVER_ROOT:+$MISSION_DRIVER_ROOT/tools/mission-weekly-report.py}" \
               tools/mission-weekly-report.py \
               "$HOME/dev/sunholo-data/ailang/tools/mission-weekly-report.py" \
               "$HOME/dev/sunholo-data/ailang-motoko/tools/mission-weekly-report.py"; do
        [ -n "$c" ] && [ -f "$c" ] || continue
        if rm -f "$WK"; then
          rc=0
          python3 "$c" --mission "$MISSION_NAME" > "$WK" 2>/dev/null || rc=$?
          if [ "$rc" -eq 0 ] && [ -s "$WK" ]; then
            RPT="$c"
            break
          fi
          bytes=0
          if [ -f "$WK" ]; then
            bytes=$(wc -c < "$WK") || bytes=unknown
            bytes=${bytes//[[:space:]]/}
          fi
          tried="$tried [$c rc=$rc, bytes=$bytes]"
        else
          tried="$tried [$c cleanup rc=$?, bytes=0]"
        fi
      done
      if [ -n "$RPT" ]; then
        gh issue comment "<new>" --repo "${MISSION_REPO:-sunholo-data/ailang}" --body-file "$WK" \
          || printf '%s\n' 'weekly report generated but did not post (non-fatal) — rotation continues' || :
      else
        printf 'NO capable weekly report for %s — tried:%s — skipping (non-fatal)\n' \
          "$MISSION_NAME" "${tried:- none (no candidate file exists)}" || :
      fi
      # --- WEEKLY OPENER END ---
      ```
      Four properties, each the fix for something that has already bitten:
      **(a) FAIL-SOFT.** Rotating the thread is essential; opening it with a summary is not. A
      formatting bug in the report must never wedge the bookkeeping of three loops, so every arm
      falls through to `echo` and rotation proceeds.
      **(b) The `$HOME` fallbacks cover missions such as Ailang World with no repo-local copy.**
      The generator reads its checkout's mission registry and uses the workdirs it declares.
      A shared generator avoids a separate copy in every mission repo (the drivers were already
      233 lines adrift as of 2026-08-12).
      **(d) CAPABILITY, NOT EXISTENCE.** A copy must generate a nonempty report and return zero for
      the current mission: in stapledon iteration 153, the motoko copy passed `--help` and failed
      `--mission stapledon` with rc 1 and 0 B. Try the driver pin first because rig missions run
      the shared `origin/dev` driver and its checkout carries the corresponding mission registry.
      **(c) `--body-file`, never an inline `--body`.** A markdown body is *made* of backticks, and
      iteration 149 lost its evidence out of a `gh issue close --comment` when unescaped backticks
      triggered zsh command substitution — `gh` reported `✓ Closed` on a comment whose evidence had
      been surgically removed. Same class, same surface.
      **`--mission` scopes it deliberately:** each mission rotates independently, so an unscoped
      fleet report would land three times, two thirds of it off-topic for the thread it is in.
   3. Final comment on the OLD issue: "→ continues in #<new>" — then `gh issue close` it.
   4. Write the new number to `~/.ailang/state/mission-${MISSION_NAME}-gh-issue` and the old one
      to `~/.ailang/state/mission-${MISSION_NAME}-gh-issue-prev`. **NEVER the bare
      `mission-gh-issue`** — that path is fleet-shared and this step is the one that would clobber
      a sibling's live pointer (Repo Profile, iteration 246).
   5. Post this iteration's report to the NEW issue.
   **Rotation-week catch:** on the first iteration after a rotation (the `-prev` file is fresh),
   Gate-0's Mark-comment read must ALSO check the predecessor issue — Mark may have replied to the
   old thread over the boundary. Same allowlist + watermark: `mission_directives.sh --issue <prev>
   --watermark-file ~/.ailang/state/mission-<prev>-last-seen`, and `--mark` against that same file.
