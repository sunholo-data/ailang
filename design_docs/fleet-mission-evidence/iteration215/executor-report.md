# SonarCloud dev coverage, 21–22 December 2026

**Measured result.** The previous-version window (2026-12-21 12:51:32Z, 2026-12-22 09:22:35Z] contains **23,134 coverable lines, 7,372 uncovered, 15,762 covered (68.133%)**. Published at 2e9e27acb was 68.2%, a difference of −0.067 percentage points (pp). The 80% gate was missed by 11.867 pp.
**Inference.** The first red was driven by code extracted into leaf packages in #2872. The dominant final-window cause was #2874's package relocation, followed by #2883's CLI relocation and new shared packages. Most counted lines were existing implementation.

## 1. Method and controls

Read 925 JSON files (200,332 rows), selected SCM dates strictly after the first baseline and inclusive of the second, counted non-null hits in C (coverable) and zero hits in U (uncovered). Coverage = (C−U)/C. No condition terms for these Go lines. The supplied name-status predicts 926 eligible paths. The only missing snapshot is cmd/smoke-motoko/main.go (404 in errors.txt, Git shows two changed import lines). Its Sonar contribution is unknown.
Positive controls from internal/ops/coordinator/daemon_tasks_exec_run.go are line 27 (hit=1) and 53 (hit=0), both at 5e680b770 and both included in C, with only 53 in U. Negative controls are internal/ops/cli/access_approvals.go:20 (old date, hit=0) and internal/ops/eval_analyzer/design_generator.go:1 (new date, null hit), both excluded. Synthetic controls verify the lower and upper boundary inclusivity rules. All controls passed.
Run `python3 attribute.py` for the tables and Git move checks, or `python3 attribute.py --uncovered` for all 7,372 uncovered line numbers, grouped into ranges by SCM revision and current path.

## 2. Final-window attribution by SCM revision

| SCM revision | PR / Git subject (shortened) | C | U | Coverage |
|---|---|---:|---:|---:|
| d63b0e52f | #2872 Sprint 1 M0 metrics, M1 seams, M2 language build | 709 | 452 | 36.2% |
| 5e680b770 | #2874 M3a move 30 ops/message-plane packages | 22,054 | 6,604 | 70.1% |
| 3086e9ccc | Fleet mission loops, executor chain and benchmark suite to Claude 5.6 | 1 | 1 | 0% |
| e5adbb44a | #2883 M3b move ops CLI to internal/ops/cli | 328 | 315 | 4.0% |
| 5e92cf2a1 | #2886 one-word quorum verdict retry/reserve | 42 | 0 | 100% |
| Total | | 23,134 | 7,372 | 68.133% |

The other commits have zero final-window coverable lines by SCM revision. #2874 accounts for 95.3% of C and 89.6% of U.

## 3. Cumulative series (UTC)

Raw columns accumulate final snapshot C/U by SCM date. Adjusted columns omit current internal/ops/cli rows before #2883, when their Git paths were under excluded cmd/ailang. **Inference.** Adjusted values estimate past analyses using current hits.

| Git commit | UTC day/time | Raw C/U | Raw % | Adjusted C/U | Adj. % | Published |
|---|---|---:|---:|---:|---:|---:|
| 5b21bd406 | 21 12:39 | — | — | — | — | 84.4 pass (old window) |
| d63b0e52f | 21 15:29 | 709/452 | 36.25 | 489/232 | 52.56 | 52.6 |
| 409d88b39 | 21 16:33 | 709/452 | 36.25 | 489/232 | 52.56 | 52.6 |
| 5e680b770 | 21 18:41 | 22763/7056 | 69.00 | 22543/6836 | 69.68 | 69.6 |
| 4fa7da4be | 21 19:56 | 22763/7056 | 69.00 | 22543/6836 | 69.68 | 69.6 |
| c6efc146a | 21 21:24 | 22763/7056 | 69.00 | 22543/6836 | 69.68 | 69.6 |
| 2cfc786b3 | 21 21:28 | 22763/7056 | 69.00 | 22543/6836 | 69.68 | 69.8 |
| 5d2ff4644 | 21 21:32 | 22763/7056 | 69.00 | 22543/6836 | 69.68 | 69.6 |
| 3086e9ccc | 21 21:37 | 22764/7057 | 69.00 | 22543/6836 | 69.68 | — |
| e5adbb44a | 22 07:38 | 23092/7372 | 68.08 | 23092/7372 | 68.08 | 68.0 |
| 5e92cf2a1 | 22 08:01 | 23134/7372 | 68.13 | 23134/7372 | 68.13 | 68.1 |
| 7a85fb7cc | 22 08:23 | 23134/7372 | 68.13 | 23134/7372 | 68.13 | 68.1 |
| 2e9e27acb | 22 08:29 | 23134/7372 | 68.13 | 23134/7372 | 68.13 | 68.2 |
| 1ab502f94 | 22 11:24 | — | — | — | — | pass (new window) |

**Inference.** First two adjusted points round exactly to the published values. All later estimated red points are within 0.13 pp. Before #2883 the 220 d63b0e52f CLI lines and the one 3086e9ccc CLI line were excluded. After #2883 they enter along with the new M3b rows. #2874 also changes paths/exclusion prefixes and rewrites SCM attribution, so the historical denominator and hits cannot be recovered exactly from this snapshot. 4fa7da4be's delegation Go changes were in excluded cmd/ailang, and c6efc146a's changed Go lines have null hits in the snapshot. The 2cfc786b3 and 5d2ff4644 diffs are docs, and 7a85fb7cc and 2e9e27acb contain no coverable Go changes. Their published variation is unresolved. Historical hits or analysis inputs could differ. 63fcf394b and bdeb06d8e add no measured rows and have no supplied published result.

## 4. Directory breakdown (at most three directory components)

| Directory | C | U | Coverage | Directory | C | U | Coverage |
|---|---:|---:|---:|---|---:|---:|---:|
| internal/ops/coordinator | 8415 | 2995 | 64.4% | internal/ops/dispatch | 316 | 85 | 73.1% |
| internal/ops/executor | 5226 | 1168 | 77.7% | internal/embedder | 264 | 58 | 78.0% |
| internal/ops/eval_harness | 2165 | 535 | 75.3% | internal/ops/claudegateway | 294 | 44 | 85.0% |
| internal/ops/mission | 2013 | 488 | 75.8% | internal/ops/messaging | 61 | 43 | 29.5% |
| internal/ops/eval_analysis | 1112 | 347 | 68.8% | internal/ops/storage | 92 | 39 | 57.6% |
| internal/ops/eval_analyzer | 456 | 347 | 23.9% | internal/ops/accessapproval | 162 | 34 | 79.0% |
| internal/ops/cli | 294 | 281 | 4.4% | internal/policy | 18 | 18 | 0% |
| internal/clikit | 229 | 229 | 0% | internal/ops/riggate | 97 | 17 | 82.5% |
| internal/pkgmsg | 165 | 165 | 0% | internal/ops/daemon | 268 | 15 | 94.4% |
| internal/ops/observatory | 413 | 146 | 64.6% | internal/riglease | 20 | 3 | 85.0% |
| internal/ops/browser | 633 | 115 | 81.8% | internal/apiserver | 16 | 1 | 93.8% |
| internal/ops/websocket | 291 | 101 | 65.3% | internal/ai/ollama | 1 | 0 | 100% |
| internal/ops/feedback | 109 | 98 | 10.1% | internal/ai/openai | 1 | 0 | 100% |
| internal/ops/riglock | 1 | 0 | 100% | internal/runner | 2 | 0 | 100% |

## 5. Top 25 files and move evidence

All paths below start with internal/ops/. For the 24 M3a rows the original path was internal/ + the displayed suffix (all previously coverage-included). Git -M50% detects the listed renames. For CLI ops_pkg_hooks.go, Git shows d63b0e52f created it in excluded cmd/ailang, and e5adbb44a moved it (R095). Its SCM lines remain dated d63b0e52f. Test column gives renamed same-prefix tests, or package test count when there is no such file. Prefix matches show physical moves, with no assertion of execution or exact test coverage.

| # | Path suffix | C | U | SCM PR | Git similarity | Tests moved (examples/count) |
|---:|---|---:|---:|---|---:|---|
| 1 | eval_analyzer/design_generator.go | 334 | 334 | 2874 | 99% | 2 package tests, no matching name |
| 2 | coordinator/daemon_tasks_exec_run.go | 469 | 288 | 2874 | 99% | daemon_tasks_exec_run_test |
| 3 | coordinator/approval_processor.go | 384 | 243 | 2874 | 99% | 179 package tests, no matching name |
| 4 | coordinator/github_poster.go | 202 | 201 | 2874 | 99% | 179 package tests, no matching name |
| 5 | coordinator/task_chain.go | 348 | 185 | 2874 | 99% | task_chain_test, task_chain_agent_test |
| 6 | cli/ops_pkg_hooks.go | 178 | 178 | 2872 | 95% | 129 CLI tests, no matching name |
| 7 | coordinator/daemon_tasks_polling.go | 463 | 178 | 2874 | 99% | 179 package tests, no matching name |
| 8 | coordinator/daemon.go | 297 | 177 | 2874 | 99% | daemon_test, daemon_approval_test etc. |
| 9 | coordinator/daemon_tasks_exec.go | 319 | 175 | 2874 | 99% | daemon_tasks_exec_run_test, shutdown_test |
| 10 | coordinator/daemon_github.go | 181 | 174 | 2874 | 99% | daemon_github_repo_test |
| 11 | executor/codex/codex.go | 548 | 146 | 2874 | 99% | codex_test |
| 12 | coordinator/daemon_tasks_init.go | 243 | 143 | 2874 | 99% | 179 package tests, no matching name |
| 13 | eval_analysis/export_json.go | 384 | 131 | 2874 | 99% | export_json_{harness,matrix,split,sweet_spot}_test |
| 14 | executor/claude/claude.go | 496 | 126 | 2874 | 99% | claude_test, claude_auth_test |
| 15 | coordinator/daemon_http.go | 276 | 120 | 2874 | 99% | daemon_http_test |
| 16 | eval_analysis/loader.go | 122 | 106 | 2874 | 99% | loader_test, loader_chains_test |
| 17 | executor/pi/pi.go | 442 | 104 | 2874 | 99% | pi_test, pi_args_extensions_test |
| 18 | observatory/api_spans.go | 158 | 101 | 2874 | 99% | api_spans_chat_test |
| 19 | websocket/server.go | 291 | 101 | 2874 | 99% | server_test |
| 20 | coordinator/store_sqlite.go | 495 | 99 | 2874 | 99% | store_sqlite_test + 5 related |
| 21 | feedback/publisher.go | 109 | 98 | 2874 | 98% | publisher_package_test |
| 22 | executor/codex/daemon.go | 244 | 97 | 2874 | 99% | daemon_test, daemon_live_test, daemon_transport_test |
| 23 | executor/opencode/opencode.go | 435 | 97 | 2874 | 99% | opencode_test, compat_test, streaming_test |
| 24 | eval_harness/agent_runner_multi.go | 243 | 86 | 2874 | 99% | agent_runner_multi_test, agent_runner_multi_cost_test |
| 25 | dispatch/cloudrun/dispatcher.go | 309 | 85 | 2874 | 99% | dispatcher_test |

**Measured Git comparison.** Every M3a-attributed C row belongs to one of 185 Git-renamed files. Matching unchanged line sequences between the pre-M3a and final blobs finds 22,048 of 22,054 C and 6,598 of 6,604 U unchanged. For example, design_generator.go's diff changes one import and daemon_tasks_exec_run.go changes two imports. Across M3a, 742 _test.go files were renamed into internal/ops/. **Inference.** Sonar attributed old lines at these new paths to the move, making existing uncovered lines count toward the new-code gate.
**Initial red, #2872.** Of the 232 uncovered lines in the adjusted estimate, 139 are in pkgmsg. Its classify.go, schema.go and routing.go respectively contribute 66, 67, 6 U (extracted from internal/messaging/pkg_events.go, pkg_schema.go, pkg_routing.go, all old paths included). Messaging tests (pkg_schema_test, pkg_status_test) stayed in messaging, and pkgmsg has no own tests. embedder/embedder.go and config.go contribute 53+5 U (extracted from included internal/messaging/embedder.go and config.go). Five embedder test files moved. policy/credentials.go contributes 18 U, extracted from included internal/executor/envpolicy.go. No credential tests moved. CLI hooks were also extracted from cmd/ailang/pkg_msg.go and pkg_publish.go (excluded). The 178 U plus 42 U in ops_init.go enter only after #2883.
**M3b, #2883.** All 229 C in internal/clikit are uncovered. Git shows extractions from excluded cmd/ailang including normalize_args.go (52 U), shared_helpers.go/policy_check.go (helpers, 47 U), memory_limit_cgroup.go (41 U), routing_flags.go (38 U), configdriven_init.go (24 U). Corresponding normalize, memory, routing and config-driven tests remained in cmd/ailang. Clikit has no own tests. pkgmsg/schema_class.go (26 U) is extracted from excluded cmd/ailang/pkg_publish.go. The pkg_publish_classify_test moved to internal/ops/cli. New CLI register/shims wiring contributes 34+23 U, and exec.go/commands_eval.go add 3 U. Git records 129 CLI test renames in #2883.
**Exclusions.** sonar-project.properties always excludes cmd/ailang/** in this range. #2874 moves the existing internal/server/** and internal/storage/firestore/** exclusions to their internal/ops equivalents. internal/agentprompt/**, internal/devtoolsprompt/** and internal/docsearch/** remain excluded. There is no exclusion for internal/ops/cli/**, clikit or pkgmsg. CI uses per-package Go coverage (no -coverpkg, profile filtered to packages with TestGoFiles in make/coverage.mk). **Inference.** Tests left in caller packages can exercise extracted code without contributing hits to those leaf packages' reported coverage.

## 6. Counterfactuals and green check

| Final-window scenario | C | U | Coverage |
|---|---:|---:|---:|
| Exclude only internal/ops/cli/** | 22,840 | 7,091 | 68.954% |
| Full coverage of first 14 files above | 23,134 | 4,693 | 79.714% |
| Full coverage of first 15 files above | 23,134 | 4,573 | 80.233% |
| Full coverage of internal/ops/coordinator alone | 23,134 | 4,377 | 81.080% |

**Inference (counterfactual arithmetic).** With a fixed denominator, 2,746 additional hits are needed. The 14 largest U totals sum to 2,679, so even the best 14 files fail. The 15 largest sum to 2,799, proving 15 is minimum. At directory depth 3, coordinator alone (2,995 U) is sufficient and one directory is minimum. This assumes every uncovered new line in selected files is hit and all other hits are unchanged.

**Why green at 1ab502f94.** Git describe gives v1.3.0 at d63b0e52f and v1.4.0 at 2e9e27acb and 1ab502f94. CI computes sonar.projectVersion from git describe --tags --abbrev=0 and the configured previous_version period resets at a version change. Release 2e9e27acb changes std/VERSION and docs, with its published 68.2% still red. The supplied next baseline is 09:22:35Z. 1ab502f94 (11:24:04Z) changes five tools/finetune Python files only, outside sonar.sources=cmd,internal,prompts. **Inference.** The window reset left zero new coverable Go lines, so the new-code coverage gate passed without needing additional covered Go lines.
**Limits.** Historical Sonar snapshots, coverage profiles, precise treatment of the missing 404 file, and exact reasons for sub-0.13 pp adjusted discrepancies were unavailable. Current SCM revisions/hits and Git rename evidence support attribution, but exact past per-line hits and tests actually exercised cannot be measured. No repository files or Git state were modified. No network was accessed.
