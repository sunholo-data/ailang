# Fleet iteration 161 — guard temporary paths in launchd tests

Base `433529cd1`. Mark resolved D-FLEET-50 as A on 2026-12-01, authorizing the fleet to fix the harness defect it found and audit the other launchd suites. Iteration 155 recorded a commit, a local Git identity change, and an `origin/dev` ref move in the caller's checkout after temp creation failed. [Ruling](design_docs/fleet-mission.md#decisions-policy-rulings-the-fleet-may-act-on-hd-2a) · [Incident](design_docs/fleet-mission-evidence/iteration155/incident-disk-full.md)

## Design

Put a common allocator in `tools/launchd/lib/test-tmp.sh` with `mc_test_mktemp_d <label> [parent]` and `mc_test_mktemp_f <label> [parent]`, calling PATH-resolved `mktemp` with a `label.XXXXXX` template under the specified parent or `${TMPDIR:-/tmp}`. Require successful status, non-empty output and the requested existing type, then canonicalize directories with `CDPATH= cd -- "$path"` and `pwd -P` in a subshell and compare to the caller's `pwd -P`, printing only the validated path or returning nonzero with empty stdout and a reason-specific `FATAL:` on stderr if a check fails or the paths agree. Guard every consuming assignment explicitly, for example `T=$(mc_test_mktemp_d x) || exit 1` or `|| return 1` with propagation to the caller, because `exit` inside `$(…)` only exits that subshell and `local d=$(…)` masks the substitution status, so declare locals and assign separately. Source the helper before any CWD changes from a checked physical directory resolved using `BASH_SOURCE[0]` and `CDPATH=`, using `lib/test-tmp.sh` from `tools/launchd` and reaching the repo root via `..` from `scripts`, `../..` from `scripts/hooks`, or `../../../..` from `.claude/skills/<skill>/scripts`. Route directory and single-file allocations in the suites through the helper, including redirect, cleanup and Git inputs, and give the production installer a checked assignment and type check using its existing `err` path.

## Sites and changes

Lines refer to the base. Bare filenames are under `tools/launchd/`. **D** and **F** mean the shared directory and file entry points with an explicit caller status check. Keep existing parent placement when a suite specifies one and keep deliberate SUT failure handling.

| File and raw hit lines | Where the path goes | Change |
|---|---|---|
| `test_mission_base.sh:16` | `tmpdir` → `scratch_clone` / `scratch_clone_main` → Git, `cd`, state writes, `rm -rf` | D in `tmpdir`. Guard both clones' allocations, require a directory before Git or `cd`, propagate Git setup failures, and guard every outer clone/temp assignment, including chained ones. |
| `test_mission_worktree.sh:12` | Nested `cd`, EXIT `rm -rf`, fixture Git | D directly into `T` before any trap. |
| `test_mission_slots.sh:12` | Nested `cd`, `finish` EXIT `rm -rf`, fixture Git | D directly into `T` before any trap. |
| `test_mission_fire_env.sh:15` | Nested `cd`, EXIT `chmod -R` and `rm -rf`, fixture Git | D directly into `T` before any trap. End-to-end cleanup regression target. |
| `install_coordinator.sh:228` | Plist redirect, compare, print/install, `rm` | Keep its template and use `|| err "mktemp failed for coordinator plist"`, then require non-empty existing regular file before render. |
| `test_agents_skills_sync.sh:26,98` | Fixture writes and cleanup | D at both sites before `mkdir`. |
| `test_agy_lane.sh:11` | Fixture/log writes and EXIT `rm -rf` | D. |
| `test_codex_auth_profiles.sh:4` | HOME and stub writes, EXIT `rm -rf` | D. |
| `test_codex_controller_env.sh:15` | Extracted block writes and EXIT `rm -rf` | D. |
| `test_driver_notify.sh:118–1163` | State and spool dirs, trace/attempt/redirect files, `rm -rf` and `rm -f` | D for dirs and F for files at every allocation. Split status checks on multi-assignment lines and propagate failures through captured fixture functions. |
| `test_hook_stdout.sh:56` | Stub writes and EXIT `rm -rf` | D. |
| `test_mission_heartbeat.sh:13,205` | State and driver-extraction writes, cleanup, concatenated skill file | D through `tmpdir`, guarding every caller. Split `file=$(tmpdir)/basename` into checked allocation then append basename. F for the skill file. |
| `test_mission_idle_fingerprint.sh:3,13` | Worktree-local state/HOME and EXIT `rm -rf` | D with `$ROOT` parent at line 13. Line 3 is a comment. |
| `test_mission_iteration.sh:5` | HOME, project and trace writes, EXIT `rm -rf` | D. |
| `test_mission_kill_tree.sh:7` | PID/state files and EXIT cleanup | D. |
| `test_mission_lane_check.sh:15` | Fixture writes, Git and EXIT `rm -rf` | D. |
| `test_mission_pi_run_commits.sh:6` | Synthetic HOME, Git fixture, EXIT `rm -rf` | D. |
| `test_mission_pi_run_orphan_reap.sh:16` | Synthetic HOME, Git fixture, EXIT cleanup | D. |
| `test_mission_pi_run_provider_quota.sh:23` | Synthetic HOME and provider fixture writes, EXIT `rm -rf` | D. |
| `test_mission_pi_run_sandbox.sh:6` | Synthetic HOME and sandbox fixture, EXIT `rm -rf` | D. |
| `test_mission_pi_run_tool_stall.sh:13` | Synthetic HOME, Git fixture, EXIT `rm -rf` | D. |
| `test_mission_routing.sh:96,372,651,670,694` | Fixture writes and `rm -rf`, concatenated skill file and EXIT `rm -f` | Four D and one F. |
| `test_mission_scope_guard.sh:102,144` | Git fixtures and EXIT `rm -rf` | D at suite entry and in `record_repo`, preserving failure propagation. |
| `test_mission_triage_idle.sh:16` | Test state/logs and EXIT `rm -rf` | D. |
| `test_mission_workdir_sync.sh:9` | Fixture Git and EXIT `rm -rf` | D. |
| `test_ollama_quota_admission.sh:56` | Override file and EXIT `rm -rf` | D. |
| `test_pi_ext_args.sh:9` | Fixture writes and EXIT `rm -rf` | D. |
| `test_pin_root.sh:274` | Tool-list word used by `command -v` and symlink setup | No allocation. Retain the lookup and use it as a lint positive control. |
| `test_quorum_artifacts.sh:14` | Physical `cd`, synthetic HOME, fixture repos and writes | D directly, replacing the second normalization. |
| `test_secrets_scope.sh:7,214,295` | Suite/HOME/mutation fixture writes and EXIT `rm -rf` | D in all three places. Guard fixture allocation even in a function tested by `if`. |
| `test_skill_sync.sh:47` | Fixture writes, fixture `cd` and EXIT `rm -rf` | D before installing the traps. |
| `test_spawn_pin_hook.sh:21,181,196,236` | Fake HOME/PATH/state, logs, cleanup | D in `run_hook` and at three top-level sites. |
| `test_suite_env.sh:7` | Fixture writes and EXIT `rm -rf` | D. |
| `test_transcript_secret_scan.sh:11,601` | Shared lab and per-arm HOME/TMPDIR/state, traps | D twice, retaining the explicit parent and exit 2. |
| `scripts/test_mission_directives.sh:21` | Stub/state writes, EXIT `rm -rf` | D. |
| `scripts/test_mission_evidence_secret_scan.sh:17,53` | Suite and case fixture writes, `cd`, EXIT cleanup | D twice, retaining exit 2 and the case parent. |
| `scripts/test_mission_gate0_self_notices.sh:25` | Fixture writes, EXIT `chmod` and `rm -rf` | D. |
| `scripts/test_mission_ledger_provenance.sh:6` | Git, `cd`, EXIT `rm -rf` | D. |
| `scripts/test_mission_pi_run.sh:12` | Synthetic HOME, fixture Git and `cd`, EXIT `rm -rf` | D. |
| `scripts/test_mission_routing_models_check.sh:6` | Fixture writes and EXIT `rm -rf` | D with `$ROOT` parent, retaining exit 2. |
| `scripts/hooks/test_pre_push.sh:7` | `cd`, Git fixtures, EXIT `rm -rf` | D. |
| `scripts/hooks/test_git_health.sh:6` | Physical `cd`, Git fixtures, EXIT `rm -rf` | D, removing redundant normalization. |
| `scripts/hooks/test_install_hooks.sh:12` | Physical `cd`, Git fixtures, EXIT `rm -rf` | D, removing redundant normalization. |
| `.claude/skills/sprint-executor/scripts/test_cloud_branch_sync.sh:9` | `cd`, Git fixtures, EXIT `rm -rf` | D, retaining protection before entering the fixture. |
| `.claude/skills/sprint-planner/scripts/test_create_sprint_json.sh:7,25` | Top root and nested case, fixture Git/`cd`, EXIT `rm -rf` | D twice, retaining the case parent. |
| `.claude/skills/sprint-evaluator/scripts/test_ci_gate.sh:7` | Stub writes and EXIT `rm -rf` | D. |
| `.claude/skills/sprint-evaluator/scripts/test_check_acceptance_criteria.sh:9` | `cd`, throwaway repo/module writes, EXIT `rm -rf` | D. |
| `test_eval_park_set.sh:6` (standalone) | Fixture writes and EXIT `rm -rf` | D. |
| `test_rig_friction_digest.sh:8` (standalone) | Fixture writes and EXIT `rm -rf` | D. |
| `test_rig_model_health.sh:7` (standalone) | Fixture writes and EXIT `rm -rf` | D. |
| `test_rig_watchdog_bypass.sh:6` (standalone) | Fixture writes and EXIT `rm -rf` | D. |
| `test_rig_watchdog_kill_tree.sh:9` (standalone) | Redirect and source extracted functions, EXIT `rm -f` | F. |
| `test_rig_watchdog_lender.sh:11` (standalone) | Fixture writes and EXIT `rm -rf` | D. |
| `test_secrets_scope_dry_run.sh:6` (child) | TMPDIR, fixture writes, EXIT `rm -rf` | D. |
| `test_secrets_scope_spawn.sh:7` (child) | TMPDIR, fixture writes, EXIT `rm -rf` | D. |
| `tools/attended/test_codex_oauth_profiles.sh:5` | Synthetic profile paths and EXIT `rm -rf` | **REPORT**. Raw unchecked allocation before forming profile paths. |
| `tools/ci/test_require_checks.sh:9` | Physical `cd`, Git fixture, EXIT `rm -rf` | **REPORT**. Same-line exit handles nonzero status. Empty success could still enter the physical-`cd` path. |
| `scripts/test_worktree_sweep.sh:6` | Physical `cd`, worktree Git ops, EXIT `rm -rf` | **REPORT**. Same-line exit handles nonzero status. Empty success could still enter the physical-`cd` path. |
| `tools/eval/test_motoko_connection_probe.sh:6,460` (serial) | Fixture root and EXIT `rm -rf`, plus tool-list operand | **REPORT**. Allocation has a status check and no output validation. |
| `scripts/check_tmpfile_hygiene.sh:24` (separate gate) | Scratch directory for Make recipe scan | **REPORT**. Already checks allocation status. Fixed-`/tmp` recipe hygiene stays under its own gate. |

## Lint and regression suite

Add `tools/launchd/test_mktemp_guard.sh` to `LAUNCHD_SUITES`. Read the parallel and serial suite declarations from the repo-root `make/test.mk`, scope-filter the listed paths, and union them with `tools/launchd/test_*.sh` so standalone tests and child scripts are covered. Require successful enumeration, a nonempty Make list, a nonempty in-scope Make subset, and a nonempty final list of readable regular files. Print the scanned count and report actionable `file:line` failures. The helper is a library outside this suite list and owns the raw allocations. Keep the lint runnable with Bash 3.2 and system utilities on the Go-less CI job.

The lint checks literal shell command tokens, including `mktemp`, a path ending in `/mktemp`, and `command mktemp`, inside or outside substitutions. Track shell word boundaries, quotes and escapes while identifying comments, so a comment-only line or a trailing shell comment cannot trigger a violation or supply a fake `||`; keep scanning executable substitutions inside double quotes and ignore literal prose and tool-list operands. The only raw inline exception is a standalone assignment whose entire RHS is one direct `mktemp` substitution, followed on that physical line by `|| exit N` or `|| return N` with a literal nonzero exit status (1–255). Reject nested substitutions, appended paths, declaration builtins, and unrelated or nonterminal `||` branches, even with an exit later on the line. Use the shared helper for other shapes.

- **LINT-BAD** uses three fixture files containing `T=$(mktemp -d)`, `T=$(cd "$(mktemp -d)" && pwd -P)`, and `local d=$(mktemp -d)`. Each must fail at the offending line. Also check a nested variant with an outer `|| exit 1`, a `local` variant with a trailing guard, and a fake guard inside a comment.
- **LINT-GOOD** passes a raw `T=$(mktemp -d) || exit 1`, a checked helper assignment, comment-only and trailing-comment examples mentioning `mktemp`, and the tool-list operand shape from `test_pin_root.sh`.
- **LINT-LIST** proves the real list reaches both `test_mission_base.sh` and an external in-scope suite such as `scripts/hooks/test_pre_push.sh`. Also pass an empty manifest/list into the same scan path and assert nonzero with the empty-list diagnostic. Store fixtures under the guarded lab and scan them as text.
- **GUARD-STATUS**, **GUARD-EMPTY**, **GUARD-MISSING** and **GUARD-CWD** use separate PATH-shim modes that return 1 with no output, return 0 with one newline, return 0 with a nonexistent path, and return 0 with the sentinel spelled as `$sentinel/.`. Each must return nonzero with empty stdout and a matching stderr line, respectively `FATAL: … mktemp failed`, `… empty mktemp output`, `… not an existing directory` and `… caller directory`. The specific empty-output diagnostic proves that check ran even when the subsequent type check would also refuse.
- **GUARD-OK** uses real `mktemp` to verify the two entry points return the right existing types and that the directory is physical and differs from the caller. Exercise the file entry point under failing and wrong-type output as well.
- **BASE-E2E** runs the actual `test_mission_base.sh` so its first allocation passes through `scratch_clone`. **FIRE-E2E** runs the actual `test_mission_fire_env.sh` so it reaches the allocation before trap or skip. Run both with the exit-1 shim and require nonzero, the shared helper's mktemp-failure diagnostic with the respective allocation label, and the unchanged observations below. The shim records each invocation outside the sentinel, proving the arm actually reached allocation.

## Failure-injection isolation

1. With the shim absent, use the pristine guard to create a lab under `/tmp` and a fresh sentinel per run under the lab. Confirm with physical paths that the lab is below the physical `/tmp`, outside the caller's checkout, and that the sentinel is a proper child and finds no enclosing Git repo. Keep scripts, shim, captured output, Git observations and synthetic HOME/TMPDIR as siblings of the sentinel. Clear inherited Git redirection and config injection variables and provide a clean child env, including no `BASH_ENV` or `ENV`.
2. Before and after every injected run, from the parent, record sentinel existence and an exit-checked, sorted recursive listing including dotfiles. From the real checkout using its absolute path, record `git rev-parse --verify HEAD`, `git config --local --get user.email` and `git rev-parse --verify refs/remotes/origin/dev`. Preserve statuses with values, treating an unset local email (rc 1 with no output) and a missing remote ref as explicit observations. Compare snapshots and fail on any change; unexpected observation errors also fail. No seeded marker is needed in the sentinel, the real checkout or real HOME.
3. Use a child subshell whose first step is checked `cd -- "$sentinel"` and verify `pwd -P` matches it before installing the shim on PATH or invoking tested code by absolute path. Run only the chosen arm under injection, never `make test-launchd-drivers` with an injected PATH. For FIRE-E2E the physical `/tmp` placement makes the historical mutant take its existing skip after installing the destructive trap, so breakage can delete only the sentinel. The parent stays outside it, captures both streams and status, and cleans only its validated lab using the pristine guard.

## Mutation drills

Run each from the isolation harness against a fresh disposable copy of candidate sources with the necessary relative layout. Select the affected arm and keep the pristine helper available for lab creation. Record the mutation, failing assertion and exit status, then discard the mutated copy and rerun the arm on pristine sources. Run the behavior arm directly where applicable so the lint cannot be the only detector.

| Mutation | Arm that must fail |
|---|---|
| (a) Replace the shared call in `test_mission_base.sh`'s `tmpdir` with its base raw `mktemp` call | **BASE-E2E** must flag the missing guard diagnostic even if the outer caller propagates the raw failure and the snapshots stay unchanged. |
| (b) Restore `T=$(cd "$(mktemp -d)" && pwd -P)` in `test_mission_fire_env.sh` | **FIRE-E2E** must flag the lost sentinel and missing guard diagnostic. The base path can exit 0 via its skip. |
| (c) Drop the non-empty check in the shared allocator | **GUARD-EMPTY** must flag the lost empty-output diagnostic even if path validation still rejects the empty string. |
| (d) Drop the physical-path comparison against the caller's CWD | **GUARD-CWD** must flag acceptance of the sentinel alias. |
| (e) Replace lint enumeration with an empty file list | **LINT-LIST** must fail the live scan, which expects a nonzero audited count; the empty list itself must be rejected explicitly. |

## Milestones and gates

1. **Guard and priority sites.** Add and source the helper, migrate the four priority suites and harden the installer. Accept when both temp types pass real-allocation smokes, every priority allocation stops before Git or trap installation on failure, and the changed shell files pass `/bin/bash -n` and `shellcheck -S error`.
2. **Complete migration and enforce it.** Finish the table, add the suite and Make entry, then run all lint/guard/end-to-end arms and drills (a)–(e). Accept when each pristine arm passes, the designated arm kills each mutant, repo observations match in every run, and the live scan covers both Make-listed in-scope paths and standalone launchd suites. Repeat syntax and ShellCheck gates on the expanded patch.
3. **Verify and record.** Add `changelogs/unreleased/2026-12-01-launchd-suites-mktemp-guard.md` starting with `### Fixed — launchd suites fail safely when temporary path creation fails`. Require `make check-changelog` and `make test-launchd-drivers` rc 0 with the new suite reported, the three priority slot/worktree suites actually exercising their normal arms, and the controller's pinned-base result recorded alongside the candidate. Keep changes and gates within the iteration's write scope.

- Run `/bin/bash -n` and `shellcheck -S error` on every changed/new shell file, including the helper, installer and lint suite. Use `make -n test-launchd-drivers` for `make/test.mk` and `make check-changelog` for the Markdown fragment.
- For the no-new-finding gate, materialize comparable base (`git archive 433529cd1`) and candidate layouts under verification scratch. Run the same ShellCheck version/options on the same repo-relative shell paths at all severities using `-f gcc`. Strip line/column offsets, retain repo-relative path, SC code and message, sort with counts, and diff the multisets by path and code, checking message additions within a code too. An added file has an empty baseline. Require zero added findings and distinguish findings from a tool error. Fix regressions without adding suppressions just to pass the gate.
- Run the normal Make suite with a known writable non-`/tmp` macOS `TMPDIR` and the real PATH. Separately run the focused guard suite through `suite-env.sh` with TMPDIR unset to exercise the fallback. Smoke the installer only with synthetic config/home and `--dry-run` if exercising runtime behavior.

## Risks

- **Sourced or staged code.** SUT libraries retain their own allocation behavior. Source the new functions in the suite that owns the allocation, before fixture `cd` and PATH changes. If a fixture actually executes a copied suite, include the helper at the same relative path. Preserve arguments and status where fixture setup runs in a substitution, subshell or `if`.
- **Bash 3.2 and `set -e`.** Explicit status checks handle shells with or without errexit and conditionally invoked functions. Keep fixture setup diagnostics separate from deliberate SUT failures and register traps only after validated allocation. Avoid Bash 4 features.
- **Clean CI env and TMPDIR.** Resolve the helper from the invoking script, use the fallback when TMPDIR is unset, and retain explicit worktree/fixture-local parents. A non-`/tmp` temp root for the normal macOS verification avoids a green run made up of slot-related skips.

## Evidence from the pinned checkout

| Command run | Result |
|---|---|
| `git --no-optional-locks status --short --branch` and `git rev-parse --short HEAD` | `## HEAD (no branch)` and `433529cd1`. |
| `rg -n 'ANSWERED — A: the fleet may fix' design_docs/fleet-mission.md -o` and `cat design_docs/fleet-mission-evidence/iteration155/incident-disk-full.md` | Ledger line 204. Incident lists commit `85f617334`, local config and remote-tracking ref changes, and repairs. |
| `/bin/bash --version \| head -1` and `/bin/bash -c 'cd /tmp \|\| exit; x=$(cd "" && pwd -P); rc=$?; printf "rc=%s x=[%s]\n" "$rc" "$x"'` | Bash 3.2.57. `rc=0 x=[/private/tmp]`, measured without injection. |
| `nl -ba tools/launchd/test_mission_base.sh \| sed -n '1,205p'` and `rg -n 'mktemp\|trap\|finish\(|SKIP' tools/launchd/test_mission_{worktree,slots,fire_env}.sh` | Base lines 16, 20–41 and 44 show the wrapper, two Git setup functions and first unchecked caller. The other three show the nested allocations at 12, 12 and 15, with respective cleanup and `/tmp` skips immediately below. |
| `rg -n 'mktemp' tools/launchd -g '*.sh' -g '!test_*.sh'` and `rg -n '^(set \|.*RENDERED\|err\(\))' tools/launchd/install_coordinator.sh` | Other production raw calls have explicit failure branches, such as `pin-root.sh:73` → return 125 and `mission-worktree.sh:119` → exit 1. Installer line 228 is bare under `set -euo pipefail`; `err` is at 85 and `RENDERED` is used at 229, 234, 279–280, 297 and 301. |
| `sed -n '65,165p' make/test.mk`, `sed -n '911,954p' .github/workflows/ci.yml`, and reads of `tools/launchd/lib/{run-suites,suite-env}.sh` | Make lists 63 parallel plus one serial suite and invokes `run-suites.sh` at line 165; the runner uses `suite-env.sh`, whose `env -i` forwards TMPDIR only if set. CI names Bash 3.2, macOS and no Go. `getconf DARWIN_USER_TEMP_DIR` printed a non-`/tmp` path under `/var/folders`. |
| `rg -n '^(check-changelog\|check-tmpfile-hygiene):\|check_(tmpfile_hygiene\|changelog)\.sh' make/code-health.mk` and `rg -n 'mktemp' scripts/check_tmpfile_hygiene.sh` | Lines 198–203 identify fixed `/tmp` recipes and the separate gate. Lines 219–220 wire the changelog gate. The hygiene script's own line 24 already checks status. |
| `nl -ba tools/launchd/githooks/pre-push \| sed -n '12,34p'` | Harness and support cases include launchd, skill paths, mission scripts, hooks, changelogs and `make/test.mk`. The iteration's explicit write scope controls the REPORT rows. |
| `shellcheck --version`; `shellcheck -S error -f gcc` on the 45 Make-listed migration files plus installer, then on the eight additional test files | ShellCheck 0.11.0. Both batches rc 0. |

Inventory command run under Bash 3.2. The table gives its file/line results and the sinks inspected with `rg -n -B 1 -A 3 'mktemp' "$f"` and follow-up `rg -n 'trap|cd |git -C|rm -[rf]|tmpdir'` on the call sites.

```bash
/bin/bash -c 'for f in $(sed -n "/^LAUNCHD_SUITES :=/,/^LAUNCHD_SERIAL_SUITES/p" make/test.mk | grep -o "[A-Za-z0-9_./-]*\.sh"); do grep -n mktemp "$f" /dev/null; done'
```

Counting that listing with `cut -d: -f1 | sort -u | wc -l` and `grep -vcF '||'` printed 49 files, 99 lines and 76 lines without literal `||`; excluding the non-call tool-list row at `test_pin_root.sh:274` leaves 75. Three more rows are comments, two in notify and one in idle fingerprint. The serial check `rg -n 'mktemp' tools/eval/test_motoko_connection_probe.sh tools/launchd/test_mission_base.sh` printed lines 6 and 460 for the external suite and the positive base match at 16.

For the standalone comparison, iterated `rg -l 'mktemp' tools/launchd -g 'test_*.sh' | sort` under Bash, tested each path against the extracted Make list with `rg -xF "$f"`, and printed missing members with `rg -nH 'mktemp' "$f"`. It printed the eight standalone/child rows above and the known-member control printed `tools/launchd/test_mission_base.sh`. The call-site search `rg -n 'test_secrets_scope_(spawn|dry_run)\.sh' -g '*.sh' -g '*.mk' tools scripts .claude make` printed the two child invocations in `test_secrets_scope.sh:397,402`.
