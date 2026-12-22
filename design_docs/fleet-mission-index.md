# fleet-mission — ITERATION INDEX

One line per iteration, newest first, covering the live log AND the archive.

**GREP THIS BEFORE PICKING WORK.** It is the cheapest way to find out whether
something has already been tried, and it is small enough to read in full — which the
log (2.8 MB, ~715k tokens) has not been for a long time.

Regenerated wholesale by `ailang mission rotate-log`, never appended to: an
append-only index drifts the moment an entry is edited, and an index that answers
confidently and wrongly is worse than none.

| # | date | what happened |
|---|---|---|
| 215 | 2026-12-22 | `ci:sonar-new-code-coverage-dev` RESOLVED again as a measured diagnosis: the platform split's moved code turned dev red and the v1.4.0 window roll ... |
| 214 | 2026-12-22 | `quorum:content-free-reject:gemini-4-neon` LANDED and resolved: #2886 → `5e92cf2a1` makes a one-word verdict a `content_free` absence with one capp... |
| 213 | 2026-12-21 | `ci:sonar-new-code-coverage-dev` RESOLVED as a measured diagnosis: real uncovered new code (`internal/ast/test_body_hygiene.go`, 0/203 per-package)... |
| 212 | 2026-12-21 | Recovered iteration 211 and landed row 99 in #2857 [HARNESS] |
| 210 | 2026-12-20 | `soft-deny:agy-executor-read_file` + `soft-deny:agy-executor-write_file` LANDED and resolved: #2850 → `546751490` adds `tools/launchd/lib/agy-direc... |
| 209 | 2026-12-19 | `resolver:evaluator-collision-assumes-executor-generator` LANDED and resolved: #2845 → `4327f064d` adds `resolve-role-spawn.sh evaluator --generato... |
| 208 | 2026-12-18 | `slow:pi-run-untracked-fingerprint:per-file-hash` LANDED and resolved: PR #2829 rebased for a fresh check set, 6/6 required green, auto-merged as `... |
| 207 | 2026-12-18 | `slow:pi-run-untracked-fingerprint:per-file-hash` BUILT, not merged: PR #2829 (`a25c7fc99` + judge follow-up `a01fe7a8d`) hashes the pi runner's un... |
| 206 | 2026-12-18 | ADMIN: dev unchanged since iteration 205 (`898853dc9`, 0 new heads, 0 new filings); recorded for the first time that open PR #2822 already carries ... |
| 205 | 2026-12-18 | ADMIN: row 94 re-measured on the two dev heads since iteration 204, one Go tree (Linux `test` 632.2 s and 616.6 s; macOS 753.6–804.9 s plus a real ... |
| 204 | 2026-12-17 | ADMIN: row 94 re-measured on the three dev heads since iteration 203 (Linux `test` 446–615 s, and the same `110ca8211` tree ran 614.6 s then 413.8 ... |
| 203 | 2026-12-17 | ADMIN: row 94 re-measured and D-FLEET-57 amended — the macOS `Build and Release` legs time `internal/pipeline` out at their own 900 s budget on dev... |
| 202 | 2026-12-17 | ADMIN: row 94 `ci:pipeline-package-timeout` escalated to Mark as D-FLEET-57 (`internal/pipeline` at 655.4 s = 99% of the required `test` job's 660 ... |
| 201 | 2026-12-16 | LANDED row 91, D-FLEET-55 = A: the shared mission Go cache is age-trimmed at its 40 GiB cap (#2813 → `f7b2ef98c`); also fixed `test_mission_routing... |
| 200 | 2026-12-16 | RESOLVED `ci:process-descendants-limitation-probe` under D-FLEET-46 = A (`ecaa1c789`, fixed outside the fleet; the probe step green on all 10 dev h... |
| 199 | 2026-12-15 | `prune:iter-state-deletes-live-plan-scratch` LANDED + RESOLVED: #2758 → `742e731f3` makes the driver's per-iteration state prune honour a `.mission... |
| 198 | 2026-12-13 | `probe-false-green:pi-ollama-429-rc0` LANDED + RESOLVED: #2731 → `5c12e906f` makes the pi lane probe read pi's NDJSON through the runner's own prov... |
| 197 | 2026-12-13 | `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` LANDED + RESOLVED: #2729 → `a3f3d261d` builds D-FLEET-54 = A (7-day fleet idle expiry, dev r... |
| 196 | 2026-12-13 | `resolver:evaluator-reroute-ignores-over-ration` LANDED + RESOLVED: #2726 → `dd8affece` makes the evaluator's generator-equals-judge reroute take t... |
| 195 | 2026-12-12 | NONE: the one open ticket (row 87) still waits on D-FLEET-54 and the D-FLEET-55 build on its ruling; directives, ledger and tickets unchanged since... |
| 194 | 2026-12-12 | NONE: the one open ticket (row 87) is ruling-gated on D-FLEET-54 and the D-FLEET-55 build waits on its ruling; directives and ledger unchanged sinc... |
| 193 | 2026-12-12 | disk ticket DELIVERED: a one-off 72-hour trim freed 28 GiB of the mission Go cache, and the bounded policy went to Mark as new ask D-FLEET-55 (cap-... |
| 192 | 2026-12-12 | idle-precheck ticket DESIGNED and PARKED on new ask D-FLEET-54: the design quorum blocked twice on the only buildable part (absent required context... |
| 191 | 2026-12-11 | NONE: the 12 open tickets, the four OPEN rows and the directive channel are all unchanged since 190, and none is workable (ruling-gated, out of Aut... |
| 190 | 2026-12-11 | NONE: the 12 open tickets, the four OPEN rows and the directive channel are all unchanged since 189, and none is workable (ruling-gated, out of Aut... |
| 189 | 2026-12-10 | NONE: the 12 open tickets, the four OPEN rows and the directive channel are all unchanged since 188, and none is workable (ruling-gated, out of Aut... |
| 188 | 2026-12-10 | NONE: the 12 open tickets, the four OPEN rows and the directive channel are all unchanged since 187, and none is workable (ruling-gated, out of Aut... |
| 187 | 2026-12-09 | 186 record PR #2697 rebased (patch-identical) and landed once attended `e9c211d98` cleared dev's required `checks` red; no ticket workable (12 open... |
| 186 | 2026-12-09 | `skill:weekly-report-lookup-picks-copy-without-mission` LANDED + RESOLVED: #2689 rebased onto `803c49d9d` and merged as `92bde8879` (fix `a43ce905c... |
| 185 | 2026-12-09 | NONE: #2689 still blocked only on dev's required `lint` (`os.Getenv` at `internal/executor/pi/args.go:103`, outside fleet scope), unchanged at `aef... |
| 184 | 2026-12-08 | `skill:weekly-report-lookup-picks-copy-without-mission` BUILT as #2689 (judge sonnet PASS 90, 0 blocking; 7/7 real mutants killed; 66/66 launchd su... |
| 183 | 2026-12-08 | Gate-1 dev red from attended `4a0668a1e`: the fleet-scope half (`test_codex_quota_admission.sh` still pinned the old haiku executor rung) built as ... |
| 182 | 2026-12-08 | `recipe:codex-role-gocache-not-forwarded` LANDED + RESOLVED: #2679 → `f07a5b5b2` makes `mc_codex_env_args` forward exactly `GOCACHE` and `GOMODCACH... |
| 181 | 2026-12-07 | D-FLEET-46 = A: RESOLVED `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (`acaf9a301`): all three shapes green at `5219f456d`, the Windows walk te... |
| 180 | 2026-12-07 | `driver:late-kill-misreads-ff-pulled-record-as-landed` LANDED + RESOLVED: #2669 → `127f315dd` makes a late-kill notice require the new log heading ... |
| 179 | 2026-12-07 | NONE: no input changed since 178 except 178's own resolved ticket leaving the set (13 open, no ruling, no directive); row 80's Windows walk test st... |
| 178 | 2026-12-06 | `idle-fingerprint:controller-inbox-ack-rewakes-next-fire` LANDED + RESOLVED: #2661 → `98162eb3d` makes `--record` keep only the snapshot's inbox id... |
| 177 | 2026-12-06 | NONE: no input changed since 176 (same 13 tickets as 175's set, no ruling, no directive); row 80's Windows walk test still fails at `89ed8fbbd`, ro... |
| 176 | 2026-12-06 | `idle-fingerprint:own-record-merge-rewakes-nightly` LANDED + RESOLVED: #2647 → `48c8b60fc` makes the idle fingerprint hash a nightly report's faili... |
| 175 | 2026-12-06 | NONE: the only changed input is dev's `docs-gate` going green (attended `69a8bf1ca` fixed 174's MDX `<dep>` red); row 80's Windows walk test still ... |
| 174 | 2026-12-05 | NONE: new ticket `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (triage 77) is only partly fixed by attended `438904551`: `checks` is green, but ... |
| 173 | 2026-12-05 | First NONE fire: no input changed since 172, and every open ticket is gated on a ruling, an unclosed sprint, attended work or scope (independent so... |
| 172 | 2026-12-04 | #2632 rebased onto a green dev and landed with the 167–172 records; re-screen of every RESOLVED ruling with an open ticket finds three tickets whos... |
| 171 | 2026-12-04 | D-FLEET-18 = A: RESOLVED `eval:motoko-connection-probe-orphaned` (kept, the fleet owns it; `b1942b7f9`): the ruling folded this ticket in and both ... |
| 170 | 2026-12-04 | D-FLEET-46 = A: RESOLVED `ci:modelreg-qwen-slug-pricing-mismatch` (`cb6bb75be`): the attended fix gives `or-qwen3-8-27b` the `pi-or-qwen3-8-27b` ra... |
| 169 | 2026-12-04 | D-FLEET-46 = A: RESOLVED `ci:agy-pin-test-home-isolation` (`cb6bb75be`): the attended fix swaps the hand-rolled HOME for `testutil.SetHomeDir`; the... |
| 168 | 2026-12-03 | D-FLEET-46 = A: RESOLVED `ci:verify-gap-map-workflow-wiring` (`cb6bb75be`): the attended fix is the ticket's own option 2, a one-target documented ... |
| 167 | 2026-12-03 | D-FLEET-46 = A: RESOLVED `quorum:claude-p-ration-usage-429` (`0222baeb9`): after the fix, 12 of 12 `@claude-p` quorum seats ran, 6 of them stapledo... |
| 166 | 2026-12-03 | D-FLEET-46 = A: RESOLVED the `ad2148b23` pair (`executor:3h-timeout-from-queue-and-unsliced-sprints`, `executor:timeout-loses-work-and-may-never-st... |
| 165 | 2026-12-03 | D-FLEET-46 = A re-check: none of the `509146d24` trio is resolvable, because the 11-16 codex-lane fix is inert in prod: the cloud completion path n... |
| 164 | 2026-12-02 | LANDED #2580 (carrying #2578): D-FLEET-50's temp-path guard and D-FLEET-49's fleet idle fingerprint are on dev as `6b460bdfd`, after dev's `checks`... |
| 163 | 2026-12-02 | D-FLEET-46 = A bookkeeping: `quorum:gpt6-1-sol-openai-api-credits-exhausted` resolved; with codex headroom at 4.9pp, live 1-seat quorums seated bot... |
| 162 | 2026-12-02 | D-FLEET-49 = A built: the fleet gets an idle fingerprint (tickets, ledger statuses, directives, inbox, dev's required-check verdicts), so a fire ma... |
| 161 | 2026-12-01 | D-FLEET-50 = A built: every launchd suite takes temp paths through one guard (`tools/launchd/lib/test-tmp.sh`) and a lint enforces it; three suites... |
| 160 | 2026-12-01 | pick NONE: 21 tickets identical to 159's set (independent sonnet judge NONE 80%); the sixth D-FLEET-50 hold was escalated to Mark directly, and Mar... |
| 159 | 2026-12-01 | pick NONE: 21 tickets identical to 158's set (independent sonnet judge NONE 72%); the judge's objection is that D-FLEET-50's `mktemp` fix has been ... |
| 158 | 2026-12-01 | pick NONE: 21 tickets identical to 157's set (independent sonnet judge NONE 88%, round 1 asked for the written step screen of all seven OPEN rows);... |
| 157 | 2026-11-30 | pick NONE: 21 tickets identical to 156's set (independent sonnet judge NONE 88%); dev HEAD `f3a55e2ff`, an attended push, fails the required `lint`... |
| 156 | 2026-11-30 | pick NONE: `disk-full:rig-data-volume` was fixed attended (worktree slots M3 `74c1768e5`, M4 `ecc81d3c4`, `go clean -cache` at 08:58), so it joins ... |
| 155 | 2026-11-30 | `driver:pin-fetch-ref-lock-race` LANDED + RESOLVED: #2502 → `eb013cc8f`, the driver pin retries its fetch once on a ref-lock race (independent sonn... |
| 154 | 2026-11-30 | bookkeeping: a second mission (stapledon 130) filed `skill:idle-record-barred-on-degraded-no-pick-fire` (14 → 15 slots); measured into D-FLEET-45 w... |
| 153 | 2026-11-29 | pick NONE: 19 open tickets, identical to iteration 152's set on all 8 ticket fields (independent sonnet judge NONE 72%); no directive, no ledger fl... |
| 152 | 2026-11-29 | pick NONE: 19 open tickets, identical to iteration 151's set on all 8 ticket fields (independent sonnet judge NONE 85%); no directive, no ledger fl... |
| 151 | 2026-11-29 | pick NONE: 19 open tickets, identical to iteration 150's set on all 8 ticket fields (independent sonnet judge NONE 85%); no directive, no ledger fl... |
| 150 | 2026-11-28 | pick NONE: 19 open tickets, byte-identical to iteration 149's set (independent sonnet judge NONE 86%); no directive, no ledger flip, no new ticket ... |
| 149 | 2026-11-28 | pick NONE: 19 open tickets, byte-identical to iteration 148's set (independent sonnet judge NONE 90%); no directive, no ledger flip, no new ticket ... |
| 148 | 2026-11-28 | pick NONE: 19 open tickets, byte-identical to iteration 147's set (independent sonnet judge NONE 88%); no directive, no ledger flip, no new ticket ... |
| 147 | 2026-11-28 | pick NONE: 19 open tickets, the set iteration 146 left minus the one it resolved (independent sonnet judge NONE 90%); no directive, no ledger flip,... |
| 146 | 2026-11-27 | `idle-fingerprint:blind-to-nightly-rig-red` LANDED + RESOLVED: #2481 → `7b67c35b4` after its test was hardened against the i145 judge's two survivi... |
| 145 | 2026-11-27 | `idle-fingerprint:blind-to-nightly-rig-red` BUILT + JUDGED (independent sonnet judge PASS 82 → 88): #2481 makes the idle fingerprint see a red nigh... |
| 144 | 2026-11-27 | pick NONE: 19 open tickets, none routable (independent sonnet judge NONE 88%); no directive, no new ticket since 143; dev `9b35c44d0` has the requi... |
| 143 | 2026-11-26 | `idle-fingerprint:record-eval-json-moves-head` LANDED + RESOLVED: #2473 → `216d6562b` after its test was hardened against the i142 judge's four sur... |
| 142 | 2026-11-26 | `idle-fingerprint:record-eval-json-moves-head` BUILT + JUDGED (independent sonnet judge PASS 88): #2473 excludes stapledon's record-only `eval_MISS... |
| 141 | 2026-11-26 | #2463, #2466 and #2471 LANDED + RESOLVED: dev went green at `63b605cbc` (Release v0.62.1), the stack was rebased and re-judged (independent sonnet ... |
| 140 | 2026-11-25 | `skill:rotate-log-index-only-targets-registry-workdir` BUILT + JUDGED (independent sonnet judge PASS 92): #2471, stacked on #2466, adds `ailang mis... |
| 139 | 2026-11-25 | #2463 and the i138 branch REBASED + RE-JUDGED (independent sonnet judge PASS 90), not merged: dev went fully green at `7a61839c7` once D-FLEET-48's... |
| 138 | 2026-11-25 | `skill:mission-base-relative-path-records-driver-repo` BUILT + JUDGED (independent sonnet judge PASS 90): `mission-base.sh` refuses a CWD whose ori... |
| 137 | 2026-11-24 | pick NONE: 20 open tickets, none routable (independent sonnet judge NONE 90%); triage 55 filed three of dev's required reds as tickets, all outside... |
| 136 | 2026-11-24 | `publish:evidence-pack:no-secret-value-guard` BUILT + JUDGED (independent sonnet judge PASS 84 → PASS 90 after two fix rounds): #2463 adds a value-... |
| 135 | 2026-11-24 | `push:scope-guard:rebased-record-inherited-sibling-paths` LANDED + RESOLVED: #2456 → `18acb95b7` (independent sonnet judge PASS 92); the pre-push s... |
| 134 | 2026-11-23 | pick NONE: all 16 tickets ruling-gated, byte-identical to 133 (independent sonnet judge NONE 90%); World 427 ran undegraded and recorded the `1ac80... |
| 133 | 2026-11-23 | pick NONE: all 16 tickets ruling-gated (independent sonnet judge NONE 85%); World 425/426 ran two more full, codex-degraded fires on the unrecorded... |
| 132 | 2026-11-23 | pick NONE: all 16 tickets ruling-gated (independent sonnet judge NONE 88%); World 423/424 add two slots to D-FLEET-45's ticket (10 → 12) on an idle... |
| 131 | 2026-11-21 | pick NONE: all 16 tickets ruling-gated, byte-identical to 130 (independent sonnet judge NONE 85%); World 422 recorded its idle fingerprint undegrad... |
| 130 | 2026-11-21 | pick NONE: all 16 tickets ruling-gated (independent sonnet judge NONE 82%); World 421 adds a 10th slot to D-FLEET-45's ticket but no identical pair... |
| 129 | 2026-11-20 | pick NONE: all 16 tickets ruling-gated (independent sonnet judge NONE 78%); World 420's idle snapshot is byte-identical to 419's, a second identica... |
| 128 | 2026-11-20 | pick NONE: all 16 tickets ruling-gated (independent sonnet judge NONE 75%); World 418's idle snapshot is byte-identical to 417's, the first World s... |
| 127 | 2026-11-20 | pick NONE: all 16 tickets ruling-gated (independent sonnet judge NONE 75%); World 416/417 occurrences of `skill:idle-record-barred-on-degraded-no-p... |
| 126 | 2026-11-20 | `driver:idle-fingerprint-head-ignores-design-docs-verification` LANDED and RESOLVED: #2431 → `ff08818ae` (idle pre-check excludes `design_docs/veri... |
| 125 | 2026-11-19 | `pi:unowned-dirty-absolute-vs-relative-paths` LANDED and RESOLVED: #2411 → `224f1257f` (D-FLEET-33 A; attended pi-assets sync `d2ee7dc03`, merged b... |
| 124 | 2026-11-19 | `quorum:codex-gpt-6.2-sol-not-allowlisted` RESOLVED as a ghost of `8e04a29c5` (stale rig binary); the seat still fails because the mission codex da... |
| 123 | 2026-11-19 | `gate0:self-notices-rc2-no-watermark-file` LANDED and RESOLVED: #2421 → `cf540337e`; Gate 0 step 6a is a DEGRADED whole-issue read when no watermar... |
| 122 | 2026-11-18 | D-FLEET-36 A + D-FLEET-38 A LANDED and RESOLVED: follow-up #2419 → `d2f2ec238` (fresh judge sonnet PASS 92; PR CI 24/24, dev CI 18/18 green); done-... |
| 121 | 2026-11-18 | D-FLEET-36 A + D-FLEET-38 A guard arm LANDED (#2413 → `55d336df7`, dev CI 18/18 green); follow-up 8-site `[0-9]` edit + 16-skill sync BUILT and jud... |
| 120 | 2026-11-18 | D-FLEET-36 A + D-FLEET-38 A guard arm BUILT, not landed: rebuilt fresh as #2413 (supersedes draft #2108; judge sonnet PASS 93); merge waits on dev'... |
| 119 | 2026-11-17 | D-FLEET-33 A BUILT, not landed: pi `unowned-dirty` relative-path fix on #2411 (judge sonnet PASS 93); merge waits on the attended `make pi-assets` ... |
| 118 | 2026-11-17 | D-FLEET-25 A BUILT and LANDED: World-fork text #2396 → `ad1fdac57` (judge PASS 93) and the fleet-wide rulings ledger + report-only doctor check #24... |
| 117 | 2026-11-17 | row 13's two live probe flakes FIXED via #2385 → `b1942b7f9` (sonnet PASS 88); timer arm lost a SIGTERM before exec, lsof stub turned an empty lane... |
| 116 | 2026-11-16 | D-FLEET-18 A guard arm LANDED via #2382 → `97e792147` (sonnet PASS 94); fleet scope guard admits exactly the two motoko probe files; #2110 closed a... |
| 115 | 2026-11-16 | D-FLEET-26 A LANDED via #2368 → `89a28a09c` (sonnet PASS 88); draft #2065 never matched the live daemon path; four ruling-directed ticket resolutio... |
| 114 | 2026-11-16 | idle: inputs byte-identical to iteration 113; all 27 tickets ruling-gated; independent sonnet judge NONE on the no-originating-ticket ground; weekl... |
| 113 | 2026-11-16 | idle: inputs byte-identical to iteration 112 after three capacity-paused days; all 27 tickets ruling-gated; independent minimax judge PICK (D-FLEET... |
| 112 | 2026-11-13 | idle: inputs byte-identical to iteration 111; all 27 tickets ruling-gated, independent sonnet judge NONE; nothing designed, planned, built or merge... |
| 111 | 2026-11-13 | pick NONE (inputs byte-identical to iteration 110, independent sonnet judge NONE); Gate 5 skill fix LANDED: harness share counts log headlines (#23... |
| 110 | 2026-11-13 | idle: inputs byte-identical to iteration 108 (iteration 109's one new ticket resolved); all 27 tickets ruling-gated, independent sonnet judge NONE;... |
| 109 | 2026-11-12 | `orphan:pi-runner:own-pgid-children-survive-role-exit` LANDED: #2267 → `47b123139`, independent sonnet judge PASS 86 then PASS 91; ticket resolved ... |
| 108 | 2026-11-12 | idle: inputs byte-identical to iteration 107; all 27 tickets ruling-gated, independent sonnet judge NONE; nothing designed, planned, built or merge... |
| 107 | 2026-11-12 | idle: inputs byte-identical to iteration 106; all 27 tickets ruling-gated, independent sonnet judge NONE; nothing designed, planned, built or merge... |
| 106 | 2026-11-11 | idle: inputs byte-identical to iteration 104 after iteration 105's resolution; all 27 tickets ruling-gated, independent sonnet judge NONE after rea... |
| 105 | 2026-11-11 | `tool-hang:pi-evaluator:stall-bound-below-single-test-run` LANDED: #2235 → `956af1ae6`, independent sonnet judge FAIL 68 then PASS 82; ticket resol... |
| 104 | 2026-11-11 | idle: inputs byte-identical to iteration 103; all 27 tickets ruling-gated, independent sonnet judge NONE after a first-party ticket-to-row re-deriv... |
| 103 | 2026-11-10 | idle: inputs byte-identical to iteration 102; all 27 tickets ruling-gated, independent sonnet judge NONE; nothing designed, planned, built or merge... |
| 102 | 2026-11-10 | idle: inputs byte-identical to iteration 101; all 27 tickets ruling-gated, independent sonnet judge NONE; nothing designed, planned, built or merge... |
| 101 | 2026-11-10 | idle: inputs byte-identical to iteration 100; all 27 tickets ruling-gated, independent sonnet judge NONE; D-FLEET-43 exclusion grounded in the char... |
| 100 | 2026-11-10 | idle: inputs byte-identical to iteration 99; all 27 tickets ruling-gated, independent sonnet judge NONE; nothing designed, planned, built or merged... |
| 99 | 2026-11-09 | idle: inputs byte-identical to iteration 98; all 27 tickets ruling-gated, independent sonnet judge NONE after a resumed first-party re-derivation; ... |
| 98 | 2026-11-09 | idle: inputs unchanged since iteration 97; all 27 tickets ruling-gated, independent sonnet judge NONE; nothing designed, planned, built or merged [... |
| 97 | 2026-11-09 | World's idle-record degraded-bar ticket: design blocked by quorum twice, independent sonnet judge PARK-UPHELD, D-FLEET-45 parks it; nothing planned... |
| 96 | 2026-11-08 | HOME-search incident gets a concrete instruction-only design; final quorum BLOCKED, independent final judge FAIL (score N/A); no implementation [HA... |
| 95 | 2026-11-07 | new triage command-hang ticket captured; independent evaluator exhausted; PARKED-ON-LANE, no judge verdict or substantive landing [HARNESS] |
| 94 | 2026-11-07 | idle: no authorized buildable step; all 25 open tickets ruling-gated, fresh independent MiniMax judge NONE; nine drafts preserved, no implementatio... |
| 93 | 2026-11-07 | D-FLEET-25's remaining mechanism drafted; independent MiniMax pick judge overturned NONE; proposal parked for design approval, no implementation or... |
| 92 | 2026-11-06 | idle: no buildable step; all 25 open tickets ruling-gated, independent sonnet idle-screen judge ruled NONE; nothing built or merged; new ask D-FLEE... |
| 91 | 2026-11-06 | `driver:idle-fire-writes-full-block-report` LANDED and resolved (#2160 → `d08031597`, dev CI + Build and Release green): product missions skip an u... |
| 90 | 2026-11-06 | D-FLEET-42 A's M3 built as a proposed diff (draft #2150, `26b713887`, stacked on #2143), unmerged pending a ruling: a pinned dry-run probes the con... |
| 89 | 2026-11-06 | D-FLEET-42 A's M2 wiring built as a proposed diff (draft #2143, `7f1e13d5f`, stacked on #2141), unmerged pending a ruling: controller children, a r... |
| 88 | 2026-11-05 | D-FLEET-42 A's first step built as a proposed diff (draft #2141, `4ea46f05e`), unmerged pending a ruling: a per-lane `secrets.env` scope library, a... |
| 87 | 2026-11-05 | Gate 0's self-notice read now reports the driver's transcript-scan notices (#2132 → `7e9e9192b`): both public wordings are recognised, rows carry o... |
| 86 | 2026-11-05 | the transcript scan now matches only bytes written in the fire window (#2127 → `9ea8adcf4`): a byte-size baseline taken before the controller spawn... |
| 85 | 2026-11-04 | the transcript secret detector LANDED (#2122 → `26b35b081`): every legacy controller fire scans the session files it wrote for `secrets.env` values... |
| 84 | 2026-11-04 | dev's required-check red repaired: the `.agents` mission-control mirror of `gate-3-triage.md` re-synced via #2116 → `981028c46`; ticket `ci:skill-m... |
| 83 | 2026-11-04 | D-FLEET-18 A's guard step, the fleet scope-guard arm for the two motoko probe files, built as a proposed diff (draft PR #2110, `875581f46`), unmerg... |
| 82 | 2026-11-03 | D-FLEET-36 A and D-FLEET-38 A's shared first step, the fleet scope-guard arm, built as a proposed diff (draft PR #2108, two independent commits `bc... |
| 81 | 2026-11-03 | D-FLEET-25's shared mechanical sub-item built as a proposed diff (draft PR #2082, `399cf799b`), unmerged pending a ruling; the "World is a fork" cl... |
| 80 | 2026-11-03 | D-FLEET-21 option A built as a proposed diff (draft PR #2067, `bdaad2825`), unmerged pending a ruling; fresh CI re-measure; independent sonnet PASS... |
| 79 | 2026-11-03 | D-FLEET-26 option A built as a proposed diff (draft PR #2065, `edb099371`), unmerged pending a ruling; independent sonnet PASS-WITH-EDITS 88 then P... |
| 78 | 2026-11-02 | D-FLEET-24 option A LANDED (#2053 → `3d9112bb9`), built as a proposed diff before an attended ruling arrived mid-fire; 7 `agent-tool` tickets resol... |
| 77 | 2026-11-02 | `agent-tool:workspace-routing-discovery-timeout` folds into D-FLEET-24 (one codex-internal transport error, recovered by `followup_task`; none in 6... |
| 76 | 2026-10-31 | `executor-image:no-make-no-cc-cgo-tests` RESOLVED as a ghost of #1753 (`939beb6fd`) for the sprint-executor; the cloud sprint-evaluator's image sti... |
| 75 | 2026-10-31 | `coordinator:job-retry-success-dropped-after-failed-completion` folds into D-FLEET-39 (9 dropped retry successes, 7 on pi) and the two executor-tim... |
| 74 | 2026-10-31 | `skills:agents-copies-stale-non-mission` parks on D-FLEET-38 and the two codex-credential tickets park on D-FLEET-39 (`79ede6ee9` live, lane frees ... |
| 73 | 2026-10-30 | `skill:design-doc-creator-grep-portability` parks on D-FLEET-36 and `sprint-evaluator:worktree-cap-and-exit1` parks on D-FLEET-37 (ask 3 a ghost of... |
| 72 | 2026-10-30 | `skills:showcase-feature-discoverability` RESOLVED as a ghost of #1691 (`03263525c`) plus the attended #476 closure; `pi:openrouter:uncapped-max-to... |
| 71 | 2026-10-30 | two `gate0:watermark-*` tickets RESOLVED as ghosts of #1962 (`5ad75cad9`), independent sonnet PASS 88; `stall:watchdog:slow-on-hung-tool` parks on ... |
| 70 | 2026-10-29 | `pi:provider-error:no-retry` LANDED via #2022 → `52e8958f0`, independent sonnet PASS 91 (round 2); the retry was a ghost of #1391, and the seam it ... |
| 69 | 2026-10-29 | `gate0:session-protocol-deadlock:agent-policy-unset` LANDED via #2014 → `9ac96e78b`, independent sonnet PASS 93 (round 2); pi controllers now get a... |
| 68 | 2026-10-29 | `sprint-planner:template-make-test-changelog-filesize` LANDED via #2001 → `e29a42482`, independent sonnet PASS ~88–90; `quorum:zero-signal-guard-va... |
| 67 | 2026-10-28 | `pin-root:worktree-removed-mid-fire` LANDED via #1999 → `17ec65d68`, independent sonnet PASS 88; root cause was fleet iteration 66's own synthetic-... |
| 66 | 2026-10-28 | `gate5:controlplane-send-refused-local-store` LANDED via #1994 → `d95ead6af`, independent sonnet PASS 91 (round 2); `pi:unowned-dirty-absolute-vs-r... |
| 65 | 2026-10-28 | planner-lane fence parsing LANDED via #1977 → `7c5cc5d33`, independent sonnet PASS 90 (round 2), two duplicate tickets resolved; `quota:admission-h... |
| 64 | 2026-10-28 | `gate5:controlplane-assert-marks-read` LANDED via #1975 → `8f8294c4e`; independent sonnet PASS 91 (round 2); ticket resolved in ~14h [HARNESS] |
| 63 | 2026-10-27 | dev's required-check red repaired: the sprint-evaluator `.agents` mirror re-synced via #1972 → `6094d2b33`, independent sonnet PASS 94; no ticket m... |
| 62 | 2026-10-27 | `quorum:oc-glm-5-3-output-cap-invalid`: diagnosis half LANDED via #1966 → `0802749cb`, independent sonnet PASS 93; policy half filed as D-FLEET-31;... |
| 61 | 2026-10-26 | `quorum-reader:zsh-nomatch` LANDED through replacement #1944 → `b7dd07599`; independent sonnet CODE ACCEPT 94; ticket resolved; orphan iteration 60... |
| 60 | 2026-10-26 | ORPHAN (no record written): #1942 refresh of the zsh-safe helper fix judged CODE ACCEPT 93 (MiniMax); merge parked on a runner-image `test` red later fixed by #1940; slot PAUSED-NO-CAPACITY at gate-3; credited in 61 [HARNESS] |
| 59 | 2026-10-23 | watchdog fix #1937 recovered after the post-merge capacity stop; independent MiniMax PASS94/100; ticket resolved [HARNESS] |
| 58 | 2026-10-22 | `routing-models-check:bold-colon-heading` LANDED through replacement #1935; independent MiniMax PASS 93; ticket resolved [HARNESS] |
| 57 | 2026-10-22 | `quorum-reader:zsh-nomatch` BUILT: #1932 head `6268fb0b8`; judge PASS 94 (sonnet); merge PARKED on dev's inherited required red (D-FLEET-17); ticke... |
| 56 | 2026-10-22 | `rotate-log:heading-parse-stapledon` RESOLVED as a ghost of #1912 (stale rig binary), judge CONFIRMED (sonnet); `quorum:claude-p-ration-usage-429` ... |
| 55 | 2026-10-22 | `stall:watchdog:foreground-agent-and-wrong-transcript` BUILT: #1929 head `9d131c76a`; judge PASS 91, round 2 PASS 91 (sonnet); merge PARKED on dev'... |
| 54 | 2026-10-21 | `routing-models-check:bold-colon-heading` BUILT: #1927 head `ec9e54a1e`; judge PASS 80 then PASS 88 (sonnet); merge PARKED on dev's inherited requi... |
| 53 | 2026-10-21 | `routing:retired-codex-models-still-spawnable-natively` LANDED: #1922 → `d75ef77f5`; judge PASS 85, round 2 PASS 85 (sonnet); ticket resolved; D-FL... |
| 52 | 2026-10-21 | `quota:opencode-reported-as-a-pool` LANDED: #1917 → `9aebccf9b`; judge PASS 93 (sonnet); ticket resolved; six `agent-tool` tickets parked on D-FLEE... |
| 51 | 2026-10-20 | `rotate-log:legacy-heading-format` LANDED: #1912 → `3b4d11759`; judge PASS 82 then PASS 90 (sonnet); ticket resolved [HARNESS] |
| 50 | 2026-10-20 | `probe:pi-duplicate-extension-discovery` LANDED: #1907 → `e5ab9f84f`; judge PASS 90 then PASS 91 (sonnet); ticket resolved [HARNESS] |
| 49 | 2026-10-20 | `crash:sprint-executor:sigbus-ram-tmp-full-make-test` ask 1 LANDED: #1905 → `3f9a0c092`; judge PASS 86 then PASS 87 (sonnet); ticket stays open, as... |
| 48 | 2026-10-19 | `skill:design-scaffold-hardcodes-owning-repo` + `sprint-skill:estimated-loc-zero-is-placeholder-sentinel` resolved as GHOSTS (#1542 `b51353bcd`, #1... |
| 47 | 2026-10-19 | `rotate-log:status-archive-structural-header` LANDED: orphaned iteration 46's #1877 verified and merged → `f048d6fa9`; judge PASS 93 (sonnet); tick... |
| 45 | 2026-10-17 | `mission:index-regenerate-needs-rotatable-archive` + `rotate-log:index-regen-drops-orphan-rows` LANDED: #1870 → `2061f445e`; judge PASS 90 (sonnet)... |
| 44 | 2026-10-16 | `skill:gate4-status-stamp-shape-unprescribed` LANDED: #1866 → `91d5d6390`; judge PASS 94 then PASS 97 (sonnet); ticket resolved [HARNESS] |
| 43 | 2026-10-16 | `skill:gate3b-ci-poll-exceeds-foreground-bash` LANDED: #1853 → `a8042fa3f`; judge PASS 74 (blocker) then PASS 90 (sonnet); D-FLEET-20 filed [HARNESS] |
| 42 | 2026-10-16 | `worktree:native-background-terminal-marker-missing` LANDED: #1843 → `51f9ecb29`; judge FAIL 66 then PASS 86 (sonnet); ticket resolved [HARNESS] |
| 41 | 2026-10-15 | The blocked stack LANDED: #1824 → `514ca3bc3`, #1839 (ex-#1825) → `10cb2fae0`, #1840 (ex-#1828) → `7c10ce00d`; three CI-only defects fixed on the w... |
| 40 | 2026-10-15 | stack recovery rechecked; required dev reds persist, no further builds; independent disposition review PASS 95 (fresh-context Sol) [ADMIN] |
| 39 | 2026-10-14 | P2 #15 slot verdict UNCLASSIFIED made reachable, judged PASS 91 (sonnet, round 2); stacked on #1825, BLOCKED on dev's required reds; Gate 1 skill f... |
| 38 | 2026-10-14 | P2 #14 quorum artifact dir designed, quorum'd, built and judged PASS 90 (sonnet); stacked PR on #1824, BLOCKED on dev's required reds [HARNESS] |
| 37 | 2026-10-14 | No landing possible: #12 (PR #1824) still BLOCKED on dev's required reds; #13 reproduction measured, live flakes outside fleet scope; judged PASS 8... |
| 36 | 2026-10-14 | P2 #11 ghost-resolved (`08ce76f30`); P2 #12 quorum salvage designed, quorum'd, built and judged PASS 88 (sonnet), PR #1824 BLOCKED on inherited dev... |
| 35 | 2026-10-13 | P2 #10 Gate 0 ledger provenance instrument, judged PASS 92 (sonnet, round 2), PR #1815 → `130486515` [HARNESS] |
| 34 | 2026-10-13 | Phase 3a skill-resolution spike measured (P1–P3), judged PASS 88 (sonnet); Phase 3b mechanism parked as D-FLEET-16 [HARNESS] |
| 33 | 2026-10-12 | P1 #9 exit-path notices bounded and store-scoped, judged PASS 90 (sonnet), PR #1791 → `e7dd6c127` [HARNESS] |
| 32 | 2026-10-12 | P1 #8 quorum zero-signal guard BUILT and judged PASS 95 (sonnet), PR #1767; orphan iterations 30/31 credited [HARNESS] |
| 31 | 2026-10-12 | ORPHAN (no record written): P1 #8 revisions replayed onto `0a2202ad6`, plan left untracked; slot PAUSED-NO-CAPACITY at gate-3 [HARNESS] |
| 30 | 2026-10-09 | ORPHAN (no record written): P1 #8 quorum rounds 1–2 BLOCKED, revisions 2–3 under the carve-out; slot PAUSED-NO-CAPACITY at gate-2 [HARNESS] |
| 29 | 2026-10-09 | native evaluator capability confirmed absent → PARKED-ON-LANE (external native capability); no runtime fix [HARNESS] |
| 28 | 2026-10-08 | P1 #8 candidate designed; independent evaluator unavailable → PARKED-ON-LANE, no implementation [HARNESS] |
| 27 | 2026-10-08 | main-checkout ff-only auto-sync LANDED: #1647 `15d47b5dc` (D-FLEET-15 = A), judged PASS 91; ticket resolved [HARNESS] |
| 26 | 2026-10-08 | gate0 self-notice read LANDED: #1604 `59c3e6a55`, re-judged PASS 96 on the merged head; ticket resolved; record #1636 landed [HARNESS] |
| 25 | 2026-10-07 | `blocking=all` codex-controller role-env ticket LANDED: #1635 `0ceb1db01`, judged PASS 93; ticket resolved [HARNESS] |
| 24 | 2026-10-07 | native role pins absent; planner/evaluator Agent pins rejected → PARKED-ON-LANE, no acceptance [ADMIN] |
| 23 | 2026-10-06 | P1 #8 verified live at HEAD, but every role lane is over ration (ollama hard-capped mid-fire by this controller's own session) → PARKED-ON-LANE; ze... |
| 22 | 2026-10-06 | Gate-0 self-notice read built + judged PASS 87→91→93 as PR #1604; merge blocked by an inherited dev red (07e1a89bc) → PARKED-ON-CLOCK; P1 #6 parked... |
| 21 | 2026-10-06 | pi-runner pre-dirty fix LANDED: #1593 `c2bf04af3`, re-judged PASS 100 after the Actions incident cleared; ticket resolved [HARNESS] |
| 20 | 2026-10-05 | pi-runner pre-dirty fix built + judged PASS 86→85 as PR #1593; landing blocked by a GitHub Actions major outage → PARKED-ON-CLOCK [HARNESS] |
| 19 | 2026-10-05 | both P0 heads LANDED: heartbeat #1578 and rotate-log pair #1580 (after a Windows walk-up hang fix); 3 tickets resolved [HARNESS] |
| 18 | 2026-10-04 | rotate-log pair built + judged PASS 97 as PR #1580; parked on the same weekend TestOllamaQuota* red; #1578 re-probed still red [HARNESS] |
| 17 | 2026-10-03 | heartbeat fix pushed as #1578 and re-judged PASS 95; merge blocked by a weekend-only red in TestOllamaQuota* → PARKED-ON-CLOCK [HARNESS] |
| 16 | 2026-10-03 | heartbeat driver-root fix built + judged PASS 96; push blocked by the pinned scope guard, guard arm LANDED #1575 [HARNESS] |
| 15 | 2026-10-03 | controller HTTP 402 classified as capacity; pause no longer reads as a crash — LANDED #1549 [HARNESS] |
| 14 | 2026-10-02 | controller HTTP 402 proposal parked for D-FLEET-11; admission-bypass premise refuted [HARNESS] |
| 13 | 2026-10-02 | interrupted iteration 12 record recovered; heartbeat remains parked for D-FLEET-10 [ADMIN] |
| 12 | 2026-10-02 | heartbeat design Revision 4 after three quorum rounds; PARKED needs-human-review on reviewer-vs-measurement deadlock (D-FLEET-10) [HARNESS] |
| 11 | 2026-10-01 | heartbeat ticket parked on unavailable independent Agent evaluator lanes [HARNESS] |
| 10 | 2026-10-01 | pi runner types a provider quota refusal as `provider_quota` rc 19; stale-pin re-file of mission-base resolved [HARNESS] |
| 9 | 2026-09-30 | mission-base derives its base ref from origin/HEAD (stapledon's `main`); ticket resolved; iteration 8's record landed [HARNESS] |
| 8 | 2026-09-30 | paired rotate-log design parked after two quorum blocks; independent Sonnet review completed, compatibility decision D-FLEET-9 [HARNESS] |
| 7 | 2026-09-29 | approved stall-watchdog CPU arm merged; heartbeat design parked after two quorum blocks [HARNESS] |
| 6 | 2026-09-28 | iteration 5's kicker and sandbox fixes re-judged (PASS 92 / PASS 96) and combined in #1377; merge blocked on the inherited dev `lint` red [HARNESS] |
| 5 | 2026-09-28 | slot crashed at Gate 3b (API DNS error) with both fixes built and evaluated; no record written, recovered by iteration 6 [HARNESS] |
| 4 | 2026-09-27 | stall-watchdog CPU measured: `ps -S` blind on the rig, rusage separates drill from wedges; threshold to Mark (D-FLEET-7) [HARNESS] |
| 3 | 2026-09-27 | pi sandbox wiring parks for Mark (extension fails open); launchd suites run under an allowlisted env (built, PASS 97, merge blocked) [HARNESS] |
| 2 | 2026-09-27 | stall-watchdog descendant arm parks as policy; pi runner counts commits (built, PASS 97, merge blocked) [HARNESS] |
| 1 | 2026-09-26 | slot kill now reaps the controller's whole process tree (P0 #1) [HARNESS] |
| 0 | 2026-09-26 | charter ratified as written (attended, Mark) |
