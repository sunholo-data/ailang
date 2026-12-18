# Sprint plan: fleet iteration 197, ticket `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci`

Ruling: D-FLEET-54 = A (Mark, attended 2026-12-13, "the recommended option as written").
Base: `origin/dev` = `a155525b4`. Line numbers below were re-read at that commit.
Cause 3 (40-commit lookback / `absent` token) is **dropped** and is not planned.

**Milestones (the full change is about 480 changed code lines plus docs, over the ~400 cap):**
- **M1 = parts 1 + 2**: fleet expiry 7 days (an expired fleet record still means a full fire, as today), plus the open-fleet-PR gate on dev's required checks. It lands green on its own.
- **M2 = part 3**: the re-screen fire, built on M1.

Ready-to-apply patches, generated from the prototype and checked to apply to a clean `git archive a155525b4 tools/launchd` in sequence:
- `/tmp/fleet_i197/patches/M1.patch`: 136 changed lines, including the real fixtures and PROVENANCE.
- `/tmp/fleet_i197/patches/M2.patch`: 340 changed lines.

Apply with `patch -p1 < …` from the repo root. Docs and the changelog (section 5) are not in the patches.

Prototype trees:
- `/tmp/fleet_i197/m1/tools/launchd` (M1 only)
- `/tmp/fleet_i197/proto/tools/launchd` (M1 + M2)

---

## 1. Interpretations of the ruling

Where the ruling's words left a choice open, these are the readings used. Each is the one closest to the doc's proposed D-FLEET-55 B and D-FLEET-56 A text.

| # | Ruling words | Reading used | Why |
|---|---|---|---|
| I1 | "fleet expiry 7 days" | A fleet record expires when `age > 604800` s. This is a strict `>`, the same semantics as today's `> 86400`. A garbled, missing or negative `at=` counts as expired: the default age becomes `604801`, which is past both expiries. | Same rule as today, scaled to 7 days. Garbage must still expire for the fleet. |
| I2 | "(product missions keep 24 h)" | Product records still expire at `> 86400`. Product missions get no PR read and no re-screen. The literal `[ "$_mi_age" -gt 86400 ]` is kept on purpose: the product suite's `--mutations` `age` mutant edits that exact text with sed. | Product suite must stay green **unmodified**, including its mutation harness (measured: `MUTATION age KILLED`, EXIT=0). |
| I3 | "a fleet PR" | An **open** PR in `MISSION_REPO` whose `headRefName` starts with `fleet/`. Drafts and any base branch count. It is read with `gh pr list --repo R --state open --json number,headRefName --limit 1000` and filtered client-side, **not** with `--search`. | D-FLEET-55 B: "head `fleet/*`". The search index lags; the GraphQL list does not. |
| I4 | "other than the fire's own record PR" | This is identified **by timing, not by branch name**. (a) The **pre-check** runs before the fire has done anything, so its own record PR cannot exist. (b) **`--snapshot`** runs after the overlap guard and before the controller is spawned (asserted by the existing `driver_snapshot` order check), so it cannot exist yet either. (c) **`--record`** reads no PRs: it promotes the snapshot's rows and refilters only `inbox` rows. The existing `snapshot_promotion` arm already pins "promotion reads exactly once, from ailang". So no call site needs an exclusion. An **earlier** fire's record PR that is still open does count as a fleet PR. | Gate 5's dev-red exception still works: a record PR left open, blocked only on a red dev check, keeps dev's checks hashed, so dev turning green still wakes the fleet to merge it. Excluding `fleet/*-record` heads would have parked that PR for 7 days. Cost: one extra full fire per such episode (risk R2). |
| I5 | "otherwise one constant row" | The row is `required-gated no-open-fleet-pr` (the doc's D-FLEET-55 B text). The summary shows `required=gated` in place of `required=N red=M`. | Doc text, verbatim. The driver parses only the hash and `at=` (doc V11, V20). |
| I6 | "no check-runs read at all" | No check-runs read **and no protection (`required_status_checks`) read**: the whole of `fleet_required()` is skipped. | "The docs-gate lookback runs only while a fleet PR is open". The protection read exists only to feed that lookback. |
| I7 | A failed PR read | It **dies** (exit 1), so the driver fails OPEN to a full fire. Each of these refuses: non-zero `gh` exit, empty stdout (`jq -s` would otherwise slurp it to `[]`), not exactly one JSON array, a bad `number` or `headRefName`, a duplicate number, or `length >= 1000` (truncation). Only the real API's `[]` means "no PRs". | Ruling plus the controller brief: never silently produce the constant row. |
| I8 | Bounded network call | The PR read runs inside the existing `_mc_bounded 180` that wraps the helper at both the pre-check and the snapshot. No new bound. Measured live: the whole helper takes 2–3 s. | Same bound as every other read the helper makes. |
| I9 | "a fire whose fingerprint equals the expired record" | Fleet only, and only when `age > 604800`. The fingerprint is computed anyway (the same bounded helper call) and the **hash field** is compared, as the normal pre-check does. Changed → full fire. Failed read → full fire. | D-FLEET-54 C / 56 A text: "computes the fingerprint first and flags the fire `rescreen` when it equals the expired record". |
| I10 | "re-screens on sonnet" | The controller is `claude:claude-sonnet-5-5`, through the **same** gates as `select_model`: `_mc_is_demoted`, then `_mc_ration_refuses`, then `_mc_probe` (rc 0 required). If sonnet is unavailable, the re-screen is abandoned and **a normal full fire** runs on the normal walk, with a log line. The `MISSION_MODEL` env pin and the override file govern full fires only. | The ruling names the lane. A re-screen on another lane is not what was ruled. Falling back to a full fire keeps today's behaviour. |
| I11 | "20-min budget" | `HARD_TIMEOUT = min(HARD_TIMEOUT, 1200)` and **one attempt**: `TRANSIENT_RETRIES=1`, and a runtime-quota hit does not re-walk (`break`). Controller wall clock is at most 1200 s TERM + 60 s KILL. The stall watchdog is unchanged: its 2400 s grace means it never samples inside 1200 s, so HARD_TIMEOUT is the bound. The pre-controller overhead (bounded reads, probes, snapshot) sits outside the budget, as it does for every fire. | Retries would turn 20 min into 60. A re-walk would run the re-screen prompt on an opus or codex lane. |
| I12 | "instead of a full opus fire" | The re-screen **is** the fire. No full fire runs in the same slot. | Ruling text. |
| I13 | NO / YES outcome | **YES** writes no record; the next scheduled fire runs in full on the normal lane (D-FLEET-56 A: "A YES writes no record and leaves the next scheduled fire to run in full on the normal opus lane"). **NO** refreshes the record. **The driver** runs the existing `idle-fingerprint.sh --record`, which promotes this fire's own start snapshot (keyed by `MISSION_FIRE_ID`). The controller writes nothing. | The doc does not say who records. A driver-side record is deterministic and lets the controller run with Write, Edit and Agent disallowed. It uses the existing snapshot + `--record` path, not a hand-written file. |
| I14 | The verdict | The output of this attempt must contain **exactly one** line with the token `RESCREEN-VERDICT:`. That line must be exactly `RESCREEN-VERDICT: NO`, or `RESCREEN-VERDICT: YES` optionally followed by a space and a reason. Every other count or shape is `RESCREEN-UNCLEAR`: no record, next fire full (fail open). | A misjudged NO is bounded by the next input change (ruling), so an ambiguous NO must not record. |
| I15 | Gate 5's "no failed probe, controller or role fallback" | It does not apply to a re-screen. Sonnet is the ruled lane, not a fallback. The re-screen spawns no roles, so role-lane degradation (codex over ration) is irrelevant to it. If sonnet is unavailable, the fire becomes a full fire, and Gate 5 applies as usual. | Controller brief. Recorded in gate-5-retro.md. |
| I16 | Bookkeeping posts | A re-screen posts **nothing** new to the issue or messages. IDLE fires post nothing either. Existing driver notices are unchanged: the rc≠0 FAILED notice is episode-gated, and the lane-degradation notice is episode-gated. A RESCREEN-* slot verdict never triggers the REAPED notice. | "Keep it minimal". The YES fire's successor posts a full digest anyway. |
| I17 | When the expired record is consumed | It is **kept** at the pre-check. It is removed at the IDLE RESCREEN SELECT point, after every yield (overlap guard, boot stagger, memory gate), whether the re-screen launches or falls back. | A fire that yields after the pre-check would otherwise turn the next fire's cheap re-screen into a full fire. |

---

## 2. Code changes per file

### M1 — `tools/launchd/lib/idle-fingerprint.sh` (+31 −4)

(a) Insert `fleet_open_prs()` between `fleet_tickets()` (ends `:213`) and `fleet_required()` (`:215`):

```bash
# D-FLEET-54 = A: dev's required checks are a fleet input only while a fleet PR is open.
# "Other than the fire's own record PR" holds by timing: the pre-check runs before the fire
# and --snapshot before its controller, so neither can see a record PR this fire opens, and
# --record reads no PRs. An EARLIER fire's record PR left open counts. A failed, empty or
# truncated list dies (fail OPEN): it must never yield the constant row.
fleet_open_prs() {
  local LIMIT=1000
  gh pr list --repo "$repo" --state open --json number,headRefName --limit "$LIMIT" \
    >"$tmp/prs.json" 2>"$tmp/err" || die "open PR read failed: $(tail -1 "$tmp/err")"
  n_fleet_prs=$(jq -ers --argjson limit "$LIMIT" '
    if length==1 and (.[0]|type)=="array" then .[0] else error("expected one PR array") end
    | if length>=$limit then error("PR list hit --limit \($limit) (truncates silently)")
      elif all(.[]; type=="object" and (.number|type=="number" and .>0 and .==floor)
          and (.headRefName|type=="string" and length>0)) and (map(.number)|unique|length)==length
      then map(select(.headRefName|startswith("fleet/")))|length
      else error("invalid PR fields") end' "$tmp/prs.json" 2>"$tmp/err") \
    || die "open PR list unparseable: $(tail -1 "$tmp/err")"
}
```

(b) Call site (`:274-276`): replace the bare `fleet_required` with

```bash
  fleet_tickets
  fleet_open_prs
  if [ "$n_fleet_prs" -gt 0 ]; then
    fleet_required
  else
    printf '%s\n' 'required-gated no-open-fleet-pr' >"$tmp/required" || die 'cannot stage gated required row'
  fi
```

(c) Summary (`:353-355`, fleet branch only; the product `line=` at `:358` is untouched):

```bash
  n_tickets=$(grep -c . "$tmp/tickets")
  if [ "$n_fleet_prs" -gt 0 ]; then
    required="required=$(grep -c . "$tmp/required") red=$(grep -c ',"red"\]$' "$tmp/required")"
  else
    required='required=gated'
  fi
  line="$hash tickets=$n_tickets ledger=$n_ledger open=$n_open directives=$n_dir inbox=$n_in $required"
```

(d) Header comment (`:2-11`): add one line: "Fleet: dev's required checks are hashed only while a `fleet/*` PR is open (D-FLEET-54 = A); otherwise one constant row."

### M1 — `tools/launchd/mission-control.sh` (+9 −4)

MISSION IDLE PRE-CHECK block (`:1804-1857`):

- Comment `:1809-1810` becomes: "Records expire so inputs outside the fingerprint still get a full fire: product after 24h, fleet after 7 days (D-FLEET-54 = A)."
- `:1822` and `:1826`: change `86401` to `604801 # past both expiries`.
- `:1828`: replace `if [ "$_mi_age" -gt 86400 ]; then` with:

```bash
    _mi_expired=0
    if [ "$_mi_age" -gt 86400 ] && { [ "$MISSION_NAME" != fleet ] || [ "$_mi_age" -gt 604800 ]; }; then
      _mi_expired=1
    fi
    if [ "$_mi_expired" -eq 1 ]; then
```

The exact hunk is in `M1.patch`.

### M1 — tests and fixtures

- `tools/launchd/testdata/idle-fingerprint-fleet/` (new). Three real `gh pr list` outputs plus `PROVENANCE`; contents in section 3. The executor regenerates them with the commands in PROVENANCE and checks them in byte-for-byte.
- `tools/launchd/test_mission_fleet_idle.sh` (+~75 for M1):
  - The `gh` shim gains the exact argv case `'10:pr list --repo example/fleet --state open --json number,headRefName --limit 1000'`. It serves `$FIX/prs`, or fails when `$FIX/prs-error` exists.
  - `write_base` copies `prs-fleet.json` to `$BASE/prs`. Every existing arm therefore still exercises the required rows; existing assertions are unchanged.
  - New helper arm `pr_gate`.
  - `driver_precheck` gets new expiry arms, and `TEST_AT` lets a test seed a garbled `at=`.
  - The IDLE-row slot assertion is keyed on "exit + `nothing changed`" instead of the one label.

### M2 — `tools/launchd/mission-control.sh` (+113 −3 on top of M1)

1. **Re-screen picker.** Insert right after `select_model`'s closing `# ---…` line (`:1180`), before `HARD_TIMEOUT=` (`:1182`). Keep it **out of column 0** as `HARD_TIMEOUT=`/`TRANSIENT_RETRIES=`, because `test_controller_capacity.sh:63` greps those.

```bash
# D-FLEET-54 = A: a fleet fire whose inputs equal its expired idle record re-screens on
# sonnet with a 20-minute budget. Same demotion, ration and probe gates as select_model;
# an unavailable rung returns 1 and the caller runs a normal full fire instead.
MC_RESCREEN_MODEL=claude-sonnet-5-5
MC_RESCREEN_BUDGET=1200
_mc_select_rescreen() {
  local id="claude:$MC_RESCREEN_MODEL" rcode
  if _mc_is_demoted "$id" || _mc_ration_refuses "$id"; then
    log "re-screen controller $id unavailable (runtime limit or quota admission)"
    return 1
  fi
  _mc_probe "$MC_RESCREEN_MODEL"; rcode=$?
  if [ "$rcode" -ne 0 ]; then
    log "re-screen controller $id probe failed (rc=$rcode)"
    return 1
  fi
  _mc_set_controller "$id" "idle re-screen (D-FLEET-54)"
}
```

2. **Pre-check** (M1's block):
   - The comment gains: "A fleet record lives 7 days (D-FLEET-54 = A); an expired one is still compared, and equal inputs make this a re-screen fire (sonnet, 1200 s; IDLE RESCREEN blocks below), not a full fire."
   - Put `MC_RESCREEN=0` on the line before the `if [ -n "${MISSION_NAME:-}" ] …` (inside the markers).
   - Change the expiry branch to `if [ "$_mi_expired" -eq 1 ] && [ "$MISSION_NAME" != fleet ]; then`, so an expired fleet record falls into the helper read.
   - Insert this before the existing `elif … = "$_mi_hash" ]; then` (the idle exit):

```bash
      elif [ "${_mi_last%% *}" = "$_mi_hash" ] && [ "$_mi_expired" -eq 1 ]; then
        # Kept until the re-screen launches (IDLE RESCREEN SELECT): a fire that yields
        # before then leaves it for the next fire to re-screen again.
        MC_RESCREEN=1
        MC_RESCREEN_AGE_D=$((_mi_age / 86400)); [ "$MC_RESCREEN_AGE_D" -ge 7 ] || MC_RESCREEN_AGE_D=7
        log "$MISSION_NAME: idle record expired (${MC_RESCREEN_AGE_D}d old) but nothing changed ($_mi_now) — re-screen fire, not a full fire"
```

3. **IDLE RESCREEN SELECT.** A new marked block immediately before `# --- REFUSAL NOTICE START ---` (`:2302`). Then change `:2303` to `if [ "${MC_RESCREEN:-0}" != 1 ] && ! select_model; then`. `test_driver_notify.sh` extracts the REFUSAL block with `select_model(){ return 1; }` and `MC_RESCREEN` unset, so it is still exercised.

```bash
# --- IDLE RESCREEN SELECT START ---
# Here, after every yield (overlap, boot stagger, memory gate), the re-screen either launches
# or falls back to a full fire, so the expired record is consumed either way.
if [ "${MC_RESCREEN:-0}" = 1 ]; then
  rm -f "$STATE_DIR/mission-${MISSION_NAME}-idle-fingerprint"
  if _mc_select_rescreen; then
    [ "$HARD_TIMEOUT" -le "$MC_RESCREEN_BUDGET" ] || HARD_TIMEOUT=$MC_RESCREEN_BUDGET
    TRANSIENT_RETRIES=1               # one attempt: the budget is the whole fire
    EXEC_ONCE_FILE=/dev/null/rescreen # a one-shot executor override belongs to a full fire
    MC_CLAUDE_TOOL_ARGS=(--disallowedTools "Agent,Edit,Write,NotebookEdit")
    log "$MISSION_NAME: re-screen fire on $CONTROLLER_ID, budget ${HARD_TIMEOUT}s, one attempt"
  else
    MC_RESCREEN=0
    log "$MISSION_NAME: re-screen controller unavailable — proceeding with a full fire"
  fi
fi
# --- IDLE RESCREEN SELECT END ---
```

   The `EXEC_ONCE_FILE` reassignment stops a re-screen from burning an armed one-shot override. The one-shot block's `if [ -f "$EXEC_ONCE_FILE" ]; then` line is **not** edited, because `test_ollama_quota_admission.sh:73` extracts it by that exact text.

4. **Last-model file** (`:2335`): append `&& [ "${MC_RESCREEN:-0}" != 1 ]` to the condition. Otherwise a re-screen rewrites `mission-*-model-last` to sonnet, and the next full fire's digest reports a spurious "sonnet → opus" routing change.

5. **IDLE RESCREEN PROMPT.** A new marked block right after `# --- PROMPT ROLE SENTENCE END ---` (`:2671`). The assignment is **indented**: `test_mission_prompt_role.sh` pins exactly one column-0 `PROMPT=`, and this is a deliberate conditional override pinned by its own arm. The text is one line (backslash-newline inside double quotes) and about 2.2 KB:

```bash
# --- IDLE RESCREEN PROMPT START ---
# Self-contained: the re-screen must not load the mission-control skill. The driver parses the
# verdict line (IDLE RESCREEN VERDICT) and records a NO itself; the controller writes nothing.
if [ "${MC_RESCREEN:-0}" = 1 ]; then
  PROMPT="Fleet idle re-screen (ruling D-FLEET-54 = A). You are an unattended scheduled run with a \
hard ${HARD_TIMEOUT}-second budget; no human is present. This is NOT a mission-control iteration: do \
not read or invoke the mission-control skill, do not spawn agents, do not edit, commit or push \
anything, do not open, merge or comment on any PR or issue, and do not send ailang messages. \
Every fleet idle input (the open-ticket set with slots_lost and last_seen, decision-ledger \
statuses, allowlisted directives, the unread mission-fleet inbox, and dev's required checks while \
a fleet PR is open) is identical to the fire that last judged NONE, ${MC_RESCREEN_AGE_D:-7} days ago. \
Answer one question: is any open fleet ticket now workable even though those inputs are \
unchanged? What can change outside them: a commit landed on origin/dev, a non-fleet PR merged or \
closed, a lane or quota recovered, or a ticket's own stated wait (a date, a release, another \
item) has passed. A ticket that waits on an OPEN ledger row or on a human is not workable. \
Read-only, from ${REPO}: (1) ailang mission ticket open --json; (2) the newest NONE entry in \
${MISSION_DOC%.md}-log.md (grep -n 'NONE' on its '## ' headings, then read that entry) for why \
each ticket was unworkable; (3) git fetch -q origin dev, then git log --oneline \
--since='$(( ${MC_RESCREEN_AGE_D:-7} + 1 )) days ago' origin/dev, plus gh pr list / gh pr view as \
needed, to test each ticket's blocker against what changed. If unsure, answer YES: a YES costs \
one full fire later, a wrong NO hides work until an input changes. Finish with exactly one plain \
line, unformatted, as the last line of your reply: either RESCREEN-VERDICT: NO or \
RESCREEN-VERDICT: YES <ticket signature> - <one-sentence reason>. Write that token nowhere else."
fi
# --- IDLE RESCREEN PROMPT END ---
```

6. **claude launch** (`:2826-2830`): add one line after the `MC_CLAUDE_SESSION_ARGS` line:
   `      ${MC_CLAUDE_TOOL_ARGS[@]+"${MC_CLAUDE_TOOL_ARGS[@]}"} \`
   The guarded expansion is empty under `set -u` in bash 3.2, so full fires are byte-for-byte unchanged on the wire. A re-screen is claude-only by construction, so no codex, pi or agy edit is needed.

7. **Runtime-quota branch.** After `log "RUNTIME BUCKET LIMIT on …"` (`:2911`), add:

```bash
    # A re-screen never re-walks: its prompt is not a mission iteration. No record; next fire runs in full.
    [ "${MC_RESCREEN:-0}" != 1 ] || break
```

   Without it, a spent sonnet bucket either re-walks to opus or codex with the re-screen prompt, or posts a false "PAUSED — no capacity" notice.

8. **IDLE RESCREEN VERDICT.** A new marked block between the retry loop's `done` (`:2948`) and `# --- SLOT VERDICT START ---` (`:2950`):

```bash
# --- IDLE RESCREEN VERDICT START ---
# Exactly one line naming RESCREEN-VERDICT in this (single) attempt's output, and it must be the
# exact NO or YES form; any other count or shape is unclear. NO promotes this fire's own
# start snapshot through the same --record path Gate 5 uses; anything else writes no record,
# so the next scheduled fire runs in full on the normal lane (D-FLEET-56 A text).
_mc_rescreen_verdict=""
if [ "${MC_RESCREEN:-0}" = 1 ]; then
  _mc_rs_lines=$(tail -n +$((logpos + 1)) "$LOG" 2>/dev/null | grep -F 'RESCREEN-VERDICT:')
  _mc_rs_n=$(printf '%s' "$_mc_rs_lines" | grep -c .)
  if [ "$RC" -ne 0 ]; then
    log "$MISSION_NAME: re-screen exited rc=$RC — no idle record; the next fire runs in full"
  elif [ "$_mc_rs_n" -ne 1 ]; then
    _mc_rescreen_verdict=RESCREEN-UNCLEAR
    log "$MISSION_NAME: re-screen gave $_mc_rs_n verdict lines (expected 1) — no idle record; the next fire runs in full"
  else
    case "$_mc_rs_lines" in
      'RESCREEN-VERDICT: NO')
        IDLE_STATE_DIR="$STATE_DIR" _mc_bounded 120 /bin/bash "$MC_DRIVER_ROOT/tools/launchd/lib/idle-fingerprint.sh" --record < /dev/null; _mc_rs_rc=$?
        if [ "$_mc_rs_rc" -eq 0 ]; then
          _mc_rescreen_verdict=RESCREEN-NO
          log "$MISSION_NAME: re-screen NO — idle record refreshed ($(printf '%s\n' "$MC_BOUNDED_OUT" | tail -1))"
        else
          _mc_rescreen_verdict=RESCREEN-NO-UNRECORDED
          log "$MISSION_NAME: re-screen NO but --record failed (rc=$_mc_rs_rc: $(printf '%s\n' "$MC_BOUNDED_OUT" | tail -1)) — the next fire runs in full"
        fi ;;
      'RESCREEN-VERDICT: YES'|'RESCREEN-VERDICT: YES '*)
        _mc_rescreen_verdict=RESCREEN-YES
        log "$MISSION_NAME: re-screen YES (${_mc_rs_lines#RESCREEN-VERDICT: YES}) — no idle record; the next scheduled fire runs in full on the normal lane" ;;
      *)
        _mc_rescreen_verdict=RESCREEN-UNCLEAR
        log "$MISSION_NAME: re-screen verdict malformed ($_mc_rs_lines) — no idle record; the next fire runs in full" ;;
    esac
  fi
fi
# --- IDLE RESCREEN VERDICT END ---
```

   Driver `log()` lines start with `[date]`, and the prompt travels as argv and is never written to `$LOG`. Even if it were, its two token mentions would make the count ≥2, which is UNCLEAR and fails open.

9. **SLOT VERDICT.** After the `PAUSED-NO-CAPACITY` line (`:2974`), add:

```bash
  # A re-screen stamps no gates; its verdict line decides, and RESCREEN-* never notifies as REAPED.
  if [ "${MC_RESCREEN:-0}" = 1 ]; then
    _mc_slot_verdict="${_mc_rescreen_verdict:-RESCREEN-$_mc_slot_verdict}"
  fi
```

   The slot-verdicts log row becomes `verdict=RESCREEN-NO|RESCREEN-NO-UNRECORDED|RESCREEN-YES|RESCREEN-UNCLEAR rc=0 attempt=1/1 … controller=claude:claude-sonnet-5-5`. On rc≠0 it is `verdict=RESCREEN-KILLED_at=fired` or `RESCREEN-CRASHED_at=fired`. Without this override, the heartbeat's lone `fired` stamp would classify every re-screen as `DIED-PRE-GATE-0` and post a REAPED notice. No program parses `verdict=` values: grep found only the `--slot-verdict` free-text flag.

Unchanged for re-screens, by design:
- The MISSION IDLE SNAPSHOT block (it already runs for every non-triage fire, so it provides the snapshot a NO promotes).
- The stall watchdog.
- The lane-degradation and pin notices.
- The role probes (1 token each).

Product missions never set `MC_RESCREEN`.

### M2 — `tools/launchd/test_mission_fleet_idle.sh` (+~230)

New functions, wired into the default run and into `--driver rescreen`:
- `driver_rescreen_select`
- `driver_rescreen_prompt`
- `driver_rescreen_verdict`
- `driver_rescreen_slot`
- `driver_rescreen_model_file`
- `driver_rescreen_loop`

In `run_driver_precheck`, the fall-through echo becomes `FELLTHROUGH rescreen=$MC_RESCREEN age_d=…`, and `assert_precheck` checks `TEST_WANT_RESCREEN` (default 0). New `shellcheck disable` directives on the new functions keep findings at zero new (measured).

---

## 3. Test arms

Fixture commands (real `gh`, saved byte-for-byte to `tools/launchd/testdata/idle-fingerprint-fleet/`; already generated in `/tmp/fleet_i197/fixtures`):

```bash
gh pr list --repo sunholo-data/ailang --state all  --search 'head:fleet/i196-record'           --json number,headRefName --limit 1000 > prs-fleet.json     # [{"headRefName":"fleet/i196-record","number":2727}]
gh pr list --repo sunholo-data/ailang --state open --search 'head:dependabot/'                --json number,headRefName --limit 1000 > prs-nonfleet.json  # 5 dependabot heads today
gh pr list --repo sunholo-data/ailang --state open --search 'head:fleet/no-such-branch-i197'  --json number,headRefName --limit 1000 > prs-empty.json     # the API's own "[]\n"
```

`PROVENANCE` records these commands, the date, gh 2.99.0, and why #2727 (merged) stands in for an open fleet PR: none was open when the fixtures were generated (`gh pr list --state open` gave 30 PRs, 0 fleet). Test-side transforms are visible in the test: `jq -s add` builds the mixed list, and `jq range(1000)` builds the truncation list.

| Arm (M) | Setup | Assertion | Kills mutation |
|---|---|---|---|
| `pr_gate` fixture guard (M1) | real fixtures | non-fleet list is non-empty with no fleet head; fleet list has a fleet head | a regenerated fixture that silently goes empty and makes the gated arm vacuous |
| `pr_gate` gated (M1) | `prs` = nonfleet | summary ends `inbox=2 required=gated`; digest differs from the open-PR digest; **0 check-runs reads**; exactly 2 gh reads (comments + pr list) | gate always open (`if 1 -eq 1`); any PR counting as fleet (`startswith("")`); summary still printing counts; check-runs still read |
| `pr_gate` dev red ignored (M1) | gated, plus the checks fixture turned red and **the protection fixture deleted** | `assert_unchanged` | protection or check-runs read in the gated state (the deleted fixture makes such a read fail) |
| `pr_gate` real `[]` (M1) | `prs` = prs-empty.json | unchanged vs gated | `[]` mishandled as an error |
| `pr_gate` constant row (M1) | gated | hash equals an independently computed sha256 of the rows plus `required-gated no-open-fleet-pr` | constant row renamed or dropped; extra rows |
| `pr_gate` open restores (M1) | `prs` = nonfleet + fleet | `required=2 red=2` | gate never opens (`if 1 -eq 0`) |
| `pr_gate` refusals (M1, anti-vacuity) | gh exit 1; **empty stdout**; `null`, `{}`, `[] []`; missing, zero, fractional or empty fields; duplicate numbers; 1000 rows; fixture absent | each refused with the named diagnostic; stdout empty | read failure swallowed (`\|\| true`); empty output treated as no PRs (`.[0] // []`); limit check removed; field validation removed; duplicate check removed |
| existing arms (M1) | base now has an open fleet PR | all assertions unchanged and green | `gate-never-open` reds `stable_order` (summary `required=1 red=0`) |
| shim argv (M1) | exact `pr list … --state open … --limit 1000` | any other argv exits 9 | `--state all`; dropped `--limit`; `--search` added |
| `snapshot_promotion` (existing) | `--record` | reads exactly one `ailang` | `--record` starting to read PRs (I4c) |
| `driver_precheck` 24 h + 1 s (M1) | fleet record age 86401 | IDLE exit, one IDLE slot row | fleet TTL left at 24 h |
| `driver_precheck` exactly 7 d (M1) | age 604800 | IDLE exit | `-ge 604800` (off by one) |
| `driver_precheck` expiry (M1) | age 604801 | M1: fall-through, no helper read, record removed. M2: re-screen flag, record **kept** | fleet never expires; record consumed at pre-check (M2) |
| `driver_precheck` garbled `at=` (M1/M2) | `at=garbled` | expires (M1) or re-screens with `age_d=7` (M2) | default age left at 86401 (fleet would idle on garbage) |
| `driver_precheck` product 24 h (M1) | `TEST_MISSION=world`, age 86401 | fall-through, **no helper read**, record removed, `idle record expired` | product TTL widened to 7 d |
| `driver_precheck` expired + changed / failed (M2) | 604801 with a changed hash / rc=1 | full fire, `rescreen=0`, record removed | a re-screen on changed inputs or on a failed read |
| `driver_precheck` age_d (M2) | 691200 | `age_d=8` | wrong days in the prompt |
| `driver_rescreen_select` picker (M2) | stub demoted / ration / probe rc 0, 1, 2, 75 | healthy: probe `claude-sonnet-5-5`, `CONTROLLER_ID=claude:claude-sonnet-5-5`. Demoted or over ration: **no probe**, rc 1. Probe failure: rc 1 | probe skipped; ration gate removed; model changed to opus |
| `driver_rescreen_select` block (M2) | MC_RESCREEN=1 with select ok / fail; MC_RESCREEN=0 | ok: `T=1200 N=1 once=/dev/null/rescreen tools=--disallowedTools Agent,Edit,Write,NotebookEdit`, record removed. Lower `MISSION_TIMEOUT` 600 kept. Fail: `R=0 T=21600 N=3`, no tools, record removed. Inert: nothing touched | budget not applied; budget raising a lower timeout; retries kept; one-shot not hidden; tools not restricted; flag kept on fallback; record kept |
| `driver_rescreen_select` wiring (M2) | grep and order | `if [ "${MC_RESCREEN:-0}" != 1 ] && ! select_model` present. Order: overlap guard < `MEM_MIN_AVAIL_MB=` < SELECT < REFUSAL < one-shot < PROMPT ROLE END < RESCREEN PROMPT < `CONTROLLER_PID=$!` < VERDICT < SLOT VERDICT. Claude launch carries `MC_CLAUDE_TOOL_ARGS` | normal walk not skipped (the sonnet pick overwritten by opus); blocks moved above a yield |
| `driver_rescreen_prompt` (M2) | eval the block under `bash -u` | contains the budget, no-spawn, no-edit, the question, the log path, `--since='9 days ago'`, both verdict forms; no `SKILL.md`; < 3000 bytes; **0 lines start with `RESCREEN-VERDICT:`**; MC_RESCREEN=0 leaves PROMPT untouched | prompt not replaced; prompt replaced on full fires |
| `driver_rescreen_verdict` NO (M2) | **real** `--snapshot`, then a single NO line; the stub calls the **real** helper `--record` | `RESCREEN-NO`; the record equals the start snapshot (`fire=` stripped); pending removed; argv `120 /bin/bash …/idle-fingerprint.sh --record`; `IDLE_STATE_DIR` seam; stdin EOF | `--snapshot` used instead of `--record`; wrong state dir |
| `driver_rescreen_verdict` failed record (M2) | stub rc 1 | `RESCREEN-NO-UNRECORDED` with the diagnostic | — |
| `driver_rescreen_verdict` YES (M2) | `YES sig - reason` | `RESCREEN-YES`, **no record call** | YES records |
| `driver_rescreen_verdict` repeated (M2) | NO, NO | `gave 2 verdict lines` | count check loosened (`-lt 1`) |
| `driver_rescreen_verdict` unclear shapes (M2) | empty output; no token; NO+YES; YES+NO; an inline token in prose plus NO; indented; backticked; `NO, probably`; `NOPE`; `YESTERDAY` | `RESCREEN-UNCLEAR`, no record call | count taken only from `^`-anchored lines (inline token missed); `'RESCREEN-VERDICT: NO'*` prefix match; loose `YES*` |
| `driver_rescreen_verdict` offset (M2) | NO line before `logpos`, none after | UNCLEAR | `cat "$LOG"` instead of `tail -n +$((logpos+1))` |
| `driver_rescreen_verdict` killed / full fire (M2) | RC=143 with NO; MC_RESCREEN=0 with NO | no record call, verdict empty | a killed fire records; a full fire parses verdicts |
| `driver_rescreen_slot` (M2) | the real SLOT VERDICT + SLOT NOTIFY blocks | `verdict=RESCREEN-NO rc=0 attempt=1/1 … controller=claude:claude-sonnet-5-5`; UNCLEAR and RC 143 give `RESCREEN-KILLED_at=fired` with **no notify**; MC_RESCREEN=0 still gives `DIED-PRE-GATE-0` plus a notify | override removed (a REAPED notice on every re-screen) |
| `driver_rescreen_model_file` (M2) | the real PREV_MODEL block | re-screen leaves `model-last` = opus with no routing note; a full fire updates it | guard removed |
| `driver_rescreen_loop` (M2) | the real retry loop; `_mc_run_once` emits the runtime-quota signature | re-screen: 1 run, no `select_model`, no PAUSE notice; full fire: re-walk happens | the `break` removed (a re-walk with the re-screen prompt) |
| `test_mission_idle_fingerprint.sh` | **unmodified** | 3 PASS, and `--mutations` EXIT=0 including `MUTATION age KILLED` | product regression |

---

## 4. Mutation list, anchored to the diff (all run, all KILLED)

Helper (`/tmp/fleet_i197/mutate_helper.sh` on a scratch copy; 11 of 11 killed):

| Mutant | Anchor (M1 helper) | Killed by |
|---|---|---|
| gate-always-open | first `if [ "$n_fleet_prs" -gt 0 ]` → `1 -eq 1` | `gated and open-PR states hashed alike` |
| gate-never-open | same → `1 -eq 0` | `stable output differed … required=1 red=0` |
| any-pr-counts | `startswith("fleet/")` → `startswith("")` | `no fleet PR did not read as gated` |
| read-failure-swallowed | `\|\| die "open PR read failed…"` → `\|\| true` | `PR list nonzero exit gave the wrong diagnostic` |
| empty-output-as-none | slurp check → `(.[0] // [])` | `empty PR list output was accepted` |
| no-limit-check | `length>=$limit` → `false` | `PR list at --limit was accepted` |
| state-all | `--state open` → `--state all` | shim `unexpected gh argv` |
| summary-not-gated | `required=gated` → `required=0 red=0` | `no fleet PR did not read as gated` |
| constant-row-renamed | `required-gated no-open-fleet-pr` → `required-gated` | `gated digest is not the constant-row digest` |
| no-field-validation | `all(...)` → `true or all(...)` | `malformed PR list [{"number":0…}] was accepted` |
| no-dup-check | dropped `unique` clause | `malformed PR list [… 1 … 1 …] was accepted` |

Driver (`/tmp/fleet_i197/mutate_driver.sh`, perl on a scratch copy; 33 run). The first pass had 5 survivors, and each was fixed before the final run:
- Three were redundant defenses (count vs. exact `case`). They were resolved by requiring exactly one token-bearing line anywhere and adding arms that tell the two apart.
- One was mis-targeted at the retry loop's `tail` and was re-run against the verdict line.
- One was missing coverage, so the `model_file` arm was added.

All are killed in the final prototype:

| Mutant | Anchor | Killed by |
|---|---|---|
| fleet-ttl-24h | `-gt 604800` → `-gt 86400` | `fleet record past 24 h still idles` |
| fleet-ttl-off-by-one | `-gt 604800` → `-ge` | `fleet record at exactly 7 days idles` |
| product-ttl-7d | drop `MISSION_NAME != fleet \|\|` | `product expiry stays 24 h, unread` |
| garbled-default-86401 | `_mi_age=604801` → `86401` | `garbled at= expires to a re-screen` |
| expired-idles | re-screen `elif` → `false` | `expired + unchanged = re-screen` |
| rescreen-consumes-record-early | `rm -f "$_mi_file"` added in the re-screen branch | same arm (record=no) |
| select-keeps-record | drop `rm -f` in SELECT | `launch state` |
| budget-not-applied / budget-raises-lower | HARD_TIMEOUT line | `launch state` / `lower MISSION_TIMEOUT was raised` |
| retries-kept / once-not-hidden / tools-not-restricted | the three SELECT lines | `launch state` |
| fallback-keeps-flag | drop `MC_RESCREEN=0` | `fallback did not leave a normal full fire` |
| walk-not-skipped | REFUSAL `if` reverted | `normal walk is not skipped` |
| no-probe / no-ration-gate / opus-model | `_mc_select_rescreen` | `healthy pick` / `over-ration rung probed` / `healthy pick` |
| prompt-not-replaced | `PROMPT=` renamed | `prompt lacks 'hard 1200-second budget'` |
| verdict-count-lt | `-ne 1` → `-lt 1` | `a repeated verdict was not counted` |
| verdict-whole-log | `tail -n +…` → `cat "$LOG"` (verdict line) | `a verdict before this attempt's log offset was taken` |
| verdict-anchored-count | `grep -F 'RESCREEN-VERDICT:'` → `grep '^RESCREEN-VERDICT:'` | `unclear verdict 'I weighed RESCREEN-VERDICT: YES…'` |
| no-prefix-match | `'…NO')` → `'…NO'*)` | `unclear verdict 'RESCREEN-VERDICT: NO, probably' was taken` |
| yes-prefix-loose | YES pattern → `'…YES'*` | `unclear verdict 'RESCREEN-VERDICT: YESTERDAY'` |
| killed-records | `if [ "$RC" -ne 0 ]` → `if false` | `killed fire recorded` |
| yes-records | `--record` call added to the YES arm | `YES:` arm (record call seen) |
| record-wrong-mode | `--record` → `--snapshot` | `unexpected record argv` |
| slot-not-overridden | slot override → `:` | `slot row for NO … DIED-PRE-GATE-0` |
| rewalk-allowed | drop `\|\| break` | `spent bucket re-walked or paused: WALK` |
| model-file-updated | drop the MC_RESCREEN guard | `re-screen rewrote the last-model file` |

---

## 5. Skill, doc and changelog edits

**`.claude/skills/mission-control/resources/gate-5-retro.md`, IDLE RECORD (lines 11–36).** Then run `bash tools/launchd/sync-agents-skills.sh` (the mirror is currently identical).

- In the fleet input list (`:24-25`), change "dev's required-check verdicts" to "dev's required-check verdicts **while an open `fleet/*` PR exists (otherwise one constant row)**".
- Replace "A record older than 24 h forces a full fire." (`:26`) with:

  > A product record older than 24 h forces a full fire. A fleet record lives 7 days (D-FLEET-54 = A). When it has expired and the inputs still equal it, the driver runs a **re-screen fire** instead of an iteration. The re-screen uses controller `claude:claude-sonnet-5-5`, 1200 s, one attempt, and a short read-only prompt that never loads this skill. If sonnet is unavailable, the fire is a normal full fire. The driver parses the reply's single `RESCREEN-VERDICT:` line. On an exact NO it runs `--record` itself (this fire's start snapshot). Anything else records nothing, and the next scheduled fire runs in full. A re-screen's sonnet controller is the ruled lane, not a fallback, and it spawns no roles, so the no-fallback rule above does not apply to it. Slot rows read `verdict=RESCREEN-*`.

- After "…or role fallback, or gate you could not run." (`:16`), add: "(This rule governs full fires; a re-screen fire is recorded by the driver, see below.)"

**Comment block above the pre-check**: as in section 2 (M1 sentence; M2 sentence).

**`design_docs/planned/v1_0_1/m-fleet-idle-precheck-cost.md`**:

- Status line, at M1: `**Status**: In progress — D-FLEET-54 = A ruled build; M1 (7-day fleet expiry + open-fleet-PR gate) landed, M2 (re-screen) next. Cause 3 dropped by the ruling.`
- At M2 the controller sets `**Status**: Implemented` **in the same commit** as `git mv` to `design_docs/implemented/v1_0_1/`. `make check-planned-status` refuses an Implemented doc left in `planned/`.
- New section directly under the header block:

  > ## Ruled build (D-FLEET-54 = A, Mark, attended 2026-12-13)
  >
  > Built as ruled, in two milestones. (1) Fleet idle records expire after 7 days (`604800` s); product missions keep 24 h. (2) The fleet fingerprint hashes dev's required-check rows only while an open PR with head `fleet/*` exists. The fire's own record PR cannot appear at any call site: the pre-check runs before the fire, `--snapshot` before the controller, and `--record` reads no PRs. Otherwise it writes the one row `required-gated no-open-fleet-pr`, reads no protection or check-runs, and shows `required=gated`. A failed, empty or truncated PR list refuses, and the fire runs in full. (3) An expired fleet record whose inputs still match makes the fire a sonnet re-screen (`claude:claude-sonnet-5-5`, 1200 s, one attempt, read-only, prompt in the driver). The driver records a single exact NO through `--record`. YES or unclear records nothing, and the next scheduled fire runs in full. **Cause 3 (the 40-commit lookback and `absent` token) was dropped by the ruling and not built**; the "Build scope (cause 3 only)" section below is historical. The accepted blind spot: with no fleet PR open, a new required red on dev no longer wakes the fleet; it waits for another input or the 7-day expiry. Interpretations of the ruling's words are listed in the iteration-197 plan.

**`changelogs/unreleased/2026-12-13-fleet-idle-precheck-ruled.md`**. Created at M1 with the first two paragraphs; M2 appends the third.

```markdown
### Changed — fleet idle pre-check: 7-day expiry, PR-gated dev checks, sonnet re-screen (D-FLEET-54 = A)

The fleet mission's idle record now lasts 7 days instead of 24 hours (product missions keep 24 h),
and dev's required-check verdicts enter the fleet fingerprint only while an open `fleet/*` PR exists.
Otherwise a single constant row `required-gated no-open-fleet-pr` is hashed and no protection or
check-runs are read, so unrelated dev CI churn no longer wakes a full fleet fire. A failed, empty or
truncated `gh pr list` refuses, so the fire runs in full.

When a fleet record has expired but its inputs still match, the driver runs a re-screen fire instead
of a full iteration: `claude:claude-sonnet-5-5`, a 1200-second hard timeout, one attempt, no Agent,
Edit or Write tools, and a short self-contained prompt. A single `RESCREEN-VERDICT: NO` refreshes the
record through `idle-fingerprint.sh --record`; YES or an unclear reply records nothing, and the next
scheduled fire runs in full. Slot rows read `verdict=RESCREEN-*`. Ruling D-FLEET-54 = A (Mark,
attended 2026-12-13); the cause-3 lookback change was dropped. Ticket
`fleet:idle-precheck-woken-by-expiry-and-unrelated-ci`.
```

---

## 6. Done-gate commands

Each milestone runs all of these unpiped, and greps the full output for `FAIL`.

```bash
cd <repo> && make test-launchd-drivers
/bin/bash tools/launchd/test_mission_fleet_idle.sh                 # M1: 14 PASS, M2: 20 PASS
/bin/bash tools/launchd/test_mission_fleet_idle.sh --driver rescreen   # M2 only
/bin/bash tools/launchd/test_mission_idle_fingerprint.sh           # unmodified, 3 PASS
/bin/bash tools/launchd/test_mission_idle_fingerprint.sh --mutations   # EXIT 0, incl. "MUTATION age KILLED" (slow, ~10 min)
MISSION_PROFILE=fleet MISSION_DRY_RUN=1 /bin/bash tools/launchd/mission-control.sh          # lanes=ok
MISSION_PROFILE=fleet MISSION_DRY_RUN=1 MISSION_EXECUTOR_MODEL=codex:bogus MISSION_PROBE_TIMEOUT=10 \
  /bin/bash tools/launchd/mission-control.sh                                                # lanes=DEGRADED(...)
```

The dry run exits before both the pre-check and the snapshot (doc V15). It proves the wiring only.

Shellcheck, zero new findings (line numbers stripped):

```bash
mkdir -p /tmp/sc_base/lib && for f in mission-control.sh lib/idle-fingerprint.sh test_mission_fleet_idle.sh; do
  git show a155525b4:tools/launchd/$f > /tmp/sc_base/$f
  diff <(cd /tmp/sc_base && shellcheck -s bash -f gcc $f | sed 's/:[0-9]*:[0-9]*:/:/' | sort) \
       <(cd tools/launchd && shellcheck -s bash -f gcc $f | sed 's/:[0-9]*:[0-9]*:/:/' | sort) | grep '^>' && echo "NEW FINDINGS in $f"
done
```

This is the same method the prototype used: a copied original, the same relative filename on both sides, and line numbers stripped.

Live read-only smoke (bare mode writes no state; expect a 64-hex line ending `required=gated`, or `required=N red=M` if a fleet PR is open):

```bash
git clone -q --no-checkout https://github.com/sunholo-data/ailang.git /tmp/fleet_smoke/work; mkdir -p /tmp/fleet_smoke/state
env IDLE_STATE_DIR=/tmp/fleet_smoke/state MISSION_NAME=fleet MISSION_REPO=sunholo-data/ailang \
  MISSION_WORKDIR=/tmp/fleet_smoke/work MISSION_DOC=design_docs/fleet-mission.md \
  MISSION_GH_ISSUE="$(cat ~/.ailang/state/mission-fleet-gh-issue)" \
  /bin/bash tools/launchd/lib/idle-fingerprint.sh </dev/null; ls /tmp/fleet_smoke/state   # must be empty
```

Context gates for the doc and skill edits: `make check-planned-status check-context-docs`. Also check the mirror: `bash tools/launchd/sync-agents-skills.sh && git diff --stat .agents/`.

---

## 7. Risks and what was measured

**Measured (prototype, 2026-12-13)**

| What | Command | Output |
|---|---|---|
| Baseline fleet suite | `/bin/bash tools/launchd/test_mission_fleet_idle.sh` in a copy at a155525b4 | 12 PASS |
| M1 alone, applied to a clean archive | `patch -p1 < patches/M1.patch && /bin/bash tools/launchd/test_mission_fleet_idle.sh` | rc 0, **14 PASS**; product suite rc 0 |
| M1 + M2 applied | `… patch -p1 < patches/M2.patch && /bin/bash tools/launchd/test_mission_fleet_idle.sh` | rc 0, **20 PASS**; product suite rc 0; tree identical to the prototype |
| Product suite, unmodified, against the M2 driver and helper | `/bin/bash tools/launchd/test_mission_idle_fingerprint.sh` and `--mutations` | 3 PASS; `--mutations` **EXIT=0** including `MUTATION age KILLED`, `dry-run KILLED`, `wrong-record KILLED` |
| Whole launchd gate | `make test-launchd-drivers` in `/tmp/fleet_i197/full` (git archive + prototype) | 65/66 suites pass. The one failure was `test_mktemp_guard.sh` ("not a git repository"), because the scratch copy had no `.git`. After `git init` and a commit there, it gave `passed=11 failed=0`. |
| Neighbouring suites standalone | prompt_role, stall, controller_capacity, ollama_quota, triage_idle | all rc 0. `test_mission_prompt_role` first failed ("PROMPT assigned 2 times at top level") and was fixed by indenting the re-screen assignment. |
| Pre-existing (not ours) | `test_codex_quota_admission.sh`, `test_mission_routing.sh` run standalone | fail **at baseline too** (live ration env); pass under make's isolated env |
| Shellcheck | diff of normalised findings, orig vs proto | driver 33 → 33, helper 0 → 0, test 27 → 26 (**0 new**) |
| Live helper smoke | bare helper against a fresh clone, issue 2670 | orig: `87589ab8… tickets=2 ledger=54 open=0 directives=0 inbox=8 required=6 red=0` (3 s). Proto: `8f6b2e6a… … inbox=8 required=gated` (2 s). State dir empty afterwards. |
| Open PRs right now | `gh pr list --repo sunholo-data/ailang --state open --json number,headRefName --limit 1000 \| jq length, fleet filter` | 30 open, 0 fleet, so the limit of 1000 leaves room |
| `--disallowedTools` is real | `claude -p '…use the Write tool…' --disallowedTools "Agent,Edit,Write,NotebookEdit" --model claude-sonnet-5-5 --permission-mode bypassPermissions` | `BLOCKED`, no file written. Positive control without the flag: `WROTE`, file created. |
| Mutations | `mutate_helper.sh`, `mutate_driver.sh` | helper 11/11, driver 33/33 killed (final prototype) |

**Risks**

- **R1 (most important for the judge).** The savings are gated on full fleet fires being able to record at all. Gate 5 forbids a record after any role fallback. With codex over ration, planner and executor are routinely handed to Anthropic lanes, and iterations 194/195 logged that this blocks every fleet idle record. No record means no idle, no expiry and no re-screen. This build does not change that rule, and the ruling did not address it. Expect few or no re-screens until the fallback rule (or codex ration) is resolved; it is worth a separate ticket or ask.
- **R2.** Gate 5's dev-red exception now costs one extra full fire per episode. A record PR left open, blocked on a red dev check, was not in that fire's own start snapshot (constant row). The next pre-check sees a fleet PR open, hashes the required rows, and wakes once. Its snapshot then holds the PR-open rows, so later fires idle until dev changes. This is the price of I4.
- **R3.** The first fleet fire after M1 lands wakes once: an on-disk record holding required rows now differs from the constant row. This is expected; do not chase it.
- **R4.** Accepted blind spot (ruling): with no fleet PR open, a new required red on dev does not wake the fleet. A misjudged sonnet NO is bounded by the next input change.
- **R5.** The re-screen controller keeps the Bash tool, which it needs for `gh`, `git` and `ailang` reads. Read-only is enforced by the prompt, the disallowed Write, Edit and Agent tools, and the existing pre-push scope guard. The driver is the only record writer.
- **R6.** If the snapshot fails in a re-screen fire, the sonnet fire is spent and its NO cannot be recorded (`RESCREEN-NO-UNRECORDED`), so the next fire runs in full. This is rare under the gate, which skips the lookback while no fleet PR is open.
- **R7.** Role probes (1 token each) and the episode-gated lane-degradation notice still run on a re-screen fire. They are left as they are to keep the diff small.
- **R8.** The verdict parse assumes the claude provider writes its final message as plain text into `$LOG`. A re-screen is claude-only by construction. Any other shape is UNCLEAR, which fails open.
- **R9.** Text pinned by other suites: `test_controller_capacity` greps column-0 `HARD_TIMEOUT=` and `TRANSIENT_RETRIES=`; `test_ollama_quota_admission` extracts the exact one-shot `if` line; `test_mission_prompt_role` pins one column-0 `PROMPT=`; the product `--mutations` sed needs `"$_mi_age" -gt 86400`. All four are preserved. Do not "tidy" them.
- **R10.** Concurrent edits: fleet iterations have edited this helper before. Rebase onto origin/dev before applying, and check `gh pr list --search 'head:fleet/ idle'`.
