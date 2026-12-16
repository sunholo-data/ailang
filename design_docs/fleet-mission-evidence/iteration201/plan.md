# Fleet 201 · D-FLEET-55 A · Bound the mission Go build cache

**Planner handoff for the harness lane, 2026-12-16.** Base `0113d79f889416da63e17632486b28dd2036a4a6`. Mark approved A as written on 2026-12-13 (fleet ledger line 225). Implement one age-based pass when the shared cache reaches the size threshold. The design's parked status predates the ruling. Preserve the two BLOCKED quorum records and the controller's round-two refinements. Scope is the legacy driver, its existing test, the in-place design and one release note. No new decision or deployment step for the executor.

## Diagnosis at this checkout

Commands and output supporting the line references are in the evidence appendix. The cache readings and suite baseline in the first bullet come from the controller. The planner did no live-cache scan.

* Around 20:40Z on 2026-12-16, `du -sk` measured 73,158,356 KiB (69.8 GiB), 31,215,316 KiB above 41,943,040. Today's sampled logs showed 60–67 GB. The pre-change fire-env suite took about 39 seconds outside the sandbox with 43 passed and 0 failed.
* The underlying policy gap is D3's reliance on Go expiry (design sections Problem Statement and Concurrency and limits). In `tools/launchd/mission-control.sh:2554–2569` the driver creates and exports the cache, runs bounded `du`, parses output without testing its status, truncates to GiB for display and comparison, then only notifies. Integer truncation still fires at an integer cap. The missing eviction step explains why sustained growth has no driver response beyond notices.
* The per-mission PID check at driver lines 83–107 and 2164–2167 cannot serialize different missions. Dry run exits at 2186–2248 and binary iteration execs at 2321–2329. Keep section (2) inside 2538–2667, after the slot trap at 2553 and before iteration pruning and the legacy controller (2957–2958). Leave the sole EXIT trap, PID handling, binary path and prune logic alone.
* `tools/launchd/test_mission_fire_env.sh:11–51,81–95,166–169` extracts the block and covers export, creation, size, threshold zero, unknown size, placement and trap count. Explicitly isolate inherited state because driver line 2590 accepts `STATE_DIR` for the adjacent prune.
* Use `design_docs/planned/v1_0_1/m-fleet-mission-gocache-bound.md:98–161,175–203` as the contract. Fleet authority at `design_docs/fleet-mission.md:91–120` and `tools/launchd/githooks/pre-push:16,32–33` cover all four files.

## Implementation decisions

| Choice | Reason and alternative rejected |
|---|---|
| Extend `tools/launchd/test_mission_fire_env.sh`, aiming for under 500 lines total. | Reuse the actual fire block, allocator, scratch repo and mutation override. A second suite would duplicate setup and require registration. `make/test.mk:75,85,145–168` already runs it. The driver has 3,284 lines and the test 174. The 800-line gate scans Go in internal and cmd (`make/code-health.mk:164–169`). Keep helpers local to section (2) so extraction works. |
| Keep `/usr/bin/find` literal in production. Intercept its exact budget and argv in the suite's existing `_mc_bounded` stub. | A PATH shim cannot intercept the absolute binary. A production override could redirect deletion. Only the timeout test substitutes a scratch executable at the stub boundary and invokes the real watchdog. |
| Use `$HOME/.ailang/state/mission-gocache.lock` and a single fd 9. | Stable path and inode cover all mission names. Per-mission files, PID checks, unlink-on-release and waiting locks fail the overlap requirement. |
| Keep the old size line and add structured trigger and outcome lines only when needed. | Preserve operator searches and quiet under-cap fires. Raw KiB distinguishes the boundary, fractional GiB helps operators, and recording free space avoids making unrelated disk usage a trigger. |
| Use `_mc_notify "$title" "$body" "mission-gocache" messages`. Exact base titles are `Mission ${MISSION_NAME}: mission Go cache still at or above cap` and `Mission ${MISSION_NAME}: mission Go cache trim failed`. | One stable title per mission and outcome lets failure through even after a breach. Variable sizes in titles defeat daily dedupe. Choose the existing messages-only route (driver 2460) because the default GitHub leg at 338–344 can still comment after inbox suppression. Leave shared notice code unchanged. |

## M1 · Day 1 · Implement one guarded pass and prove admission

Budget **245 added lines** (about 145 driver and 100 test). Files are `tools/launchd/mission-control.sh` and `tools/launchd/test_mission_fire_env.sh`. Dependency is the ruled design. `registry_reuse=none` for Bash driver integration with existing macOS tools. Start with the failing arms below. Finish all deletion guards before running a positive deletion case. Do not deploy M1 alone.

1. Amend section (2)'s comment to say D3 amended by D-FLEET-55 A. Preserve `export GOCACHE="$HOME/.cache/ailang-mission-go"` regardless of a trim skip. Require a nonempty absolute HOME. Resolve physical HOME with `CDPATH= cd -P -- "$HOME"` and `pwd -P` in a checked substitution. Refuse a linked root even if dangling. Create .cache if absent, refusing a dangling link. Validate the physical parent before creating a missing cache so mkdir cannot follow a redirected .cache. Verify the resulting directory with `pwd -P` equals exactly `<physical HOME>/.cache/ailang-mission-go`. Reject errors, empty results and mismatches before scanning. Keep a distinct root-link check and parent/root equality checks. Never remove the root.
2. Ensure the fixed state directory exists. Open `9>>"$HOME/.ailang/state/mission-gocache.lock"` only inside a subshell, acquire `/usr/bin/lockf -t 0 9` immediately, suppress expected contention stderr and check status. Return `skip reason=busy` on 75, `skip reason=lock-error rc=N` on other acquisition/open errors. Continue the fire without probes, waiting, retry, notice or unlocking by unlink. Hold the descriptor from before the first measurement through the last. Apply `9>&-` to **each** bounded call (du, df, find), leaving the owning shell's descriptor intact between calls.
3. Return a single well-defined stdout record from the locked function in command substitution, e.g. `class|legacyGB|triggerFields|outcomeFields`, using `-` for unused fields. Save rc immediately, sanitize separators/newlines and bound diagnostic tails. Treat missing/malformed results as logged errors. No eval, subshell variable handback, or `log` in captured stdout (driver 123 tees). Parent parses with `IFS='|' read -r ...`, logs and calls the notifier only after the subshell has exited. All paths return control to the fire. Use Bash **3.2.57** with `set -uo pipefail`, initialized locals, guarded indexed arrays or function positional arguments. No `declare -A`, `mapfile`, `${v,,}`, negative subscripts or unguarded empty array expansion.
4. Default `${MISSION_GOCACHE_NOTICE_GB-40}` only if unset. Validate ASCII decimal digits before arithmetic, accept zero and leading zeros in base ten. Reject empty, signed, fractional, expression-like or unrepresentable values with `invalid-cap`. Strip leading zeros and check length/value before conversion (largest cap for signed 64-bit multiplication is 8796093022207). Run `_mc_bounded 120 du -sk "$GOCACHE" 9>&-`. Save its rc immediately and check it even with numeric output. Require a single valid measurement with nonnegative, representable integer first field. Log `du-failed rc=N` or `du-invalid` and the old `? GB` on failed/invalid pre-measurement. These inputs, unsafe paths and lock problems are skips without deletion or notice. Compare **raw KiB** using `-ge` against `cap * 1048576`. For valid under-cap readings log only the existing size line. No free-space check can authorize a pass.
5. On breach capture start time, bounded `_mc_bounded 5 df -k "$GOCACHE" 9>&-` (available KiB, data row field 4) and the trigger. Failed/invalid df means `?` and a reason, with no change to admission. Enumerate existing immediate children using a quoted root and literal lowercase hex character classes twice under C locale. Require `-d` and `! -L` and compare each device number with the root via checked macOS `/usr/bin/stat -f %d`. A mount at a starting bucket needs this check in addition to `-xdev`. Skip foreign devices, fail closed and report stat errors. Recheck root safety before deletion. If no eligible bucket, log `noop reason=no-real-buckets` and the known remaining breach, no find. Keep the zero-threshold notice even here.
6. With eligible paths in a quoted, nonempty array issue precisely one direct call per fire.

```bash
_mc_bounded 60 /usr/bin/find -P "${buckets[@]}" -xdev -maxdepth 1 -type f \
  \( -name '*-a' -o -name '*-d' \) -mmin +4320 -delete 9>&-
```

   Never pass the cache root or a trailing slash on a link. No pipeline, `-exec rm`, delete subprocess, separate age scan, wipe, retry or second pass. Save rc and `MC_BOUNDED_OUT` **before** the next probe. Treat 124 as `timeout possibly partial`, other nonzero codes (including 125) and unexpected find diagnostics as failures. Preserve a short diagnostic even on a nominal zero exit. After **every attempted find**, including timeout, make exactly one more bounded du and df with the same budgets, compute remaining breach from raw KiB and elapsed seconds from `date +%s`. A bad post-du yields `remaining=unknown` and failure. Keep the original error too. Free-space errors alone are informational.

### Log and notice contract

Use the following templates without the timestamp added by `log`. Display whole truncated GiB only on the compatibility line. Use two decimal places for the new GiB fields. Use `?` for unavailable measurements and label their cause. The before line uses the initial reading.

```text
mission GOCACHE: <path> = <integer|?> GB
mission GOCACHE trim: skip reason=<reason> [rc=<n>]
mission GOCACHE trim: trigger=cap cap_kib=<n> before_kib=<n> before_gib=<n.nn> free_before_kib=<n>
mission GOCACHE trim: result=<ok|noop|failed> rc=<n|-> reason=<reason> after_kib=<n> after_gib=<n.nn> free_after_kib=<n> elapsed_s=<n> remaining=<yes|no|unknown> [detail=<diagnostic>]
```

Use `reason=timeout detail=possibly partial ...` with contiguous words `possibly partial`. For a no-op reuse the initial observations with `detail=no rescan` because no deletion was attempted. After release send **one** failure notice on a failed pass even if the cache fell below cap. Otherwise send the breach notice only when still at/above cap, including a no-op. A recovered pass is quiet. Put path, cap, window, before/after, reason and remaining status in the body. Advise inspection of the driver log and working set if pressure persists. Remove the obsolete never-cleaned statement and wipe advice. Use the existing UTC title stamp and duplicate handling (202–213, 282–348).

### Fixture discipline for both milestones

**The controller reruns this suite outside the sandbox. Any path escaping scratch HOME could delete real cache entries.** Never seed, touch, clean, probe for changes or put a sentinel in the real cache or real `~/.ailang/state`. Never run a live fire to validate deletion.

* Keep `mc_test_mktemp_d` and check success before use. Unset inherited GOCACHE, STATE_DIR, cap, slot roots and test overrides except the explicitly chosen driver copy. Set HOME and MISSION_WORKTREE_STATE to scratch before any invocation, including the TERM arm. Retain the prune arms' explicit scratch STATE_DIR overrides. For each new scenario use a fresh directory beneath `$T/home` as HOME, private `.ailang/state`, and a fixture only at `$HOME/.cache/ailang-mission-go`. Share it only across the paired fires of one scenario. Check physical HOME is inside the allocated tree before fixture setup and block execution. All redirected parents, link targets, temp files and fake executables stay there. Verify the fixed export in the extracted block before sourcing. Abort setup errors. No links to live trees.
* Retain the existing awk extraction and default stub behavior for old arms. Add a scenario mode with selectable mission name, per-fire logs and append-only call traces under scratch. Stub du/df results and rc in order using files across subshells. Record budget, command, argument boundaries, fd state and invocation counts **before** dispatch. Reject unexpected commands and paths. Allow real absolute find only on vetted scratch fixtures. Observe actual files, child continuation, logs, notices and call records. Require successful fixture creation, including canaries, and positive controls. No test that just greps driver text counts.
* Age regular files immediately before execution via `now=$(date +%s)` then `TZ=UTC touch -t "$(date -u -r "$((now-age_s))" +%Y%m%d%H%M.%S)" "$file"`. Keep boundary cases fast with stub probes. Record elapsed time and recreate the fixture if scheduling consumed the 30-second margin, at most once. Use explicit `date +%s` deadlines on every added wait, including readiness, process teardown, smoke and mutation drills. Reap only owned PIDs.

### M1 acceptance and mutation matrix

Each row names the arm that must fail on the indicated single change in a scratch copy of production. Run the common gates below.

| ID and arm | Required observation on clean code | Mutation → red arm |
|---|---|---|
| TST-GOCACHE-01 `cap_equal` | Unset cap, 41943040 KiB and healthy free space above 100 GiB, old `00/old-a` disappears. One find with budget 60, two du at 120 and df at 5, distinct before/after values, elapsed and remaining=no, no notice. | `-ge` → `-gt` on admission, or drop the after sample → `cap_equal` |
| TST-GOCACHE-02 `below_low_space` | 41943039 KiB, df stub would return 1 KiB. One size line, old eligible file present, no find, df, trim log or notice. | Lower trigger by 1 KiB or add low-space admission → `below_low_space` |
| TST-GOCACHE-03 `empty_buckets` | At cap with only non-hex dirs, no find, logged no-op and remaining=yes, one breach notice. Also keep existing cap=0 arm. | Remove empty-list branch or suppress no-op log → `empty_buckets`. Stub must reject zero roots before real find can default to cwd. |
| TST-GOCACHE-09 `bad_cap` | Empty, negative, decimal fraction, text, overflow all log invalid-cap. Zero and `0008` work as decimal controls. No invalid case deletes or notifies. | Substitute zero on invalid input → `bad_cap` |
| TST-GOCACHE-09 `bad_du` | rc=1 with numeric at-cap stdout, rc=124, empty and nonnumeric success each log reason and `? GB`, preserve old file, zero find/notice, no stderr. | Ignore du rc or coerce malformed success to at-cap → `bad_du` |

## M2 · Day 2 · Prove containment, failure recovery and contention

Budget **235 added lines** (about 205 in `tools/launchd/test_mission_fire_env.sh`, 24 design, 6 release note). Depends on M1. `registry_reuse=none` for shell fixtures reusing the existing watchdog and notifier. Run the same milestone gates below after the following arms and documentation edits. The runnable examples are the fixture arms. No Go dependency in the launchd suite. Together the milestones budget 480 lines over two days including rig validation. Recent driver changes of 104 and 118 additions inform the production estimate, with extra time for the deletion and concurrency tests.

**Timeout seam.** In the scratch stand-in source `tools/launchd/lib/lane-probe.sh` and preserve its actual `_mc_bounded` definition under a test-only name (rename only the function header via `declare -f` and checked substitution before installing the dispatcher). Assert the original call was `60 /usr/bin/find`. For `hung_find` alone dispatch to the real helper with 2 seconds and an absolute executable scratch Bash stub, forwarding predicates. Inherit fd state unchanged at this seam. Record the child's PID, start, `/dev/fd/9` open/closed state and an output marker, then `exec /bin/sleep 30` so the PID stays the direct child with no orphan. Use real `date` here. Capture rc, output and finish time. Bound the outside check to 10 seconds for 2 s budget, 2 s polling, 2 s grace, 2 s kill confirmation and scheduling slack (library 27–58). Fail if the child survives, the deadline expires or the marker never appeared. A later successful acquisition alone cannot prove fd closure.

**Contention.** Start one fixture driver in the background. At entry to its first bounded du signal ready and hold on a scratch release marker with a 10 s deadline. Launch a second named mission sharing that HOME while held. Require it to finish within 3 s before release, verify continued execution after sourcing, then release and reap the first. Verify the same lock inode survives and another fire measures. Bound ready and teardown separately. Distinguish bad lock setup with a scratch directory occupying the lock path. In the notifier stub independently open the same path and acquire a fresh descriptor lock immediately, recording success to prove ordering.

**Daily notices.** For the repeated-breach arm extract the actual `_mc_notice_title`, `_mc_notice_suppressed` and `_mc_notify` definitions from `$DRV` using anchored start through top-level closing brace. Set scratch STATE_DIR, MSG_FROM and NOTIFY_TIMEOUT. Freeze only the UTC timestamp request for those calls. Intercept `_mc_bounded ... env ... ailang messages send` at the stub, record title/body, accept a new title and return rc 1 with `MC_BOUNDED_OUT="duplicate message exists"` for the second identical stamped title. Simulate a configured issue with a dummy number and reject any GH invocation. Never execute env/ailang/gh for notices. Assert actual suppression log, no retries, spool or issue post. For other arms retain the recording notifier and capture all four arguments.

### M2 acceptance and mutation matrix

| ID and arm | Required observation on clean code | Mutation → red arm |
|---|---|---|
| TST-GOCACHE-04 `warm_refresh` | Age 259170 s (71:59:30) and 80 h then freshly touched entries survive alongside an old positive deletion control. | Drop `-mmin +4320` or use +4319 → `warm_refresh` |
| TST-GOCACHE-05 `bsd_boundary` | Real BSD find removes both `00/key-a` and `ff/key-d` at 259230 s (72:00:30) in one invocation. Verify exact -P, -xdev and predicates in the trace. | +4321, omit -d suffix alternative or remove -delete → `bsd_boundary` |
| TST-GOCACHE-06 `bucket_scope` | Mix valid old file with old root `root-a`, trim.txt, README, non-hex `zz/old-d`, non-entry, symlink file, directory `exec-d/nested-a` and linked hex bucket targeting a scratch canary. Only valid file goes. Assert exact starting path list excludes link and root, and -xdev is present. | Widen maxdepth to 2, expand to all dirs, drop symlink-bucket skip or remove -xdev → `bucket_scope`. The argv assertion independently catches redundant protections even when -P keeps the canary safe. |
| TST-GOCACHE-06 `root_refusal` | Separate scratch cases for symlinked root, dangling root and redirected .cache ancestor. Check specific reason, no scan or creation through links, intact old targets and no notice. | Remove explicit link refusal → `root_refusal` by reason. Remove physical path equality checks together → `root_refusal` on ancestor. |
| TST-GOCACHE-07 `hung_find` | Real watchdog rc 124 before deadline, PID gone, marker and timeout “possibly partial” logged. Exactly one after du/df pair falling below cap, failure title still sent after release. Next fire reacquires. | Ignore 124, skip after probe on timeout or gate failure notice on remaining=yes → `hung_find` |
| TST-GOCACHE-07 `fd_closed` | Same run, observe closed fd 9 in the executed stub and on entry to every bounded probe. Use a separate open-fd control to prove the observation works. | Remove `9>&-` from find or a probe → `fd_closed` |
| TST-GOCACHE-08 `two_missions` | First fire measures and trims once. Second logs busy, no probes or notices, reaches its body while first still holds lock. | Drop lock, move acquisition past du or key by mission → `two_missions` |
| TST-GOCACHE-08 `lock_error` | Lock open fails, reason logged, old file survives and fire continues without probes. | Suppress open-error handling → `lock_error` |
| TST-GOCACHE-09 `pass_errors` | Separate runs with failed df, nonzero find with diagnostic, zero find with diagnostic, bad after-du. df alone leaves trigger intact. Failures report original cause and send one failure notice even with unknown remaining. | Gate on df success, discard find output or treat unknown after-size as recovery → `pass_errors` |
| TST-GOCACHE-10 `daily_hot` | Two fires, same mission and UTC day, recent files only, first ends at cap and second above it. Each runs one pass and logs remaining=yes. Two identical stamped title attempts, one delivery and one suppression. Confirm post-lock notification. `hung_find` separately proves the failure title. | Include size in title, skip second pass, bypass duplicate check or use default GH channel → `daily_hot`. Notify inside lock → `hung_find` via notifier lock check. |

**Mutation procedure for M1 and M2.** Make one targeted change per scratch copy of the complete driver, verify the intended diff and syntax, then run `MISSION_CONTROL_UNDER_TEST="$copy" /bin/bash tools/launchd/test_mission_fire_env.sh`. Optionally select only the named new arms with a suite-only filter for speed. Require a positive arm count, clean baseline, the named assertion red and nonzero suite rc, then green on original. Record mutation, arm, diagnostic and rc. A setup failure, parse error, SKIP, absent tool, incidental timeout or unrelated failure proves nothing. Keep safety checks in the harness even for mutants. For missing/unsafe roots record the forbidden attempted invocation and fail without calling find. Never mutate the working driver for drills.

**Documentation.** In `design_docs/planned/v1_0_1/m-fleet-mission-gocache-bound.md` mark A implemented in place, cite the attended ledger, update dependencies, conditional headings, affected files, actual limits and implementation/verification sections. Distinguish historical proposal and old V-log from current evidence. Record arm names, measured results, exceptions and pending controller gates truthfully. Mark success boxes only when observed. Add `changelogs/unreleased/2026-12-16-fleet-mission-gocache-trim.md` starting with `### `, explaining trigger, retention, remaining breaches, notices and rebuild risk. The wording search below returned only driver lines 2557 and 2567. Leave skills, debugging guide, ledger, make wiring and shared libraries untouched.

## Gates for each milestone

Run these on clean production code after M1 and again after M2. Capture rc and output. Use a non-`/tmp` macOS TMPDIR so line 19 cannot skip. Require the previous assertions plus all named arms for the milestone to execute, zero failures, and no new ShellCheck findings. The planning checkout has ShellCheck and 82 baseline diagnostic lines in gcc format. Compare messages and codes against the base, allowing line shifts. Report absence explicitly if missing on the executing host.

```bash
/bin/bash tools/launchd/test_mission_fire_env.sh
bash -n tools/launchd/mission-control.sh
/bin/bash -n tools/launchd/mission-control.sh
/bin/bash -n tools/launchd/test_mission_fire_env.sh
if command -v shellcheck >/dev/null 2>&1; then
  shellcheck -f gcc tools/launchd/mission-control.sh tools/launchd/test_mission_fire_env.sh
else
  echo 'shellcheck absent from PATH'
fi
make test-launchd-drivers
```

Controller owns the full `make test-launchd-drivers` outside the sandbox and repeats the focused suite there. Any sandbox denial, including sockets or writes outside the worktree, is **UNINFORMATIVE UNDER SANDBOX**. Record the affected command and reason without grading it. Genuine failures remain blockers. Use `date +%s` deadlines around waits for all gates and distinguish a deadline from a completed test.

## Controller only · done-gate before rig enablement

1. Verify the installed launch paths and pin against the candidate SHA and the shared `origin/dev` route per charter 128–149. Do not edit a live script or reload jobs mid-iteration. Use an idle armed sibling's profile, with kill switch absent and no live PID, in a synthetic HOME with private state and cache. If none is available, use fleet under the charter's synthetic HOME procedure. Keep the profile/config and lane access needed for probes separate from all deletion fixtures. Never link the real state or cache. Use an absolute candidate script path, no worktree sweep, and no unpinned re-exec. Record the profile and both rc/logs. With `probe_home`, `profile`, `sha` and `driver` set, run each under a deadline.

```bash
env -i HOME="$probe_home" PATH="$PATH" USER="$USER" TMPDIR="$TMPDIR" \
  AILANG_WORKTREE_SWEEP=0 AILANG_DRIVER_PINNED="$sha" MISSION_PROFILE="$profile" \
  MISSION_DRY_RUN=1 /bin/bash "$driver"
env -i HOME="$probe_home" PATH="$PATH" USER="$USER" TMPDIR="$TMPDIR" \
  AILANG_WORKTREE_SWEEP=0 AILANG_DRIVER_PINNED="$sha" MISSION_PROFILE="$profile" \
  MISSION_DRY_RUN=1 MISSION_EXECUTOR_MODEL=codex:bogus MISSION_PROBE_TIMEOUT=10 \
  /bin/bash "$driver"
```

   Expect rc 0 and `DRY RUN ok` with `lanes=ok` then `lanes=DEGRADED(...)` showing the handoff. A yield is inconclusive. These runs exit at 2248 before 2538 and prove wiring only. Never remove the dry-run flag to exercise the block.
2. Repeat the focused and full gates. For an end-to-end pass use a **new disposable HOME** without any live symlinks. Use the same extracted block in a stand-in with private state, dummy fire ID, scratch log and recording notifier, retaining the real `lib/lane-probe.sh` watchdog, lock, du, df and `/usr/bin/find`. Keep slot release entirely in scratch. Use the fixed export path inside this HOME, old and fresh eligible files with allocated blocks, and threshold 0 to force one pass. Observe child export, before/after metrics, only old eligible entries gone, remaining breach and notice, then repeat below cap. Do not run the controller or any real sender.
3. In a separate disposable HOME prewarm a local dependency-free Go build with `GOTOOLCHAIN=local GOPROXY=off`, explicit `GOCACHE="$HOME/.cache/ailang-mission-go"` and scratch outputs. Verify `go env GOCACHE` and physical paths before aging a sample of actual bucket entries via UTC touch. Keep trim.txt fresh. Start repeated builds of the same target under a `date +%s` deadline, capture each status and verify actual build overlap during the same extracted threshold-zero real pass. Include an old deletion control and a recent survivor. Check logs, successful builds and a subsequent clean invocation reusing that cache. Retry an inconclusive overlap within a fixed deadline. Investigate any failure and **block release on reproducible concurrent build failures**. Capture evidence before disposing only the validated scratch trees. Confirm pinned reach after landing through the controller's normal route.

## Risks and non-goals

The lock serializes driver trims only. Go can refresh or remove an entry between inspection and unlink, or lose an entry between lookup and open. Expect occasional misses and possible extra work. Physical checks reduce traversal risk but cannot make concurrent path replacement atomic. Timeouts may leave partial results. A hot working set can stay above cap and growth can recur between fires. This is one pass per eligible fire, with no free-space trigger, hard quota, repeated sweep, or full cache wipe.

Ollama models, Hugging Face caches, World workspaces, `observatory.db`, and
the attended `~/Library/Caches/go-build` are outside this policy. Moving cache
ownership, trim and notice to the binary path is a separate change (V24).

## Evidence appendix · planner commands at base

Read-only observations. Each console block gives commands followed by their output in order. Line selection and width limits are in the commands. The driver export is the positive control for the lock and age search. The driver comment and body control the wording search. The descriptor probe opens an existing repository file read-only.

```console
$ git rev-parse HEAD; /bin/bash --version | head -1; command -v shellcheck; wc -l tools/launchd/{mission-control,test_mission_fire_env}.sh
0113d79f889416da63e17632486b28dd2036a4a6
GNU bash, version 3.2.57(1)-release (arm64-apple-darwin25)
/opt/homebrew/bin/shellcheck
    3284 tools/launchd/mission-control.sh
     174 tools/launchd/test_mission_fire_env.sh
    3458 total
```

```console
$ nl -ba design_docs/fleet-mission.md | sed -n '91p;93p;97p;128,136p;140p;143,145p;148p;225p' | cut -c1-111
$ grep -n '^| D-FLEET-55 |' design_docs/fleet-mission.md | grep -o 'ANSWERED — A ([^)]*)'
$ grep -nE '^(- \*\*Status|## (Solution|Concurrency|Testing|Success|Non-goals)|### Concurrency)' design_docs/planned/v1_0_1/m-fleet-mission-gocache-bound.md | cut -c1-86
    91	## Authority (the write scope — enforced by `tools/launchd/githooks/pre-push`)
    93	- **May change**, as an allowlist enforced by the guard: the loop harness (`tools/launchd/**`,
    97	  `design_docs/fleet-mission*`), plus support paths (`design_docs/**`, `changelogs/**`,
   128	- **Done-gate = the mission-loop-change skill's five-line pre-flight**: the surface that actually
   129	  runs was edited; reach was confirmed (pushed, since every mission runs the pinned `origin/dev`);
   130	  dry-run healthy **and** degraded (set `AILANG_DRIVER_PINNED=<sha>` so the pin cannot re-exec into
   131	  another copy, design V15); `make test-launchd-drivers` green; nothing reloaded mid-iteration.
   132	  **The fleet cannot dry-run itself mid-iteration** (its own overlap guard, driver :1895, yields
   133	  before the dry-run exit at :1908; iterations 9 and 15). Dry-run the patched driver under an idle,
   134	  armed sibling profile instead: `env -i HOME=$HOME PATH=$PATH USER=$USER TMPDIR=$TMPDIR
   135	  AILANG_WORKTREE_SWEEP=0 AILANG_DRIVER_PINNED=<sha> MISSION_PROFILE=<idle armed mission>
   136	  MISSION_DRY_RUN=1 /bin/bash
   140	  `MISSION_PROFILE=fleet` under a synthetic HOME instead: symlink every `~/.ailang/*` entry except `stat
   143	  AILANG_WORKTREE_SWEEP=0 AILANG_DRIVER_PINNED=<sha> MISSION_PROFILE=fleet MISSION_DRY_RUN=1
   144	  /bin/bash tools/launchd/mission-control.sh`.
   145	  The kill switch and pidfile then resolve to the empty synthetic `state/`, the real lanes still probe,
   148	- **Every mission runs `origin/dev` until Phase 3b** (`harness-stable`). A fleet push reaches all
   225	| D-FLEET-55 | RESOLVED | **May the mission driver age-trim its shared mission-only Go build cache, amen
ANSWERED — A (Mark, attended 2026-12-13 — the recommended option as written)
3:- **Status** — Planned. Build parked on an attended ruling on D-FLEET-55. Quorum BLO
98:## Solution Design if A is ruled
147:### Concurrency and limits
175:## Testing Strategy
190:## Success Criteria and Done-gate
199:## Non-goals
```

```console
$ d=tools/launchd/mission-control.sh
$ nl -ba "$d" | sed -n '38p;83p;89p;107p;123p;2164,2167p;2178,2179p;2186p;2248p;2321p;2329p;2530p;2538p;2553p;2559,2569p;2666,2667p;2957,2958p' | cut -c1-154
$ grep -nE 'lockf|[[:space:]]-mmin |^export GOCACHE=' "$d"
    38	set -uo pipefail
    83	STATE_DIR="$HOME/.ailang/state"
    89	  PIDFILE="$STATE_DIR/mission-control.pid"
   107	  PIDFILE="$STATE_DIR/mission-${MISSION_NAME}.pid"
   123	log() { echo "[$(date '+%F %H:%M:%S')] $*" | tee -a "$LOG"; }
  2164	if [ -f "$PIDFILE" ]; then
  2165	  oldpid=$(head -1 "$PIDFILE" 2>/dev/null)
  2166	  if [ -n "$oldpid" ] && kill -0 "$oldpid" 2>/dev/null; then
  2167	    log "previous iteration still running (pid $oldpid) — yield (next interval retries)"; exit 0
  2178	#   MISSION_PROFILE=<m> MISSION_DRY_RUN=1 MISSION_EXECUTOR_MODEL=codex:bogus \
  2179	#     MISSION_PROBE_TIMEOUT=10                                                 -> lanes=DEGRADED(...)
  2186	if [ "${MISSION_DRY_RUN:-0}" = "1" ]; then
  2248	  log "DRY RUN ok: mission=$MISSION_NAME repo-slug=$MISSION_REPO doc=$MISSION_DOC workdir=$REPO pidfile=$PIDFILE prefs=$PREFS timeout=${HARD_TIMEOU
  2321	if [ -n "${AILANG_MISSION_WORK_ITEM:-}" ]; then
  2329	  exec ailang mission iterate --work-item "$AILANG_MISSION_WORK_ITEM"
  2530	MISSION_FIRE_ID="${MISSION_NAME:-mission}-$(date +%s)-$$"; export MISSION_FIRE_ID
  2538	# --- MISSION SLOT FIRE ENV START ---
  2553	trap _mc_release_slots EXIT
  2559	export GOCACHE="$HOME/.cache/ailang-mission-go"
  2560	mkdir -p "$GOCACHE" 2>/dev/null || true
  2561	_mc_bounded 120 du -sk "$GOCACHE"
  2562	_mc_gocache_gb=$(printf '%s\n' "${MC_BOUNDED_OUT:-}" | awk 'NR==1 && $1 ~ /^[0-9]+$/ {printf "%d", $1/1048576; ok=1} END {if (!ok) print "?"}')
  2563	log "mission GOCACHE: $GOCACHE = ${_mc_gocache_gb} GB"
  2564	if [ "$_mc_gocache_gb" != "?" ] && [ "$_mc_gocache_gb" -ge "${MISSION_GOCACHE_NOTICE_GB:-40}" ]; then
  2565	  # _mc_notify date-stamps the title, so this arrives once per mission per day, not per fire.
  2566	  _mc_notify "Mission ${MISSION_NAME}: mission Go cache is ${_mc_gocache_gb} GB" \
  2567	    "GOCACHE=$GOCACHE is ${_mc_gocache_gb} GB (notice at ${MISSION_GOCACHE_NOTICE_GB:-40} GB). It is never auto-cleaned. If the disk is short, run
  2568	    "mission-gocache"
  2569	fi
  2666	_mc_prune_iter_state
  2667	# --- MISSION SLOT FIRE ENV END ---
  2957	  CONTROLLER_PID=$!
  2958	  printf '%s\n' "$CONTROLLER_PID" > "$PIDFILE"   # overlap guard reads this (per-attempt: retries refresh it)
2559:export GOCACHE="$HOME/.cache/ailang-mission-go"
$ nl -ba tools/launchd/mission-control.sh | sed -n '2248s/^.*\(lanes=.*\)$/2248 ...\1/p;2590p;2604p;2635p'
2248 ...lanes=$_dry_lanes | pin=$PIN_STATUS($PIN_DRIFT behind) | skill-sync=$SKILL_SYNC_STATUS"; exit 0
  2590	  local st="${STATE_DIR:-$HOME/.ailang/state}" name="${MISSION_NAME:-}"
  2604	  for d in "$st/${name}-iter"*; do
  2635	    if _mc_prune_iter_rm "$d"; then
```

```console
$ grep -rn 'never auto-cleaned\|never cleaned\|Never cleaned' tools/launchd docs .claude/skills | cut -c1-165
tools/launchd/mission-control.sh:2557:# make mission growth visible instead of silent. Never cleaned here: Go's own 5-day trim applies,
tools/launchd/mission-control.sh:2567:    "GOCACHE=$GOCACHE is ${_mc_gocache_gb} GB (notice at ${MISSION_GOCACHE_NOTICE_GB:-40} GB). It is never auto-cleaned. If the
```

```console
$ nl -ba tools/launchd/mission-control.sh | sed -n '202,203p;211,212p;282,283p;287p;308p;323,325p;336p;338,340p;343p;2460p'
$ nl -ba tools/launchd/lib/lane-probe.sh | sed -n '27p;30,33p;36,37p;43,44p;49p;52,58p'
   202	_mc_notice_title() {
   203	  printf '%s [%s]' "$1" "$(printf '%s' "$2" | cut -c1-10)"
   211	_mc_notice_suppressed() {
   212	  case "${MC_BOUNDED_OUT:-}" in *"duplicate message exists"*) return 0 ;; esac
   282	_mc_notify() {
   283	  local title="$1" body="$2" label="$3" channels="${4:-all}" _try rc=1 _rc=1 _ts
   287	  _ts="$(date -u '+%Y-%m-%dT%H:%M:%SZ')"
   308	      ailang messages send controlplane "$body" --title "$(_mc_notice_title "$title" "$_ts")" --from "$MSG_FROM"; _rc=$?; _out="$MC_BOUNDED_OUT"
   323	    if _mc_notice_suppressed; then
   324	      log "${label} notice already recorded for $(printf '%s' "$_ts" | cut -c1-10) — suppressed by the inbox dedupe, not retried"
   325	      rc=0; break
   336	      >> "$STATE_DIR/mission-${MISSION_NAME}-notice-spool.tsv" 2>/dev/null || true
   338	  if [ "$channels" = messages ]; then
   339	    :   # digest-carried (see the header): no issue comment by design
   340	  elif [ -n "${MISSION_GH_ISSUE:-}" ]; then
   343	    _mc_bounded "$NOTIFY_TIMEOUT" gh issue comment "$MISSION_GH_ISSUE" --repo "$MISSION_REPO" --body "$body" \
  2460	    _mc_notify "Mission ${MISSION_NAME}: executor/planner lane degraded" "$_deg_body" "lane-degradation" messages
    27	_mc_bounded() {
    30	  out_f=$(mktemp -t mc_bounded) || { MC_BOUNDED_OUT=""; return 125; }
    31	  ( exec "$@" ) >"$out_f" 2>&1 &
    32	  pid=$!
    33	  deadline=$(( $(date +%s) + secs ))
    36	      kill "$pid" 2>/dev/null
    37	      grace_deadline=$(( $(date +%s) + ${MC_BOUNDED_TERMINATION_GRACE:-2} ))
    43	      kill -9 "$pid" 2>/dev/null || true
    44	      grace_deadline=$(( $(date +%s) + 2 ))
    49	        wait "$pid" 2>/dev/null || true
    52	      return 124
    53	    fi
    54	    sleep 2
    55	  done
    56	  wait "$pid"; rc=$?
    57	  MC_BOUNDED_OUT="$(cat "$out_f" 2>/dev/null)"; rm -f "$out_f"
    58	  return "$rc"
```

```console
$ nl -ba tools/launchd/test_mission_fire_env.sh | sed -n '11p;17p;19p;21,22p;26p;34,37p;40p;51p;81,85p;88,89p;92,95p;166p;169p' | cut -c1-136
    11	DRV="${MISSION_CONTROL_UNDER_TEST:-$HERE/mission-control.sh}"
    17	T=$(mc_test_mktemp_d mission-fire-env) || exit 1
    19	case "$T" in /tmp/*|/private/tmp/*) echo "SKIP: TMPDIR is under /tmp; slot roots there are refused"; exit 0 ;; esac
    21	export HOME="$T/home" MISSION_WORKTREE_STATE="$T/state"
    22	unset MISSION_SLOT_ROOT GOCACHE
    26	awk '/^# --- MISSION SLOT FIRE ENV START ---/,/^# --- MISSION SLOT FIRE ENV END ---/' "$DRV" > "$T/block.sh"
    34	LOG="\$T_OUT/log"; MISSION_NAME=m; MC_DRIVER_ROOT="$ROOTDIR"
    35	log() { echo "\$*" >> "\$LOG"; }
    36	_mc_bounded() { shift; if [ -n "\${BOUNDED_FAIL:-}" ]; then MC_BOUNDED_OUT=""; return 124; fi; MC_BOUNDED_OUT=\$("\$@" 2>&1); }
    37	_mc_notify() { printf '%s|%s\n' "\$1" "\$3" >> "\$T_OUT/notices"; }
    40	. "$T/block.sh"
    51	  env T_OUT="$O" BODY="$body" "$@" /bin/bash "$T/driver.sh" 2> "$O/stderr"
    81	[ "$(cat "$O/child")" = "$want" ] && ok "child sees GOCACHE=$want" || bad "child GOCACHE" "$(cat "$O/child")"
    82	[ "$(cat "$O/goenv")" = "$want" ] && ok "go env GOCACHE agrees" || bad "go env GOCACHE" "$(cat "$O/goenv")"
    83	[ -d "$want" ] && ok "cache dir created" || bad "cache dir" "missing"
    84	grep -q "^mission GOCACHE: $want = 0 GB$" "$O/log" && ok "size logged" || bad "size log" "$(cat "$O/log")"
    85	[ ! -s "$O/notices" ] && ok "no notice under 40 GB" || bad "unexpected notice" "$(cat "$O/notices")"
    88	run notice ':' MISSION_GOCACHE_NOTICE_GB=0
    89	[ "$(cut -d'|' -f2 "$O/notices" 2>/dev/null)" = mission-gocache ] && ok "notice sent with label mission-gocache" || bad "notice"
    92	run dufail ':' BOUNDED_FAIL=1 MISSION_GOCACHE_NOTICE_GB=0
    93	grep -q "= ? GB$" "$O/log" && ok "logged '?'" || bad "du-fail log" "$(cat "$O/log")"
    94	[ ! -s "$O/notices" ] && ok "no notice on an unknown size" || bad "notice on unknown" "$(cat "$O/notices")"
    95	[ ! -s "$O/stderr" ] && ok "no stderr" || bad "stderr" "$(cat "$O/stderr")"
   166	p_pin=$(lineof 'lib/pin-root.sh" \]; then'); p_fire=$(lineof '^MISSION_FIRE_ID='); p_blk=$(lineof '^# --- MISSION SLOT FIRE ENV S
   169	[ "$(grep -c -E '^[[:space:]]*trap ' "$DRV")" = 1 ] && ok "the block's trap is the driver's only trap (nothing replaces it)" || b
```

```console
$ grep -nE 'tools/launchd/\*|design_docs/\*|make/test.mk' tools/launchd/githooks/pre-push
$ nl -ba make/test.mk | sed -n '75p;85p;145p;159p;167,168p'
$ nl -ba make/code-health.mk | sed -n '164p;167p;169p'
$ git log -3 --oneline --shortstat -- tools/launchd/mission-control.sh tools/launchd/test_mission_fire_env.sh | cut -c1-84
16:    tools/launchd/*|internal/mission/*|cmd/ailang/mission*|missions/*) return 0 ;;
32:    design_docs/*|changelogs/*|CHANGELOG.md|docs/*|.ailang/state/sprints/*) return 0 ;;
33:    internal/config/mission.go|make/test.mk) return 0 ;;
    75	LAUNCHD_SUITES := \
    85		tools/launchd/test_mission_fire_env.sh \
   145	test-launchd-drivers: ## Run launchd driver tests (pin-root + routing + notices + hook stdout, bash 3.2)
   159		@for f in tools/launchd/*.sh tools/launchd/lib/*.sh; do /bin/bash -n "$$f" || exit 1; done
   167	# Keep this shell-only: the bash-3.2 CI job deliberately has no Go toolchain.
   168		@/bin/bash tools/launchd/lib/run-suites.sh $(LAUNCHD_JOBS) $(LAUNCHD_SUITES) --serial $(LAUNCHD_SERIAL_SUITES)
   164	check-file-sizes: ## Check for files >800 lines (CI gate)
   167		for file in $$(find internal cmd -name "*.go" -not -path "internal/third_party/*"); do \
   169			if [ $$SIZE -gt 800 ]; then \
bf0607aca test(launchd): no-marker prune arm asserts empty stderr; sharpen keep-mark
 1 file changed, 1 insertion(+)
622e105b5 fix(launchd): iter-state prune honours a bounded .mission-keep marker
 2 files changed, 104 insertions(+), 5 deletions(-)
ace3b191f fleet i197 M2: an expired fleet idle record whose inputs still match runs
 1 file changed, 118 insertions(+), 6 deletions(-)
```

```console
$ /usr/bin/find -P tools/launchd -xdev -maxdepth 1 -type f -name 'mission-control.sh' -print
$ MANPAGER=cat man find | col -b | grep -A3 '^ *-mmin '
$ /bin/bash -c 'exec 9<CLAUDE.md; /usr/bin/lockf -t 0 9; echo lock=$?; (exec 8<CLAUDE.md; /usr/bin/lockf -t 0 8; echo busy=$?)'
$ /bin/bash -c 'exec 9<CLAUDE.md; bounded() { (exec /bin/bash -c "if [ -e /dev/fd/9 ]; then echo open; else echo closed; fi"); }; bounded 9>&-; bounded'
tools/launchd/mission-control.sh
     -mmin [-|+]n
	     True if the difference between the file last modification time
	     and the time find was started, rounded up to the next full
	     minute, is more than n (+n), less than n (-n), or exactly n
lock=0
lockf: 8: already locked
busy=75
closed
open
```

```console
$ shellcheck -f gcc tools/launchd/mission-control.sh tools/launchd/test_mission_fire_env.sh | awk '{n++} END {print "diagnostic lines", n+0}'
diagnostic lines 82
```
