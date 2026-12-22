# fleet-mission-status-archive — ITERATION INDEX

One line per iteration, newest first, covering the live log AND the archive.

**GREP THIS BEFORE PICKING WORK.** It is the cheapest way to find out whether
something has already been tried, and it is small enough to read in full — which the
log (2.8 MB, ~715k tokens) has not been for a long time.

Regenerated wholesale by `ailang mission rotate-log`, never appended to: an
append-only index drifts the moment an entry is edited, and an index that answers
confidently and wrongly is worse than none.

| # | date | what happened |
|---|---|---|
| 212 | 2026-12-21 | recovered iteration 211 and landed row 99 in #2857 as `d59fb4db2`. Stapledon notified. Row 100 remains open. [HARNESS] |
| 210 | 2026-12-20 | rows 97 + 98 `soft-deny:agy-executor-read_file` / `-write_file` LANDED and resolved. #2850 → `546751490` adds `tools/launchd/lib/agy-directive.sh` ... |
| 209 | 2026-12-19 | row 96 `resolver:evaluator-collision-assumes-executor-generator` LANDED and resolved. #2845 → `4327f064d` adds `resolve-role-spawn.sh evaluator --g... |
| 208 | 2026-12-18 | row 95 LANDED and resolved. PR #2829 was rebased onto dev for a fresh check set, went green on all 6 required checks, and squash-merged as `6c999c2... |
| 207 | 2026-12-18 | row 95 `slow:pi-run-untracked-fingerprint:per-file-hash` BUILT and judged, not yet merged — PR #2829 (`a25c7fc99` + judge follow-up `a01fe7a8d`) ha... |
| 206 | 2026-12-18 | ADMIN — dev unchanged since iteration 205 (`898853dc9`, 0 new heads, 0 new filings), so no new row-94 dev reading; recorded for the first time that... |
| 205 | 2026-12-18 | ADMIN — row 94 re-measured on the two dev heads since iteration 204, one Go tree: Linux `test` 632.2 s (96%) and 616.6 s (93%); macOS legs 753.6–80... |
| 204 | 2026-12-17 | ADMIN — row 94 re-measured on the three dev heads since iteration 203 (Linux `test` 446–615 s; macOS legs 480–875 s, 0 timeouts, 3 of 6 legs ≥94%; ... |
| 203 | 2026-12-17 | ADMIN — row 94 re-measured and D-FLEET-57 amended: the macOS `Build and Release` legs time `internal/pipeline` out at their own 900 s budget on dev... |
| 202 | 2026-12-17 | ADMIN — row 94 `ci:pipeline-package-timeout` escalated as D-FLEET-57: `internal/pipeline` hit 655.4 s = 99% of CI's 660 s required `test` budget on... |
| 201 | 2026-12-16 | row 91 LANDED — #2813 → `f7b2ef98c`: the shared mission Go cache is age-trimmed at its 40 GiB cap (D-FLEET-55 = A: files 72 h or older in the hex b... |
| 200 | 2026-12-16 | ADMIN — `ci:process-descendants-limitation-probe` RESOLVED under D-FLEET-46 = A (`ecaa1c789`, the probe step green on all 10 dev heads since); `ci:... |
| 199 | 2026-12-15 | `prune:iter-state-deletes-live-plan-scratch` LANDED + RESOLVED — #2758 → `742e731f3`: the driver's per-iteration state prune now honours a `<iter-d... |
| 198 | 2026-12-13 | `probe-false-green:pi-ollama-429-rc0` LANDED + RESOLVED — #2731 → `5c12e906f`: the pi lane probe now reads pi's NDJSON through the runner's own pro... |
| 197 | 2026-12-13 | `fleet:idle-precheck-woken-by-expiry-and-unrelated-ci` LANDED + RESOLVED — #2729 → `a3f3d261d` builds D-FLEET-54 = A: fleet idle record lives 7 day... |
| 196 | 2026-12-13 | `resolver:evaluator-reroute-ignores-over-ration` LANDED + RESOLVED — #2726 → `dd8affece`: the evaluator's generator-equals-judge reroute now skips ... |
| 195 | 2026-12-12 | NONE — the one open ticket (row 87) still waits on D-FLEET-54 and the D-FLEET-55 build on its ruling; directives, ledger and tickets unchanged sinc... |
| 194 | 2026-12-12 | NONE — the one open ticket (row 87) is ruling-gated on D-FLEET-54 and the D-FLEET-55 build waits on its ruling; directive channel and ledger unchan... |
| 193 | 2026-12-12 | disk ticket DELIVERED — one-off 72-hour trim freed 28 GiB of the mission Go cache (volume 94.8 → 123.1 GiB free), and the bounded policy went to Ma... |
| 192 | 2026-12-12 | idle-precheck ticket DESIGNED and PARKED on new ask D-FLEET-54 — design quorum BLOCKED twice on the only buildable part (absent required context), ... |
| 191 | 2026-12-11 | NONE — the 12 open tickets, the four OPEN rows and the directive channel are unchanged since 190 and none is workable; 190's `govulncheck` hand-off... |
| 190 | 2026-12-11 | NONE — the 12 open tickets, the four OPEN rows and the directive channel are unchanged since 189 and none is workable; new non-required `govulnchec... |
| 189 | 2026-12-10 | NONE — the 12 open tickets, the four OPEN rows and the directive channel are unchanged since 188 and none is workable; dev green on all 19 checks a... |
| 188 | 2026-12-10 | NONE — the 12 open tickets, the four OPEN rows and the directive channel are unchanged since 187 and none is workable; dev `lint` red at `7c7204fcd... |
| 187 | 2026-12-09 | 186 record PR #2697 rebased (patch-identical) and landed once attended `e9c211d98` cleared dev's required `checks` red; none of the 12 tickets is w... |
| 186 | 2026-12-09 | `skill:weekly-report-lookup-picks-copy-without-mission` LANDED + RESOLVED — #2689 rebased onto `803c49d9d` and merged as `92bde8879` (fix `a43ce905... |
| 185 | 2026-12-09 | NONE — #2689 still blocked only on dev's required `lint` (`os.Getenv` at `internal/executor/pi/args.go:103`, outside fleet scope), unchanged at `ae... |
| 184 | 2026-12-08 | `skill:weekly-report-lookup-picks-copy-without-mission` BUILT as #2689 — Gate 5's weekly opener now tries the driver pin's `mission-weekly-report.p... |
| 183 | 2026-12-08 | Gate-1 dev red from attended `4a0668a1e` — the fleet-scope half (`test_codex_quota_admission.sh` still pinned the old haiku executor rung) built, j... |
| 182 | 2026-12-08 | `recipe:codex-role-gocache-not-forwarded` LANDED + RESOLVED — #2679 → `f07a5b5b2`; `mc_codex_env_args` now forwards exactly `GOCACHE` and `GOMODCAC... |
| 181 | 2026-12-07 | D-FLEET-46 = A: RESOLVED `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (`acaf9a301`) — all three shapes green at `5219f456d`, the Windows walk t... |
| 180 | 2026-12-07 | `driver:late-kill-misreads-ff-pulled-record-as-landed` LANDED + RESOLVED — #2669 → `127f315dd`; a late-kill notice now needs the new log heading to... |
| 179 | 2026-12-07 | NONE — no input changed since 178 except 178's own resolved ticket leaving the set (13 open, no ruling, no directive); row 80's Windows walk test s... |
| 178 | 2026-12-06 | `idle-fingerprint:controller-inbox-ack-rewakes-next-fire` LANDED + RESOLVED — #2661 → `98162eb3d`; `--record` now keeps only the snapshot's inbox i... |
| 177 | 2026-12-06 | NONE — no input changed since 176 (same 13 tickets, no ruling, no directive); row 80's Windows walk test still fails at `89ed8fbbd`, row 78's sprin... |
| 176 | 2026-12-06 | `idle-fingerprint:own-record-merge-rewakes-nightly` LANDED + RESOLVED — #2647 → `48c8b60fc`; the idle fingerprint now hashes a nightly report's fai... |
| 175 | 2026-12-06 | NONE — the only changed input is dev's `docs-gate` going green (attended `69a8bf1ca` cleared 174's MDX red); row 80's Windows walk test still fails... |
| 174 | 2026-12-05 | NONE — new ticket `ci:pkg-docs-home-and-pkg-walk-windows-fixtures` (triage 77) is only partly fixed by attended `438904551`: `checks` is green, but... |
| 173 | 2026-12-05 | first NONE fire. No input changed since 172: no new ticket, directive or ledger flip, and every open ticket is gated on a ruling, an unclosed sprin... |
| 172 | 2026-12-04 | #2632 rebased onto a green dev and landed with the 167–172 records; re-screen of every RESOLVED ruling with an open ticket finds three tickets whos... |
| 171 | 2026-12-04 | D-FLEET-18 = A — RESOLVED `eval:motoko-connection-probe-orphaned` (kept, the fleet owns it; `b1942b7f9`): the ruling folded this ticket in and both... |
| 170 | 2026-12-04 | D-FLEET-46 = A — RESOLVED `ci:modelreg-qwen-slug-pricing-mismatch` (`cb6bb75be`): the attended fix gives `or-qwen3-8-27b` the `pi-or-qwen3-8-27b` r... |
| 169 | 2026-12-04 | D-FLEET-46 = A — RESOLVED `ci:agy-pin-test-home-isolation` (`cb6bb75be`): the attended fix swaps the hand-rolled HOME for `testutil.SetHomeDir`; th... |
| 168 | 2026-12-03 | D-FLEET-46 = A — RESOLVED `ci:verify-gap-map-workflow-wiring` (`cb6bb75be`): the attended fix is the ticket's own option 2, a one-target documented... |
| 167 | 2026-12-03 | D-FLEET-46 = A — RESOLVED `quorum:claude-p-ration-usage-429` (`0222baeb9`): after the fix 12 of 12 `@claude-p` quorum seats ran (6 stapledon) with ... |
| 166 | 2026-12-03 | D-FLEET-46 = A — RESOLVED the `ad2148b23` pair (`executor:3h-timeout-from-queue-and-unsliced-sprints`, `executor:timeout-loses-work-and-may-never-s... |
| 165 | 2026-12-03 | D-FLEET-46 = A re-check — none of the `509146d24` trio is resolvable: the 11-16 codex-lane fix is inert in prod (the cloud completion path never wr... |
| 164 | 2026-12-02 | LANDED #2580 (carrying #2578) as `6b460bdfd` — D-FLEET-50's temp-path guard and D-FLEET-49's fleet idle fingerprint are on dev after dev's `checks`... |
| 163 | 2026-12-02 | D-FLEET-46 = A bookkeeping — `quorum:gpt6-1-sol-openai-api-credits-exhausted` RESOLVED: with codex headroom back at 4.9pp, live 1-seat quorums seat... |
| 162 | 2026-12-02 | D-FLEET-49 = A built — the fleet gets an idle fingerprint (tickets, ledger statuses, directives, inbox, dev's required-check verdicts) promoted onl... |
| 161 | 2026-12-01 | D-FLEET-50 = A built — one guard (`tools/launchd/lib/test-tmp.sh`) for every launchd suite's temp paths, plus a lint; independent judge sonnet PASS... |
| 160 | 2026-12-01 | pick NONE — 21 open tickets, identical to iteration 159's set (independent judge sonnet NONE 80%); the fleet escalated the sixth D-FLEET-50 hold to... |
| 159 | 2026-12-01 | pick NONE — 21 open tickets, identical to iteration 158's set (independent judge sonnet NONE 72%); the judge's strongest objection is that D-FLEET-... |
| 158 | 2026-12-01 | pick NONE — 21 open tickets, identical to iteration 157's set (independent judge sonnet NONE 88%, after a round-1 objection that asked for the writ... |
| 157 | 2026-11-30 | pick NONE — 21 open tickets, identical to iteration 156's set (independent judge sonnet NONE 88%); dev HEAD `f3a55e2ff`, an attended push, fails th... |
| 156 | 2026-11-30 | pick NONE — `disk-full:rig-data-volume` was fixed ATTENDED (worktree slots M3 `74c1768e5` and M4 `ecc81d3c4`; attended `go clean -cache` at 08:58),... |
| 155 | 2026-11-30 | `driver:pin-fetch-ref-lock-race` LANDED + RESOLVED — #2502 → `eb013cc8f`, the driver pin retries its fetch once on a ref-lock race (independent jud... |
| 154 | 2026-11-30 | bookkeeping — a second mission (stapledon 130) filed `skill:idle-record-barred-on-degraded-no-pick-fire` (14 → 15 slots), measured into D-FLEET-45 ... |
| 153 | 2026-11-29 | pick NONE — 19 open tickets, identical to iteration 152's set on all 8 ticket fields (independent judge sonnet NONE 72%); no directive on #2445, no... |
| 152 | 2026-11-29 | pick NONE — 19 open tickets, identical to iteration 151's set on all 8 ticket fields (independent judge sonnet NONE 85%); no directive on #2445, no... |
| 151 | 2026-11-29 | pick NONE — 19 open tickets, identical to iteration 150's set on all 8 ticket fields (independent judge sonnet NONE 85%); no directive on #2445, no... |
| 150 | 2026-11-28 | pick NONE — 19 open tickets, byte-identical to iteration 149's set (independent judge sonnet NONE 86%); no directive on #2445, no ledger flip, no n... |
| 149 | 2026-11-28 | pick NONE — 19 open tickets, byte-identical to iteration 148's set (independent judge sonnet NONE 90%); no directive on #2445, no ledger flip, no n... |
| 148 | 2026-11-28 | pick NONE — 19 open tickets, byte-identical to iteration 147's set (independent judge sonnet NONE 88%); no directive on #2445, no ledger flip, no n... |
| 147 | 2026-11-28 | pick NONE — 19 open tickets, the same set iteration 146 left minus the one it resolved (independent judge sonnet NONE 90%); no directive on #2445, ... |
| 146 | 2026-11-27 | `idle-fingerprint:blind-to-nightly-rig-red` LANDED + RESOLVED — #2481 → `7b67c35b4`; this fire first killed the i145 judge's two surviving mutants ... |
| 145 | 2026-11-27 | `idle-fingerprint:blind-to-nightly-rig-red` BUILT + JUDGED — #2481 (independent judge sonnet PASS 82 → 88 after a test-only hardening round, 0 bloc... |
| 144 | 2026-11-27 | pick NONE — 19 open tickets, none routable (independent judge sonnet NONE 88%); no directive on #2445 and no ticket filed or re-seen since iteratio... |
| 143 | 2026-11-26 | `idle-fingerprint:record-eval-json-moves-head` LANDED + RESOLVED — #2473 → `216d6562b`; this fire first hardened its test against the i142 judge's ... |
| 142 | 2026-11-26 | `idle-fingerprint:record-eval-json-moves-head` BUILT + JUDGED — #2473 (independent judge sonnet PASS 88, 0 blocking, 17/17 mutations killed) exclud... |
| 141 | 2026-11-26 | #2463, #2466 and #2471 LANDED + RESOLVED — dev went fully green at `63b605cbc` (Release v0.62.1), so the D-FLEET-48 default ran: the stack was reba... |
| 140 | 2026-11-25 | `skill:rotate-log-index-only-targets-registry-workdir` BUILT + JUDGED — stacked on #2466 as #2471 (independent judge sonnet PASS 92, 0 blocking, 11... |
| 139 | 2026-11-25 | #2463 and the i138 branch REBASED + RE-JUDGED (independent judge sonnet PASS 90, all patches identical), NOT merged — dev went fully green at `7a61... |
| 138 | 2026-11-25 | `skill:mission-base-relative-path-records-driver-repo` BUILT + JUDGED — stacked on #2463 (independent judge sonnet PASS 90, 0 blocking); `mission-b... |
| 137 | 2026-11-24 | pick NONE — 20 open tickets, none routable (independent judge sonnet NONE 90%); triage 55 filed three of dev's required reds (`verify-gap-map` wiri... |
| 136 | 2026-11-24 | `publish:evidence-pack:no-secret-value-guard` BUILT + JUDGED — #2463 (independent judge sonnet PASS 84 → PASS 90 after two fix rounds, 0 blocking) ... |
| 135 | 2026-11-24 | `push:scope-guard:rebased-record-inherited-sibling-paths` LANDED + RESOLVED — #2456 → `18acb95b7` (independent judge sonnet PASS 92, 0 blocking); t... |
| 134 | 2026-11-23 | pick NONE — all 16 tickets ruling-gated, byte-identical to iteration 133 (independent judge sonnet NONE 90%); World 427 (20:16) ran undegraded (cod... |
| 133 | 2026-11-23 | pick NONE — all 16 tickets ruling-gated, unchanged from 132 except two more World occurrences on D-FLEET-45's ticket (12 → 14 slots; independent ju... |
| 132 | 2026-11-23 | pick NONE — all 16 tickets ruling-gated, unchanged from 131 except two more World occurrences on D-FLEET-45's ticket (10 → 12 slots; independent ju... |
| 131 | 2026-11-21 | pick NONE — all 16 tickets ruling-gated, byte-identical to iteration 130 (independent judge sonnet NONE 85%); World 422 recorded its idle fingerpri... |
| 130 | 2026-11-21 | pick NONE — all 16 tickets ruling-gated (independent judge sonnet NONE 82%); World 421 is a 10th slot of `skill:idle-record-barred-on-degraded-no-p... |
| 129 | 2026-11-20 | pick NONE — all 16 tickets ruling-gated (independent judge sonnet NONE 78%); World 420's idle snapshot is byte-identical to 419's (`dae8092b…`), a ... |
| 128 | 2026-11-20 | pick NONE — all 16 tickets ruling-gated (independent judge sonnet NONE 75%); World 418's idle snapshot is byte-identical to 417's (`0355e1e2…`), th... |
| 127 | 2026-11-20 | pick NONE — all 16 tickets ruling-gated (independent judge sonnet NONE 75%); World 416/417's new occurrences of `skill:idle-record-barred-on-degrad... |
| 126 | 2026-11-20 | `driver:idle-fingerprint-head-ignores-design-docs-verification` LANDED and RESOLVED — #2431 → `ff08818ae` (idle pre-check now excludes `design_docs... |
| 125 | 2026-11-19 | `pi:unowned-dirty-absolute-vs-relative-paths` LANDED and RESOLVED — #2411 → `224f1257f` (D-FLEET-33 A; the attended pi-assets sync `d2ee7dc03` clea... |
| 124 | 2026-11-19 | `quorum:codex-gpt-6.2-sol-not-allowlisted` RESOLVED as a ghost of `8e04a29c5` (stale rig binary; existing guard `TestCodexReviewerID_IsAnAllowliste... |
| 123 | 2026-11-19 | `gate0:self-notices-rc2-no-watermark-file` LANDED and RESOLVED — #2421 → `cf540337e` (PR CI 24/24, dev CI 18/18 green; independent judge sonnet PAS... |
| 122 | 2026-11-18 | D-FLEET-36 A + D-FLEET-38 A LANDED and RESOLVED — #2419 → `d2f2ec238` (PR CI 24/24, dev CI 18/18 green; fresh judge sonnet PASS 92, 0 blocking); do... |
| 121 | 2026-11-18 | D-FLEET-36 A + D-FLEET-38 A guard arm LANDED — #2413 → `55d336df7` (dev CI 18/18 green; iteration-120 judge PASS 93, merged diff byte-identical); f... |
| 120 | 2026-11-18 | D-FLEET-36 A + D-FLEET-38 A guard arm BUILT, not landed — rebuilt fresh as #2413 (supersedes draft #2108; judge sonnet PASS 93); merge waits on dev... |
| 119 | 2026-11-17 | D-FLEET-33 A BUILT, not landed — pi `unowned-dirty` relative-path fix on #2411 (judge sonnet PASS 93); merge waits on the attended `make pi-assets`... |
| 118 | 2026-11-17 | D-FLEET-25 A BUILT and LANDED — World-fork text #2396 → `ad1fdac57` (judge PASS 93) and the fleet-wide rulings ledger + report-only `ailang mission... |
| 117 | 2026-11-17 | row 13's two live probe flakes FIXED (#2385 → `b1942b7f9`, judge sonnet PASS 88); timer arm lost a SIGTERM before exec, lsof stub turned an empty l... |
| 116 | 2026-11-16 | D-FLEET-18 A guard arm LANDED (#2382 → `97e792147`, judge sonnet PASS 94); the fleet scope guard now admits the two motoko probe files; #2110 close... |
| 115 | 2026-11-16 | D-FLEET-26 A LANDED (#2368 → `89a28a09c`, judge PASS 88) after Mark's attended rulings; four ruling-directed ticket resolutions; record stack merge... |
| 114 | 2026-11-16 | idle — inputs byte-identical to iteration 113; all 27 tickets ruling-gated; independent sonnet judge NONE on the no-originating-ticket ground; week... |
| 113 | 2026-11-16 | idle — inputs byte-identical to iteration 112 after three capacity-paused days; all 27 tickets ruling-gated; independent minimax judge PICK (D-FLEE... |
| 112 | 2026-11-13 | idle — inputs byte-identical to iteration 111; all 27 tickets ruling-gated; independent sonnet judge NONE; nothing built or merged [ADMIN] |
| 111 | 2026-11-13 | pick NONE (inputs byte-identical to iteration 110; independent sonnet judge NONE); Gate 5 skill fix LANDED — harness share counts log headlines, #2... |
| 110 | 2026-11-13 | idle — inputs byte-identical to iteration 108 (iteration 109's one new ticket resolved); all 27 tickets ruling-gated; independent sonnet judge NONE... |
| 109 | 2026-11-12 | `orphan:pi-runner:own-pgid-children-survive-role-exit` LANDED — #2267 → `47b123139`, independent sonnet judge PASS 86 then PASS 91; ticket resolved... |
| 108 | 2026-11-12 | idle — inputs byte-identical to iteration 107; all 27 tickets ruling-gated; independent sonnet judge NONE; nothing built or merged [ADMIN] |
| 107 | 2026-11-12 | idle — inputs byte-identical to iteration 106; all 27 tickets ruling-gated; independent sonnet judge NONE; nothing built or merged [ADMIN] |
| 106 | 2026-11-11 | idle — inputs byte-identical to iteration 104 (iteration 105's one new ticket resolved); all 27 tickets ruling-gated; independent sonnet judge NONE... |
| 105 | 2026-11-11 | `tool-hang:pi-evaluator:stall-bound-below-single-test-run` LANDED — #2235 → `956af1ae6`, independent sonnet judge FAIL 68 then PASS 82; ticket reso... |
| 104 | 2026-11-11 | idle — inputs byte-identical to iteration 103; all 27 tickets ruling-gated; independent sonnet judge NONE after a first-party ticket-to-row re-deri... |
| 103 | 2026-11-10 | idle — inputs byte-identical to iteration 102; all 27 tickets ruling-gated; independent sonnet judge NONE; nothing built or merged [ADMIN] |
| 102 | 2026-11-10 | idle — inputs byte-identical to iteration 101; all 27 tickets ruling-gated; independent sonnet judge NONE; nothing built or merged [ADMIN] |
| 101 | 2026-11-10 | idle — inputs byte-identical to iteration 100; all 27 tickets ruling-gated; independent sonnet judge NONE; D-FLEET-43 exclusion grounded in the cha... |
| 100 | 2026-11-10 | idle — inputs byte-identical to iteration 99; all 27 tickets ruling-gated; independent sonnet judge NONE; nothing built or merged [ADMIN] |
| 99 | 2026-11-09 | idle — inputs byte-identical to iteration 98; all 27 tickets ruling-gated; independent sonnet judge NONE after a resumed re-derivation; nothing bui... |
| 98 | 2026-11-09 | idle — inputs unchanged since iteration 97; all 27 tickets ruling-gated; independent sonnet judge NONE; nothing built or merged [ADMIN] |
| 97 | 2026-11-09 | World's idle-record degraded-bar ticket designed; quorum BLOCKED twice; independent sonnet judge PARK-UPHELD; D-FLEET-45 parks it [HARNESS] |
| 96 | 2026-11-08 | instruction-only HOME-search design drafted; final quorum BLOCKED and independent MiniMax FAIL; D-FLEET-44 parks planning and execution [HARNESS] |
| 95 | 2026-11-07 | new triage HOME-search hang captured; PARKED-ON-LANE because independent evaluator probes exhausted; no judge verdict, implementation or ticket res... |
| 94 | 2026-11-07 | idle — independent MiniMax NONE after a fresh protocol-complete review; all 25 tickets ruling-gated, nine drafts preserved, no implementation or ru... |
| 93 | 2026-11-07 | D-FLEET-25’s remaining mechanism proposed in draft #2165; one GLM revision, re-quorum BLOCKED and independent MiniMax judge NEEDS-HUMAN-REVIEW; pla... |
| 92 | 2026-11-06 | idle — no buildable step; all 25 open tickets are ruling-gated and an independent sonnet idle-screen judge ruled NONE, as iteration 90 predicted; n... |
| 91 | 2026-11-06 | `driver:idle-fire-writes-full-block-report` LANDED and resolved — #2160 → `d08031597`, dev CI + Build and Release green (18/18): product missions n... |
| 90 | 2026-11-06 | D-FLEET-42 A's M3 built as a proposed diff — draft PR #2150 (`26b713887`), stacked on #2143, unmerged pending your ruling; a pinned dry-run now pro... |
| 89 | 2026-11-06 | D-FLEET-42 A's M2 wiring built as a proposed diff — draft PR #2143 (`7f1e13d5f`), stacked on #2141, unmerged pending your ruling; controller childr... |
| 88 | 2026-11-05 | D-FLEET-42 A's first step built as a proposed diff — draft PR #2141 (`4ea46f05e`), unmerged pending your ruling; a per-lane `secrets.env` scope lib... |
| 87 | 2026-11-05 | Gate 0's self-notice read now reports the driver's transcript-scan notices — #2132 → `7e9e9192b`; both public wordings are recognised, rows carry o... |
| 86 | 2026-11-05 | the transcript scan now matches only bytes written in the fire window — #2127 → `9ea8adcf4`; a byte-size baseline taken before the controller spawn... |
| 85 | 2026-11-04 | the transcript secret detector LANDED — #2122 → `26b35b081`; every legacy controller fire now scans the session files it wrote for `secrets.env` va... |
| 84 | 2026-11-04 | dev's required checks green again — the `.agents` mission-control mirror of `gate-3-triage.md` re-synced via #2116 → `981028c46`; ticket `ci:skill-... |
| 83 | 2026-11-04 | D-FLEET-18 A's guard step built as a proposed diff — draft PR #2110 (`875581f46`), unmerged pending your ruling; the fleet scope guard would admit ... |
| 82 | 2026-11-03 | D-FLEET-36 A and D-FLEET-38 A's shared first step built as a proposed diff — draft PR #2108, two independent commits (`bcf7f97ac`, `261fb3b64`), un... |
| 81 | 2026-11-03 | D-FLEET-25's shared mechanical sub-item built as a proposed diff — draft PR #2082 (`399cf799b`), unmerged pending your ruling; the stale "World is ... |
| 80 | 2026-11-03 | D-FLEET-21 option A built as a proposed diff — draft PR #2067 (`bdaad2825`), unmerged pending your ruling; Gate 3b's CI poll cap would go from 1800... |
| 79 | 2026-11-03 | D-FLEET-26 option A built as a proposed diff — draft PR #2065 (`edb099371`), unmerged pending your ruling; a codex controller's column-0 `ERROR: Se... |
| 78 | 2026-11-02 | D-FLEET-24 option A LANDED — #2053 → `3d9112bb9`; an attended ruling arrived mid-fire, while A was already built as a proposed diff; 7 `agent-tool`... |
| 77 | 2026-11-02 | `agent-tool:workspace-routing-discovery-timeout` folds into D-FLEET-24 (one codex-internal transport error on 10-02, recovered by `followup_task`, ... |
| 76 | 2026-10-31 | `executor-image:no-make-no-cc-cgo-tests` RESOLVED as a ghost of #1753 (`939beb6fd`) for the sprint-executor; the cloud sprint-evaluator still runs ... |
| 75 | 2026-10-31 | `coordinator:job-retry-success-dropped-after-failed-completion` folds into D-FLEET-39 (9 dropped retry successes since 10-01, 7 of them pi) and the... |
| 74 | 2026-10-31 | `skills:agents-copies-stale-non-mission` parks on D-FLEET-38 (16 of 27 copies rename-only, with broken `.Codex` paths) and the two codex-credential... |
| 73 | 2026-10-30 | `skill:design-doc-creator-grep-portability` parks on D-FLEET-36 (outside fleet scope; real at HEAD, fails only on GNU grep) and `sprint-evaluator:w... |
| 72 | 2026-10-30 | `skills:showcase-feature-discoverability` RESOLVED as a ghost of #1691 (`03263525c`) plus the attended #476 closure; `pi:openrouter:uncapped-max-to... |
| 71 | 2026-10-30 | two `gate0:watermark-*` tickets RESOLVED as ghosts of #1962 (`5ad75cad9`), judged PASS 88 by an independent sonnet evaluator; `stall:watchdog:slow-... |
| 70 | 2026-10-29 | `pi:provider-error:no-retry` LANDED — #2022 → `52e8958f0`, judged PASS 91 (round 2) by an independent sonnet evaluator; the retry was a ghost of #1... |
| 69 | 2026-10-29 | `gate0:session-protocol-deadlock:agent-policy-unset` LANDED — #2014 → `9ac96e78b`, judged PASS 93 (round 2) by an independent sonnet evaluator; pi ... |
| 68 | 2026-10-29 | `sprint-planner:template-make-test-changelog-filesize` LANDED — #2001 → `e29a42482`, judged PASS ~88–90 by an independent sonnet evaluator; a ghost... |
| 67 | 2026-10-28 | `pin-root:worktree-removed-mid-fire` LANDED — #1999 → `17ec65d68`, judged PASS 88 by an independent sonnet evaluator; the cause was fleet iteration... |
| 66 | 2026-10-28 | `gate5:controlplane-send-refused-local-store` LANDED — #1994 → `d95ead6af`, judged PASS 91 (round 2) by an independent sonnet evaluator; `pi:unowne... |
| 65 | 2026-10-28 | planner-lane fence parsing LANDED — #1977 → `7c5cc5d33`, judged PASS 90 (round 2) by an independent sonnet evaluator; two duplicate tickets resolve... |
| 64 | 2026-10-28 | `gate5:controlplane-assert-marks-read` LANDED — #1975 → `8f8294c4e`, judged PASS 91 (round 2) by an independent sonnet evaluator; ticket resolved i... |
| 63 | 2026-10-27 | dev's required-check red repaired — the sprint-evaluator `.agents` mirror re-synced, #1972 → `6094d2b33`, judged PASS 94 by an independent sonnet e... |
| 62 | 2026-10-27 | `quorum:oc-glm-5-3-output-cap-invalid` diagnosis half LANDED — #1966 → `0802749cb`, judged PASS 93 by an independent sonnet evaluator; policy half ... |
| 61 | 2026-10-26 | `quorum-reader:zsh-nomatch` LANDED — #1944 → `b7dd07599`, judged CODE ACCEPT 94 by an independent sonnet evaluator; ticket resolved; orphan iterati... |
| 59 | 2026-10-23 | watchdog fix #1937 recovered and ticket resolved; independent MiniMax RECOVERY_ACCEPT94/100;43 open [HARNESS] |
| 58 | 2026-10-22 | `routing-models-check:bold-colon-heading` LANDED — #1935 → `2debbb027`, independently judged PASS 93 by MiniMax; ticket resolved [HARNESS] |
| 57 | 2026-10-22 | `quorum-reader:zsh-nomatch` BUILT, merge PARKED on dev's inherited required red (D-FLEET-17) — #1932 head `6268fb0b8`, judged PASS 94 by sonnet; ti... |
| 56 | 2026-10-22 | `rotate-log:heading-parse-stapledon` RESOLVED as a ghost of #1912 (the rig binary is stale), judged CONFIRMED by sonnet; `quorum:claude-p-ration-us... |
| 55 | 2026-10-22 | `stall:watchdog:foreground-agent-and-wrong-transcript` BUILT, merge PARKED on dev's inherited required red (D-FLEET-17) — #1929 head `9d131c76a`, j... |
| 54 | 2026-10-21 | `routing-models-check:bold-colon-heading` BUILT, merge PARKED on dev's inherited required red (D-FLEET-17) — #1927 head `ec9e54a1e`, judged PASS 80... |
| 53 | 2026-10-21 | `routing:retired-codex-models-still-spawnable-natively` LANDED — #1922 → `d75ef77f5`, judged PASS 85 twice by sonnet; ticket resolved; D-FLEET-25, ... |
| 52 | 2026-10-21 | `quota:opencode-reported-as-a-pool` LANDED — #1917 → `9aebccf9b`, judged PASS 93 by sonnet; ticket resolved; the six `agent-tool` tickets parked on... |
| 51 | 2026-10-20 | `rotate-log:legacy-heading-format` LANDED — #1912 → `3b4d11759`, judged PASS 82 then PASS 90 by sonnet; ticket resolved [HARNESS] |
| 50 | 2026-10-20 | `probe:pi-duplicate-extension-discovery` LANDED — #1907 → `e5ab9f84f`, judged PASS 90 then PASS 91 by sonnet; ticket resolved [HARNESS] |
| 49 | 2026-10-20 | `crash:sprint-executor:sigbus-ram-tmp-full-make-test` ask 1 LANDED — #1905 → `3f9a0c092`, judged PASS 86 then PASS 87 by sonnet; ticket stays open,... |
| 48 | 2026-10-19 | `skill:design-scaffold-hardcodes-owning-repo` + `sprint-skill:estimated-loc-zero-is-placeholder-sentinel` resolved as GHOSTS — already fixed by #15... |
| 47 | 2026-10-19 | `rotate-log:status-archive-structural-header` LANDED — orphaned iteration 46's #1877 verified and merged → `f048d6fa9`, judged PASS 93 by sonnet; t... |
| 45 | 2026-10-17 | `mission:index-regenerate-needs-rotatable-archive` + `rotate-log:index-regen-drops-orphan-rows` LANDED — #1870 → `2061f445e`, judged PASS 90 by son... |
| 44 | 2026-10-16 | `skill:gate4-status-stamp-shape-unprescribed` LANDED — #1866 → `91d5d6390`, judged PASS 94 then PASS 97 by sonnet; ticket resolved; D-FLEET-21 file... |
| 43 | 2026-10-16 | `skill:gate3b-ci-poll-exceeds-foreground-bash` LANDED — #1853 → `a8042fa3f`, judged PASS 90 by sonnet (round 2, after a PASS 74 with a blocker); ti... |
| 42 | 2026-10-16 | `worktree:native-background-terminal-marker-missing` LANDED — #1843 → `51f9ecb29`, judged PASS 86 by sonnet (round 2, after FAIL 66); ticket resolv... |
| 41 | 2026-10-15 | the blocked stack LANDED — #1824 → `514ca3bc3`, #1839 (ex-#1825) → `10cb2fae0`, #1840 (ex-#1828) → `7c10ce00d`; 4 tickets resolved [HARNESS] |
| 40 | 2026-10-15 | stack recovery rechecked; PARKED on D-FLEET-17, independent fresh-context Sol judge PASS 95 for disposition only [ADMIN] |
| 39 | 2026-10-14 | P2 #15 slot verdict UNCLASSIFIED made reachable — built and judged PASS 91 by sonnet (round 2); stacked on #1825, BLOCKED on dev's required reds; G... |
| 38 | 2026-10-14 | P2 #14 quorum artifact dir designed, quorum'd, built and judged PASS 90 by sonnet — stacked PR on #1824, BLOCKED on the same dev required reds [HAR... |
| 37 | 2026-10-14 | no landing possible — #12 still BLOCKED on dev's required reds (owner V1 disabled); #13 reproduction measured (B gone, A + an untracked timer flake... |
| 36 | 2026-10-14 | P2 #11 ghost-resolved (`08ce76f30`); P2 #12 quorum salvage built and judged PASS 88 by sonnet — PR #1824 BLOCKED on an inherited required red on de... |
| 35 | 2026-10-13 | P2 #10 Gate 0 ledger provenance LANDED — #1815 `130486515`, judged PASS 92 by sonnet (round 2); ticket resolved [HARNESS] |
| 34 | 2026-10-13 | Phase 3a skill-resolution spike MEASURED — P1–P3 answered with controlled marker skills, judged PASS 88 by sonnet; Phase 3b mechanism parked for Ma... |
| 33 | 2026-10-12 | P1 #9 exit-path notices bounded and store-scoped LANDED — #1791 `e7dd6c127`, judged PASS 90 by sonnet; ticket resolved; P1 tier exhausted [HARNESS] |
| 32 | 2026-10-12 | P1 #8 quorum zero-signal guard LANDED — #1767 `a5f9af982`, judged PASS 95 by sonnet; ticket resolved; orphans 30/31 credited [HARNESS] |
| 29 | 2026-10-09 | native evaluator unavailable → PARKED-ON-LANE (external native capability); documented independent fallback, no runtime fix [HARNESS] |
| 28 | 2026-10-08 | P1 #8 candidate designed, PARKED-ON-LANE — native Sonnet/Opus unsupported; declared independent judge lanes refused; no implementation [HARNESS] |
| 27 | 2026-10-08 | P1 #6 main-checkout ff-only auto-sync LANDED — #1647 `15d47b5dc` (D-FLEET-15 = A), judged PASS 91 by sonnet; ticket resolved [HARNESS] |
| 26 | 2026-10-08 | P1 #7 gate0 self-notice read LANDED — #1604 `59c3e6a55`, re-judged PASS 96 on the merged head (minimax); ticket resolved; record #1636 landed [HARN... |
| 25 | 2026-10-07 | `blocking=all` codex-controller role-env ticket LANDED — #1635 `0ceb1db01`, judged PASS 93; ticket resolved [HARNESS] |
| 24 | 2026-10-07 | native role admission failed → PARKED-ON-LANE; no independent evaluator, nothing landed [ADMIN] |
| 23 | 2026-10-06 | P1 #8 quorum guard verified live at HEAD but ALL role lanes over ration (ollama hard-capped mid-fire by the controller's own session) → PARKED-ON-L... |
| 22 | 2026-10-06 | Gate-0 self-notice read BUILT + judged PASS 87→91→93 as PR #1604; merge blocked by an inherited dev red (07e1a89bc, V1's lane) → PARKED-ON-CLOCK; P... |
| 21 | 2026-10-06 | pi-runner pre-dirty fix LANDED — #1593 `c2bf04af3` after the Actions incident cleared, re-judged PASS 100 (minimax); ticket resolved (39 → 38) |
| 20 | 2026-10-05 | pi-runner pre-dirty fix BUILT + judged PASS 86→85 as PR #1593; landing blocked by a GitHub Actions major outage → PARKED-ON-CLOCK |
| 19 | 2026-10-05 | both P0 heads LANDED — heartbeat #1578 `c55ca4398` and rotate-log pair #1580 `e7628b05e` (after a Windows-hang fix); 3 tickets resolved (41 → 38) |
| 18 | 2026-10-04 | rotate-log pair BUILT + judged PASS 97, PR #1580 PARKED-ON-CLOCK on the same weekend red as #1578; heartbeat #1578 re-probed still red |
| 17 | 2026-10-03 | heartbeat fix PUSHED as #1578, re-judged PASS 95; merge BLOCKED by a weekend-only red in `TestOllamaQuota*` (outside the diff) → PARKED-ON-CLOCK; t... |
| 16 | 2026-10-03 | heartbeat fix BUILT + judged PASS 96, push-blocked by the pinned scope guard; guard arm LANDED #1575 `adab9b7d9`; ticket stays open, pushes next fire |
| 15 | 2026-10-03 | controller HTTP 402 classified as capacity — LANDED #1549 `27dab5bb4`, evaluator PASS 95; ticket resolved |
| 14 | 2026-10-02 | controller capacity ticket verified; narrow 402 proposal PARKED on D-FLEET-11, no implementation |
| 13 | 2026-10-02 | iteration12 record recovered with separate Agent judge; heartbeat remains parked on D-FLEET-10 |
| 12 | 2026-10-02 | heartbeat design advanced to Revision 4 across three quorum rounds, then PARKED needs-human-review on a reviewer-vs-measurement deadlock (D-FLEET-1... |
| 11 | 2026-10-01 | heartbeat ticket PARKED-ON-LANE; independent evaluator unavailable in the requested Agent tool |
| 10 | 2026-10-01 | `pi-runner:quota-429-reported-as-empty-worktree` LANDED in [#1424](https://github.com/sunholo-data/ailang/pull/1424) (`94524a6fc`), independent eva... |
| 9 | 2026-09-30 | `mission-base:hardcoded-origin-dev` LANDED in [#1418](https://github.com/sunholo-data/ailang/pull/1418) (`cb7c51c8e`), independent evaluator PASS 1... |
| 8 | 2026-09-30 | paired rotate-log design PARKED · D-FLEET-9; quorum BLOCKED twice, independent Sonnet technical checkpoint PASS, implementation score UNMEASURED |
| 7 | 2026-09-29 | D-FLEET-7 stall-watchdog M2 merged in [#1399](https://github.com/sunholo-data/ailang/pull/1399) (`ce1c0639f`), independent evaluator PASS 88; merge... |
| 6 | 2026-09-28 | iteration 5's two fixes **re-judged (PASS 92, PASS 96) and LANDED in [#1377](https://github.com/sunholo-data/ailang/pull/1377) (`eec86ca4f`)**; bot... |
| 4 | 2026-09-27 | P0 #2 M1 **measured**. On the rig, `ps -S` cannot see reaped-child CPU; `proc_pid_rusage` separates the drill from both wedges. Threshold returns t... |
| 3 | 2026-09-27 | P0 #4 **PARKED (D-FLEET-6: fix needs `tools/pi-extensions/**`)**, plan committed; P1 #0 driver-env scrub **built, evaluated PASS 97, merge blocked ... |
| 2 | 2026-09-27 | P0 #2 **PARKED (policy, D-FLEET-4)**; P0 #3 commit-blind half **built, evaluated PASS 97, merge blocked on the inherited dev red** ([#1329](https:/... |
| 1 | 2026-09-26 | **P0 #1 LANDED**, `driver:slot-kill-leaves-orphan-descendants` ([#1325](https://github.com/sunholo-data/ailang/pull/1325), `e3dadcd07`) |
| 0 | 2026-09-26 | **charter RATIFIED as written** (Mark, attended) |
