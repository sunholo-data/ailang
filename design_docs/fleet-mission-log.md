# Fleet Mission Log

Append-only, one entry per iteration, newest at the bottom. Charter: [fleet-mission.md](fleet-mission.md).

> **Older entries are ARCHIVED.** This file holds the newest 20. The full record of every
> iteration is in `fleet-mission-log-archive.md`, and a one-line index of ALL of them —
> the thing to grep before picking work, so the loop never repeats itself — is in
> `fleet-mission-index.md`.

## 150 — 2026-11-28 — pick NONE: 19 open tickets, byte-identical to iteration 149's set (independent sonnet judge NONE 86%); no directive, no ledger flip, no new ticket since 11-24; fourth consecutive NONE fire (147–150); dev `165ab8539` required checks green again, so 149's blocked record lands with this one stacked on it [ADMIN]

**Pick**: NONE. Iteration 149's **Next** was to land #2492 once dev's `test` was green, and otherwise pick NONE unless a ruling (D-FLEET-44/45/46/49) or a new in-scope ticket arrived. Dev is green; neither pick trigger fired.
- [Tickets](fleet-mission-evidence/iteration150/tickets.json): 19 open. The [diff](fleet-mission-evidence/iteration150/ticket-diff.txt) against iteration 149's set (signature, slots_lost, last_seen) is empty (diff rc 0, 19 = 19 rows). The newest last_seen is still 2026-11-24T16:06:24Z.
- Ledger: `mission_decisions.sh --check` rc 0, 48 rows. OPEN rows D-FLEET-44, 45, 46, 48, 49. No charter, log or `fleet-rulings.md` commit on origin/dev since 148's record; no attended ruling.
- Directives: 0 allowlisted on #2445 (24 comments, no watermark file, whole issue read).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration150/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; `MISSION_OVER_RATION=codex google` (the driver handed the planner to `opus` and the executor to `claude:claude-haiku-5-5`, codex probe rc 75).
- Self-notices rc 1 with `verdict: 1 crash notice`: the 11-21 #2341 crash, already credited. Three transcript notices; the one not yet in the log is `fleet-1795874975-65601` (iteration 149's own fire, 1 hit, 11-28 14:41Z). Key names are in the private controlplane notice only.
- Skill drift: SKILL.md and all 13 resources match origin/dev, for both the resolved symlink copy and the pin copy (149's `gate-5-retro.md` one-line delta is gone).
- Pin HEAD = origin/dev `165ab8539` (drift 0). Blocked-PR rule: PR #2492 (`fleet/i149-record`) held iteration 149, one record newer than origin/dev, so 149's record was read from that branch and this record is stacked on it.
- Died-mid-flight: no i150 worktree, branch or PR before this fire.
- Dev ([dev CI](fleet-mission-evidence/iteration150/dev-ci.txt)): `165ab8539` has CI, Build and Release and Docs Deploy success; 22 check-runs, only the non-required SonarCloud red. Every required context (`test`, `lint`, `build`, `docs-gate`, `checks`) is green. The v1.0.0-rc.1 `TestDocsTools_EveryToolSucceeds` red that blocked #2492 was fixed attended by `f04bce1a7`.

**Did**:
- Judge: sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, on the record worktree. Verdict **NONE 86%** ([judge](fleet-mission-evidence/iteration150/judge.md)), with a 19-row per-ticket table and its own ticket re-read with a positive control.
- The judge checked today's attended commits against the open tickets: the agy keychain commits (`f4ec9df83`, `3c32a8c99`) do not touch `pin_test.go` (`ci:agy-pin-test-home-isolation` was already fixed by `cb6bb75be`); the mission worktree slot commits (`6b215ea8c`, `a07d8b695`) are `tools/launchd/lib/` only and leave `coordinator:cloud-lane-capped-by-local-worktree-limit` untouched.
- Strongest objection, applied: queue rows 71–73 carried a stale `outside fleet Authority · D-FLEET-48 A` tag, which reads as if they were no longer gated. Retagged `attended-fixed cb6bb75be · D-FLEET-46`, the gate their bodies already named. No ticket resolved, no ledger row changed.
- Rebased #2492's two commits onto `165ab8539` and recorded this entry, the STATUS stamp (147 rotated to the status archive), the dashboard and the iteration150 evidence.

**Ruled out**:
- Resolving rows 71–73 or the D-FLEET-46 set as bookkeeping while 46 is OPEN (judge agrees, as at 144, 147, 148, 149).
- Building the fleet idle arm: D-FLEET-49's open question (default B).
- Treating today's attended worktree-slot work as a fix for the coordinator worktree-cap ticket: different surface (judge measured).

**Retro lane**: observation only, no skill edit, no new decision row.
- Fourth consecutive recorded NONE fire (147, 148, 149, 150) on the ruling-gated set; this fire's judge cost 58,294 tok. D-FLEET-49 already carries the ask.
- The NONE comparison reads three ticket fields (signature, slots_lost, last_seen); a change to `blocking`, `message_ids` or `missions` would not show. The judge named it; it is noted here and not widened mid-fire.

**Progress**: 19 open tickets (none resolved, none new). Goal unmoved.
- Clause 1 UNMEASURED.
- Clause 2 no change.
- Clause 3 MET; clause 4 met by its letter; clause 5 preserved (nothing landed but records).
- Last 3 landings: 141, 143, 146.

**Validation**: darwin/arm64. `mission_decisions.sh --check` rc 0 (48 rows). STATUS rotation scripted with assertions (see the commit). Log has 24 entries, below the ~40 rotation threshold.

**Landing**: record only, branch `fleet/i150-record` (149's two commits rebased onto `165ab8539` plus this record), pushed to the PR #2492 head and merged once its required checks are green; the outcome is in the #2445 report. The diff has 0 `.go` files.

**Next**: pick NONE unless a ruling lands (D-FLEET-44/45/46/49) or a new in-scope ticket arrives. If #2492 did not merge, land it first. If D-FLEET-49 = A, the next fire designs the fleet idle arm. D-FLEET-48 is moot; Mark may close it.

**Routing evidence**: base=`165ab8539821c3ba0229f263e4b055ced98292f2`@2026-11-28T20:45:56Z (Gate 4; Gate 1 read the same SHA at 20:43:15Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer `claude:claude-opus-5-5` (recipe): not spawned, because there was no pick and nothing to design. The rotation pointer is unchanged.
- Planner `opus` (agent-tool; driver fallback from codex `gpt-6.2-sol`, probe rc 75 over ration): not spawned, because there was no pick.
- Executor `claude:claude-haiku-5-5` (recipe; driver fallback from codex `gpt-6.2-sol`, probe rc 75 over ration): not spawned, because there was no pick.
- Evaluator: resolver `agent-tool sonnet` → Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only, 1 spawn (58,294 tok). Judge independence: sonnet is distinct from the controller (opus). There was no generator this fire; the judge reviewed the controller's idle verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. The designer, planner and executor had no work for a NONE pick and are recorded as not spawned, with reasons. No role was unspawnable and no fallback was used by this controller.
- Driver routing note verbatim: lanes degraded: ; `planner`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `claude:claude-haiku-5-5`
- Cost: metered $0 (Anthropic subscription only).

## 151 — 2026-11-29 — pick NONE: 19 open tickets, identical to iteration 150's set on all 8 ticket fields (independent sonnet judge NONE 85%); no directive, no ledger flip, no new ticket since 11-24; fifth consecutive NONE fire (147–151); dev `842e7569c` required checks green and 149/150's records merged as #2492 [ADMIN]

**Pick**: NONE. Iteration 150's **Next** was to pick NONE unless a ruling (D-FLEET-44/45/46/49) or a new in-scope ticket arrived. Neither did.
- [Tickets](fleet-mission-evidence/iteration151/tickets.json): 19 open. The [diff](fleet-mission-evidence/iteration151/ticket-diff.txt) against iteration 150's set is empty on all 8 fields: blocking, first_seen, last_seen, latest, message_ids, missions, signature and slots_lost (`jq -S 'sort_by(.signature)'`, diff rc 0). Iteration 150 compared 3 fields; its judge asked for more, and this widens it. The newest last_seen is still 2026-11-24T16:06:24Z.
- Ledger: `mission_decisions.sh --check` rc 0, 48 rows. OPEN rows D-FLEET-44, 45, 46, 48, 49. No attended ruling.
- Directives: 0 allowlisted on #2445 (25 comments, no watermark file, whole issue read).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration151/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; `MISSION_OVER_RATION=codex google` (the driver handed the planner to `opus` and the executor to `claude:claude-haiku-5-5`, codex probe rc 75).
- Self-notices: `verdict: 1 crash notice` = the 11-21 #2341 crash, already credited. The three transcript notices are the ones iteration 150 already named; none for 150's own fire.
- Skill drift: SKILL.md and all 13 resources match origin/dev, for the resolved symlink copy and the pin copy.
- Pin HEAD = origin/dev `842e7569c` (drift 0). No open fleet PR; 149 and 150's records merged as #2492 (`26f891307`).
- Harness surface since 150's base `165ab8539`: only the fine-tune prompts (`cmd/ailang/prompts/ft-*.md`, `versions.json`). The other 43 files in the range are fine-tune work and the fleet record.
- Died-mid-flight: no i151 worktree, branch or PR before this fire.
- Dev ([dev CI](fleet-mission-evidence/iteration151/dev-ci.txt)): `842e7569c` has CI, Build and Release and Docs Deploy success; 22 check-runs, only the non-required SonarCloud red. Required contexts `test`, `lint`, `build`, `docs-gate`, `checks` all green.

**Did**:
- Judge: sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only. Verdict **NONE 85%** ([judge](fleet-mission-evidence/iteration151/judge.md)). It re-ran the ticket read with a one-field-mutation positive control and found that no commit since `165ab8539` touches a ticket surface.
- Strongest objection: D-FLEET-48 is stale, because #2463 merged and its ticket is closed. Accepted as a fact; it was already recorded at iteration 150. The loop may not close a ledger row, so it stays OPEN for Mark and is no longer cited as a gate on the pick.
- Recorded this entry, the STATUS stamp (148 rotated to the status archive), the dashboard, the index row and the iteration151 evidence. No ticket resolved, no ledger row changed, no queue row retagged.

**Ruled out**:
- Resolving the D-FLEET-46 set (rows 21, 50, 54–56, 68, 71–73) as bookkeeping while 46 is OPEN (judge agrees, as at 144 and 147–150).
- Building the fleet idle arm: D-FLEET-49's open question (default B).
- Treating today's fine-tune prompt commits as a fix for any ticket: no ticket names `cmd/ailang/prompts/`.

**Retro lane**: observation only, no skill edit, no new decision row.
- Fifth consecutive recorded NONE fire (147–151) on the ruling-gated set; this fire's judge cost 50,017 tok. D-FLEET-49 already carries the ask.
- Instrument: the NONE comparison now reads all 8 ticket fields, which closes the gap iteration 150's judge named. One fire, no rule; kept as the record's convention.

**Progress**: 19 open tickets (none resolved, none new). Goal unmoved.
- Clause 1 UNMEASURED.
- Clause 2 no change.
- Clause 3 MET; clause 4 met by its letter; clause 5 preserved (nothing landed but records).
- Last 3 landings: 141, 143, 146.

**Validation**: darwin/arm64. `mission_decisions.sh --check` rc 0 (48 rows). STATUS rotation scripted with assertions (see the commit). Log has 25 entries, below the ~40 rotation threshold.

**Landing**: record only, branch `fleet/i151-record` from `842e7569c`, PR to dev, merged once its required checks are green; the outcome is in the #2445 report. The diff has 0 `.go` files.

**Next**: pick NONE unless a ruling lands (D-FLEET-44/45/46/49) or a new in-scope ticket arrives. If this record's PR did not merge, land it first. If D-FLEET-49 = A, the next fire designs the fleet idle arm. D-FLEET-48 is moot; Mark may close it.

**Routing evidence**: base=`842e7569c624da5617bb4481bf67c9f0923e8e02`@2026-11-29T03:32:34Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer `claude:claude-opus-5-5` (recipe): not spawned, because there was no pick and nothing to design. The rotation pointer is unchanged.
- Planner `opus` (agent-tool; driver fallback from codex `gpt-6.2-sol`, probe rc 75 over ration): not spawned, because there was no pick.
- Executor `claude:claude-haiku-5-5` (recipe; driver fallback from codex `gpt-6.2-sol`, probe rc 75 over ration): not spawned, because there was no pick.
- Evaluator: resolver `agent-tool sonnet` → Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only, 1 spawn (50,017 tok). Judge independence: sonnet is distinct from the controller (opus). There was no generator this fire; the judge reviewed the controller's idle verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. The designer, planner and executor had no work for a NONE pick and are recorded as not spawned, with reasons. No role was unspawnable and no fallback was used by this controller.
- Driver routing note verbatim: lanes degraded: ; `planner`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `claude:claude-haiku-5-5`
- Cost: metered $0 (Anthropic subscription only).

## 152 — 2026-11-29 — pick NONE: 19 open tickets, identical to iteration 151's set on all 8 ticket fields (independent sonnet judge NONE 85%); no directive, no ledger flip, no new ticket since 11-24; sixth consecutive NONE fire (147–152); dev `d56869448` required checks green and 151's record merged as #2496 [ADMIN]

**Pick**: NONE. Iteration 151's **Next** was to pick NONE unless a ruling (D-FLEET-44/45/46/49) or a new in-scope ticket arrived. Neither did.
- [Tickets](fleet-mission-evidence/iteration152/tickets.json): 19 open. The [diff](fleet-mission-evidence/iteration152/ticket-diff.txt) against iteration 151's set is empty on all 8 fields (`jq -S 'sort_by(.signature)'`, diff rc 0). The newest last_seen is still 2026-11-24T16:06:24Z.
- Ledger: `mission_decisions.sh --check` rc 0, 48 rows. OPEN rows: D-FLEET-44, 45, 46, 48, 49. No attended ruling.
- Directives: 0 allowlisted on #2445 (26 comments; no watermark file, so the whole issue was read).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration152/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; `MISSION_OVER_RATION=codex google`. The driver handed the planner to `opus` and the executor to `claude:claude-haiku-5-5` (codex probe rc 75).
- Self-notices: rc 1, `verdict: 1 crash notice`. This is the 11-21 #2341 crash, already credited. The three transcript notices are the ones iterations 150 and 151 already named; there is none for 151's fire.
- Skill drift: SKILL.md and all 13 resources match origin/dev, in both the resolved symlink copy and the pin copy.
- Pin HEAD = origin/dev `d56869448` (drift 0). No open fleet PR; 151's record merged as #2496 (`2de986a8f`).
- Harness surface since 151's base `842e7569c`: **empty** over every harness path. The control is the whole range, 11 files: the i151 record plus `docs/docs/finetuning/pilot-5.md`.
- Died-mid-flight: no i152 worktree, branch or PR before this fire.
- Dev ([dev CI](fleet-mission-evidence/iteration152/dev-ci.txt)): `d56869448` passes CI, Build and Release and Docs Deploy. Of 22 check-runs, only the non-required SonarCloud is red. Required contexts `test`, `lint`, `build`, `docs-gate` and `checks` are all green.
- Session-start notice: `tools/launchd/githooks/pre-push is not ours`. `core.hooksPath` points at the pin's scope guard, which is the charter's Authority design, so this was not acted on.

**Did**:
- Judge: sonnet on the Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only. Verdict **NONE 85%** ([judge](fleet-mission-evidence/iteration152/judge.md)). It re-ran the ticket diff with a one-field-mutation positive control and re-derived the ledger, the directives, the harness-path diff and the open-PR set.
- Strongest objection: the `ci:*` and `quorum:claude-p-ration-usage-429` tickets could be verified at HEAD and resolved as bookkeeping. The judge rejected this itself, because D-FLEET-46 is OPEN and asks exactly that (default B).
- Recorded this entry, the STATUS stamp (149 rotated to the status archive), the dashboard, the index row and the iteration152 evidence. No ticket resolved, no ledger row changed, no queue row retagged.

**Ruled out**:
- Resolving the D-FLEET-46 set as bookkeeping while 46 is OPEN (judge agrees, as at 144 and 147–151).
- Building the fleet idle arm: D-FLEET-49 is an open question (default B).
- Treating the session-start pre-push warning as a ticket. It is self-sourced, and the hooksPath is the charter's scope-guard design.

**Retro lane**: observation only, no skill edit, no new decision row.
- Sixth consecutive recorded NONE fire (147–152) on the ruling-gated set; this fire's judge cost 51,671 tok. D-FLEET-49 already carries the ask, and D-FLEET-46 is the ruling that would unblock 11 of the 19 tickets.

**Progress**: 19 open tickets (none resolved, none new). Goal unmoved.
- Clause 1 UNMEASURED.
- Clause 2 no change.
- Clause 3 MET; clause 4 met by its letter; clause 5 preserved (nothing landed but records).
- Last 3 landings: 141, 143, 146.

**Validation**: darwin/arm64. `mission_decisions.sh --check` rc 0 (48 rows). STATUS rotation scripted with assertions (see the commit). The log has 26 entries, below the ~40 rotation threshold.

**Landing**: record only. Branch `fleet/i152-record` from `d56869448`, PR to dev, merged once its required checks are green; the outcome is in the #2445 report. The diff has 0 `.go` files.

**Next**: pick NONE unless a ruling lands (D-FLEET-44/45/46/49) or a new in-scope ticket arrives. If this record's PR did not merge, land it first. If D-FLEET-49 = A, the next fire designs the fleet idle arm. D-FLEET-48 is moot; Mark may close it.

**Routing evidence**: base=`d56869448c4bde3f3ad62b0f1e2a9eba852de2b9`@2026-11-29T10:21:30Z (Gate 4; the Gate 1 reading was the same SHA @10:19:17Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer `claude:claude-opus-5-5` (recipe): not spawned, because there was no pick and nothing to design. The rotation pointer is unchanged.
- Planner `opus` (agent-tool; driver fallback from codex `gpt-6.2-sol`, probe rc 75 over ration): not spawned, because there was no pick.
- Executor `claude:claude-haiku-5-5` (recipe; driver fallback from codex `gpt-6.2-sol`, probe rc 75 over ration): not spawned, because there was no pick.
- Evaluator: resolver `agent-tool sonnet`, run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only, 1 spawn (51,671 tok, 3 tool uses). Judge independence: sonnet is distinct from the controller (opus). There was no generator this fire; the judge reviewed the controller's idle verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. The designer, planner and executor had no work for a NONE pick and are recorded as not spawned, with reasons. No role was unspawnable, and this controller used no fallback.
- Driver routing note verbatim: lanes degraded: ; `planner`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `claude:claude-haiku-5-5`
- Cost: metered $0 (Anthropic subscription only).

## 153 — 2026-11-29 — pick NONE: 19 open tickets, identical to iteration 152's set on all 8 ticket fields (independent sonnet judge NONE 72%); no directive, no ledger flip, no new ticket since 11-24; seventh consecutive NONE fire (147–153); dev `88b2b22b7` required checks green and 152's record merged as #2497 [ADMIN]

**Pick**: NONE. Iteration 152's **Next** was to pick NONE unless a ruling (D-FLEET-44/45/46/49) or a new in-scope ticket arrived. Neither did.
- [Tickets](fleet-mission-evidence/iteration153/tickets.json): 19 open. The [diff](fleet-mission-evidence/iteration153/ticket-diff.txt) against iteration 152's set is empty on all 8 fields (`jq -S 'sort_by(.signature)'`, diff rc 0; a one-field mutation makes it fire, rc 1). The newest last_seen is still 2026-11-24T16:06:24Z.
- Ledger: `mission_decisions.sh --check` rc 0, 48 rows. OPEN rows: D-FLEET-44, 45, 46, 48, 49. No attended ruling.
- Directives: 0 allowlisted on #2445 (27 comments; no watermark file, so the whole issue was read).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration153/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; `MISSION_OVER_RATION=codex google`. The driver handed the planner to `opus` and the executor to `claude:claude-haiku-5-5` (codex probe rc 75).
- Self-notices: rc 1, `verdict: 1 crash notice`. This is the 11-21 #2341 crash, already credited. The three transcript notices are the ones iterations 150–152 already named; there is none for 152's fire.
- Skill drift: SKILL.md and all 13 resources match origin/dev, file by file.
- Pin HEAD = origin/dev `88b2b22b7` (drift 0). No open fleet PR; 152's record merged as #2497 (`e3c4586bc`).
- Harness surface since 152's base `d56869448`: **empty** over every harness path. The control is the whole range, 13 files: the i152 record plus `tools/finetune/train2.py`, `docs/docs/finetuning/pilot-5.md` and a finetune changelog fragment.
- Died-mid-flight: no i153 worktree, branch or PR before this fire.
- Dev ([dev CI](fleet-mission-evidence/iteration153/dev-ci.txt)): `88b2b22b7` passes CI, Build and Release and Docs Deploy. Of 22 check-runs, only the non-required SonarCloud is red. Required contexts `test`, `lint`, `build`, `docs-gate` and `checks` (read from branch protection) are all green.
- Session-start notice: `tools/launchd/githooks/pre-push is not ours`. As at 152, `core.hooksPath` is the pin's scope guard (the charter's Authority design); not acted on.

**Did**:
- Judge: sonnet on the Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only. Verdict **NONE 72%** ([judge](fleet-mission-evidence/iteration153/judge.md)). It re-ran the ticket diff with a one-field-mutation positive control and re-derived the ledger, the directives and the harness-path diff.
- Strongest objection: D-FLEET-49's option A is in-scope code with no diff, so the idle-row guardrail could ask for a draft PR. The judge sustained NONE: the row has no ticket (the loop filed it from its own retro at 148), its stated default is B, and lifting `idle-fingerprint.sh`'s fleet exclusion is the very question the row asks.
- The judge did not read the held tickets' queue rows; the controller read rows 44, 52 and 58 first-party, and each matches its disposition.
- Recorded this entry, the STATUS stamp (150 rotated to the status archive), the dashboard, the index row and the iteration153 evidence. No ticket resolved, no ledger row changed, no queue row retagged.

**Ruled out**:
- Resolving the D-FLEET-46 set as bookkeeping while 46 is OPEN (as at 144 and 147–152).
- Building a D-FLEET-49 draft unasked: self-sourced, and its default is B (judge agrees).
- Resolving `eval:motoko-connection-probe-orphaned` on the strength of RESOLVED D-FLEET-18: its retire-or-own step still needs the guard arm and is the act D-FLEET-46 asks permission for elsewhere.

**Retro lane**: observation only, no skill edit, no new decision row.
- Seventh consecutive recorded NONE fire (147–153); this fire's judge cost 62,750 tok, and its confidence fell from 85% to 72% because the D-FLEET-49 question now weighs against the streak. D-FLEET-49 already carries the ask; D-FLEET-46 would unblock 11 of the 19 tickets. No second friction points at a skill gap.

**Progress**: 19 open tickets (none resolved, none new). Goal unmoved.
- Clause 1 UNMEASURED.
- Clause 2 no change.
- Clause 3 MET; clause 4 met by its letter; clause 5 preserved (nothing landed but records).
- Last 3 landings: 141, 143, 146.

**Validation**: darwin/arm64. `mission_decisions.sh --check` rc 0 (48 rows). STATUS rotation scripted with assertions (see the commit). The log has 27 entries, below the ~40 rotation threshold.

**Landing**: record only. Branch `fleet/i153-record` from `88b2b22b7`, PR to dev, merged once its required checks are green; the outcome is in the #2445 report. The diff has 0 `.go` files.

**Next**: pick NONE unless a ruling lands (D-FLEET-44/45/46/49) or a new in-scope ticket arrives. If this record's PR did not merge, land it first. The next fire is the first after Monday 2026-11-30 07:00, so it rotates #2445 and runs the weekly external-issue sweep. If D-FLEET-49 = A, the next fire designs the fleet idle arm. D-FLEET-48 is moot; Mark may close it.

**Routing evidence**: base=`88b2b22b7181c1d200932d97a87ba128e16a777f`@2026-11-29T17:07:25Z (Gate 4; the Gate 1 reading was the same SHA @17:04:35Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer `claude:claude-opus-5-5` (recipe): not spawned, because there was no pick and nothing to design. The rotation pointer is unchanged.
- Planner `opus` (agent-tool; driver fallback from codex `gpt-6.2-sol`, probe rc 75 over ration): not spawned, because there was no pick.
- Executor `claude:claude-haiku-5-5` (recipe; driver fallback from codex `gpt-6.2-sol`, probe rc 75 over ration): not spawned, because there was no pick.
- Evaluator: resolver `agent-tool sonnet`, run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only, 1 spawn (62,750 tok, 5 tool uses). Judge independence: sonnet is distinct from the controller (opus). There was no generator this fire; the judge reviewed the controller's idle verdict.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. The designer, planner and executor had no work for a NONE pick and are recorded as not spawned, with reasons. No role was unspawnable, and this controller used no fallback.
- Driver routing note verbatim: lanes degraded: ; `planner`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `opus`; `executor`: **codex** lane `gpt-6.2-sol` unusable (probe rc=`75` — over daily ration) → handed to `claude:claude-haiku-5-5`
- Cost: metered $0 (Anthropic subscription only).

## 154 — 2026-11-30 — bookkeeping: a second mission (stapledon 130) filed `skill:idle-record-barred-on-degraded-no-pick-fire` (14 → 15 slots); measured into D-FLEET-45 with an A-lite option, still OPEN (independent sonnet judge SUSTAIN 80%); other 18 tickets unchanged, no directive, no ledger flip; dev `9882de48e` required checks green [ADMIN]

**Pick**: bookkeeping. Iteration 153's **Next** was to pick NONE unless a ruling (D-FLEET-44/45/46/49) or a new in-scope ticket arrived. Neither did, but the ticket set changed.
- [Tickets](fleet-mission-evidence/iteration154/tickets.json): 19 open. The [diff](fleet-mission-evidence/iteration154/ticket-diff.txt) against iteration 153's set is non-empty (rc 1) on one ticket only. `skill:idle-record-barred-on-degraded-no-pick-fire` gained a stapledon occurrence (iteration 130, fire `stapledon-1795973158-15876`), and its slots went from 14 to 15. The newest last_seen is 2026-11-29T17:30:33Z.
- Ledger: `mission_decisions.sh --check` rc 0, 48 rows. OPEN rows: D-FLEET-44, 45, 46, 48, 49. No attended ruling.
- Directives: 0 allowlisted on #2445 (28 comments; no watermark file, so the whole issue was read).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration154/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; `MISSION_OVER_RATION=google`. The routing note is **empty**, so this fire is not degraded: codex is under its daily ration, and the planner and executor resolve to `codex:gpt-6.2-sol`.
- Self-notices: rc 1, `verdict: 1 crash notice`. This is the 11-21 #2341 crash, already credited. The three transcript notices are the ones iterations 150–153 named.
- Skill drift: SKILL.md and all 13 resources match origin/dev, file by file. The pin copy is byte-identical to the resolved copy.
- Pin HEAD = origin/dev `9882de48e` after fetch (`AILANG_DRIVER_DRIFT=1` at pin time). No open fleet PR; 153's record merged as #2498 (`c0beb91e8`).
- Harness surface since 153's base `88b2b22b7`: 0 of 15 files are on a harness path.
- Died-mid-flight: no i154 worktree, branch or PR before this fire.
- Dev ([dev CI](fleet-mission-evidence/iteration154/dev-ci.txt)): `9882de48e` passes CI and Build and Release. Of 18 check-runs, only the non-required SonarCloud is red. Required `test`, `lint`, `build` and `checks` are green. `docs-gate` has no run on this commit, because the Docs workflow is path-filtered; it was green on `88b2b22b7`.
- Clock: the fire ran at 00:32 Monday local, **before** the 07:00 boundary. #2445 was created 11-23 10:49 local and has 28 comments, so this fire neither rotates it nor runs the weekly sweep. Iteration 153's Next was wrong by one fire on this point.

**Did**:
- Ghost discipline on the stapledon claim, first-party:
  - The stapledon slot verdicts for 11-29 read 04:36Z 1758 s, 11:25Z 2970 s and 18:17Z 3121 s, all COMPLETED. Before them, the 11-28 16:06Z and 22:06Z fires were IDLE 0 s after a recorded fingerprint.
  - The unpromoted `.pending` snapshot is `521892eb…` for fire 130, and the lane-degraded episode shows codex over ration for the planner and executor.
  - Stapledon's own log on origin/main names `521892eb…` as both 129's start (line 1134) and 130's (line 1184). Iteration 129 was also woken by a new nightly.
  - So the bar cost **at most one slot** on its own (130), conditional on 129 meeting Gate 5's other record conditions, which is unmeasured.
- Measured into D-FLEET-45 and queue row 62. The filer's suggested scope ("a fallback for a role this fire did not spawn should not count") is already design A's clause (lines 57 and 112). The quorum's round-2 blocks were on the proof block's exit status and the ledger-flip test, not on that clause. So the row now names **A-lite** for Mark: drop only the unspawned-role fallback, keep the other bars, and add no ledger-flip test. Default stays B.
- Judge: sonnet on the Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only. Verdict **SUSTAIN 80%** ([judge](fleet-mission-evidence/iteration154/judge.md)). It re-derived the ticket diff (self-diff control rc 0), the ledger and the stapledon readings.
- Strongest objection: D-FLEET-49's option A is buildable in scope, and the NONE streak costs more than D-FLEET-45's one slot. The judge did not sustain it: the row is an ask that defaults to B, and iteration 152's precedent holds.
- The judge said the 129/130 shared snapshot had been taken from the ticket text. The controller then verified it in stapledon's log (above) and adopted the judge's "at most 1 slot" wording.
- Recorded this entry, the STATUS stamp (151 rotated to the status archive), the dashboard, the index row and the iteration154 evidence. No ticket resolved, no ledger row's status changed, no code built.

**Ruled out**:
- Building A-lite or D-FLEET-49 as a draft this fire. Neither row's recommendation is code, and changing a recommendation in order to qualify a build is self-sourcing (judge agrees).
- Resolving the D-FLEET-46 set as bookkeeping while 46 is OPEN (as at 144 and 147–153).
- Calling the 11-29 stapledon fires three slots the bar cost: 128 differed by its nightly hash, and 129 was woken by a nightly too.

**Retro lane**: observation only, no skill edit, no new decision row.
- One friction: iteration 153's **Next** assumed the next fire would fall after Monday 07:00, but fires run every 6 h and this one landed at 00:32. It is a single instance, so there is no skill edit. The rotation rule itself (`date`, local) read correctly.

**Progress**: 19 open tickets (none resolved, none new; one gained an occurrence). Goal unmoved.
- Clause 1 UNMEASURED.
- Clause 2 no change.
- Clause 3 MET; clause 4 met by its letter; clause 5 preserved (nothing landed but records).
- Harness share 10/20 (fleet work is harness by charter).
- Last 3 landings: 141, 143, 146.

**Validation**: darwin/arm64. `mission_decisions.sh --check` rc 0 (48 rows). STATUS rotation scripted with assertions: the charter's net line delta is 0 (+4 stamp, −4 moved), the archive grep for `ITERATION 151` returns 1 (control 150: 1), and the queue row 62 grep returns 1. The stamp regex passed. The log has 28 entries, below the ~40 rotation threshold.

**Landing**: record only. Branch `fleet/i154-record` from `9882de48e`, PR to dev, merged once its required checks are green; the outcome is in the #2445 report. The diff has 0 `.go` files.

**Next**: pick NONE unless a ruling lands (D-FLEET-44/45/46/49) or a new in-scope ticket or occurrence arrives. If this record's PR did not merge, land it first. The first fire after Monday 2026-11-30 07:00 local rotates #2445 and runs the weekly external-issue sweep. If D-FLEET-45 = A-lite, design the one-clause narrowing and quorum it.

**Routing evidence**: base=`9882de48ed50c128b129e029c5d88e4ebdedbaf2`@2026-11-29T23:32:38Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer `claude:claude-opus-5-5` (recipe): not spawned, because a bookkeeping pick has nothing to design. The rotation pointer is unchanged.
- Planner `codex:gpt-6.2-sol` (configured, no fallback this fire): not spawned, because there was nothing to plan.
- Executor `codex:gpt-6.2-sol` (configured, no fallback this fire): not spawned, because there was nothing to build.
- Evaluator: resolver `agent-tool sonnet`, run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only, 1 spawn (56,378 tok, 6 tool uses). Judge independence: sonnet is distinct from the controller (opus). There was no generator this fire; the judge reviewed the controller's verdict and its ledger measurement.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. The designer, planner and executor had no work for a bookkeeping pick and are recorded as not spawned, with reasons. No role was unspawnable, and this controller used no fallback.
- Driver routing note verbatim: (empty, as configured).
- Cost: metered $0 (Anthropic subscription only).

## 155 — 2026-11-30 — `driver:pin-fetch-ref-lock-race` LANDED + RESOLVED: #2502 → `eb013cc8f`, the driver pin retries its fetch once on a ref-lock race (independent sonnet judge PASS 82 → 87); the rig disk filled mid-iteration and a launchd suite wrote into the shared clone and V1's heartbeat, all repaired; D-FLEET-50/51 filed [HARNESS]

**Pick**: `driver:pin-fetch-ref-lock-race` (stapledon iteration 131, 1 slot), the only new ticket since iteration 154's set, which is otherwise byte-identical ([tickets](fleet-mission-evidence/iteration155/tickets.json), [diff](fleet-mission-evidence/iteration155/ticket-diff.txt)).
- Ghost check: the stapledon driver log has exactly one `DRIVER PIN FAILED … cannot lock ref 'refs/remotes/origin/dev': is at 40f2fc8c0 but expected 9882de48e` (01:17:22). Every other mission's log has 0.
- `pin-root.sh:187` ran a single fetch with no retry, and it is the only pin fetch.
- Mechanical, not policy class; in scope (`tools/launchd/**`). Index grep: no prior attempt.
- Ledger rc 0, 48 rows at Gate 2; OPEN D-FLEET-44/45/46/48/49. 0 allowlisted directives on #2445 (29 comments, whole issue read).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration155/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty (undegraded).
- Skill: all 14 files match origin/dev in the resolved and pin copies.
- Self-notices rc 0: the 11-21 crash (already credited) and the same three transcript notices as 150–154.
- Dev `40f2fc8c0` green on required checks (SonarCloud red, not required). No open fleet PR, and no i155 traces before this fire.
- Clause map: **1** UNMEASURED; **2** moves (filed 00:22Z, landed ~08:35 local); **3** MET; **4** met by its letter; **5** preserved.

**Did**:
- Planner: codex `gpt-6.2-sol` in a detached sibling worktree ([plan](fleet-mission-evidence/iteration155/plan.md)). One retry after 1 s, only on `cannot lock ref` and not on a timeout; a stderr trace on success and attempt counts in the STALE reason; 11 new checks and 4 named mutants.
- The controller cut the plan's test-harness reshuffle (HOME/TMPDIR/GIT_* hardening) as out of ticket scope.
- Executor round 1: codex `77baf3230`, 128/0, 4/4 plan mutants killed.
  - Deviation: §17 needed an onboarding fixture in the test's fake HOME. It was adjudicated correct.
- Controller gates outside the sandbox: 128/0, `shellcheck -S error` rc 0 (10 = 10 base findings, none new), `bash -n` ok, `check-changelog` rc 0.
- Judge round 1 (sonnet): **PASS 82**, 0 blocking. Survivors: m5 (trace on stdout), m7 (trace on every clean fetch), m6 (no backoff) and m1 (timeout retried, near-equivalent).
- Executor round 2: codex `97ebe9216`, test and changelog only. Arm 17d (a clean fetch is silent, 1 call) and stream-specific 17a checks, 132/0. The changelog now states the source-clone limit. The controller re-ran outside the sandbox (132/0) and reproduced kills of m5 and m7.
- Judge round 2 (same agent, resumed): **PASS 87**, 0 blocking ([judge](fleet-mission-evidence/iteration155/judge.md)).
- PR #2502, SHA-pinned PR CI on `b333c2957`: 24/24, bad=[] ([ci](fleet-mission-evidence/iteration155/ci.txt)).
  - Squash-merged with `--match-head-commit` → `eb013cc8f`, whose tree is identical to the judged head.
  - Dev CI on the merge: 18 checks; required plus `launchd drivers (bash 3.2)` green; only SonarCloud red, as on the parent.
- Done-gate:
  - The edited surface is the one that runs.
  - Reach is pushed.
  - Dry-runs under idle armed `triage` with `AILANG_DRIVER_PINNED`: healthy `lanes=ok`, degraded `lanes=DEGRADED(1)`.
    - The pinned dry-run skips the fetch by design, so it proves the driver loads the new helper, not the retry. The retry itself is covered by §17 and by CI.
    - The degraded arm's `$extra` did not word-split under zsh (model value `codex:bogus MISSION_PROBE_TIMEOUT=10`), but it is still a bogus lane.
  - Local `make test-launchd-drivers` is UNMEASURED: 17/63 suites failed amid 63 ENOSPC lines, while `test_pin_root.sh` passed in that run. CI's `launchd drivers (bash 3.2)` job is the full-suite reading.
- `ailang mission ticket resolve driver:pin-fetch-ref-lock-race --sha eb013cc8f…`: resolved, replied to stapledon.

**Incident** ([incident](fleet-mission-evidence/iteration155/incident-disk-full.md)):
- The rig disk filled to 147–496 MB free of 926 GiB; `~/Library/Caches/go-build` is 219 G.
- `[urgent]` controlplane `inbox_1796020025974_a0c2aea9` was sent and its body verified. Nothing was deleted by the fleet.
- Under ENOSPC, `test_mission_base.sh`'s `cd ""` fell through to the caller's checkout:
  - It committed `85f617334` "A" (`test@test`) onto the build branch.
  - It set the shared clone's local `user.email`/`user.name` to `test`, so every worktree, including Mark's checkout, would have committed as `test@test`.
  - It moved `refs/remotes/origin/dev` to the stray commit.
  - A suite also appended two lines to V1's real heartbeat.
- All four were repaired and verified: `reset --keep`, unset the two keys, a fetch, and a truncate back to 9 lines.
- **Controller error:** `--remove-section user` also deleted the clone's `user.signingkey`. It was recovered from `77baf3230`'s signature fingerprint (`SHA256:7Io3lw8f…` = `~/.ssh/id_ed25519_signing.pub`) and verified on the next signed commit. The original spelling is unknown.
- `ailang mission ticket file` refuses the fleet mission, so the leak became D-FLEET-50 and the disk became D-FLEET-51.
- World 459 freed 11.6 G of its own scratch and filed `disk-full:rig-data-volume` mid-fire.

**Ruled out**:
- Deleting the go-build cache unattended: shared, affects live sessions, outside Authority. Asked as D-FLEET-51.
- Using the planner's test-harness hardening: out of scope; the judge noted it as non-blocking.
- A third round for m1 and m6: low risk, recorded as residue.
- Working `disk-full:rig-data-volume` this fire: one item per iteration, and it arrived mid-fire.
- The weekly external-issue sweep: it belongs to the first iteration after this fire's rotation, i.e. 156.

**Retro lane**: no skill edit (one instance each).
- (a) A launchd suite under ENOSPC writes outside its lab: D-FLEET-50.
- (b) The controller's `--remove-section` overreach during a repair. The lesson: unset exactly the keys a bug added; never remove a whole section you did not inspect.
- (c) The ticket CLI cannot carry a fleet-found defect, so clause 3 ("one queue") has a hole for the fleet's own findings, which D-FLEET-50 asks about.
- (d) zsh does not word-split an env-prefix variable in a dry-run one-liner. Known (memory), and harmless here.

**Progress**: 20 open tickets (one resolved, one new). Clause 2 moved: ~8 h filed → resolved.
- Clause 1 UNMEASURED; clause 3 MET; clause 4 met by its letter; clause 5 preserved (done-gate passed before resolve).
- Harness share 10/20.
- Last 3 landings: 143, 146, 155 (155 moved clause 2).

**Validation**: darwin/arm64. `mission_decisions.sh --check` rc 0 (50 rows). The STATUS rotation was scripted with assertions. Index regenerated with `rotate-log --index-only`.

**Landing**: #2502 → `eb013cc8f` (fix). This record goes on branch `fleet/i155-record` from `eb013cc8f`, PR to dev, merged once its required checks are green. The diff has 0 `.go` files.

**Next**: work `disk-full:rig-data-volume` (world 459, blocking=item). Its cleanup half is rig ops and routes through D-FLEET-51; a scratch-budget or rotation half in `tools/launchd/**` may be buildable. Run the weekly external-issue sweep (first fire after this rotation). If D-FLEET-50 = A, fix `test_mission_base.sh`'s mktemp fall-through and audit the other suites.

**Routing evidence**: base=`40f2fc8c02d9486b29e78fbc3b33383c725fb158`@2026-11-30T05:58:01Z (Gate 1); Gate 3b `eb013cc8f` (drift 1 = this iteration's own merge).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: no design doc warranted for a one-helper fix; the plan carries the design. Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:no-doc`. The role is pinned `codex:gpt-6.2-sol`, so per role-spawn-routing §2(a) it ran on the pin under the codex recipe (probe rc 0), 1 run (91,513 tok). `import-github` skipped (ticket-queue mission).
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`, 2 runs (103,752 + 60,291 tok).
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`, run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only, 1 spawn plus 1 `SendMessage` resume (67,009 + 72,629 tok). Judge independence: sonnet is distinct from the generator (codex) and the controller (opus).
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. Planner and executor ran on the codex recipe the table names, and the evaluator on the Agent tool. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0 (codex and Anthropic subscriptions only).

## 156 — 2026-11-30 — pick NONE: `disk-full:rig-data-volume` was fixed attended (worktree slots M3 `74c1768e5`, M4 `ecc81d3c4`, `go clean -cache` at 08:58), so it joins the D-FLEET-46 class; new triage ticket `ci:sonar-new-code-coverage-agy` is 28 of 31 lines outside Authority; weekly sweep 0 harness-scope orphans of 89 (independent sonnet judge NONE 70%) [ADMIN]

**Pick**: NONE. 21 open tickets ([tickets](fleet-mission-evidence/iteration156/tickets.json), [diff](fleet-mission-evidence/iteration156/ticket-diff.txt)): one new since 155's end set, none changed.
- `disk-full:rig-data-volume` (world 459, blocking=item) was 155's **Next**. Re-measured at `5e4f111f5`, the durable fix had landed attended this morning:
  - M-MISSION-WORKTREE-SLOTS M3 `74c1768e5`: a mission-only `GOCACHE` (`~/.cache/ailang-mission-go`) with a 40 GB notice, never auto-cleaned (ratified D3).
  - M4 `ecc81d3c4` and `e5336c1b1`: recipes and probe trees reuse slot paths, so Go action IDs repeat.
  - An attended `go clean -cache` at 08:58.
  - Disk 201 GiB free (78%); go-build 25 G (219 G at 155); mission cache 14 G. The sprint JSON still reads `in_progress`.
  - Under D-FLEET-46 (default B) the fleet does not resolve a ticket whose fix was attended. It becomes queue row 78 and the ninth ticket named in D-FLEET-46.
  - D-FLEET-51 is amended: its "now" half was done attended, and option A (loops auto-clean) contradicts D3. It recommends marking the row superseded.
- `ci:sonar-new-code-coverage-agy` (triage 66, 1 slot, new) asks about non-required SonarCloud coverage: 26.2% against 80%, with 31 uncovered new lines.
  - 24 are in `internal/executor/agy/keychain.go`, which the guard refuses.
  - The 4 in scope are `internal/mission/google_quota.go:78–81` (`sources/lines`: new, `lineHits=0`), one call to `agyexec.EnsureLockedKeychain` from attended `f4ec9df83`. Testing them needs a seam in the agy package, and covering them leaves the gate far under 80%.
  - Row 79 [PARKED · out of Authority]. No decision row is filed, per the iteration 137 precedent.
- The other 19 are unchanged on signature, slots and last_seen: ruling-gated (D-FLEET-44/45/46), held, or out of Authority.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration156/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty (undegraded); `MISSION_OVER_RATION=google` (no role used it).
- Skill: SKILL.md and all 13 resources match origin/dev, checked per file. Pin = origin/dev = `5e4f111f5`.
- Directives: 0 on #2504 (2 comments) and 0 on `-prev` #2445 (30). There are no watermark files, so both issues were read whole.
- Self-notices rc 0: 0 crash notices. Two transcript-scan notices on #2445 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`; 1 hit each; key names only in the private notice).
- Dev `5e4f111f5`: required checks green. `launchd drivers (bash 3.2)` and the macOS builds were queued at record time. SonarCloud is red (not required).
- No open `fleet/*` PR and no i155 or i156 orphan trace.
- Ledger rc 0, 50 rows; OPEN D-FLEET-44/45/46/48/49/50/51.
- Clause map: **1** UNMEASURED; **2** no change; **3** MET (21 open, all in `mission-fleet`); **4** met by its letter; **5** preserved.

**Weekly sweep** ([issue-sweep.md](fleet-mission-evidence/iteration156/issue-sweep.md)): 0 harness-scope orphans of 89 enumerated.
- `gh issue list` length 89 = search total 89; the positive control (`#2445`) fires and a fresh negative control reads 0.
- 79 issues have zero mentions. The 9 filed since the 11-23 sweep (#2494, #2504, #2505, #2507, #2512, #2518, #2519, #2521, #2522) are language core, CLI, a World feature request and two bookkeeping threads.
- No queue row.

**Did**:
- Bookkeeping only: queue rows 78 and 79; evidence appended to D-FLEET-46 and D-FLEET-51; the weekly sweep; STATUS rotation (153 to the archive).
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 65,845 tok): **NONE 70%** ([judge](fleet-mission-evidence/iteration156/judge.md)). It re-derived the ticket diff, the disk and cache sizes, the Sonar line hits and the guard arm.
  - Strongest objection: D-FLEET-50's `test_mission_base.sh` fix (line 16 `tmpdir()`, `cd "$d"` at 22 and 34) meets the literal screen-by-step test. Not sustained: the row has no ticket, defaults to B, and asks exactly whether the fleet may build it. Iterations 152 and 154 ruled the same way on D-FLEET-49.

**Ruled out**:
- Resolving `disk-full:rig-data-volume` on the attended merge. That is D-FLEET-46's open question, and the sprint is still `in_progress`.
- Building D-FLEET-51 option A: it contradicts ratified D3.
- Covering `google_quota.go:78–81` alone: it needs an out-of-scope seam and does not move the gate.
- Building D-FLEET-50 as a draft: ruling-gated, as above.

**Retro lane**: no skill edit.
- (a) The clean-up of a ticket's cause can land attended while the ticket is still in the fleet queue (here within ~2 h). The skill already covers this, via D-FLEET-46.
- (b) Controller slip: during the STATUS rotation a `sed` range was off by one line and left the archived stamp's body in the charter. `git diff` caught it before commit and it was repaired. One instance; no rule.

**Progress**: 21 open tickets (+1 new, 0 resolved).
- Clause 1 UNMEASURED; clause 2 no change; clause 3 MET; clause 4 met by its letter; clause 5 preserved.
- Last 3 landings: 143, 146, 155.

**Validation**: darwin/arm64. `mission_decisions.sh --check` rc 0 (50 rows). Canonical heading test and stamp grep before commit. Index regenerated with `rotate-log --index-only`.

**Landing**: this record goes on branch `fleet/i156-record` from `5e4f111f5`, PR to dev, merged once its required checks are green. The diff has 0 `.go` files.

**Next**: pick NONE unless a ruling (D-FLEET-44/45/46/49/50/51) or a new in-scope ticket arrives. If D-FLEET-46 = A, resolve the attended-fix tickets one per fire, `disk-full:rig-data-volume` once M-MISSION-WORKTREE-SLOTS closes. If D-FLEET-50 = A, fix `test_mission_base.sh`'s `mktemp` fall-through and audit the other suites.

**Routing evidence**: base=`5e4f111f586672d75c5154b7bb665c052215bd82`@2026-11-30T14:09:05Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5`. **Not spawned**: no build. Rotation pointer unchanged.
- Planner: resolver `recipe codex:gpt-6.2-sol`. **Not spawned**: no build.
- Executor: resolver `recipe codex:gpt-6.2-sol`. **Not spawned**: no build.
- Evaluator: resolver `agent-tool sonnet`, run as Agent tool `model=sonnet`, `MISSION-ROLE: evaluator`, foreground, read-only, 1 spawn (65,845 tok). Judge independence: sonnet is distinct from the controller (opus); no generator ran.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran on the Agent tool as the table names. Designer, planner and executor were not spawned because NONE has no build to route. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty).
- Cost: metered $0 (Anthropic subscription only).

## 157 — 2026-11-30 — pick NONE: 21 tickets identical to 156's set (independent sonnet judge NONE 88%); dev HEAD `f3a55e2ff`, an attended push, fails the required `lint` check on harness path `scripts/hooks/test_pre_push.sh:85`; the fleet notified the author with a checked fix and added the case to D-FLEET-50 instead of building it (judge B 68%) [ADMIN]

**Pick**: NONE. 21 open tickets ([tickets](fleet-mission-evidence/iteration157/tickets.json), [diff](fleet-mission-evidence/iteration157/ticket-diff.txt)). All 21 match iteration 156's set on signature, `slots_lost`, `last_seen` and `blocking`. The newest `last_seen` (07:56Z) predates iteration 156. Iteration 156's verdict stands: every ticket is ruling-gated (D-FLEET-44/45/46), held, or out of Authority.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration157/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty (undegraded); `MISSION_OVER_RATION=google` (no role used it).
- Skill: `SKILL.md` and all 13 resources match origin/dev, file by file, for both the resolved symlink copy and the CWD copy. Pin = origin/dev = `f3a55e2ff`.
- Directives: 0 allowlisted of 4 comments on #2504. There is no watermark file, so the whole issue was read.
- Self-notices rc 0: 0 crash notices. Two transcript-scan notices on #2445 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`), the same two iteration 156 reported.
- Ledger rc 0, 50 rows; OPEN D-FLEET-44/45/46/48/49/50/51. No open `fleet/*` PR; the i156 record is on origin/dev.
- **Dev `f3a55e2ff` is RED on a required check.** `lint` is `failure`; the required contexts are `test`, `lint`, `build`, `docs-gate` and `checks`.
  - The failing step is `make shellcheck-autopush`: SC2010 (`ls | grep`) at `scripts/hooks/test_pre_push.sh:85`, in CI job 142172449628.
  - On the rig, ShellCheck 0.11.0 gives rc 1 at HEAD and rc 0 on the parent's copy, so `f3a55e2ff` introduced it. That commit is an attended direct push at 20:50Z.
  - Seven other required or matrix jobs were still pending at 21:02Z, so lint is not proven to be the only red.

**Did**:
- Dev-red disposition B: record and notify, do not build.
  - Why not build: `scripts/hooks/*` is harness scope (`_scope_is_harness`, pre-push line 19), so V1, the repo's owning mission, is refused there. There is no ticket. The charter is ticket-driven, and D-FLEET-50 asks exactly whether the fleet may fix a first-hand find (default B). The author's attended session was still active in the main checkout (unpushed `9b7a1439f`).
  - The fleet sent the author a glob-count replacement for line 85 (`user` inbox, `inbox_1796072465417_908e0c2c`). It is checked shellcheck-clean on a scratch copy (rc 0; HEAD rc 1 as the control). The test itself was not run.
  - Appended the case to D-FLEET-50 as its second instance, with a narrower option, A-red: admit only a required-check red on `dev` in harness scope.
- Bounded re-check at 21:02Z: still red, no fix commit on origin/dev.
- STATUS rotation (154 to the archive).
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 53,676 tok): **NONE SUSTAIN 88%; red disposition B 68%** ([judge](fleet-mission-evidence/iteration157/judge.md)).
  - Strongest objection: Gate 1's owner exception plausibly fits a harness-scope red that V1 cannot touch. The verdict changes to A if dev stays red for about 2 h with no attended push.
  - The judge's own suggested fix still piped `ls` to `grep`, so it was not used.

**Ruled out**:
- Building the lint fix (A) or a draft PR (C) this fire. The reasons are D-FLEET-50 (OPEN, default B), the ticket-driven guardrail, and the risk of a duplicate fix with the live attended author (the #758/#759 class).
- Treating lint as dev's only red: other required jobs were still pending.
- Building D-FLEET-50's `test_mission_base.sh` fix, for the same reason as in iterations 152, 154 and 156.

**Retro lane**: no skill edit.
- (a) Gate 1's red-ownership rule names the owning mission and a "domain knowledge" exception. It does not address a red in a path the owner's scope guard refuses. That is one instance; it is routed into D-FLEET-50 rather than into a skill edit, because the rule change is policy.
- (b) Not verified, and not self-sourced: the attended pre-push gate let an SC2010 through, which suggests `shellcheck-autopush` is not in that gate. This was named to the author only.

**Progress**: goal unmoved. 21 open tickets (0 new, 0 resolved).
- Clause 1 UNMEASURED; clause 2 no change; clause 3 MET; clause 4 met by its letter; clause 5 preserved.
- Last 3 landings: 143, 146, 155.

**Validation**: darwin/arm64. `mission_decisions.sh --check` rc 0 (50 rows). Canonical heading test and stamp grep before commit. Index regenerated with `rotate-log --index-only`.

**Landing**: this record goes on branch `fleet/i157-record` from `f3a55e2ff`, PR to dev. The diff has 0 `.go` files. It cannot merge while dev's required `lint` is red, because the PR inherits line 85. It merges once the attended fix lands and the PR is rebased.

**Next**: first, re-measure the `lint` red at origin/dev HEAD. If it is still red with no attended push, D-FLEET-50's A-red case strengthens; re-judge the disposition. Otherwise pick NONE unless a ruling (D-FLEET-44/45/46/49/50/51) or a new in-scope ticket arrives.

**Routing evidence**: base=`f3a55e2ff660cc04a8aa3974188c9be24bf2ec11`@2026-11-30T20:56:08Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5`. **Not spawned**: no build. Rotation pointer unchanged.
- Planner: resolver `recipe codex:gpt-6.2-sol`. **Not spawned**: no build.
- Executor: resolver `recipe codex:gpt-6.2-sol`. **Not spawned**: no build.
- Evaluator: `sonnet` via the Agent tool (path `agent-tool`), `MISSION-ROLE: evaluator`, foreground (53,676 tok). It judged the idle verdict and the red disposition; generator ≠ judge holds trivially, since no generator ran.
- Metered $0.

## 158 — 2026-12-01 — pick NONE: 21 tickets identical to 157's set (independent sonnet judge NONE 88%, round 1 asked for the written step screen of all seven OPEN rows); 157's dev `lint` red was fixed attended in 62 min (`19a976ae4`), so D-FLEET-50's A-red trigger did not fire; 157's blocked record PR #2556 rebased with this record stacked on it [ADMIN]

**Pick**: NONE. 21 open tickets ([tickets](fleet-mission-evidence/iteration158/tickets.json), [diff](fleet-mission-evidence/iteration158/ticket-diff.txt)), identical to iteration 157's set on signature, `slots_lost`, `last_seen` and `blocking`. Every ticket is ruling-gated (D-FLEET-44/45/46), held, or out of Authority.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration158/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty (undegraded); `MISSION_OVER_RATION=google` (no role used it).
- Skill: `SKILL.md` and all 13 resources match origin/dev, file by file, for both the resolved symlink copy and the CWD copy. Pin = origin/dev = `b00299bb6`.
- Directives: 0 allowlisted on #2504 (6 comments) and `-prev` #2445 (30). No watermark file for either, so both were read whole.
- Self-notices rc 0: 0 crash notices (control 852 fired). Two transcript-scan notices on #2445 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`), the same two iterations 156 and 157 reported.
- Open fleet PR #2556 (`fleet/i157-record`) carried iteration 157's record, one iteration ahead of origin/dev, blocked only by the `lint` red it inherited from `f3a55e2ff`. Its record was this iteration's Gate-1 input.
- Dev `b00299bb6`: `lint`, `test`, `build`, `docs-gate`, `checks` success (22 check runs). The only non-green check is SonarCloud (not required; ticket `ci:sonar-new-code-coverage-agy`, row 79).

**Did**:
- Re-measured 157's red first, as its **Next** asked. `lint` failed on `f3a55e2ff` (20:50Z) and passed on attended `19a976ae4` (21:52Z), which replaced `ls | grep` with `find`. Red for 62 min, so disposition B held and the A-red trigger (about 2 h with no attended push) did not fire. `shellcheck scripts/hooks/test_pre_push.sh` rc 0 at HEAD.
- Wrote the step screen for all seven OPEN rows into the evidence, row by row: 44 asks for design evidence; 45 recommends no change; 46's act is the ruling itself; 48 is moot (default executed at iteration 141, #2463 `MERGED` 11-25); 49 and 50 each ask whether the fleet may build (default B); 51 contradicts the ratified M-MISSION-WORKTREE-SLOTS D3.
- Rebased 157's record onto `b00299bb6` (clean cherry-pick, identical patch-id `b92540a52…`) in the fleet `record-1` slot, stacked this record on it, and force-pushed `fleet/i157-record` so #2556 carries both.
- STATUS rotation (155 to the archive).
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only), two rounds on one transcript ([judge](fleet-mission-evidence/iteration158/judge.md)):
  - Round 1, 45,186 tok: SUSTAIN 85%. Strongest objection: the evidence screened only 44/45/46, not 48–51, so NONE was not yet earned in writing.
  - Round 2, 53,075 tok, after the screen was written: NONE 88%. It checked 48 (`gh pr view 2463` → MERGED) and 50 first-hand.
  - Residual: D-FLEET-50's `mktemp` fix passes the screen literally and has gone unbuilt for four iterations (155–158). Not sustained: the row asks exactly whether the fleet may build it, and building it would pre-empt the ruling.

**Ruled out**:
- Building D-FLEET-50's `test_mission_base.sh` fix or a draft PR, for the same reason as in iterations 152, 154, 156 and 157.
- Landing anything under D-FLEET-48's default: it already ran at iteration 141.
- Re-running the weekly sweep: iteration 156 ran it after Monday's rotation.

**Retro lane**: no skill edit. The round-1 objection was a gap in this record's evidence, not in the rule: the charter's step-screen rule already says "put every idle verdict before the independent judge", and the evidence handed to the judge listed only the three ticket-gating rows. Fixed in-iteration by writing the full screen.

**Progress**: goal unmoved. 21 open tickets (0 new, 0 resolved).
- Clause 1 UNMEASURED; clause 2 no change; clause 3 MET; clause 4 met by its letter; clause 5 preserved.
- Last 3 landings: 143, 146, 155.

**Validation**: darwin/arm64. `mission_decisions.sh --check` rc 0 (50 rows). Canonical heading test and stamp grep before commit. Index regenerated with `rotate-log --index-only`.

**Landing**: records 157 and 158 on `fleet/i157-record`, rebased onto `b00299bb6`, PR #2556 to dev. The diff has 0 `.go` files.

**Next**: pick NONE unless a ruling (D-FLEET-44/45/46/49/50/51) or a new in-scope ticket arrives.

**Routing evidence**: base=`b00299bb686d4a72350e807320afb4ca89f7a894`@2026-12-01T03:20:29Z (Gate 4; Gate 1 read the same SHA at 03:17:17Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5`. **Not spawned**: no build. Rotation pointer unchanged.
- Planner: resolver `recipe codex:gpt-6.2-sol`. **Not spawned**: no build.
- Executor: resolver `recipe codex:gpt-6.2-sol`. **Not spawned**: no build.
- Evaluator: `sonnet` via the Agent tool (path `agent-tool`), `MISSION-ROLE: evaluator`, foreground (45,186 + 53,075 tok). It judged the idle verdict, the closed red, the step screen and the landing plan; generator ≠ judge holds trivially, since no generator ran.
- Metered $0.

## 159 — 2026-12-01 — pick NONE: 21 tickets identical to 158's set (independent sonnet judge NONE 72%); the judge's objection is that D-FLEET-50's `mktemp` fix has been held five fires (155–159) against the charter's screen-by-step rule, so it is raised to the top of DECISIONS; 158's evidence named that file's path wrongly, corrected here [ADMIN]

**Pick**: NONE. 21 open tickets ([tickets](fleet-mission-evidence/iteration159/tickets.json), [diff](fleet-mission-evidence/iteration159/ticket-diff.txt)), identical to iteration 158's set on signature, `slots_lost`, `last_seen` and `blocking`. Every ticket is ruling-gated (D-FLEET-44/45/46), held, or out of Authority.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration159/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty (undegraded); `MISSION_OVER_RATION` empty.
- Skill: `SKILL.md` and all 13 resources match origin/dev, file by file, for both the resolved symlink copy and the CWD copy. Pin = origin/dev = `f2173a3ae` (drift 0).
- Directives: 0 allowlisted on #2504 (8 comments). No watermark file, so it was read whole.
- Self-notices rc 0: 0 crash notices on #2504 or `-prev` #2445 (control 852 fired). The same two transcript-scan notices on #2445 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`) as 156–158.
- No open `fleet/*` PR. Iteration 158's record landed on dev with 157's (`e05978918`, #2556).
- Dev `f2173a3ae` (attended): required `test`, `lint`, `build`, `checks` success; `Build macos-latest` in progress at read time; SonarCloud red (not required; row 79). The parent's `Build windows-latest` failure (not required) did not recur at HEAD. V1 owns repo reds, and nothing here is harness scope.

**Did**:
- Diffed the ticket set against 158's: empty.
- Checked the ledger: rc 0, 50 rows, the same seven OPEN rows. The only charter commit since 158's base is the 157 + 158 record.
- Checked the died-mid-flight traces: there is no `fleet/i158*` or later worktree. The leftover fleet worktrees (iterations 157 and earlier) hold only evidence scratch.
- Re-ran the step screen for all seven OPEN rows ([gates](fleet-mission-evidence/iteration159/gates.md)). It is unchanged from 158, except for a path correction: D-FLEET-50's file is `tools/launchd/test_mission_base.sh` (line 16 `tmpdir()`, unguarded `mktemp -d`), not `scripts/test_mission_base.sh` as iteration 158's evidence wrote.
- Judge: sonnet on the Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, one round, 56,442 tok ([judge](fleet-mission-evidence/iteration159/judge.md)). Verdict SUSTAIN NONE, 72%. It re-measured the ticket set, the ledger and the dev checks itself, and found the path error.
  - Strongest objection: holding D-FLEET-50 conflicts with the charter's screen-by-step guardrail, which exists to produce an unmerged draft diff while a ruling is pending. Five fires of holding turn the pending ruling into a reason never to produce that evidence.
  - Why it sustains anyway: the fleet is ticket-driven only, the row has no ticket, and its default is B.
  - Its recommendation is to escalate on a sixth hold.

**Ruled out**:
- Building D-FLEET-50's fix or a draft PR this fire. The row's default is B and there is no ticket; the judge sustains the hold, but it is now the top DECISIONS ask.
- Re-running the weekly sweep: iteration 156 ran it after Monday's rotation.
- Treating the parent's `Build windows-latest` red as a pick. It is not required, it did not recur at HEAD, and it is not harness scope.

**Retro lane**: no skill edit. The path error was in a record (158's evidence), not in a rule. The judge caught it by reading the file, which is the independent-judge design working as intended.

**Progress**: goal unmoved. 21 open tickets (0 new, 0 resolved).
- Clause 1 UNMEASURED; clause 2 no change; clause 3 MET; clause 4 met by its letter; clause 5 preserved.
- Last 3 landings: 143, 146, 155.

**Validation**: darwin/arm64. `mission_decisions.sh --check` rc 0 (50 rows). Canonical heading test and stamp grep before commit.

**Landing**: record on `fleet/i159-record`, PR to dev. The diff has 0 `.go` files.

**Next**: pick NONE unless a ruling (D-FLEET-44/45/46/49/50/51) or a new in-scope ticket arrives. If D-FLEET-50 is still unanswered, iteration 160 is the sixth hold, and the judge asks that it be escalated again.

**Routing evidence**: base=`f2173a3ae2225443b456c15eeed73659db9052ec`@2026-12-01T10:14:40Z (Gate 4; Gate 1 read the same SHA at 10:11:53Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5`. **Not spawned**: no build (pick NONE). Rotation pointer unchanged.
- Planner: resolver `recipe codex:gpt-6.2-sol`. **Not spawned**: no build.
- Executor: resolver `recipe codex:gpt-6.2-sol`. **Not spawned**: no build.
- Evaluator: `sonnet` via the Agent tool (path `agent-tool`), `MISSION-ROLE: evaluator`, foreground (56,442 tok). It judged the idle verdict and the step screen. Generator ≠ judge holds trivially, since no generator ran.
- Metered $0.

## 160 — 2026-12-01 — pick NONE: 21 tickets identical to 159's set (independent sonnet judge NONE 80%); the sixth D-FLEET-50 hold was escalated to Mark directly, and Mark resolved D-FLEET-50 = A and D-FLEET-49 = A attended mid-flight (`9f49bbf73`); iteration 159's green record PR #2574 merged this fire [ADMIN]

**Pick**: NONE. 21 open tickets ([tickets](fleet-mission-evidence/iteration160/tickets.json), [diff](fleet-mission-evidence/iteration160/ticket-diff.txt)), identical to iteration 159's set on signature, `slots_lost`, `last_seen` and `blocking`. Every ticket is ruling-gated (D-FLEET-44/45/46), held, or out of Authority.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration160/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty (undegraded); `MISSION_OVER_RATION` empty.
- Skill: `SKILL.md` and all 13 resources at the resolved symlink target match origin/dev file by file. Pin `f2173a3ae` (drift 0 at pin time); origin/dev had moved to `f45ac8d50` (attended, not harness scope).
- Directives: 0 allowlisted on #2504 (9 comments). No watermark file, so it was read whole.
- Self-notices rc 0: 0 crash notices on #2504 or `-prev` #2445 (control 852 fired). The same two transcript-scan notices on #2445 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`) as 156–159.
- Open fleet PR: #2574 (`fleet/i159-record`), CLEAN, all required checks green. Merged this fire (`55ed656ff`); this record branches from it.
- Dev parent `f2173a3ae`: only SonarCloud red (not required; row 79). HEAD `f45ac8d50` still running at read time. V1 owns repo reds; nothing here is harness scope.

**Did**:
- Diffed the ticket set against 159's: empty.
- Checked the ledger: rc 0, 50 rows, the same seven OPEN rows. No ledger or harness-path commit since 159's base other than 159's record.
- Re-ran the step screen for all seven OPEN rows: unchanged. `tools/launchd/test_mission_base.sh:16` is still the unguarded `mktemp -d` (last commit `fcc3d3481`).
- Judge: sonnet on the Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, one round, 62,992 tok ([judge](fleet-mission-evidence/iteration160/judge.md)). It re-measured the tickets, the ledger, the file and the dev checks itself.
  - A, pick NONE: SUSTAIN 80%.
  - B, sixth D-FLEET-50 hold: HOLD + ESCALATE 60%, against building option A as an unmerged draft.
  - Strongest objection: the screen-by-step guardrail fits option A literally, and the fleet built drafts before rulings at iterations 82–90 (#2141, #2143, #2150). Why it sustains anyway: those drafts began from tickets, and D-FLEET-50 asks whether the fleet may act without one; building the draft answers the question by acting.
- Escalated as 159's judge asked: one direct message to Mark (`user` inbox, `inbox_1796134790688_00f7ba67`) naming D-FLEET-50 (six holds) and D-FLEET-49 (each NONE fire costs an opus controller and a sonnet judge).
- Amended D-FLEET-50's ledger row with the sixth hold.

**Attended rulings, mid-flight** (acknowledged here; Mark must see the channel worked):
- `9f49bbf73` (14:27Z, attended identity, ATTENDED LEDGER EDITS contract) resolved **D-FLEET-50 = A**: "the fleet may fix a harness defect it found first-hand with no product-mission ticket; fix tools/launchd/test_mission_base.sh next fire …".
- The same commit resolved **D-FLEET-49 = A**: "extend the idle fingerprint to the fleet mission — design and build a fleet arm …".
- Found at Gate 3b: the record PR went DIRTY with every check green. The record was rebased onto `9f49bbf73` and took both ledger rows verbatim; `mission_decisions.sh --check` rc 0, OPEN now D-FLEET-44/45/46/48/51.
- Not built this fire. The D-FLEET-50 ruling says "next fire", and D-FLEET-49 needs a design; both get a fresh fire's full gates.

**Ruled out**:
- Building D-FLEET-50 option A as a draft PR before the ruling. The judge preferred the hold (60%); the ruling then arrived.
- Re-running the weekly sweep: iteration 156 ran it after Monday's rotation.

**Retro lane**: no skill edit. One observation, not a rule: a green record PR can sit unmerged until the next fire (159's #2574 waited about 4 h), because the record lands at the end of the iteration while CI is still running. The next fire merged it at Gate 1 at no cost, so this is noted rather than fixed.

**Progress**: goal unmoved. 21 open tickets (0 new, 0 resolved).
- Clause 1 UNMEASURED; clause 2 no change; clause 3 MET; clause 4 met by its letter; clause 5 preserved.
- Last 3 landings: 143, 146, 155.

**Validation**: darwin/arm64. `mission_decisions.sh --check` rc 0 (50 rows) after the D-FLEET-50 amendment.

**Landing**: record on `fleet/i160-record`, PR to dev. The diff has 0 `.go` files.

**Next**: merge this record's PR first if it is still open and green. Then build D-FLEET-50's fix (`tools/launchd/test_mission_base.sh` `mktemp` guard plus the audit of other launchd suites; in scope, mechanical, done-gate = the mission-loop-change pre-flight). Then D-FLEET-49's fleet idle-fingerprint arm, which needs a design.

**Routing evidence**: base=`f45ac8d5063b68f401bb1ea3c9f85de8c1e79fea`@2026-12-01T14:16:35Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5`. **Not spawned**: no build (pick NONE). Rotation pointer unchanged.
- Planner: resolver `recipe codex:gpt-6.2-sol`. **Not spawned**: no build.
- Executor: resolver `recipe codex:gpt-6.2-sol`. **Not spawned**: no build.
- Evaluator: `sonnet` via the Agent tool (path `agent-tool`), `MISSION-ROLE: evaluator`, foreground (62,992 tok). It judged the idle verdict, the step screen and the sixth-hold disposition. Generator ≠ judge holds trivially, since no generator ran.
- Metered $0.

## 161 — 2026-12-01 — D-FLEET-50 = A built: every launchd suite takes temp paths through one guard (`tools/launchd/lib/test-tmp.sh`) and a lint enforces it; three suites could have `rm -rf`'d the caller's directory, not just the one iteration 155 hit (independent sonnet judge PASS 88 → 92); PR #2578 is blocked on an inherited required red, `checks` / `check-planned-status`, from attended finetune work [HARNESS]

**Pick**: D-FLEET-50 = A, Mark's attended ruling of 2026-12-01 (`9f49bbf73`): "fix tools/launchd/test_mission_base.sh next fire … fail loudly on a mktemp failure, assert the directory exists before cd, and audit the other launchd suites". The 21 open tickets are identical to iteration 160's set ([diff](fleet-mission-evidence/iteration161/ticket-diff.txt) empty).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration161/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty; `MISSION_OVER_RATION=google`.
- `SKILL.md` and all 13 resources at the resolved symlink target match origin/dev file by file.
- Pin = origin/dev = `433529cd1`. No open fleet PR. Iteration 160's record had merged.
- Directives: 0 allowlisted on #2504 (13 comments, read whole).
- Self-notices rc 0: 0 crash notices. The same two transcript-scan notices on #2445 (fires `fleet-1795741616-87106`, `fleet-1795874975-65601`) as 156–160.
- Ledger rc 0, 50 rows.
- Dev HEAD `433529cd1`: required `checks` red and SonarCloud red (not required). See Did.

**Reality check (first-party, rig `/bin/bash` 3.2.57)**:
- `cd /tmp; x=$(cd "" && pwd -P)` prints `rc=0 x=[/private/tmp]`, so `T=$(cd "$(mktemp -d)" && pwd -P)` yields the caller's directory when `mktemp` fails.
- `test_mission_worktree.sh:12`, `test_mission_slots.sh:12` and `test_mission_fire_env.sh:15` pair that with an EXIT `rm -rf "$T"`; `${T:?}` does not help. On a full disk they would have deleted the caller's checkout.
- `test_mission_base.sh:16` is iteration 155's incident.
- Inventory: 49 of 63 LAUNCHD_SUITES files call `mktemp`, 99 lines, 75 without `||` ([inventory](fleet-mission-evidence/iteration161/mktemp-inventory.txt)).

**Did**:
- Planner: codex `gpt-6.2-sol` in the `plan` slot ([plan](fleet-mission-evidence/iteration161/plan.md)). The design is one shared allocator and about 50 site rows, plus a lint, isolated failure-injection arms and 5 drills.
- The controller replaced the plan's quote-tracking lint parser with a line-based rule and an explicit `# mktemp-guard: not-an-allocation` annotation, and split execution into two runs to fit the 30-min cap.
- Executor run A (`3730b16c3`):
  - Added the guard `mc_test_mktemp_d`/`_f`. It refuses a failed, empty, missing or caller-directory result with a single `FATAL:` line and empty stdout.
  - Migrated the four priority suites and checked `install_coordinator.sh:228`.
  - Added the suite `test_mktemp_guard.sh`. It runs the guard and two real suites under a failing `mktemp` shim inside a sentinel directory, and compares the real checkout's HEAD, local email and `origin/dev` before and after.
- Executor run B (`57d8ebc2f`):
  - Migrated the remaining in-scope suites, plus the four `.agents` mirrors, copied byte-identical by the controller because the sandbox could not write them.
  - Added lint arms LINT-BAD, GOOD, LIST and LIVE over 69 files.
  - Added the changelog fragment.
- Drills (a)–(f) each red their named arm.
- Controller gates outside the sandbox:
  - `make test-launchd-drivers`: base 64 PASS / 0 FAIL; candidate 65 / 0.
  - All 36 suites that print a count print the same count as base.
  - Observations of the slot and the shared clone are unchanged.
  - `bash -n` (61 files) and `shellcheck -S error` clean; `check-changelog` rc 0.
- Judge round 1 (sonnet): **PASS 88**. Strongest objection: the lint accepted any `||` after the helper, so `|| true` survived. The controller fixed it (`2c6f6f871`) and mutation-checked the fix: reverting the rule reds LINT-BAD, and planting `|| true` reds LINT-LIVE ([drill](fleet-mission-evidence/iteration161/controller-lint-drill.txt)).
- Judge round 2: **PASS 92**. The survivor dies and 10 further evasions are caught ([judge](fleet-mission-evidence/iteration161/judge.md)).
- PR #2578, round 1 CI: `lint` red, ours. `make shellcheck-autopush` lints `scripts/hooks/test_pre_push.sh` alone at every severity, and the new `source` line raised SC1091 (info). Fixed with `# shellcheck source=/dev/null` (`f1cab6cc6`). Locally: `shellcheck-autopush` rc 0, its mutation controls rc 0, `test_pre_push` 37/0 as at base. No judge on this comment-only hunk.
- Dev red, not ours: required `checks` fails `make check-planned-status` on `design_docs/planned/v1_1_0/m-finetune-round6-useful-12b.md` ("Superseded 2026-12-01", attended `a177cb6fd`). CI on dev was also red at `ffd1fb033`; its cause there was not read.
  - Finetune docs are outside harness scope, and D-FLEET-50 = A covers first-hand harness defects, not the narrower A-red option, so the fleet did not push the fix.
  - Measured on a scratch slot: `git mv … design_docs/archive/2026-12/` makes `check-planned-status` rc 2 → 0. Five files link to the old path.
  - Sent to Mark (`user` inbox, `inbox_1796164843665_507dbaa8`, [text](fleet-mission-evidence/iteration161/dev-red-handoff.txt)). It blocks #2578, because `checks` is required.

**Ruled out**:
- The plan's quote- and escape-tracking lint parser. Too much code for the defect; the line rule plus the annotation passed the judge's 10 evasions.
- Fixing the dev `checks` red from the fleet. Out of scope; see Did.
- Out-of-scope suites with raw or under-validated `mktemp`, reported only: `tools/attended/test_codex_oauth_profiles.sh:5`, `tools/ci/test_require_checks.sh:9`, `scripts/test_worktree_sweep.sh:6`, `tools/eval/test_motoko_connection_probe.sh:6`.

**Retro lane**: no skill edit (one friction). The friction: the gate list the controller wrote (`shellcheck -S error` plus a "no new finding" multiset diff) was not the required CI job's own command. The executor's batch diff passed the helper as an input, which hid SC1091 from a per-file run, so `lint` went red on the PR. This is false-green (4) of `codex-lane-false-greens.md`: a gate list nobody baselines. Its rule (a), run the list on base, was followed. What it does not say is to include the required CI jobs' own make targets for the files touched. A second instance would justify a skill edit.

**Progress**: goal unmoved (no ticket resolved; D-FLEET-50 had none).
- Clause 1 UNMEASURED; clause 2 no change; clause 3 MET (21 open); clause 4 met by its letter; clause 5 preserved (nothing landed).
- Last 3 landings: 143, 146, 155.
- Harness share: 6/20 over the last 20 log headlines (all 20 tagged).

**Validation**: darwin/arm64, bash 3.2.57, ShellCheck 0.11.0. `mission_decisions.sh --check` rc 0 (50 rows). Closing-keyword scan of the commit messages and the PR body: 0 hits (control fired). PR body secret scan clean.

**Landing**: NOT landed. PR #2578 (`fleet/i161-mktemp-guard`; code head `f1cab6cc6`, with this record stacked on it). The diff has 0 `.go` files.
- PR CI at `f1cab6cc6`: `lint`, `launchd drivers (bash 3.2)`, `docs-gate`, `govulncheck` and `float determinism` success.
- Required `checks` FAILURE, with the same single error as dev (`check-planned-status`, the finetune doc). The job stops there, so its later gates are unmeasured for this PR.
- `test` and the `Build` legs were still running when this record was written.

**Next**: re-measure dev's `checks`. If green, merge #2578 once its required checks are green, then re-run `make test-launchd-drivers` on the merged `origin/dev`. Then design D-FLEET-49's fleet idle-fingerprint arm.

**Routing evidence**: base=`433529cd1d3a6d3176410d87a0228899d4530967`@2026-12-01T21:29:56Z (Gate 1). Gate 3 re-read: no drift.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: the ruling names the fix, so no design doc was warranted; the plan carries the design. Rotation pointer unchanged (`claude:claude-opus-5-5`).
- Planner: resolver `agent-tool opus fail-closed:no-doc`. The role is pinned `codex:gpt-6.2-sol`, so per role-spawn-routing §2(a) it ran on the pin under the codex recipe (probe rc 0): 1 run, 133,841 tok. `import-github` skipped (ticket-queue mission).
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`, 2 runs (119,608 + 275,381 tok).
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`, run as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, in its own `judge` slot. 1 spawn plus 1 `SendMessage` resume (80,209 + 85,619 tok). Judge independence: cross-vendor (sonnet ≠ codex generator ≠ opus controller).
- The controller authored two hunks itself: the lint tightening (judged in round 2) and the SC1091 directive (comment-only, not judged).
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The planner and executor ran on the codex recipe the table names, and the evaluator ran on the Agent tool. The designer was not needed. No role was unspawnable and no fallback was used.
- Driver routing note verbatim: (empty). Cost: metered $0 (codex and Anthropic subscriptions only).

## 162 — 2026-12-02 — D-FLEET-49 = A built: the fleet gets an idle fingerprint (tickets, ledger statuses, directives, inbox, dev's required-check verdicts), so a fire matching the last judged NONE exits before any probe (independent sonnet judge PASS 82 → 86); PR #2580 stacks on #2578 and is blocked by the same inherited dev red; D-FLEET-46 = A ticket `pi:openrouter:uncapped-max-tokens-402` resolved [HARNESS]

**Pick**: D-FLEET-49 = A, Mark's attended ruling of 2026-12-01 (`9f49bbf73`), as iteration 161's **Next** named. The 21 open tickets were identical to 161's set ([diff](fleet-mission-evidence/iteration162/ticket-diff.txt) empty).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration162/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty; `MISSION_OVER_RATION=google`.
- Running skill (`SKILL.md` + 13 resources) matches origin/dev at both the resolved symlink target and the pin.
- Pin = origin/dev = `433529cd1`.
- Open fleet PR #2578 carries iteration 161's record, so it was this fire's Gate-1 input. The build stacks on it because it shares three files with #2578.
- Directives: 0 allowlisted on #2504 (15 comments; no watermark file, so the whole issue was read).
- Self-notices rc 0: 0 crash notices. The same two transcript-scan notices on #2445 as 156–161.
- Dev HEAD `433529cd1`: required `checks` still red on the same `check-planned-status` finetune doc as at 161, and SonarCloud red. V1, the repo's owning mission, is disabled.
- **Ledger correction:** Mark resolved D-FLEET-46 = A, D-FLEET-48 (moot) and D-FLEET-51 (superseded) attended at `166b553de` (2026-12-01 15:54). That was before iteration 161 ran, yet 161's dashboard still listed 46 and 51 as parked. Provenance verdict for all three: `attended`. Only D-FLEET-44 and D-FLEET-45 are OPEN.

**Reality check**: `lib/idle-fingerprint.sh:23` refused `MISSION_NAME=fleet`, and the driver's MISSION IDLE PRE-CHECK and SNAPSHOT both excluded fleet. The only fleet idle exit was `ticket open --count` = 0, which ruling-gated tickets never reach. `required_status_checks` reads `test, lint, build, docs-gate, checks`. The unread `mission-fleet` inbox holds 62 messages against 57 ticket message ids; the 5 others date from Sept–Oct.

**Did**:
- Planner: codex `gpt-6.2-sol` in the `plan` slot, 1 run ([plan](fleet-mission-evidence/iteration162/plan.md)).
- Controller narrowings in the executor directives:
  - Required-check lookup matches by exact context name. The plan's `app_id` binding was dropped.
  - Pending is handled by inheriting the newest completed verdict per required context, over at most 8 first-parent tips.
  - No head input and no nightly-rig input in the fleet hash.
- Executor run A (`243f301cb`, M1): the fleet arm in `lib/idle-fingerprint.sh`. It hashes:
  - the ticket set (signature, slots_lost, last_seen);
  - ledger statuses from the charter on origin/dev;
  - allowlisted directives on the current and `-prev` issue;
  - the unread `mission-fleet` ids;
  - the required-context green/red vector.

  Any failed read prints nothing and exits non-zero. The product arm is unchanged. Drills M1 (a)–(d) each red a named helper arm.
- Executor run B (M2) **hit the 30-min cap** (rc 143, empty final message, no `.snap/M2`, no drills). No mutant was left applied. The controller finished M2 (`7055e0034`):
  - Fixed a test-stub argc bug: the ticket-count call has 6 arguments, not 5.
  - Mirrored `gate-5-retro.md` to `.agents`.
  - Ran drills (e) and (f); each reds its driver arm ([drills](fleet-mission-evidence/iteration162/controller-drills-M2.txt)).
- What M2 changed: the driver runs the shared pre-check and snapshot for fleet after the ticket count. Gate 5's IDLE RECORD covers fleet: record only a NONE pick that the judge sustained.
- Live read-only smoke on the rig: `tickets=21 ledger=50 open=2 directives=0 inbox=62 required=5 red=1`, stable, 3 s, no state written.
- Gates outside the sandbox:
  - `make test-launchd-drivers`: base 65/65; M1 tree 64/65; M2 tree 65/65. The M1 failure was `test_mission_kill_tree` "completed by deadline" under the parallel runner; it passed 2/2 alone and the diff does not touch it.
  - `bash -n`, `shellcheck -S error`, `check-context-docs`, `check-skills`, `check-changelog`, `check-file-sizes`, `shellcheck-autopush`: all rc 0.
- Judge round 1 (sonnet): **PASS 82**. Strongest objection: a fleet record PR left open could strand behind a matching idle fire until the 24 h expiry, and Gate 5 did not say which way to read it. Two mutants survived in the pending lookback because the fixture's older verdict was already red.
- Controller fix (`d245bc3b2`):
  - A green-older-tip busy case; both survivors now red.
  - Gate 5 now says merging an earlier record PR is bookkeeping, and to record only if this fire leaves no fleet PR open. The exception is a PR blocked only on dev's required red.
- Judge round 2: **PASS 86** ([judge](fleet-mission-evidence/iteration162/judge.md)).
- **Second item, bookkeeping under D-FLEET-46 = A (one per fire):**
  - Ticket 1, `quorum:gpt6-1-sol-openai-api-credits-exhausted` (fix `41c628b94`): NOT resolved. Its own tests pass at HEAD. A live 1-seat quorum on `codex:gpt-6.2-sol` still came back **ABSENT (quota)**, because "Codex headroom 0.5pp is below the 2pp start margin". The original API-credit defect is gone, but a present seat could not be shown, so the ruling's re-check condition was not met. Status: PARKED-ON-LANE until codex headroom is ≥ 2pp.
  - Ticket 2, `pi:openrouter:uncapped-max-tokens-402` (fix #2349 → `005641f82`): **RESOLVED**. At HEAD, all four routed `pi:openrouter` rungs carry `maxTokens 32000`, and `TestDriverPiOpenRouterRungsAreHeld` and `TestPreflight_HoldsDFleet35Rungs` pass. Control: deleting kimi-k3's cap reds the first. Stapledon was replied to. The resolution text notes that the 402 still classifies as capacity, by the fix's own decision. Open tickets: 21 → 20.

**Ruled out**:
- The plan's `checks[].app_id` / `.app.slug` binding: adds code for a producer this repo does not have. The judge kept it as a nit.
- Hashing dev's head for fleet: every dev push would wake it.
- Resolving ticket 1 on the strength of its unit tests alone: the ruling asks for the ticket's own repro, and that repro, an absent seat, still reproduces.

**Retro lane**: no skill edit beyond the build's own Gate 5 text.
- Friction 1: executor run B ran out of time. The plan sized each milestone at one 30-min run, and M2 carried driver, tests, two skill files, a changelog and drills. This is the first instance.
- Friction 2: iteration 161 recorded D-FLEET-46/51 as parked after they were resolved. Gate 0 tells you to run provenance on ledger rows changed since the watermark. The fleet has no watermark file, so "since the watermark" names nothing. This is the first instance in this form.
- Friction 3: three codex runs (planner plus two executors) left codex headroom at 0.5pp, below the 2pp start margin. The next fire's codex lanes may refuse.

**Progress**: one D-FLEET-46 ticket resolved; the clause-4 spirit is advanced by the new arm.
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed. It was filed 2026-10-07, so this is not a turnaround win.
- Clause 3 MET (20 open).
- Clause 4 met by its letter, and once #2580 lands an unchanged ruling-gated queue costs no controller session.
- Clause 5 preserved (nothing landed on dev).

**Validation**: darwin/arm64, bash 3.2.57, ShellCheck 0.11.0. `mission_decisions.sh --check` rc 0. Closing-keyword scan of the PR body: 0 hits.

**Landing**: NOT landed. PR #2580 (`fleet/i162-fleet-idle-fp`, code head `d245bc3b2`, record stacked on it) carries #2578. The diff has 0 `.go` files. PR CI at `d245bc3b2`: every check success except the required `checks` FAILURE. Its only `##[error]` is the same `check-planned-status` finetune doc as on dev (job log read with `--allow-escape-sequences`, 179 KB, 57 step groups). Both PRs wait on dev's `checks` going green.

**Decision filed**: D-FLEET-52 (OPEN). May the fleet clear dev's `checks` red, a `git mv` inside `design_docs/**`, when it blocks a fleet PR? A = one-off (recommended), A-general = standing, B = wait (default).

**Next**:
1. Under D-FLEET-52 = A, do the `git mv` fix first. Otherwise, re-measure dev's `checks`. When green, merge #2580, which carries #2578. Then run `make test-launchd-drivers` on the merged origin/dev, and resolve nothing for D-FLEET-49 (it has no ticket).
2. Under D-FLEET-46 = A, re-probe the codex headroom. At ≥ 2pp, re-run the 1-seat quorum and resolve ticket 1 if the seat is present. Otherwise take the next ticket in the class.

**Routing evidence**: base=`433529cd1d3a6d3176410d87a0228899d4530967`@2026-12-02T04:56:01Z (Gate 1); build base `8c2e0e59a` (#2578 tip, stacked). Gate 3 re-read: no drift.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: resolver `recipe claude:claude-opus-5-5 declared:provider-pin`. **Not spawned**: the ruling names the inputs and policy, and the plan carries the design (iteration 161 precedent). Rotation pointer unchanged.
- Planner: resolver `agent-tool opus fail-closed:no-doc`. The role is pinned `codex:gpt-6.2-sol`, so per role-spawn-routing §2(a) it ran on the pin under the codex recipe (probe rc 0): 1 run, 169,127 tok. `import-github` skipped (ticket-queue mission).
- Executor: resolver `recipe codex:gpt-6.2-sol declared:provider-pin`, 2 runs: A 197,741 tok; B (tok: not reported, killed at the 30-min cap, rc 143).
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`, run as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, own `judge` slots (judge-1, judge-2). 1 spawn plus 1 `SendMessage` resume (108,609 + 119,244 tok). Judge independence: cross-vendor (sonnet ≠ codex generator ≠ opus controller).
- Controller-authored hunks: the stub argc fix, the `.agents` mirror, the green-older-tip case and the Gate 5 PR rule. All were judged in round 2.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The planner and executor ran on the codex recipe the table names, and the evaluator ran on the Agent tool. The designer was not needed. No role was unspawnable and no fallback was used. Executor B's cap is a timeout, not a lane failure.
- Driver routing note verbatim: (empty). Cost: metered $0 (codex and Anthropic subscriptions). Quorum probe: 1 codex seat, ABSENT (quota), $0.

## 163 — 2026-12-02 — D-FLEET-46 = A bookkeeping: `quorum:gpt6-1-sol-openai-api-credits-exhausted` resolved; with codex headroom at 4.9pp, live 1-seat quorums seated both OpenAI seats at $0 (independent sonnet judge RESOLVE 88%); #2580/#2578 stay blocked on dev's inherited `checks` red, and D-FLEET-52 is unanswered (default B) [ADMIN]

**Pick**: iteration 162's **Next** item 2, D-FLEET-46 = A bookkeeping (one ticket per fire). Item 1, the D-FLEET-52 `git mv`, has no ruling, so its default B holds.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration163/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty; `MISSION_OVER_RATION=google`.
- Running skill (`SKILL.md` + 13 resources) matches origin/dev at the resolved symlink target. Pin = origin/dev = `6a8e067ce`, drift 0.
- Open fleet PR #2580 (stacked on #2578) carries iteration 162's record, so it was this fire's Gate-1 input, and this record stacks on it.
- 0 allowlisted directives on #2504 (17 comments, whole issue read).
- Self-notices rc 0: 0 crash notices; the same two transcript-scan notices on #2445 as 156–162.
- Ledger: rc 0 with 50 rows on origin/dev. Provenance `attended` for D-FLEET-46/48/49/50/51. D-FLEET-52 is OPEN on the PR branch only.
- Dev HEAD `6a8e067ce`: required `checks` is still red on the same `check-planned-status` finetune doc. The 3 dev CI runs since 162 were all attended finetune pushes, and all are red. SonarCloud is also red (not required).
- Tickets: 20 open. The diff against 162's snapshot is only 162's own resolution.
- No died-mid-flight trace.

**Reality check**:
- Codex window: `used 2.0% / allowed 6.9%`, so headroom is 4.9pp, at or above the 2pp start margin that parked the ticket at 162.
- `41c628b94` (#2347) is an ancestor of origin/dev and of the installed binary `a177cb6fd`.
- `go test ./internal/mission/quorum/ ./cmd/ailang/ -run Codex`: 34 PASS.
- The ticket's own repro (stapledon i44, world): the OpenAI quorum seat was ABSENT (unreachable) because it billed the out-of-credit API org.

**Did**:
- Live 1-seat quorum on `design_docs/fleet-rulings.md` with `--reviewers codex:gpt-6.2-sol`: the seat was present, cost $0, 282k tok in, and returned a real verdict ([artifact](fleet-mission-evidence/iteration163/quorum-1seat-sol.json)). The run's rc 3 is the doc being blocked. That verdict is about the doc, not the seat.
- Judge (sonnet, Agent tool, foreground, read-only): **RESOLVE 88%**, **SUSTAIN 80%** for holding the PRs and for taking one ticket only. Its strongest objection: the default pool's OpenAI seat is `codex:gpt-6.2-astra`, which the probe did not exercise.
- Closed that objection with a second 1-seat probe on `codex:gpt-6.2-astra`: present, $0 ([artifact](fleet-mission-evidence/iteration163/quorum-1seat-astra.json)).
- `ailang mission ticket resolve quorum:gpt6-1-sol-openai-api-credits-exhausted` rc 0: 3 occurrences, replied to stapledon and world. Open tickets: 20 → 19.
  - The [resolution](fleet-mission-evidence/iteration163/resolution.txt) names both seats and states the quota caveat: below the 2pp margin the seat is ABSENT (quota) by design.
- **Slip, corrected:** `--sha` was given a hand-typed `41c628b94c1d`, which is not a commit (the true SHA is `41c628b948fa…`). The CLI stores `--sha` unvalidated and ships it in the reply payload. Corrections naming the full SHA went to `mission-world` (`inbox_1796219015533_98d1af87`) and `mission-stapledon` (`inbox_1796219021871_18067601`, `--force` because no agent serves that inbox).
- Queue rows 21 and 50 are tagged RESOLVED (50 was resolved at 162 but never tagged). STATUS 160 rotated to the archive.

**Ruled out**:
- Doing the D-FLEET-52 `git mv` without a ruling: the default is B, and D-FLEET-50 = A covers first-hand *harness* defects, not a finetune doc's status.
- A second D-FLEET-46 ticket this fire: the ruling says one per fire.
- Chasing the quorum reviewer's objection to `fleet-rulings.md` (World and Stapledon charters do not link the ledger): it was a probe by-product, not a ticket, and the guardrails forbid self-sourcing. It is noted here only.

**Retro lane**:
- Friction 1 is a first-hand harness defect. `ailang mission ticket resolve --sha` accepts any string, while the charter guardrail says `--sha <commit on origin/dev>`, and nothing enforces it. D-FLEET-50 = A admits fixing it with no ticket. The fix is small: `cmd/ailang/mission_ticket.go` resolves `--sha` via `git rev-parse --verify <sha>^{commit}`, asserts ancestry of origin/dev, and stores the full SHA. Not built this fire (one item per iteration).
- Friction 2: the D-FLEET-52 row exists only on a blocked PR branch, so the attended ledger channel (`mission_answer.sh` on dev) cannot answer it. Only the bookkeeping issue can. This is the first instance, and a consequence of records stacking behind a red.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed. It was filed 10-01, so it is not a turnaround win.
- Clause 3 MET (19 open).
- Clause 4 met by its letter.
- Clause 5 preserved (nothing landed on dev).

**Validation**: darwin/arm64. `mission_decisions.sh --check` rc 0 (51 rows on the branch). STATUS arithmetic asserted (491 → 491: +4 new, −4 moved), with archive `ITERATION 160` = 1 and control `159` = 1.

**Landing**: NOT landed. The record commits to `fleet/i162-fleet-idle-fp` (PR #2580), stacked on 162's record. No code changed.

**Next**:
1. Under D-FLEET-52 = A, do the `git mv` first. Otherwise re-measure dev's `checks`, and when it is green, merge #2580 (carrying #2578) and run `make test-launchd-drivers` on the merged origin/dev.
2. D-FLEET-46 = A: the next ticket in the class is the `509146d24` trio (`executor:codex-credential-collision-drops-automatic-planner-handoffs`, `executor:codex-credential-lease-collision-fails-concurrent-dispatch`, `coordinator:job-retry-success-dropped-after-failed-completion`). Re-check each ticket's own repro at HEAD.
3. When a fire has room, use D-FLEET-50 = A for the `ticket resolve --sha` validation (Friction 1).

**Routing evidence**: base=`6a8e067ce4d35e134b489951c50035d295e257ed`@2026-12-02T13:44:02Z (Gate 4); Gate 1 base the same SHA @13:38:25Z.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned. Bookkeeping, no doc.
- Planner: not spawned. Bookkeeping, no code.
- Executor: not spawned. Bookkeeping, no code.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Run as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 54,542 tok.
- Judge independence: sonnet ≠ opus controller. No generator ran.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. The other three roles had no work: nothing to design, plan or build.
- Quorum probes: 2 × 1 codex seat, $0: `gpt-6.2-sol` 282,132 in + 1,720 out; `gpt-6.2-astra` 20,713 in + 324 out. The iteration chain `6c339144` over-posted astra as 283,000 quota tokens (controller estimate; the true total is 21,037).
- Cost: metered $0.

## 164 — 2026-12-02 — LANDED #2580 (carrying #2578): D-FLEET-50's temp-path guard and D-FLEET-49's fleet idle fingerprint are on dev as `6b460bdfd`, after dev's `checks` red cleared (`a66b85410`); rebased because the scope guard refused a dev merge, patch-id identical to the judged diff (independent sonnet judge LAND-WITH-CONDITIONS 82%) [HARNESS]

**Pick**: iteration 163's **Next** item 1. Dev's required `checks` is green again, so merge #2580, which carries #2578, then run `make test-launchd-drivers` on the merged origin/dev. D-FLEET-52, which asked whether the fleet may fix that red itself, has been overtaken: attended `a66b85410` archived the superseded finetune doc. The row stays OPEN for Mark.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration164/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty; `MISSION_OVER_RATION=google`.
- Running skill (`SKILL.md` plus 13 resources) matches origin/dev per file at the resolved symlink target. Pin = origin/dev = `a3572ea43`, drift 0.
- 0 allowlisted directives on #2504 (18 comments, whole issue read).
- Self-notices rc 0: 0 crash notices, and the same two transcript-scan notices on #2445 as 156–163.
- Ledger rc 0 (50 rows on origin/dev).
- Tickets: 19, identical to 163's post-resolution set ([diff](fleet-mission-evidence/iteration164/ticket-diff.txt) empty).
- Open fleet PRs #2578 and #2580 (stacked, carrying the 161–163 records), so #2580's branch was this fire's Gate-1 input.
- Dev `a3572ea43`: required `test`, `lint`, `build`, `docs-gate`, `checks` all green; SonarCloud red (not required).

**Did**:
- Merged origin/dev into the branch: clean. Then the fleet pre-push scope guard **refused** the push, because a merge commit's first-parent diff carries dev's own language-core and finetune files. The guard was not routed around (no `--no-verify`, no server-side update-branch).
- Instead, rebased the 12 PR commits from merge-base `433529cd1` onto `a3572ea43`, with no conflicts. The PR's net diff patch-id is `f2cf7b1f…` both before and after, and the tree `6e336e64e` is identical to the merge tree. Force-pushed with lease (`a7042e306` → `0d9f2816c`).
- Local gates on that tree:
  - `make test-launchd-drivers`: all 65 suites passed.
  - `shellcheck-autopush`, `check-planned-status`, `check-changelog` and `check-file-sizes`: rc 0.
- Done-gate dry-runs of the patched driver (`AILANG_DRIVER_PINNED=0d9f2816c`):
  - triage healthy: `lanes=ok`;
  - triage under a simulated Anthropic drought: designer → codex, evaluator → minimax, DRY RUN ok;
  - fleet under a synthetic empty-state HOME: `19 open ticket signature(s) — proceeding`, DRY RUN ok.
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 71,351 tok): **LAND-WITH-CONDITIONS 82%** ([judge](fleet-mission-evidence/iteration164/judge.md)).
  - It verified the patch-id, and that dev changed 0 of the PR's 108 files since the old base.
  - It **refuted the dry-runs as proof of the fingerprint path**: the pre-check is skipped under `MISSION_DRY_RUN=1`. The real proof is `test_mission_fleet_idle.sh` (match, change, expiry and failure arms), which is one of the 65.
  - Strongest objection: the fleet fingerprint omits dev HEAD and open PRs, so after a judged NONE a new fleet PR can wait up to the 24-h expiry. This is bounded and within D-FLEET-49 = A's named inputs, so it does not hold the merge.
- PR CI at `0d9f2816c`: 23/23 green, CLEAN. `gh pr merge 2580 --squash --match-head-commit` → **`6b460bdfd`**. Its tree equals the tested tree, so the local 65/65 is a reading of origin/dev itself.
- #2578: commented first (comment count 1 → 2), then closed unmerged, naming the squash SHA.
- Merge CI on dev `6b460bdfd`: see **Landing**.

**Ruled out**:
- Merging dev into a fleet PR branch. The scope guard judges the merge commit's first-parent diff and refuses it. Rebase, then force-push with lease.
- GitHub's server-side `update-branch` to get past that refusal: it would land the same commit the guard just refused, i.e. routing around a guardrail.
- Merging #2578 first and #2580 second: it doubles the CI waits for no gain. #2578's commits are a strict subset of #2580's, so it closed with a pointer instead.
- Resolving any ticket for D-FLEET-49 or D-FLEET-50: neither has a ticket (both were attended rulings).

**Retro lane**:
- Friction 1 (first-hand): the fleet's PR-update move is "rebase, never merge dev", because the scope guard sees a merge commit's first-parent diff. Nothing in Gate 3b says so, and a merge is the natural first try. First instance, so recorded and not yet a skill edit.
- Friction 2 (judge-found): the charter's done-gate says "dry-run healthy and degraded", but `MISSION_DRY_RUN=1` skips every pre-check that runs before the probes (the idle fingerprints). For a pre-check change, the dry-run proves only wiring, and the done-gate should name the suite that drives the pre-check instead. First instance; recorded.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed (both rulings were ticketless).
- Clause 3 MET (19 open).
- Clause 4: **advanced**. The fleet now takes the idle pre-check, so a fire matching the last judged NONE exits before any probe or spawn, once a NONE is judged and recorded.
- Clause 5: preserved. The done-gate ran: surface edited, reach is the push to origin/dev, dry-runs plus the pre-check suite, `make test-launchd-drivers` 65/65, nothing reloaded mid-iteration.

**Validation**: darwin/arm64, bash 3.2.57. `mission_decisions.sh --check` rc 0 on the record branch. STATUS rotation asserted (see the record commit). Closing-keyword scan of #2580's body: 0 hits, and the control fired.

**Landing**: LANDED. Merge `6b460bdfd07ac30fbdb0ed64300d8b6f6bb2e7c3` on dev (#2580, carrying #2578). Push CI on the merge has the required `build`, `checks`, `lint` and `test` all success, and no check red at 20:45Z. (`docs-gate` does not run on a dev push. Non-required Build and Sonar runs were still pending at read time.)

**Next**:
1. The first live fleet fire on `6b460bdfd` must check its driver log for a `cannot read idle fingerprint` line (judge condition 3; a protection-API read failure makes the arm fail open and save nothing). The first NONE fire must confirm that the idle record is written only after a sustained NONE (condition 4).
2. D-FLEET-46 = A: the next ticket in the class is the `509146d24` trio (`executor:codex-credential-collision-drops-automatic-planner-handoffs`, `executor:codex-credential-lease-collision-fails-concurrent-dispatch`, `coordinator:job-retry-success-dropped-after-failed-completion`). Re-check each ticket's own repro at HEAD.
3. Under D-FLEET-50 = A, when a fire has room: validate `ticket resolve --sha` (163's Friction 1).

**Routing evidence**: base=`a3572ea434937d38b5c509ef126fdc0330970260`@2026-12-02T19:50:02Z (Gate 1). Landing base is the same SHA (the rebase target).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned. No doc; the code was designed and built at 161 and 162.
- Planner: not spawned. No new plan.
- Executor: not spawned. The landing (rebase, push, merge) is controller bookkeeping on judged code.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 71,351 tok.
- Judge independence: sonnet ≠ opus controller; the generators (161, 162) were codex and opus.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work: nothing to design, plan or build.
- Cost: metered $0.

## 165 — 2026-12-03 — D-FLEET-46 = A re-check: none of the `509146d24` trio is resolvable, because the 11-16 codex-lane fix is inert in prod: the cloud completion path never writes `completed_at`, so a failed task never holds the lane, and T1's exact repro recurred on 2026-11-28 under `v0.64.1` (independent sonnet judge AGREE 90%) [HARNESS]

**Pick**: iteration 164's **Next**. Item 1: confirm this fire's idle fingerprint read. Item 2: under D-FLEET-46 = A, re-check the `509146d24` trio against each ticket's own repro at HEAD before resolving one.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration165/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty; `MISSION_OVER_RATION=google`.
- Running skill (`SKILL.md` plus 13 resources) matches origin/dev per file at the resolved symlink target. Pin = origin/dev = `6b460bdfd`, drift 0.
- 0 allowlisted directives on #2504 (20 comments) or #2445 (30 comments); whole-issue reads, as no watermark files exist.
- Self-notices rc 0: 0 crash notices, and the same two transcript-scan notices on #2445 as 156–164.
- Tickets: 19, the same set as 164.
- Open fleet PR #2630 (`fleet/i164-record`, CLEAN) carries the 164 record, so its branch was this fire's Gate-1 input and this record stacks on it.
- Dev `6b460bdfd`: `CI` and `Build and Release` success; 18 check runs, none red.

**Did**:
- Item 1: this fire's driver log reads `fleet: idle snapshot taken … required=5 red=0`, so the protection-API read succeeded (judge condition 3 from 164). The one `cannot read idle fingerprint` grep hit is the log quoting 164's own instruction, not a driver line. Condition 4 (the first NONE fire) is still unobserved.
- Item 2: `509146d24` is an ancestor of origin/dev and of `v0.64.1`; its lane tests pass at HEAD. Prod logs, however, show T1's exact repro on 2026-11-28 under coordinator revision `ailang-coordinator-00273-m4w` (image tag `v0.64.1`):
  - task-a2ab3af9 (sprint-executor, codex) went `failed` at 14:38:27Z and its Cloud Run retry was running by 14:39;
  - the automatic `handoff:sprint-planner` task-0a62d908 was dispatched at 14:41:02Z with no lane-hold line;
  - both of its attempts died `credential already owned`, and its second completion was skipped as `already in terminal state "failed"` (T3's shape).
- Root cause: `credentialLaneHolder` skips a failed task with `CompletedAt == nil`, and the cloud completion path finalizes via `CompareAndSetTaskStatus`, which writes only `status` in both stores. The fix's test seeds the failed task with `MarkTaskFailed`, which does write `completed_at`, so the test passes on a path prod never takes. Prod data: 40 of the 60 newest failed tasks lack `completed_at`, including all 13 created after 2026-11-04T18:01Z (control: 17 of 20 completed tasks carry it).
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 67,383 tok): **AGREE 90%** ([judge](fleet-mission-evidence/iteration165/judge.md)). It confirmed all six claims, and reproduced the root cause by mutation in a deleted temp test: a task failed through the CAS has `completed_at=<nil>` and holds nothing.
- No ticket resolved. The fix (`internal/coordinator/**`, `internal/storage/**`) is outside the fleet allowlist, so it is routed to V1 under D-FLEET-39 A ("an attended or V1 session") with the evidence.

**Ruled out**:
- Resolving T1 on the strength of the merged fix and its green tests: the fix has never fired in prod, and the repro recurred after release.
- Resolving T2 on the in-tick `claimedLanes` map: it serialises only within one dispatch tick, and T2's retryable-contention ask is unbuilt.
- Resolving T3: the terminal-status skip in `pubsub_completion_handler.go` is unchanged at HEAD.
- The 50-row failed-task scan as the cause: both 11-28 tasks are near the top of it.
- A fallback timestamp in `credentialLaneHolder` when `completed_at` is nil: a silent guessed value (CLAUDE.md principle 2). The CAS should write the field.

**Retro lane**:
- Friction 1 (first-hand): D-FLEET-46 = A's "re-check at HEAD that the merged fix covers the repro" reads as a code check, and the code check passes: the fix is merged and its tests are green. Only prod logs showed the fix inert. For a cloud-plane ticket the re-check must include a prod read since the release. First instance; recorded, not yet a skill edit.
- Friction 2 (first-hand): the seam pattern again. The fix tested the lane against a store helper (`MarkTaskFailed`) that the prod completion path does not call. Recorded for the routing note to V1.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed. The trio stays open, and correctly: T1 recurred.
- Clause 3 MET (19 open).
- Clause 4: the fleet idle pre-check read succeeded on this live fire; a NONE fire is still unobserved.
- Clause 5: preserved (nothing landed except this record).

**Validation**: darwin/arm64. `mission_decisions.sh --check` on the record branch (see the record commit). STATUS rotation asserted.

**Landing**: record-only, on PR #2630's branch with the 164 record.

**Next**:
1. Check the V1 reply on the codex-lane routing. When a fix that writes `completed_at` on the CAS path lands and is released, re-check T1 and T2 against prod logs after the release, not only at HEAD.
2. D-FLEET-46 = A, next ticket in the class: the `ad2148b23` pair (`executor:3h-timeout-from-queue-and-unsliced-sprints`, `executor:timeout-loses-work-and-may-never-start`). Re-check each repro at HEAD **and** in prod since the release.
3. Watch for the first fleet NONE fire (164 judge condition 4).

**Routing evidence**: base=`6b460bdfd07ac30fbdb0ed64300d8b6f6bb2e7c3`@2026-12-03T02:48:23Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned. Nothing to design.
- Planner: not spawned. Nothing to plan.
- Executor: not spawned. Nothing to build in fleet scope.
- Evaluator: resolver `agent-tool sonnet`. Ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 67,383 tok.
- Judge independence: sonnet ≠ opus controller.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work.
- Cost: metered $0.

## 166 — 2026-12-03 — D-FLEET-46 = A: RESOLVED the `ad2148b23` pair (`executor:3h-timeout-from-queue-and-unsliced-sprints`, `executor:timeout-loses-work-and-may-never-start`): the shutdown-strand fix fired in prod twice after its release and both tasks recovered, with 0 stale-detector timeouts in the 30-day log window (independent sonnet judge RESOLVE-BOTH 80%) [ADMIN]

**Pick**: iteration 165's **Next**. Item 1: V1's reply on the codex-lane routing. Item 2: under D-FLEET-46 = A, the `ad2148b23` pair, re-checked at HEAD **and** in prod since the release (165's friction 1).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration166/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty; `MISSION_OVER_RATION=google`.
- Running skill (`SKILL.md` plus 13 resources, at both the resolved symlink target and the pin) matches origin/dev per file. Pin = origin/dev = `04fa116fc`, drift 0.
- 0 allowlisted directives on #2504 (21 comments). Self-notices rc 0: 0 crash notices; the same two transcript-scan notices on #2445 as 156–165.
- No open fleet PR: #2630 (the 164 and 165 records) merged as `5e4079f66`, so origin/dev was this fire's Gate-1 input.
- Dev `04fa116fc`: `CI`, `Build and Release` and Docs deploy success; 24 check runs, none red.
- Tickets: 19 at the start, the same set as 165.

**Did**:
- Item 1: no reply. The `mission-v1` message from 165 (`inbox_1796266719701_28bca885`) is still unread, and V1's kill switch is set, so V1 will not pick it up. Under D-FLEET-39 A only an attended session can now take the fix.
- Item 2, at HEAD: `ad2148b23` is an ancestor of origin/dev, `v0.60.6` and `v0.64.1`. `TestTaskClaimedDuringShutdownIsRequeued` and `TestTransientDispatchErrorRequeuesAfterShutdown` pass. The other fixes D-FLEET-40 cites are on origin/dev: `dbe4b26a3`, `face88a3f` and `3f9a0c092`.
- Item 2, in prod since the release (Cloud Logging, project `ailang-multivac`; the `_Default` bucket keeps 30 days, so the window opens about 11-03):
  - Two shutdown strands of exactly D-FLEET-40's shape. On 2026-11-21, task-207a73de's dispatch failed with `context canceled` 0.7 ms after `Received signal: terminated` on revision `00262-tzn`. It was re-dispatched 22 min later and completed (PR #2443 merged). On 2026-11-30, task-a12e45ac failed the same way on `00273-m4w`, was re-dispatched 48 min later and finished `no_changes`. Before the fix this shape was failed at 3 h by the stale detector (task-d82dc6c8 10-01, task-18a82186 10-16).
  - Prod ran the fixed code: both revisions log `daemon_tasks_exec.go:445`, the line of that Printf in `ad2148b23`, `v0.60.6` and `v0.64.1` (it is 443 in `ad2148b23^`).
  - 0 `stale task detector: marking task` lines, 0 `Failed to publish task` and 0 `was claimed but not dispatched` since 11-03. Controls: the detector's started/stopped lines are present, and the same non-heartbeat filter returns two in-window `query error` events (11-05, 11-25).
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 54,019 tok): **RESOLVE-BOTH 80%** ([judge](fleet-mission-evidence/iteration166/judge.md)). It confirmed C1–C5 and found no third strand and no other stale-detector wording. Its strongest objection is the volume: two strands in about two weeks of fixed code. D-FLEET-40 makes the remaining timeout shapes non-goals until one is measured. Its conditions are carried in the resolution text.
- Resolved both tickets with `--sha ad2148b2339567e3937df6970869829689478a3e`; both replied to `attended`. Open tickets 19 → 17. Queue row 56 tagged.

**Ruled out**:
- Resolving on the merged fix and green tests alone (165's lesson): the prod read was made, and it is positive, not just an absence.
- The 22–48 min wait before re-dispatch as a new instance of the ticket's harm: it is well under 3 h and both tasks finished. It is recorded in the resolution as an observed residual, not a defect.
- Claiming the SIGBUS half: the original six timeouts were SIGBUS. That stays on D-FLEET-23 and the open `crash:sprint-executor:sigbus-ram-tmp-full-make-test`. The 0 `Container terminated on signal` count in job logs since 11-03 has no in-window positive control and is not used.

**Retro lane**:
- Friction 1 (first-hand, the second instance after 165): for a cloud-plane ticket, the D-FLEET-46 re-check was settled by the prod read, not by the code read. Here the prod read confirmed the fix; at 165 it refuted one. Two instances, so it now qualifies for a skill edit, but the rule is fleet-charter specific (D-FLEET-46's wording), so it belongs in the charter row, not the shared skill. Not edited this fire: the charter's D-FLEET-46 row is Mark's ruling text, and the loop does not rewrite rulings.
- Friction 2: the shell has no `timeout`/`gtimeout`, so the first two bounded `gcloud` calls failed rc 127 before running. `gcloud logging read` bounds itself with `--limit`. Recorded.
- Friction 3: the judge searched `SIGTERM` and missed the `Received signal: terminated` wording. The evidence file carried the lines. A claim's grep string belongs in the judge brief.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: two tickets closed, filed 10-12, so about 52 days. Not a turnaround win; it reduces the backlog.
- Clause 3 MET (17 open).
- Clause 4: this fire's idle snapshot (`b4d38434…`) is byte-identical to 165's; a NONE fire is still unobserved. The ticket set changed, so the next fire's snapshot will differ.
- Clause 5: preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. `mission_decisions.sh --check` and `go test ./internal/mission/ -run Canonical` on the record branch (see the record commit). STATUS rotation asserted.

**Landing**: record-only, PR from `fleet/i166-record`.

**Next**:
1. The codex-lane fix (165) needs an attended session: V1 is disabled. Watch for one landing, then re-check T1/T2 against prod logs after its release.
2. D-FLEET-46 = A, next ticket in the class: row 68 `quorum:claude-p-ration-usage-429` (`0222baeb9`). Re-check at HEAD and in its own surface since the release. Row 78 (`disk-full:rig-data-volume`) waits on its sprint closing.
3. Watch for the first fleet NONE fire (164 judge condition 4).

**Routing evidence**: base=`04fa116fca722367212cdc33f12c822e40bcc588`@2026-12-03T09:27:50Z (Gate 1).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned. Nothing to design.
- Planner: not spawned. Nothing to plan.
- Executor: not spawned. Nothing to build in fleet scope.
- Evaluator: resolver `agent-tool sonnet`. Ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 54,019 tok.
- Judge independence: sonnet ≠ opus controller.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work: a D-FLEET-46 resolution is bookkeeping.
- Cost: metered $0.

## 167 — 2026-12-03 — D-FLEET-46 = A: RESOLVED `quorum:claude-p-ration-usage-429` (`0222baeb9`): after the fix, 12 of 12 `@claude-p` quorum seats ran, 6 of them stapledon's, with the usage reading still `unknown`; before it, 11 of 11 were refused (independent sonnet judge RESOLVE 86%); dev `lint` red from attended `9574a1f00` handed to Mark [ADMIN]

**Pick**: iteration 166's **Next**. Item 1, the codex-lane fix, has no taker: V1 is still disabled. Item 2: queue row 68 under D-FLEET-46 = A, re-checked at HEAD and in its own surface (the quorum artifacts) since the merge. Item 3, a NONE fire, could not be observed: the snapshot changed.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration167/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN; routing note empty; `MISSION_OVER_RATION=openrouter google`.
- Running skill (`SKILL.md` plus 13 resources) matches origin/dev per file, at the resolved symlink target and in the pin. The pin `0baeaf336` is 2 commits behind origin/dev `7d3dd7a9f`, and neither commit touches the skill.
- 0 allowlisted directives on #2504 (22 comments). Self-notices: 0 crash notices; the same two transcript-scan notices on #2445 as 156–166.
- No open fleet PR.
- Dev `7d3dd7a9f`: `Build and Release` and Docs deploy success. **`CI` is red on the required `lint` job**, on 10 consecutive dev runs since attended `9574a1f00` (09:56Z); the last green is `edf6d893e`. The only error is `internal/eval_harness/runner_empty_code_test.go:6:31: SA1012` (a nil Context). This is outside fleet scope, and V1 (the owner) is disabled, so it went to Mark (`user` inbox `inbox_1796305441626_98773a2c`, [text](fleet-mission-evidence/iteration167/dev-red-handoff.txt)).
- Tickets: 17 at the start, the same set as after 166.

**Did**:
- At HEAD: `0222baeb9` is an ancestor of origin/dev and in `v0.60.6`..`v0.64.1`. `anthropicSeatRefused` is unchanged (`a.Blocked() && a.State != "unknown"`). `TestAnthropicSeatRefused_UnreadableIsNotExhausted` passes.
- The precondition is still live: `ailang mission quota --bucket anthropic` prints `unknown [ENFORCED] — … HTTP 429; CLI fallback also failed`. So the seat runs on exactly the reading the ticket was about.
- Quorum artifacts, split by file mtime at the merge:
  - Before: 125 files, 11 `@claude-p` seats. All 11 were absent `quota` with `Anthropic bucket blocked by the mission ration`, and 0 were present.
  - After: 40 files, 12 seats. All 12 were present with a verdict and tokens, and 0 were absent.
  - The 12 post-merge seats: 6 in `stapledons-godot`, the ticket's own repo, and 6 in `world`. 6 ran `claude-sonnet-5`, then 6 ran `claude-fable-5-2` after the 11-25 pool change.
  - Controls: the ticket's own artifact carries the error verbatim. Other models still show as absent after the merge (7 quota, 2 unreachable, 1 invalid, 1 not-allowlisted).
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 50,680 tok): **RESOLVE 86%** ([judge](fleet-mission-evidence/iteration167/judge.md)). It split on `iso_ts` and counted 15 before / 12 after.
  - Its strongest objection: the unit test covers the helper, not the `quorumSeatRunner` call site. The live artifacts are the backstop.
  - It wrote that no post-merge seat was stapledon's. Re-measured by directory, 6 are, so the record uses the re-measured count.
- Resolved with `--sha 0222baeb94bd8951c55bb14ce34033195de08258`, and the reply went to stapledon. The call-site test gap and the `design-review --reviewer …@claude-p` unknown-model side note are recorded in the resolution as residuals. Open tickets 17 → 16. Queue row 68 tagged.

**Ruled out**:
- Resolving on the merged fix and green test alone (165's lesson): the artifact read was made, and it is positive (12 seats ran), not just an absence of errors.
- Attributing post-fix presence to a quota that became readable: the reading is still `unknown` today.
- The 7 post-merge `mission ration` strings as a recurrence: all 7 are codex seats.
- Fixing the dev red in fleet: `internal/eval_harness` is outside the write scope.

**Retro lane**:
- Friction 1: the judge under-stated a finding (stapledon coverage). That is already covered by Gate 2's rule that a judge's finding can be under-stated as easily as over-stated. No edit.
- Friction 2: a `find` whose roots were `~/.ailang/state/...` paths, after `cd /tmp`, was refused by the home-sweep hook as "rooted at //". The same `find` with absolute `$Q=/Users/…/.ailang/state` roots ran. One instance; recorded only.
- Friction 3: 166 friction 1 (a prod or surface read settles a D-FLEET-46 re-check) held again here, for the third instance. It is still charter-specific ruling text, so not edited by the loop.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed. It was filed 10-21, about 43 days ago, so it reduces the backlog but is not a turnaround win.
- Clause 3 MET (16 open).
- Clause 4: a NONE fire is still unobserved (this fire's snapshot differs: `red=1`, tickets 17).
- Clause 5: preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical` and the STATUS rotation assertions.

**Landing**: record-only, PR from `fleet/i167-record`. It is blocked by dev's required `lint` red until an attended fix lands.

**Next**:
1. Merge the i167 record PR once dev's `lint` is green (attended fix for `9574a1f00`).
2. The codex-lane fix (165) still needs an attended session; then re-check T1/T2 in prod.
3. D-FLEET-46 = A row 78 (`disk-full:rig-data-volume`): check whether M-MISSION-WORKTREE-SLOTS has closed.
4. Watch for the first fleet NONE fire (164 judge condition 4).

**Routing evidence**: base=`7d3dd7a9f35b70ab1d94fa01a8687b4f7fd3073b`@2026-12-03T13:43:06Z (Gate 4; the Gate 1 base was the same SHA at 13:38:52Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol`). Nothing to build in fleet scope.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. It ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 50,680 tok.
- Judge independence: sonnet ≠ opus controller.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because a D-FLEET-46 resolution is bookkeeping.
- Cost: metered $0.

## 168 — 2026-12-03 — D-FLEET-46 = A: RESOLVED `ci:verify-gap-map-workflow-wiring` (`cb6bb75be`): the attended fix is the ticket's own option 2, a one-target documented exemption; the test passes at HEAD, an overlay mutant reproduces the ticket's exact failure, and there were 0 recurrences in dev CI 11-25..12-03; dev's new required `checks` red (planned-status, attended `21c8d5d83`) handed to Mark (independent sonnet judge RESOLVE 90%) [ADMIN]

**Pick**: queue row 71, the first of rows 71–73. Those rows were parked at iteration 137 on the D-FLEET-46 question, with attended fix `cb6bb75be`, and D-FLEET-46 = A (12-01) resolves this class one per fire. On iteration 167's **Next**: item 1 (merge #2632) is blocked because dev is red. Item 2 (codex-lane fix) has no attended taker. Item 3 (row 78) was re-measured and is not resolvable: `sprint_M-MISSION-WORKTREE-SLOTS.json` is still `in_progress`, with M4 `passes=null` and last written 11-30. Item 4 (NONE fire) is unobservable because the snapshot changed.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration168/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Routing note: the codex `gpt-6.2-sol` planner and executor are over the daily ration (rc=75), so they were handed to opus and haiku. `MISSION_OVER_RATION=codex openrouter google`.
- The running skill (`SKILL.md` plus 13 resources) matches origin/dev per file at the resolved symlink target. The pin is origin/dev `57b5ad65c` (drift 0).
- 0 allowlisted directives on #2504 (23 comments). Self-notices: 0 crash notices, and the same two transcript-scan notices on #2445 as 156–167.
- Open fleet PR #2632 (`fleet/i167-record`) carries iteration 167, so it was this iteration's Gate-1 input. This record stacks on it.
- Dev `57b5ad65c`: `Build and Release` and Docs deploy success. `CI` is red on two required jobs.
  - `lint`: SA1012 at `internal/eval_harness/runner_empty_code_test.go:6:31`, red on 12 runs since attended `9574a1f00`. Already with Mark.
  - **New:** `checks`: `make check-planned-status` finds `design_docs/planned/v1_0_0/m-let-chain-equation-body.md` marked Implemented while still in `planned/`, from attended `21c8d5d83` (13:32Z). It is a different doc from D-FLEET-52's original case, and D-FLEET-52 is still OPEN with default B, so the fleet held. Sent to Mark: `user` `inbox_1796328250704_00593ad3`, [text](fleet-mission-evidence/iteration168/dev-red-handoff.txt).
- Tickets: 16 at the start. Idle snapshot `tickets=16 … required=5 red=2`.

**Did**:
- At HEAD:
  - `cb6bb75be` is an ancestor of origin/dev, in v0.61.1+. For this ticket it adds one entry to `notWiredIntoCIVerify` (`internal/cihygiene/gate_wiring_test.go:45`): `verify-gap-map`, with the reason "developer-local verification sweep across eight sibling downstream repositories (not checked out in CI)".
  - That is the ticket's option 2, and the guard is intact for every other target, as the ticket asked.
  - `go test -run TestVerifyTargetsAreWiredIntoAWorkflow` passes.
  - A `go test -overlay` mutant without the entry (tree untouched) fails rc=1 with `not wired into any workflow: verify-gap-map`, the ticket's exact failure.
- Dev CI, 11-25..11-30:
  - 144 runs. All 37 failed `test` jobs were read in full.
  - `cihygiene` is `ok` in 36. The 37th (11-26, `cc58e9a8a`) failed on a different test, `TestGoTestTimeoutIsDerived`.
  - 0 hits for the ticket's test.
  - Each log's single `verify-gap-map` hit was the `tools/verify-gap-map` package passing, which serves as the positive control.
  - One run's job list returned HTTP 502 and was not read.
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 53,607 tok): **RESOLVE 90%** ([judge](fleet-mission-evidence/iteration168/judge.md)).
  - It made its own overlay mutation and sampled 100 runs from 11-30: 0 `test` failures.
  - Its strongest objection: no owner ruling chose the exemption over wiring the target into a workflow.
- Resolved with `--sha cb6bb75be34953151b29c1cac9d2caa0f63318f7`. The reply went to triage, and the residuals are in the resolution text. Open tickets 16 → 15. Queue row 71 tagged.

**Ruled out**:
- Resolving rows 72 and 73 in the same fire: D-FLEET-46 A says one per fire, even though they share `cb6bb75be`.
- Resolving row 78: its sprint is still `in_progress`.
- Reading 37/37 `verify-gap-map` grep hits as recurrences: each one is the `tools/verify-gap-map` package's own `ok` line.
- Clearing the new `checks` red under D-FLEET-52: that row is still OPEN, and its default is B.

**Retro lane**:
- Friction 1: the judge brief asked for "runs after 11-25" with `--limit 100`. That limit covered only 11-30 onward. The controller closed the gap with a `--created` range. Brief wording, one instance, recorded only.
- Friction 2: the ticket's subject name is also a package name, so a grep for the subject hit every log. Rule 3d (read the hit) caught it. Already covered; no edit.
- Friction 3: rows 71–73 have met the D-FLEET-46 predicate since iteration 139, yet no **Next** from 163 to 167 named them. The D-FLEET-46 ledger row lists only the first nine tickets. This **Next** names them. Charter-specific, recorded only.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed. It was filed 11-24, 9 days ago, so it is not a turnaround win.
- Clause 3 MET (15 open).
- Clause 4: a NONE fire is still unobserved.
- Clause 5: preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, and the STATUS rotation assertions.

**Landing**: record-only. It is stacked on `fleet/i167-record` (#2632), which dev's required `lint` and `checks` reds block until attended fixes land.

**Next**:
1. Merge #2632 (167 and 168 records) once dev's `lint` and `checks` are green.
2. D-FLEET-46 = A rows 72 (`ci:agy-pin-test-home-isolation`) and 73 (`ci:modelreg-qwen-slug-pricing-mismatch`), one per fire, same `cb6bb75be`.
3. Row 78 once M-MISSION-WORKTREE-SLOTS closes. The codex-lane fix (165) is still attended-only.
4. Watch for the first fleet NONE fire.

**Routing evidence**: base=`86379b35f14b392018d3ce452a3a025b33f1f40b`@2026-12-03T20:05:53Z (Gate 4). The Gate 1 base was `57b5ad65cbac3b3855d5bee9af11ebaf72d8dc96`@2026-12-03T19:53:11Z. Dev moved by one data-only commit, `86379b35f` (`docs/static/benchmarks/latest.json`), which touches neither red; its CI was in progress at Gate 4.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5`). Nothing to design.
- Planner: not spawned (resolver `opus fail-closed:env-pin`; the driver handed codex to opus over the ration). Nothing to plan.
- Executor: not spawned (resolver `recipe claude:claude-haiku-5-5`; codex over the ration). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. It ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 53,607 tok.
- Judge independence: sonnet ≠ opus controller.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because a D-FLEET-46 resolution is bookkeeping.
- Cost: metered $0.

## 169 — 2026-12-04 — D-FLEET-46 = A: RESOLVED `ci:agy-pin-test-home-isolation` (`cb6bb75be`): the attended fix swaps the hand-rolled HOME for `testutil.SetHomeDir`; the gate passes at HEAD, a scratch-copy mutant reproduces the ticket's exact failure, and 0 recurrences in every failed dev `checks` log 11-25..12-03; dev's `lint` and `checks` reds unchanged and still with Mark (independent sonnet judge RESOLVE 90%) [ADMIN]

**Pick**: queue row 72, as iteration 168's **Next** item 2 named. It was parked at iteration 137 on the D-FLEET-46 question, with attended fix `cb6bb75be`, and D-FLEET-46 = A (12-01) resolves this class one per fire. The rest of 168's **Next**: item 1 (merge #2632) is blocked because dev is still red. Item 3 (row 78) was re-measured and is not resolvable: `sprint_M-MISSION-WORKTREE-SLOTS.json` is still `in_progress`, last written 11-30 10:10. The codex-lane fix (165) still has no attended taker. Item 4 (NONE fire) is unobservable because the snapshot changed (tickets 16 → 15).

**Preflight / observe** ([gates](fleet-mission-evidence/iteration169/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Routing as configured: no routing note this fire. `MISSION_OVER_RATION=google`.
- The running skill (`SKILL.md` plus 13 resources) matches origin/dev per file, at both the resolved symlink target and the pin's CWD copy. The pin is origin/dev `b4b924f81` (drift 0).
- 0 allowlisted directives on #2504 (24 comments). Self-notices: 0 crash notices, and the same two transcript-scan notices on #2445 as 156–168.
- Open fleet PR #2632 (`fleet/i167-record`, head `34f72ded6`) carries iterations 167 and 168, so it was this iteration's Gate-1 input. This record stacks on it.
- Dev `b4b924f81`: `Build and Release` and Docs deploy success. `CI` is red on the same two required jobs as at 168, both attended and both already with Mark:
  - `lint`: SA1012 at `internal/eval_harness/runner_empty_code_test.go:6:31` (`9574a1f00`).
  - `checks`: `make check-planned-status` on the rc.5 let-chain doc still in `planned/` (`21c8d5d83`). D-FLEET-52 is still OPEN with default B, so the fleet held.
- Tickets: 15 at the start. Idle snapshot `tickets=15 … required=5 red=2`.

**Did**:
- At HEAD:
  - `cb6bb75be` is an ancestor of origin/dev, in v0.61.1+. In `internal/executor/agy/pin_test.go` it replaces `t.Setenv("HOME", home)` with `testutil.SetHomeDir(t, home)` and adds `//go:build !windows` (also on three sibling agy test files).
  - `scripts/check_home_isolation.sh` passes (2596 test files scanned, rc=0).
  - A scratch-copy mutant (`HOME_ISOLATION_ROOT` on a copy of `internal/executor/agy/`, tree untouched) with the line reverted fails rc=1 with `hand-rolled HOME override … internal/executor/agy/pin_test.go:39`, the ticket's exact message (36 then, 39 now). The unmutated copy passes as the control.
  - `TestDefaultAgyPath_PrefersPinnedInstall` passes.
- Dev CI, 11-25..12-03:
  - 222 `CI` runs, 79 failed. Every failed run's `checks` log was read (29 jobs, ANSI-stripped, 130–181 KB each).
  - 0 hits for `hand-rolled HOME` or `agy/pin_test.go`.
  - Positive control: the gate's output lines are present in 28 of 29. The 29th (11-25 20:26Z) stopped earlier at `check-boundaries`, so the gate never ran there and it is not counted as clean.
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 50,435 tok): **RESOLVE 90%** ([judge](fleet-mission-evidence/iteration169/judge.md)).
  - It built its own mutant and read 40 `checks` logs from 11-30..12-03: 0 hits, and the gate's OK line in all 40.
  - Its strongest objection: the same commit's `!windows` tag means the agy tests no longer run on Windows, so the Windows failure was suppressed as well as fixed. The ticket's repro is the isolation-guard finding, which holds.
  - Its claim that the gate scans regardless of build tags was re-checked before use: the gate enumerates with `find` (`scripts/check_home_isolation.sh:53`).
- Resolved with `--sha cb6bb75be34953151b29c1cac9d2caa0f63318f7`. The reply went to triage, and the residuals (Windows gap, the guard's documented uncovered classes) are in the resolution text. Open tickets 15 → 14. Queue row 72 tagged.

**Ruled out**:
- Resolving row 73 in the same fire: D-FLEET-46 A says one per fire, even though it shares `cb6bb75be`.
- Resolving row 78: its sprint is still `in_progress`.
- Counting the 11-25 `checks` log that stopped at `check-boundaries` as clean: the gate never ran in it.
- Clearing the `checks` red under D-FLEET-52: that row is still OPEN, and its default is B.

**Retro lane**:
- Friction 1: the judge's CI enumeration (`--created ">=2026-11-25T07:15Z"` at a 100-run limit) returned only 11-30 onward, so the limit, not the date, set its window. This is instance 2 of iteration 168's friction 1. The controller's own enumeration covered the gap (222 runs, `--limit 400`). Process-fix candidate for the fleet's judge brief: state the date range, and require the judge to print the earliest `createdAt` it got back. Two instances, both in this charter's D-FLEET-46 briefs, so it is recorded and not yet a skill edit.
- Friction 2: the planner resolver answered `agent-tool opus fail-closed:no-doc` while the role is pinned `codex:gpt-6.2-sol`. That is `role-spawn-routing.md` §2's known disagreement. No spawn was needed, so there was no denial. Already covered; no edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed. It was filed 11-24, 10 days ago, so it is not a turnaround win.
- Clause 3 MET (14 open).
- Clause 4: a NONE fire is still unobserved.
- Clause 5: preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, and the STATUS rotation assertions.

**Landing**: record-only. It is stacked on `fleet/i168-record`'s head on `fleet/i167-record` (#2632), which dev's required `lint` and `checks` reds block until attended fixes land.

**Next**:
1. Merge #2632 (the 167–169 records) once dev's `lint` and `checks` are green.
2. D-FLEET-46 = A row 73 (`ci:modelreg-qwen-slug-pricing-mismatch`), same `cb6bb75be`.
3. Row 78 once M-MISSION-WORKTREE-SLOTS closes. The codex-lane fix (165) is still attended-only.
4. Watch for the first fleet NONE fire.

**Routing evidence**: base=`b4b924f8176336875ca2087d78275b429d4294e7`@2026-12-04T02:19:12Z (Gate 4). The Gate 1 base was the same SHA at 02:09:59Z; dev did not move.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5 declared:provider-pin`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`; pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol declared:provider-pin`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. It ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 50,435 tok.
- Judge independence: sonnet ≠ opus controller. The brief gave the question and the ticket's evidence, not the controller's method or results.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because a D-FLEET-46 resolution is bookkeeping.
- Cost: metered $0.

## 170 — 2026-12-04 — D-FLEET-46 = A: RESOLVED `ci:modelreg-qwen-slug-pricing-mismatch` (`cb6bb75be`): the attended fix gives `or-qwen3-8-27b` the `pi-or-qwen3-8-27b` rate; the test passes at HEAD, a scratch-copy mutant reproduces the ticket's exact failure, and 0 recurrences in every failed dev `test` log 11-25..12-04; dev's `lint` and `checks` reds unchanged and still with Mark (independent sonnet judge RESOLVE 90%) [ADMIN]

**Pick**: queue row 73, as iteration 169's **Next** item 2 named. It was parked at iteration 137 on the D-FLEET-46 question, with attended fix `cb6bb75be`, and D-FLEET-46 = A (12-01) resolves this class one per fire. The rest of 169's **Next**: item 1 (merge #2632) is blocked because dev is still red. Item 3 (row 78) was not re-measured, since this fire's one resolution went to row 73. Item 4 (NONE fire) does not apply, because a pick was made.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration170/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN.
- Routing as configured: no routing note this fire. `MISSION_OVER_RATION=google`.
- The running skill (`SKILL.md` plus 13 resources) matches origin/dev per file, at both the resolved symlink target and the pin's CWD copy. The pin is origin/dev `b9f303103` (drift 0).
- 0 allowlisted directives on #2504 (25 comments). Self-notices: 0 crash notices, and the same two transcript-scan notices on #2445 as 156–169.
- Open fleet PR #2632 (`fleet/i167-record`, head `787bec2a3`) carries iterations 167–169, so it was this iteration's Gate-1 input. This record stacks on it.
- Dev `b9f303103`: `Build and Release` and Docs deploy success. `CI` is red on the same two required jobs as at 169, both attended and both already with Mark:
  - `lint`: SA1012 at `internal/eval_harness/runner_empty_code_test.go:6:31` (`9574a1f00`).
  - `checks`: `make check-planned-status` on the rc.5 doc still in `planned/` (`21c8d5d83`). D-FLEET-52 is still OPEN with default B, so the fleet held.
  - `SonarCloud Code Analysis` cancelled (not required).
- Tickets: 14 at the start.

**Did**:
- At HEAD:
  - `cb6bb75be` is an ancestor of origin/dev. In `internal/modelreg/models.yml` it changes `or-qwen3-8-27b` from `0.000425`/`0.00255` to `0.000035`/`0.0015` per 1K, the `pi-or-qwen3-8-27b` rate.
  - `TestModels_PricingIsSlugConsistent` passes.
  - Scratch-copy mutant: the test reads `../modelreg/models.yml` relative to its working directory, so one `go test -c` binary was run from an unmutated copy and from a copy with the two old rate lines restored. The tree was untouched. The control passes. The mutant fails rc=1 with `"openrouter|qwen/qwen3.8-27b" has 2 different recorded prices` (`or-qwen3-8-27b` vs `pi-or-qwen3-8-27b`), the ticket's exact failure.
- Dev CI, 2026-11-25T07:16Z..2026-12-04T08:25Z:
  - 226 `CI` runs, 82 failed. In those 82 runs the `test` job failed 37 times; all 37 logs were read (ANSI-stripped, 100–362 KB each).
  - 0 hits for `TestModels_PricingIsSlugConsistent` or `qwen3.8-27b`.
  - Positive controls: the `ok … internal/eval_harness` package line is in all 37, and the filed pre-fix job 138560725486 gives 4 hits for the same pattern.
- Judge (sonnet, Agent tool, `MISSION-ROLE: evaluator`, foreground, read-only, 54,340 tok): **RESOLVE 90%** ([judge](fleet-mission-evidence/iteration170/judge.md)).
  - By its own routes it reproduced the failure on an archive of the filed commit `c6b634d55`, built its own mutant, and read all 124 failed-job logs in the same window: 0 hits, positive control 2 hits in the filed log.
  - It printed its window (earliest 07:16:00Z 11-25, latest 08:25:06Z 12-04, 226 runs, not truncated), as iteration 169's friction 1 asked.
  - Its strongest objection: the ticket says the correct vendor rate needs owner evidence, and the fix's chosen rate (OpenRouter `/api/v1/models`, 2026-11-24) is unverified. The ticket's repro is the internal-consistency test, which holds whichever rate is right, so this is a residual, not a blocker.
  - Its claim that dev had moved was re-checked before use: dev `b63f78721` differs from the Gate-1 base only in docs and `tools/thirdparty-bench/`, and the qwen rows and the test are unchanged.
- Resolved with `--sha cb6bb75be34953151b29c1cac9d2caa0f63318f7`. The reply went to triage, and the residuals (vendor rate not owner-verified; `make verify-model-pricing` is the networked check and not a CI gate; the commit's other changes out of scope) are in the resolution text. Open tickets 14 → 13. Queue row 73 tagged.

**Ruled out**:
- Resolving row 78 in the same fire: D-FLEET-46 A says one per fire.
- Reading the first package-line count (0 of 37) as "the test never ran": the pattern assumed spaces where the log has a tab. The corrected pattern reads 37 of 37.
- Clearing the `checks` red under D-FLEET-52: that row is still OPEN, and its default is B.
- Verifying the vendor rate against OpenRouter: the ticket's repro is internal consistency, and the rate is the owner's call.

**Retro lane**:
- Friction 1: the controller's own positive-control pattern was wrong first time (`ok +github…` against a tab-separated line) and read 0 of 37. The control caught it, which is what it is for. Already covered by verification rule 3a; no edit.
- Iteration 169's friction 1 (judge CI window set by `--limit`, not by date): the remedy, stating the date range and requiring the judge to print its earliest `createdAt`, was applied in this brief, and the judge's window was complete (226 runs, the same count the controller got). This is a process-fix candidate that worked once in use. It is still recorded and not yet a skill edit.
- Friction 2: the planner resolver again answered `agent-tool opus fail-closed:no-doc` against a `codex:gpt-6.2-sol` pin (`role-spawn-routing.md` §2). No spawn was needed. Already covered; no edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed. It was filed 11-24, 10 days ago, so it is not a turnaround win.
- Clause 3 MET (13 open).
- Clause 4: a NONE fire is still unobserved.
- Clause 5: preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, and the STATUS rotation assertions.

**Landing**: record-only. It is stacked on iteration 169's head on `fleet/i167-record` (#2632), which dev's required `lint` and `checks` reds block until attended fixes land.

**Next**:
1. Merge #2632 (the 167–170 records) once dev's `lint` and `checks` are green.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes. The codex-lane fix (165) is still attended-only.
3. Watch for the first fleet NONE fire. With rows 72 and 73 resolved, D-FLEET-46's resolvable rows are exhausted until row 78's sprint closes.

**Routing evidence**: base=`b63f7872120f786d5451f38f54f8c5e036af4dbe`@2026-12-04T08:37:11Z (Gate 4). The Gate 1 base was `b9f30310363054e31b42ab1730b7f401e5c89ab2`@2026-12-04T08:24:10Z; dev moved by one docs-only commit.
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5 declared:provider-pin`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`; pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol declared:provider-pin`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. It ran as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 54,340 tok.
- Judge independence: sonnet ≠ opus controller. The brief gave the question, the ticket's evidence and the required CI date range, not the controller's method or results.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because a D-FLEET-46 resolution is bookkeeping.
- Cost: metered $0.

## 171 — 2026-12-04 — D-FLEET-18 = A: RESOLVED `eval:motoko-connection-probe-orphaned` (kept, the fleet owns it; `b1942b7f9`): the ruling folded this ticket in and both its steps are on dev (guard arm `97e792147`, flake fix `b1942b7f9`); the self-test passes at HEAD, 61 arms. The controller's draft was NONE; the independent sonnet judge found the row (PICK 60%). The reply's `sha` was hand-expanded wrong and has been corrected to motoko [ADMIN]

**Pick**: queue row 58. Iteration 170's **Next**: item 1 (merge #2632) is blocked, because dev is still red on the same two required jobs. Item 2 (row 78) was re-measured and is not resolvable: the sprint JSON on origin/dev is `in_progress`, last updated 11-30. Item 3 (a NONE fire) is not applicable, because a pick was made. The controller's own Gate-2 screen came out NONE. The independent judge, briefed with the open question and not with that draft, answered PICK row 58 at 60%: D-FLEET-18 = A (attended 11-16) folded this ticket in, and the ruling has been executed. Iteration 153 had ruled this resolution out for two reasons, an unbuilt guard arm and an OPEN D-FLEET-46. Both are gone: the arm landed at 116, and 46 was resolved 12-01.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration171/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_OVER_RATION=google`.
- Skill files match origin/dev per file. The pin is origin/dev `64e5e4ee8` (drift 0).
- 0 allowlisted directives on #2504 (26 comments). Self-notices: 0 crash notices, plus the same two transcript-scan notices on #2445 as 156–170.
- Open fleet PR #2632 carries 167–170, and this record stacks on it.
- Dev `64e5e4ee8`: the same two required reds as at 170.
  - `lint`: SA1012, attended `9574a1f00`.
  - `checks`: planned-status on the rc.5 doc.
- No harness path has changed since 170's base. Tickets: 13 at the start, none with a `last_seen` after 11-30.

**Did**:
- Re-checked the judge's finding first-party before acting on it:
  - D-FLEET-18's row text names this ticket and says "Under A the fleet could own the pair". The ruled answer is A.
  - `97e792147` and `b1942b7f9` are both ancestors of origin/dev. The allowlist arm is at `tools/launchd/githooks/pre-push:34`, and the test wiring at `make/test.mk:141,158-159`.
  - `/bin/bash tools/eval/test_motoko_connection_probe.sh` at `64e5e4ee8`: rc 0, `PASS: 61 probe self-test arms ran`. Every "fail" match is an arm name.
  - Dev run 47304982400: `launchd drivers (bash 3.2)` success.
- Resolved the ticket ([resolution](fleet-mission-evidence/iteration171/resolution.txt)): kept, with the fleet as owner, and the reply went to motoko. Open tickets 13 → 12. Queue row 58 retagged. Residuals stated in the resolution:
  - The unmerged `sprint/motoko-iter39-armcount-r3` (`f6750002d`) is still on origin.
  - The probe has no consumer outside its own suite.
  - Retiring it later needs a new ruling, and `scripts/test_check_referenced_paths.sh:45-46` also names both files.
- **Controller error, corrected:** the `--sha` value was hand-expanded from the short SHA, not taken from `git rev-parse`. The reply `inbox_1796395836123_e8431cc8` carries a SHA that does not exist. `ticket resolve` cannot be re-run on a closed ticket. So a correction went to `mission-motoko` (`inbox_1796395865307_20919c93`, category `harness-resolved-correction`) giving `b1942b7f9b8fbd53c41d1c712b27397b90626d3a`, verified with `git cat-file -e`. Its body was confirmed with `read --peek` and the message was left unread. Motoko is disabled, so nothing has acted on the wrong value yet.

**Ruled out**:
- Pick NONE: the controller's draft, overturned by the judge's finding and confirmed first-party.
- Resolving `messaging:pubsub-notify-wrong-project` or `reporting:daneel-reports-not-declared-triage`: config rollouts with no commit, which D-FLEET-46 excludes by name.
- Row 78: its sprint is still `in_progress`.
- Clearing either dev red: `lint` is outside fleet scope, and `checks` falls under D-FLEET-52, which is OPEN with default B. Even A-general would leave #2632 blocked on `lint`.
- Merging the motoko armcount branch: out of this ticket's ask, and not the fleet's work.

**Retro lane**:
- Friction 1: the controller hand-typed a full SHA, which is the memory rule "never hand-expand SHAs". `git rev-parse` returns any 40-hex string unchanged, so only `git cat-file -e` would have caught it. The CLI `ticket resolve --sha` does not validate either. This is a candidate harness defect, but the fleet does not self-source work, so it is recorded here only. One instance, so no skill edit.
- Friction 2: the controller's NONE screen reused 153's ruled-out reasoning for row 58 without re-measuring that reasoning's premises. Generator ≠ judge caught it. This is the Gate-2 "a blocked thing is exactly the thing nobody re-measures" rule. Already covered; no edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: one ticket closed. It was filed 10-01, 64 days ago, so it is not a turnaround win.
- Clause 3 MET (12 open).
- Clause 4: a NONE fire is still unobserved.
- Clause 5 preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check`, `go test ./internal/mission/ -run Canonical`, the STATUS rotation assertions, the secret scan and the routing-models check.

**Landing**: record-only, stacked on 170's head on `fleet/i167-record` (#2632). That PR stays blocked until dev's `lint` and `checks` reds clear.

**Next**:
1. Merge #2632 (167–171) once dev's `lint` and `checks` are green.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
3. The codex-lane `completed_at` fix (165), attended.
4. The first NONE fire. Before calling the next one, re-screen every RESOLVED ruling whose class ticket is still open, not only D-FLEET-46's.

**Routing evidence**: base=`64e5e4ee89c28517f70c27f0e80e5978611eb4ee`@2026-12-04T14:51:23Z (Gate 4; the Gate 1 base was the same SHA @14:43:02Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5 declared:provider-pin`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`; pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol declared:provider-pin`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Run as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 99,569 tok.
- Judge independence: sonnet ≠ opus controller. The brief carried the question and the inputs, not the controller's NONE draft, and the judge disagreed with that draft.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because a ticket resolution under a ruling is bookkeeping.
- Cost: metered $0.

## 172 — 2026-12-04 — #2632 rebased onto a green dev and landed with the 167–172 records; re-screen of every RESOLVED ruling with an open ticket finds three tickets whose fix is live but has no commit to cite, filed as D-FLEET-53 for Mark (independent sonnet judge PICK (d) 60%) [ADMIN]

**Pick**: iteration 171's **Next** items 1 and 4. Item 1 (merge #2632) became routable: dev went green. Item 4 asked for a re-screen of every RESOLVED ruling whose ticket is still open before the next NONE fire. Both are bookkeeping, so standing rule 1's second pick applies. Items 2 (row 78) and 3 (the codex-lane fix) were re-measured and are unchanged.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration172/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_OVER_RATION=google`.
- Skill files match origin/dev per file, at both the resolved symlink target and the pin's CWD copy. The pin is origin/dev `f8537f354` (drift 0).
- 0 allowlisted directives on #2504 (27 comments). Self-notices: 0 crash notices, plus the same two transcript-scan notices on #2445 as 156–171.
- Dev `f8537f354`: all 22 check-runs green, including `lint`, `checks` and SonarCloud. The 167–171 reds were cleared by attended `adf344ada`/`ce175c94d`.
- No harness path has changed since 171's base. Tickets: 12, none with a `last_seen` after 11-30.

**Did**:
- Rebased #2632 (`fleet/i167-record`) from base `7d3dd7a9f` onto `f8537f354` in the `record` slot. All five commits keep their patch-ids; pushed with `--force-with-lease` from `36a1f1bad`. This record stacks on it, so the PR now carries 167–172.
- Screened all 12 open tickets against their rulings, first-party and read-only:
  - `reporting:daneel-reports-not-declared-triage` (D-FLEET-22 = A): `daneel-reports` is TRIAGE in the prod registry. Live, no commit.
  - `messaging:pubsub-notify-wrong-project` (D-FLEET-19 = A): rig ADC quota project is `ailang-multivac`, written 10-16, no recurrence. Live, no commit.
  - `ci:sonar-new-code-coverage-agy` (no ruling): SonarCloud Quality Gate passed, new coverage 90.94% (the ticket had 26.2%). Most likely the new-code window rolled. No commit.
  - `crash:sprint-executor:sigbus-ram-tmp-full-make-test` (D-FLEET-23 = A): part (3) landed attended as #2346 → `4b1ff6ce7` on 11-16, which no record had cited; asks (1) and (2) are unbuilt.
  - The rest are unchanged: the codex trio (inert in prod, 165), `coordinator:cloud-lane-capped-by-local-worktree-limit` (`MaxWorktrees: 3` unchanged), `ci:distinct-build-test-failures` (outside allowlist), `disk-full:rig-data-volume` (sprint still `in_progress`), and the D-FLEET-44/45 tickets (OPEN).
- Ran the independent judge on the open question, without the controller's draft. It answered PICK (d) 60%: one new decision row for the three live-but-commitless tickets. The controller's draft reached the same action, and the judge's load-bearing claims were re-checked first-party ([judge](fleet-mission-evidence/iteration172/judge.md)).
- Filed **D-FLEET-53** (OPEN, default B): may the fleet resolve a ticket whose fix is measurably live but has no origin/dev commit to cite, citing the record commit as `--sha`? Options A (recommended), A-narrow (the two with attended rulings only) and B.
- Corrected row 27 to cite `4b1ff6ce7` (#2346).

**Ruled out**:
- Resolving the three tickets now: the Guardrail requires `--sha <commit on origin/dev>`, and D-FLEET-46 excludes rows 18 and 24 by name. Hence the decision row.
- Resolving `crash:sprint-executor:sigbus-ram-tmp-full-make-test` on `4b1ff6ce7`: it covers part (3) only.
- A merge commit instead of a rebase for #2632: the scope guard refused a dev merge at iteration 164, and the rebase is patch-id identical.
- Filing a new queue row for `coordinator:cloud-lane-capped-by-local-worktree-limit` (the judge noted it has none): it is coordinator code under D-FLEET-37/40 and nothing changed; noted in the judge file only.

**Retro lane**:
- Friction 1: three iterations (165, 171, this one) re-screened rows 18 and 24 and could only rule them out, because the `--sha` rule has no path for a fix that is not a commit. D-FLEET-53 asks Mark for one. No skill edit: this is a charter question, not a skill defect.
- Friction 2: the record missed an attended merge (`4b1ff6ce7`) for 18 days. The D-FLEET-46 class list was compiled from a list of merges at iteration 123, not from a `git log --grep` per ruling. One instance, so no skill edit; the correction is in row 27.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed. Three are now gated on D-FLEET-53 rather than on missing work.
- Clause 3 MET (12 open).
- Clause 4: a NONE fire is still unobserved.
- Clause 5 preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit: `mission_decisions.sh --check` (52 rows valid), `go test ./internal/mission/ -run Canonical`, the STATUS rotation assertions (charter 451 → 452 = +4 −4 +1 ledger row; 169 present in the archive, 168 control present; 3 stamps), the secret scan and the routing-models check.

**Landing**: record-only, stacked on #2632 (167–172), merged at Gate 3b once its checks pass on the rebased head.

**Next**:
1. D-FLEET-53 once answered: under A or A-narrow, resolve one of its tickets per fire.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise the first NONE fire: every RESOLVED ruling with an open ticket was screened here.

**Routing evidence**: base=`f8537f354a82a05e1612820ed615a532bdf94b40`@2026-12-04T21:05:37Z (Gate 4; the Gate 1 base was `f8537f354a82a05e1612820ed615a532bdf94b40`@2026-12-04T20:55:54Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5 declared:provider-pin`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`; pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol declared:provider-pin`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Run as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 121,292 tok.
- Judge independence: sonnet ≠ opus controller. The brief carried the question and the inputs, not the controller's draft.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because a rebase and a decision row are bookkeeping.
- Cost: metered $0.

## 173 — 2026-12-05 — First NONE fire: no input changed since 172, and every open ticket is gated on a ruling, an unclosed sprint, attended work or scope (independent sonnet judge NONE 80%); the non-required macOS flake in `internal/effects` was handed to V1 [ADMIN]

**Pick**: NONE. Iteration 172's **Next** was re-measured item by item:
1. D-FLEET-53 is unanswered.
2. Row 78's sprint is still `in_progress`.
3. The codex-lane fix has no taker.
4. "Otherwise the first NONE fire" is this fire.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration173/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_ROUTING_NOTE` empty; `MISSION_OVER_RATION=google`.
- Skill files match origin/dev per file, at both the resolved symlink target and the pin's CWD copy. The pin is origin/dev `1e6e86ff5` (drift 0).
- 0 allowlisted directives on #2504 (28 comments, all the loop's). Self-notices: 0 crash notices, plus the same two transcript-scan notices on #2445 as 156–172.
- No open `fleet/` PR. #2632 merged as `1e6e86ff5`, carrying 167–172.
- Dev `1e6e86ff5`: `CI` success, and the required contexts (`test`, `lint`, `build`, `docs-gate`, `checks`) are green.
  - One non-required red: `Build and Release` / `Build macos-latest`. The failing test is `TestRuntimeNestedStopUsesRemainingDeadline` (`internal/effects/process_runtime_lifetime_test.go:288`). It is in a 5.6 MB log with 26,161 `--- PASS:` lines as the control.
  - The same test failed on dev `b63f78721` and was green on the runs between. The sibling macOS leg on `1e6e86ff5` passed. #2632 is docs-only, and the test file has been unchanged since 10-11.
- Tickets: 12. None has a `last_seen` after 11-30 ([tickets](fleet-mission-evidence/iteration173/tickets.json)).
- Ledger: no commit after 172's record. OPEN rows: D-FLEET-44, 45, 52, 53.

**Did**:
- Screened for a pick. The controller came out NONE:
  - D-FLEET-53 is unanswered (default B).
  - D-FLEET-44 and D-FLEET-45 are design-gated: their A options are design revisions, not in-scope code steps that lack a diff.
  - D-FLEET-52 is overtaken.
  - Row 78's sprint is unclosed.
  - The codex trio waits on the attended `completed_at` fix.
  - The other tickets are unchanged from 172's per-ticket screen.
- Ran the independent judge without the controller's draft. It answered NONE 80% ([judge](fleet-mission-evidence/iteration173/judge.md)). Its strongest objection was that a bookkeeping pick (refreshing an OPEN row) is defensible. It rejected that itself, because the refresh would be a re-ask of an OPEN row.
- Handed the macOS flake to `mission-v1` (`inbox_1796443319899_905bbd75`). Gate 1's scope rule makes V1 the owner of a language-core red, and fleet's write scope excludes `internal/effects`.
- Promoted the idle fingerprint at Gate 5, after this record's PR merged (see Landing).

**Ruled out**:
- Attributing the macOS red to #2632: it is docs-only, the sibling macOS leg passed, and the same test failed at `b63f78721`.
- A bookkeeping pick (refreshing measurements on D-FLEET-44, 45 or 53): it re-asks OPEN rows, which is self-sourcing. Both controller and judge reached this.
- Re-screening every ticket from scratch: nothing changed since 172's full first-party screen. The changed inputs (directives, ticket dates, ledger, sprint JSON, dev checks) were each measured twice, once by the controller and once by the judge.
- Writing to the `mission-fleet` inbox, or reading it: unread = open.

**Retro lane**:
- Friction 1: the judge returned after 4 tool calls and carried most per-ticket predicates from 172 as "unverified". It said so itself. For a no-change fire, that depth is proportionate: the controller measured the same changed inputs separately. One instance, and the brief already asks for verification, so no skill edit.
- Friction 2: the Gate-1 scope rule tells a non-owning mission to hand a red to its owner. Iteration 172 noted this same flake on #2504 but did not hand it off. One instance, corrected this fire, so no skill edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed.
- Clause 3 MET (12 open).
- Clause 4: first NONE fire. The idle record makes the next matching fire exit before any probe.
- Clause 5 preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit, ran:
- `mission_decisions.sh --check`.
- `go test ./internal/mission/ -run Canonical`.
- The STATUS rotation assertions: charter 451 → 451 = +4 −4. 170 is present in the archive, the 169 control is present, the queue section is byte-identical, and there are 3 stamps.
- The secret scan and the routing-models check.

**Landing**: record-only PR `fleet/i173-record`, merged at Gate 3b once its checks pass. The idle fingerprint is promoted only after that merge, so no fleet PR is left open.

**Next**:
1. D-FLEET-53 once answered: under A or A-narrow, resolve one of its tickets per fire.
2. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
3. The codex-lane `completed_at` fix (165), attended.
4. Otherwise idle: the next fire exits before any probe until a ticket, directive, ledger row or required check changes.

**Routing evidence**: base=`1e6e86ff5949c332d371b51e2ff0bd64cb7c0dd6`@2026-12-05T04:01:06Z (Gate 4; the Gate 1 base was `1e6e86ff5949c332d371b51e2ff0bd64cb7c0dd6`@2026-12-05T03:57:58Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (`recipe claude:claude-opus-5-5`). Nothing to design.
- Planner: not spawned (`recipe codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (`recipe codex:gpt-6.2-sol`). Nothing to build.
- Evaluator: `agent-tool sonnet`. Run as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 61,221 tok, 4 tool calls.
- Judge independence: sonnet ≠ opus controller. The brief carried the question and the inputs, not the controller's draft.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because this was a NONE fire.
- Cost: metered $0.

## 174 — 2026-12-05 — NONE: new ticket `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (triage 77) is only partly fixed by attended `438904551`: `checks` is green, but the Windows walk test still fails, and a new required `docs-gate` red (a bare `<dep>` in package-publishing.md, `e4bc2d4fd`) sits on dev. Both reds were handed to V1 (independent sonnet judge NONE 85%) [ADMIN]

**Pick**: NONE. Iteration 173's **Next** was re-measured item by item:
1. D-FLEET-53 is unanswered.
2. Row 78's sprint is still `in_progress`.
3. The codex-lane fix has no taker.
4. The fire woke, so it was not idle. The driver's idle pre-check saw tickets 12 → 13, unread 52 → 53, and dev's required red count 0 → 1.

The one new input is ticket `ci:pkg-docs-home-and-pkg-walk-windows-fixtures`. It is not resolvable yet.

**Preflight / observe** ([gates](fleet-mission-evidence/iteration174/gates.md)):
- Armed; gh `sunholo-voight-kampff`; billing CLEAN. Routing as configured; `MISSION_ROUTING_NOTE` empty; `MISSION_OVER_RATION=google`.
- Skill files match origin/dev per file. The pin is origin/dev `d98ba4f4b` (drift 0).
- 0 allowlisted directives on #2504 (29 comments). Self-notices: 0 crash notices, plus the same two transcript-scan notices on #2445 as 156–173.
- No open `fleet/` PR.
- Tickets: 13. The new one was filed by triage 77 at 15:08Z (1 slot, blocking none). The other 12 have the same `last_seen` as at 173 ([tickets](fleet-mission-evidence/iteration174/tickets.json)).
- Ledger valid, 52 rows. OPEN rows: D-FLEET-44, 45, 52, 53.
- Dev moved through three heads during the fire: `d98ba4f4b` → `9e5f3c13c` → `636440ce7`, all attended M-PKG-PARALLEL-AGENTS, std/yaml, Tessera and docs work. Required contexts: `test`, `lint`, `build`, `docs-gate`, `checks`.
  - `d98ba4f4b`: `checks` red.
  - `9e5f3c13c`, the first head that carries `438904551`: `checks` green, `docs-gate` red.
  - `docs-build` (job 145743218479) fails on MDX: "Expected a closing tag for `<dep>`" at `docs/docs/guides/package-publishing.md:40`, last touched by `e4bc2d4fd`.
  - Non-required `test-windows` (job 145743225814, 72,873 B, 176 package result lines) has three `--- FAIL` lines: `TestContentHashToleratesConcurrentAtomicWrites` (`walk_test.go:96`, 50 of 1322 hashes, "being used by another process"), `TestLeaseConcurrentClaimsOneWinner` and `TestLeaseConcurrentTakeoverOneWinner`.
  - Neither file changed between `9e5f3c13c` and `636440ce7`.

**Did**:
- Screened the new ticket against the rulings.
  - D-FLEET-46 = A covers it as a class. Iterations 169 and 170 resolved triage CI tickets with attended fixes under it.
  - That ruling requires the fix to cover the ticket's own repro, and `438904551` covers 2 of its 3 named failures. The ticket stays open.
  - Added queue row 80 with its resolve predicate: `test-windows` passes the named tests, citing the completing commit.
- Ran the independent judge on the open question, before the controller had any draft (CI was still running). It answered NONE 85% ([judge](fleet-mission-evidence/iteration174/judge.md)).
  - The controller verified the judge's two load-bearing claims first-party, from the job logs.
  - The controller also corrected one of the judge's claims, that D-FLEET-46 names a fixed set of tickets: precedents 169 and 170 say otherwise. The verdict is unchanged.
- Handed both reds to `mission-v1` (`inbox_1796489609523_3060531a`, body verified with `read --peek --json`). Gate 1's scope rule makes V1 the owner, and the fleet's write scope excludes both test files.
  - The `docs-gate` red sits in `docs/**`, which is inside fleet scope. Clearing a required dev red there is exactly the OPEN D-FLEET-52 (default B), so the fleet did not touch it.
  - This is D-FLEET-52's second live instance.

**Ruled out**:
- Resolving the new ticket citing `438904551`: the walk test it names still fails on Windows at `9e5f3c13c`.
- Resolving it as moot under D-FLEET-17: that ruling is about a different red, and this red is not gone.
- Fixing the `<dep>` MDX red: it is in scope, but D-FLEET-52 is OPEN with default B, and the loop may not act ahead of an OPEN ruling.
- Re-asking D-FLEET-52: it is unchanged and still OPEN. The new instance is evidence for the digest, not a new ask.
- Writing to or reading the `mission-fleet` inbox: unread = open.

**Retro lane**:
- Friction 1: the judge read D-FLEET-46 as a fixed set of tickets, missing iterations 169 and 170's precedent. The controller caught it, and it did not change the verdict. One instance, so no skill edit.
- Friction 2: dev's head moved twice during the fire, so the base the judge measured (`9e5f3c13c`) differs from the record base (`636440ce7`). The controller checked that no later commit touched either red's files. This is already covered by Gate 1's re-read rule; no edit.
- No skill edit this fire.

**Progress**:
- Clause 1 UNMEASURED.
- Clause 2: no ticket closed. The new ticket's 48 h window runs to 12-07 15:08Z. It depends on an attended Windows fix.
- Clause 3 MET (13 open).
- Clause 4: unchanged. This fire woke on a real input change, which is correct behaviour.
- Clause 5 preserved (no code landed).
- Goal unmoved.

**Validation**: darwin/arm64. Before the record commit, ran:
- `mission_decisions.sh --check` (52 rows).
- `go test ./internal/mission/ -run Canonical`.
- The stamp regex.
- The STATUS rotation assertions: charter +5 −4 (stamp +4, row 80 +1, archived stamp −4). 171 is present in the archive, the 170 control is present, and there are 3 stamps.
- The secret scan and the routing-models check.

**Landing**: record-only PR `fleet/i174-record`, merged at Gate 3b if its required checks pass. Dev's `docs-gate` red may block it. If so, the PR stays open for the next fire, and the idle record is not promoted unless the only blocker is that dev red.

**Next**:
1. Row 80: resolve under D-FLEET-46 = A once `test-windows` passes the named tests (an attended Windows fix).
2. D-FLEET-53 once answered.
3. Row 78 once M-MISSION-WORKTREE-SLOTS closes.
4. The codex-lane `completed_at` fix (165), attended.
5. Otherwise idle.

**Routing evidence**: base=`636440ce7269f1d017c27b26db13de484856f23e` (record slot; the Gate 1 base was `d98ba4f4b0575458af8ddeaadd39233095b6c22b`@2026-12-05T16:29:12Z).
- Controller `claude:claude-opus-5-5` (session; tok: not reported).
- Designer: not spawned (resolver `recipe claude:claude-opus-5-5 declared:provider-pin`). Nothing to design.
- Planner: not spawned (resolver `agent-tool opus fail-closed:no-doc`; pin `codex:gpt-6.2-sol`). Nothing to plan.
- Executor: not spawned (resolver `recipe codex:gpt-6.2-sol declared:provider-pin`). Nothing to build.
- Evaluator: resolver `agent-tool sonnet declared:alias-pin`. Run as Agent tool `model=sonnet` with `MISSION-ROLE: evaluator`, foreground, read-only: 1 spawn, 59,218 tok, 6 tool calls, about 20 min (mostly a bounded CI wait).
- Judge independence: sonnet ≠ opus controller. The brief carried the question and the inputs; no controller draft existed yet.
- Operator request for this fire: spawn the roles as the routing table specifies, with the evaluator required. The evaluator ran. No role was unspawnable and no fallback was used. Designer, planner and executor had no work, because this was a NONE fire.
- Cost: metered $0.
