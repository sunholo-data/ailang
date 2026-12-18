# M-FLEET-MISSION-GOCACHE-BOUND

- **Status** — Option A implemented in fleet iteration 201. Mark approved A as written on 2026-12-13. The quorum log records both BLOCKED rounds and the controller's round-2 refinements. [D-FLEET-55 ledger](../../fleet-mission.md#decisions-policy-rulings-the-fleet-may-act-on-hd-2a)
- **Target** — v1.0.1.
- **Priority** — P2, based on the recovered headroom and the potential for recurrence.
- **Estimated** — 1–2 days for Option A, including rig validation.
- **Dependencies** — D-FLEET-55 = A, resolved. The legacy macOS driver uses BSD `find`, descriptor-mode `lockf`, the existing bounded command helper and the messages notifier.
- **Ticket** — `disk:rig-data-volume-94pct-mission-gocache-at-cap`, filed by Mark on 2026-12-11. Fleet iteration 193.

## Problem Statement

The ticket recorded 59 GiB free at 94% used and about 39 GB in the mission Go
build cache. The sampled driver logs repeatedly show 39 GB, just below the
notice threshold. The driver monitors size and leaves expiry to Go's roughly
120-hour retention window. See V1–V3 and V9. Driver-log timestamps (V9, V28)
are local time (UTC+1); every other time in this doc is UTC.

D3 ratified a mission-only cache with a 40 GB notice and “never auto-cleaned.”
A full wipe can remove entries during another build. The driver exports
`~/.cache/ailang-mission-go`, bounds `du -sk` at 120 seconds and notifies at
`MISSION_GOCACHE_NOTICE_GB` (default 40). Its “GB” label represents whole GiB.
See V1, V2 and [M-MISSION-WORKTREE-SLOTS](../v0_64_2/m-mission-worktree-slots.md#design-freeze).

D-FLEET-51 records that D3 superseded loop auto-clean. D-FLEET-46 covers the
prior attended disk repair and closure of verified fixes. The ticket permits
the one-off trim. Automation needs a new attended ruling. See V4 and the
[fleet ledger](../../fleet-mission.md#decisions-policy-rulings-the-fleet-may-act-on-hd-2a).

### Controller measurements from this fire

| Reading | Before the one-off at 2026-12-12 06:23Z | After the one-off |
|---|---|---|
| Data volume | 90% used, 99,457,180 KiB free (94.8 GiB) | 87% used, 123.1 GiB free |
| Mission cache (`du -sk`) | 41,779,044 KiB (39.8 GiB) | 12,176,512 KiB (11.6 GiB) |
| Cache files | 83,335, totaling 42.5 GB by file size | 42,579 files removed under `00`–`ff` with the trial's 72-hour cutoff. The trim kept 23,095 files from the last 24 hours. |

The controller's interactive `find` function uses embedded bfs. It produced
the trial trim and the overlapping pre-trim bands below, in decimal GB.
The fleet launchd PATH resolves to BSD `/usr/bin/find`. The controller's
47/49/60/71/73-hour fixtures matched only h73 with `-mtime +2` and
`-mmin +4320` in both implementations. The designer independently reproduced
the BSD results. The old trial selected the 72-hour band. See V13.

| Age at scan | Size | Files |
|---|---:|---:|
| At least 48 hours | 32.8 GB | 48,893 |
| At least 72 hours | 30.6 GB | 42,698 |
| At least 96 hours | 21.3 GB | 25,579 |
| At least 144 hours | 0.0 GB | 1 |

The controller's immediate post-trim `stat` tally was 2.62, 1.74, 4.03, 1.29,
1.34 and 0.73 GB in successive 12-hour bands from 0 to 72 hours, with no
regular entry older than 72 hours at bucket depth. The evaluator later found 119
older files inside Go's executable `*-d/` directories (one level deeper), which a
depth-limited `find` never reaches and Go's own trim handles; other old files it
counted had simply aged past 72 hours since the trim. The bands sum to 11.75 GB retained. Subtracting from
42.5 GB gives an estimated 30.75 GB (28.6 GiB) of file bytes reclaimed, close
to the pre-trim 30.6 GB band. The measured `du` drop was 28.2 GiB of allocated
cache blocks. The 06:26Z check measured 11.6 GiB in the cache and 121.9 GiB
free. The revision scan measured 0.41 GB aged at least 72 hours. Go's own trim
runs at 24-hour intervals with a 120-hour limit plus one hour of slack and
best-effort mtime refresh on use. See V3, V8, V10 and V26.

## Goals

- Reclaim older mission cache entries when the cache reaches the size cap.
- Keep recently used entries and log recovery, elapsed time and remaining breaches.
- Serialize the drivers' trim passes and bound the work of each pass.

## Historical proposal against D3

| Option | Cost | Failure mode |
|---|---|---|
| **A. Age trim in the driver** | A bounded scan when the cache reaches the 40 GiB cap, with rebuilds for older evicted entries. No free-space trigger (V28). Set a 72-hour window with `/usr/bin/find -mmin +4320`, based on the trial's measured cutoff. | Hot entries and growth between fires can keep the cache above the trigger. A tool failure or timeout can leave a partial trim. Another build can race the age check. |
| **B. Full `go clean -cache` at the size trigger** | Reclaims the most space from the mission build cache and makes subsequent builds cold for every mission using it. See V1, V6 and V11. | The wipe can remove fresh entries and their directories during a running build, including files the build is about to open. |
| **C. D3 as ratified** | Keep the notice and have an operator trim on demand. | Free space can fall below the ticket's 59 GiB between attended checks, and recovery depends on someone acting on the notice. |

**Recommendation** A with a 72-hour window and the size cap as the only
trigger. Round 1 of this doc also proposed a 100 GiB free-space floor. It is
dropped: the cache read 37–39 GB on every fire from 12-11 15:08 to 12-12 07:19
while free space moved from the ticket's 59 GiB to 94.8 GiB, so the volume swing
came from consumers this policy does not touch (V28). A floor would fire
repeatedly on pressure the trim cannot cure. Cap-only steady state: Go keeps
about 120 hours of entries (V3); the trim cuts that to 72 hours whenever the
cache reaches 40 GiB, which the trial measured as about 40 → 12 GiB.
**Note:** at the ticket's own reading (39.8 GiB, which the driver logs as
"39 GB") this cap would not yet have fired. It bounds the cache's growth; it
does not act on the volume's free space. A free-space floor is a separate ask
if you want one, and V28 shows it would mostly be chasing other consumers.
**Default if unanswered** C. D3 stands until Mark rules.

### Historical draft ledger row

```markdown
| D-FLEET-55 | OPEN | **May the mission driver age-trim its shared mission-only Go build cache, amending the “never auto-cleaned” clause of D3?** **A (recommended)** — under the mission overlap guard and a cache-wide lock, apply a 72-hour window to files in the cache's hex buckets with `/usr/bin/find -mmin +4320` when the cache reaches the 40 GiB notice threshold (no free-space trigger: the volume's swings came from other consumers). Bound the pass and log before/after sizes and failures. Reuse of older entries may require rebuilding. **B** — wipe the mission build cache at the size trigger with `go clean -cache`. Every mission's next build is cold and a running build can lose cache files. **C** — keep D3's notice and trim attended on demand. Disk pressure can recur between checks. **Default if unanswered** — C. Build A only on an attended ruling; if A is ruled, the build is filed as a new ticket citing this row and the design. Note: at the ticket's own 39.8 GiB reading the cap would not yet have fired; A bounds cache growth, not the volume's free space. | Filed iteration 193 from `disk:rig-data-volume-94pct-mission-gocache-at-cap`. [Design, controller measurements, and verification](planned/v1_0_1/m-fleet-mission-gocache-bound.md). |
```

## Implemented solution

1. Keep the work at the existing notice block, after the mission overlap
   guard and before this driver's controller starts. The legacy overlap
   check reads a per-mission PID file, and the PID is published later. Use an
   exclusive cache-wide overlap lock for this block before measuring or
   trimming. See V6.
2. Use a single lock file in `~/.ailang/state/` for the fixed cache, independent
   of mission name. Open it on a descriptor in a subshell and acquire an
   immediate lock with macOS `lockf` in descriptor mode. Keep the same inode
   across runs. Release it when the subshell and its workers close the
   descriptor, and close it for the bounded children (`9>&-` on the
   `_mc_bounded` call) so the watchdog never holds the lock. The subshell
   returns a single structured record on stdout after the final probe.
   If two missions arrive together, the loser logs a busy skip
   and continues. The next admitted fire measures again under the lock.
   Treat a lock error as a logged skip. See V12.
3. Use the existing bounded `du -sk` on the cache path. Read the existing
   notice threshold as a non-negative integer in GiB (40 when unset) and compare
   raw KiB. At or above the cap, run one pass. Below the cap, keep the existing
   size log. An invalid cap or invalid initial `du` skips deletion. A bounded
   `df -k` records available space before the pass and after any attempted
   deletion. If no real `00`–`ff` bucket exists, reuse the initial measurements
   and log a no-op.
4. Require the physical cache root to match the fixed mission path under
   the physical home directory. Enumerate existing real `00`–`ff` buckets on
   the cache filesystem with Bash 3.2. Skip symlinked buckets and refuse a
   symlinked cache root. Run `/usr/bin/find -P` over the eligible
   buckets with `-xdev`, depth at most one, `-type f`, a Go `-a` or `-d`
   entry name, and `-mmin +4320` evaluated in the same pass as `-delete`.
   The absolute executable path and minute predicate pin the 72-hour cutoff.
   Keep the root, `trim.txt`, non-entry files, links and directories. The
   Go source also handles executable directories. See V3 and V13.
5. Budget 60 seconds for the deletion command, plus bounded before/after
   probes (`du` up to 120 seconds and `df` up to five seconds each). The
   trial's whole sequence (two `du -sk`, two `df`, a count and a delete of
   42,579 files) took 10 seconds (V29), so 60 seconds is about six times the
   measured cost of the largest pass so far.
   Call `_mc_bounded` on `/usr/bin/find` directly with in-process deletion and no
   shell pipeline or deletion children. Its watchdog signals the direct
   child. Check the return code and diagnostics. Record timeouts as possibly
   partial and make one bounded after-measurement. Log the trigger, before
   and after cache size and free space, elapsed time, failure or skip reason,
   and any remaining breach. A failed or invalid final `du` leaves the remaining
   size unknown and marks the pass failed. Free-space errors are logged.
   Send a failure notice on a failed pass even if the final size fell below the
   cap. Send a breach notice if a successful pass or no-op leaves the cache at
   or above the cap. The messages-only path runs after lock release, stamps the
   title with the UTC date and treats the CLI's same-day duplicate refusal as
   delivered, so a persistent breach yields at most one notice per title per
   day (V27). See V2, V7 and V13.

### Concurrency and limits

The shared lock serializes the fleet driver trims. Go and already running
builds do not acquire that lock. Recent successful mtime refreshes keep warm
entries above the cutoff, and Go's own trim uses a similar age check. An
old entry can still be refreshed between the driver's check and unlink, or
disappear between a build's lookup and open. That can cause a cache miss,
extra work, or a build failure at a call site using a cached path. The pass
leaves the buckets and recent files in place. Treat reproducible build failures
in the concurrency smoke as a release blocker. See V3, V6 and V14.

The size threshold is checked per eligible fire. A large working set of
recent entries can exceed it. Log that
result and leave further action to the operator. There is one pass per fire.

## Conflict Surface

- **Legacy fires.** Admitted shell-driver fires export the shared cache before starting their controllers. Descendant Go builds write entries, refresh mtimes and run Go's own trim. Observed cache log counts are Fleet 27, World 42, Stapledon 24 and Triage 18. Control (V1), Docs and Motoko each have zero and last logged kill-switch skips. See V2, V3, V19 and V20.
- **Codex lanes.** The controller forwards `GOCACHE` in shell environment args. Scoped Codex roles forward it through the same helper and grant writes via `--add-dir "$GOCACHE"`. These builds can overlap another fire's trim. See V21 and V22.
- **Other writers.** An operator can target the same cache explicitly, as in the one-off trial. The repo search found one production assignment and a test fixture that uses scratch `HOME`. See V2, V5 and V23.
- **Binary bypass.** A nonempty `AILANG_MISSION_WORK_ITEM` leads to an `exec` before the export and notice. None of the nine installed plists or mission definitions sets it. With the verified host defaults, Go checks on that path would use the user cache. If a scheduled mission adopts the binary path, move the cache export, trim and existing notice together. See V24.
- **Other bypasses.** Dry run exits after its wiring report. Config print, kill switch, idle, overlap, memory and controller-admission exits also precede the cache block. The two recovery jobs can kickstart a mission and use a separate script. See V16, V20 and V25.

### Files changed

- `tools/launchd/mission-control.sh` for the M1 cache pass.
- `tools/launchd/test_mission_fire_env.sh` for scratch fixtures, controlled probes, the real watchdog and notice functions.
- This design and `changelogs/unreleased/2026-12-16-fleet-mission-gocache-trim.md` for the ruling, evidence and release note.

## Testing Strategy

| ID | Level | Given / When / Then |
|---|---|---|
| TST-GOCACHE-01 | integration | With healthy free space and cache size at the threshold, the cap alone triggers one trim and logs before/after sizes. |
| TST-GOCACHE-02 | integration | With size one KiB below the cap and free space below 100 GiB, the deletion command is never invoked and no new notice is sent. |
| TST-GOCACHE-03 | integration | With size at the cap and no real `00`–`ff` bucket, `find` is skipped with a logged no-op. |
| TST-GOCACHE-04 | integration | An entry aged 71 hours, 59 minutes and 30 seconds and an old entry refreshed after fixture creation both survive. |
| TST-GOCACHE-05 | integration | A regular entry aged 72 hours and 30 seconds in a real hex bucket is removed by `/usr/bin/find -mmin +4320`. |
| TST-GOCACHE-06 | integration | With old files at the root and beneath a non-hex bucket, and a symlinked hex bucket, all canaries survive. |
| TST-GOCACHE-07 | integration | With a hung deletion process, the real watchdog returns within its deadline and grace. The process stops, any partial result is logged, and a later fire can acquire the lock. |
| TST-GOCACHE-08 | integration | With two mission names and one cache, the second driver logs a busy skip while the first holds the lock. |
| TST-GOCACHE-09 | integration | With an invalid cap or failed measurement, the reason is logged and deletion is skipped. |
| TST-GOCACHE-10 | integration | (Controller paraphrase of the round-2 fixes.) With the cache still at the cap after a pass (all entries under 72 hours), two consecutive fires on the same UTC day each run one bounded pass and the second remaining-breach notice is refused as a same-day duplicate; a timeout failure always notifies. |

## Success Criteria and Done-gate

- [x] The cap triggers a pass. Below the cap, deletion stays off at any free-space level. TST-GOCACHE-01–03.
- [x] Only eligible old files are removed. TST-GOCACHE-04–06.
- [x] Concurrent attempts, timeouts, invalid measurements and repeated breaches have the specified outcomes. TST-GOCACHE-07–10.
- [x] `make test-launchd-drivers` passes. The export and notice assertions stay covered. See V5 and V15. Iteration 201: all 67 suites passed, rc 0, 480 s, at `4484e5eca`.
- [x] Dry-run wiring reports `lanes=ok` on the healthy profile and `lanes=DEGRADED(...)` with `MISSION_EXECUTOR_MODEL=codex:bogus` and a short probe timeout (V6, V16). Iteration 201, idle stapledon profile: healthy rc 0 `lanes=ok`; degraded rc 0 `lanes=DEGRADED(1)`, with the executor handed to Claude.
- [x] Exercise the trim with real measurements and run a concurrent Go build smoke with a disposable cache and `/usr/bin/find` before rig enablement (V13). Iteration 201: disposable HOME, cap 0, real `du`/`df`/`lockf`/`find`; 660 of 1,321 entries aged to 80 hours were deleted and none remained; two concurrent `go build -a` runs passed; a post-trim build ran; a second fire under the cap was quiet.

### Iteration 201 implementation verification

The M1 controller run outside the sandbox reported 58 passes and zero failures.
The M2 focused run reported 70 passes, including all 16 M2 assertions. Four
legacy slot assertions depended on `/bin/ps`, which the sandbox denied.
The focused suite returned 1 and those four results are **UNINFORMATIVE UNDER
SANDBOX**. Bash 3.2.57 syntax checks returned 0 for both scripts. ShellCheck
returned 1 with all 82 baseline diagnostics and no new messages or codes.

- `warm_refresh`, `bsd_boundary`, `bucket_scope` and `root_refusal` exercised
  the real BSD cutoff, refreshed files, canaries and linked-path refusals.
- `hung_find` and `fd_closed` observed watchdog rc 124 within the 10-second
  deadline, an exited child, a closed fd 9 in the child and all probes, a
  post-timeout sample and a failure notice after lock release.
- `two_missions` and `lock_error` verified the busy skip within 3 seconds,
  reuse of the lock inode, later measurement and continuation after an open error.
- `pass_errors` and `daily_hot` verified diagnostic handling, an unknown
  remaining size after a failed sample, and two stamped attempts with one
  delivery and one suppression. Every M2 matrix row turned red on its targeted
  mutation. The post-lock notice check also caught a mutant that held the
  cache lock while notifying.

## Non-goals

Ollama models, Hugging Face caches, World workspaces, `observatory.db`, and
the attended `~/Library/Caches/go-build` are outside this policy. Moving cache
ownership, trim and notice to the binary path is a separate change (V24).

## Axiom Compliance

Against the [design axioms](../../../docs/docs/references/axioms.mdx) (V17),
A3 +1 for visible deletion and failure outcomes, A5 +1 for bounded checks,
A6 +1 for serializing driver trims, and A9 +1 for before/after space metrics.
A1, A2, A4, A7, A8, A10, A11 and A12 score 0. Net +4. The inputs are explicit
host measurements, the mutation requires an attended ruling, and the path
restriction keeps the authority narrow. There are no hard violations.

## Historical design verification

Controller measurements above are supplied evidence. Commands below were run
in iteration 193 at `87e53fe5b` (V18). Paths in trimmed output are home-relative.

| ID | Claim | Exact command | Trimmed output | Verdict |
|---|---|---|---|---|
| V1 | D3 ratified the mission-only cache, 40 GB notice and no auto-clean. Its implementation section warns of a live-build wipe race. | `sed -n '149,159p;265,273p' design_docs/planned/v0_64_2/m-mission-worktree-slots.md` | D3 at 149/158, “notice threshold **40 GB**, never auto-cleaned (ratified)”. Section 4 documents the shared build-cache wipe risk. | Confirmed |
| V2 | Driver exports the fixed cache path, bounds `du`, logs the size in truncated GiB, and notifies at the default threshold. It leaves expiry to Go. | `sed -n '2490,2545p' tools/launchd/mission-control.sh` | `export GOCACHE="$HOME/.cache/ailang-mission-go"`, `_mc_bounded 120 du -sk`, `$1/1048576`, `-ge "${MISSION_GOCACHE_NOTICE_GB:-40}"`, `_mc_notify` with `mission-gocache`, and “Never cleaned here”. | Confirmed |
| V3 | Installed Go's age constants, trim stamp, cutoff and removal scope. | `go version`<br>`sed -n '330,473p' "$(go env GOROOT)/src/cmd/go/internal/cache/cache.go"` | Go 1.26.12 darwin/arm64. `mtimeInterval = 1 * time.Hour`, `trimInterval = 24 * time.Hour`, `trimLimit = 5 * 24 * time.Hour`. `markUsed` calls `os.Chtimes` at ≥1 h. `Trim` checks and updates `trim.txt`, uses `now.Add(-trimLimit - mtimeInterval)`, and visits 256 `%02x` buckets. `trimSubdir` checks `-a`/`-d` and can remove executable directories. | Confirmed |
| V4 | Ledger status, history and row format. | `rg -n '^[\|] D-FLEET-51 [\|]' design_docs/fleet-mission.md`<br>`rg -n '^[\|] D-FLEET-46 [\|]' design_docs/fleet-mission.md \| cut -c1500-2800`<br>`sed -n '146,154p;166,173p' design_docs/fleet-mission.md \| cut -c1-210`<br>`sed -n '202,212p' design_docs/fleet-mission.md \| cut -c1-125` | D-FLEET-51 resolved as “option A's loop auto-clean is superseded by ratified D3”. D-FLEET-46 records `74c1768e5`, `ecc81d3c4`, the attended clean and closure authority after verification. Four columns `ID`, `Status`, `Ruling`, `Evidence`. D-FLEET-54 OPEN precedes the ledger end. | Confirmed |
| V5 | Existing test extracts the real cache block and checks exported `GOCACHE`, size, notices and unknown size. | `sed -n '25,56p' tools/launchd/test_mission_fire_env.sh`<br>`rg -n -C 4 'GOCACHE\|MISSION_DRY_RUN\|--fire-env' tools/launchd/test_mission_fire_env.sh` | 26 extracts block, 36 stubs `_mc_bounded`, 78–95 assert child export, `go env` with fallback, size, notice and `du` failure. | Confirmed by reading |
| V6 | Mission-specific overlap PID files. Legacy cache work follows the guard and dry run and precedes publishing the controller PID. | `rg -n 'PIDFILE\|[Oo]verlap\|mission-fire-lock\|fire.lock\|lockf' tools/launchd/mission-control.sh`<br>`sed -n '2490,2545p' tools/launchd/mission-control.sh` | 89/107 PID paths, 2142–2147 guard, 2226 dry-run exit, 2520 fixed cache path shared across these drivers, 2844 legacy PID publication. The binary path writes `$$` at 2305 and execs earlier. | Confirmed |
| V7 | Watchdog bounds a directly executed child. | `sed -n '1,115p' tools/launchd/lib/lane-probe.sh` | `_mc_bounded` uses `( exec "$@" )`, records `$!`, signals that PID with TERM then KILL, and returns 124 on expiry. | Confirmed |
| V8 | Post-trim cache and free space in the designer recheck. | `LC_ALL=C df -k ~/.cache/ailang-mission-go`<br>`du -sk ~/.cache/ailang-mission-go`<br>`date -u '+%Y-%m-%dT%H:%M:%SZ'` | `/System/Volumes/Data`, available `127820228` KiB, `87%`; cache `12176512` KiB; `2026-12-12T06:26:18Z`. | Confirmed |
| V9 | Repeated near-cap readings, without a recorded threshold crossing in the sampled logs. | `rg -n 'mission GOCACHE: .* = 39 GB' /tmp/ailang-mission-control.log /tmp/ailang-mission-fleet.log /tmp/ailang-mission-world.log \| sed -E 's@/Users/[^/]+/@~/@g' \| tail -8`<br>`rg -c 'mission Go cache is\|mission GOCACHE: .* = (4[0-9]\|[5-9][0-9]\|[1-9][0-9]{2,}) GB' /tmp/ailang-mission-control.log /tmp/ailang-mission-fleet.log /tmp/ailang-mission-world.log` | Fleet 00:10 and 07:19, World 03:08 and 07:08, each at 39 GB. Second search has no matches, exit 1. | Confirmed for those logs |
| V10 | Later read-only tally by mtime and Go trim stamp. | `/usr/bin/find -P ~/.cache/ailang-mission-go -type f -exec stat -f '%m %z' {} + \| awk -v now="$(date +%s)" 'BEGIN {for (i=0;i<7;i++) b[i]=0} {i=int((now-$1)/43200); if (i<0) i=0; if (i>6) i=6; b[i]+=$2} END {for (i=0;i<7;i++) printf "band %d: %.2f GB\n", i,b[i]/1e9}'`<br>`stat -f 'mtime=%Sm' -t '%Y-%m-%dT%H:%M:%S%z' ~/.cache/ailang-mission-go/trim.txt` | Revision scan in GB from 0 to 72 hours: 2.77, 1.91, 3.99, 1.35, 1.44, 0.80. At least 72 hours: 0.41 GB. Trim stamp `2026-12-11T19:12:19+0100`. | Confirmed later snapshot |
| V11 | Full clean removes cache buckets regardless of entry age. | `rg -n -C 4 'cleanCache\|buildCache\|Trim\|RemoveAll' "$(go env GOROOT)/src/cmd/go/internal/clean/clean.go"` | `cache.DefaultDir()`, glob `[0-9a-f][0-9a-f]`, `sh.RemoveAll(subdirs...)`, then `sh.RemoveAll(logFile)`. | Confirmed |
| V12 | macOS `lockf` supports an exclusive, nonwaiting descriptor lock. | `command -v lockf`<br>`MANPAGER=cat man lockf \| col -b \| head -105`<br>`MANPAGER=cat man lockf \| col -b \| tail -35` | `/usr/bin/lockf`. `-t 0` fails immediately on contention. Descriptor form implies `-k`. Example opens fd 9 in a subshell and acquires the lock via that descriptor. | Confirmed from local manual |
| V13 | Fleet launchd resolution, Bash 3.2 and exact age predicates. | `/bin/bash --version \| head -1`<br>`rg -n 'export PATH=' tools/launchd/mission-control.sh`<br>`launcher_path=$(/usr/libexec/PlistBuddy -c 'Print :EnvironmentVariables:PATH' ~/Library/LaunchAgents/dev.ailang.mission-fleet.plist)`<br>`printf '%s\n' "$launcher_path" \| sed -E 's@/Users/[^/]+/@~/@g'`<br>`PATH="$HOME/go/bin:$HOME/.local/bin:$launcher_path:/usr/sbin:/sbin" /bin/bash --noprofile --norc -c 'command -v find; command -v bfs; type -a find'`<br>`MANPAGER=cat man find \| col -b \| sed -n '159,168p;320,329p'`<br>Fixture below. | Bash 3.2.57. Plist PATH `~/go/bin:~/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin`. Line 68 prepends the same home directories and appends `/usr/sbin:/sbin`. Sole find `/usr/bin/find`, no bfs. The manual describes in-process `-delete` and rounding to the next full minute for `-mmin`. BSD `-mtime +2` → h73, `-mtime +1` → h49 h60 h71 h73, `-mmin +4320` → h73 and the 4320m30s/4321m30s fixtures. Controller's interactive bfs also matched h73 for `-mtime +2` and `-mmin +4320`. | PATH and BSD confirmed. bfs results supplied by controller. |
| V14 | Go refreshes entry mtime on lookups and has missing-output handling. The lookup and access can be separate. | `rg -n 'func \(c \*DiskCache\) fileName\|markUsed\(' "$(go env GOROOT)/src/cmd/go/internal/cache/cache.go"`<br>`sed -n '80,95p;175,217p;264,322p' "$(go env GOROOT)/src/cmd/go/internal/cache/cache.go"` | `markUsed` for action entry at 258 and data at 321. `GetFile` calls `OutputFile` then `os.Stat`, returns its error if the output disappeared. `Get` warns the saved file may be unavailable. | Confirmed |
| V15 | Driver and test are within fleet authority. The existing suite includes the fire-env test. | `sed -n '75,87p;185,187p' design_docs/fleet-mission.md`<br>`sed -n '1,22p' tools/launchd/githooks/pre-push`<br>`sed -n '80,89p;140,150p' make/test.mk`<br>`sed -n '144,170p' make/test.mk` | Authority includes `tools/launchd/**`. `_scope_is_harness` matches `tools/launchd/*`. `LAUNCHD_SUITES` includes `test_mission_fire_env.sh`, run by the target with `/bin/bash`. | Confirmed |
| V16 | The driver documents healthy and degraded dry-run arms and exits before the cache work. | `sed -n '1275,1335p;2146,2173p;280,316p;2838,2848p' tools/launchd/mission-control.sh`<br>`rg -n 'PIDFILE\|[Oo]verlap\|mission-fire-lock\|fire.lock\|lockf' tools/launchd/mission-control.sh` | 2155–2157 document both arms. 2226 logs `DRY RUN ok` with `lanes=` and exits. V2 locates the cache block later. | Confirmed by reading |
| V17 | Axiom reference exists. | `head -22 docs/docs/references/axioms.mdx` | `# AILANG Design Axioms`. | Confirmed |
| V18 | Worktree and local `origin/dev` reference match. | `git rev-parse --short HEAD`<br>`git rev-parse --short origin/dev` | Both `87e53fe5b`. | Confirmed |
| V19 | Admitted legacy fires export and create the cache before launching children. | `sed -n '2513,2532p;2825,2849p' tools/launchd/mission-control.sh` | Export/`mkdir` at 2520–2521, size log and notice at 2522–2529. The Claude example execs at 2836 and PID publication is at 2844. | Confirmed |
| V20 | Cache log counts and kill-switch bypass. | `grep -c 'mission GOCACHE:' /tmp/ailang-mission-{control,docs,fleet,motoko,stapledon,triage,world}.log`<br>`for name in control docs motoko; do tail -1 "/tmp/ailang-mission-$name.log" \| sed -E 's@/Users/[^/]+/@~/@g'; done`<br>`sed -n '1747,1766p' tools/launchd/mission-control.sh` | Counts `0, 0, 27, 0, 24, 18, 42` in command order. All three zero-count logs end in `kill switch present (~/.ailang/state/mission-{control,docs,motoko}.disabled) — skip`. The guard exits at 1763. | Confirmed |
| V21 | Codex controller forwards the mission cache after export. | `sed -n '2741,2777p' tools/launchd/mission-control.sh`<br>`sed -n '15,34p;35,88p' tools/launchd/lib/codex-env-args.sh` | Controller calls `mc_codex_env_args` at 2759 and passes the array to `mc_codex_exec`. Helper allowlists `GOCACHE` and emits `shell_environment_policy.set.$1`. | Confirmed |
| V22 | Scoped Codex roles receive the path and writable directory. | `sed -n '14,28p' scripts/mission_scoped_run.sh`<br>`rg -n -- 'GOCACHE\|GOMODCACHE' .agents/skills/mission-control/resources/gate-3-route.md` | `codex-role` calls `mc_codex_env_args` and appends the args on exec. Recipe exports the effective cache path at 174 and passes `--add-dir "$GOCACHE"` at 177. | Confirmed |
| V23 | Direct assignments of the fixed path in the repo. | `rg -n --hidden -g '!.git/**' -g '!.ailang/**' -g '!**/*.md' -g '!design_docs/**' -F 'ailang-mission-go' .`<br>`sed -n '17,26p' tools/launchd/test_mission_fire_env.sh` | Production assignment at driver 2520. Test references at 79–80 with `HOME="$T/home"` at 21. The driver notice also shows the explicit operator override (V2). | Confirmed in searched source |
| V24 | Binary route bypasses the mission cache and notice. Installed jobs use legacy routing when admitted. | `sed -n '2295,2311p;2513,2532p' tools/launchd/mission-control.sh`<br>`grep -cE 'AILANG_MISSION_WORK_ITEM\|GOCACHE\|GOENV' ~/Library/LaunchAgents/dev.ailang.mission-*.plist`<br>`rg -n 'AILANG_MISSION_WORK_ITEM\|GOCACHE\|GOENV' missions`<br>`rg -n 'AILANG_MISSION_WORK_ITEM\|GOCACHE\|GOENV' "$HOME"/.config/ailang/mission-*.env`<br>`rg -n --hidden -g '!.git/**' -g '!.ailang/**' -g '!**/*.md' -g '!design_docs/**' -F AILANG_MISSION_WORK_ITEM .`<br>`for v in AILANG_MISSION_WORK_ITEM GOCACHE GOENV; do if [ -n "$(launchctl getenv "$v")" ]; then printf '%s set\n' "$v"; else printf '%s unset\n' "$v"; fi; done`<br>`rg -n 'GOCACHE\|GOENV' internal/mission cmd/ailang/mission_iteration_cmd.go tools/launchd/mission-recovery.sh`<br>`rg -n 'GOCACHE\|GOENV\|\.Env =\|exec.CommandContext' internal/mission/iteration/verify.go`<br>`/usr/bin/env -u GOCACHE GOTOOLCHAIN=local go env GOCACHE \| sed -E 's@/Users/[^/]+/@~/@g'` | Guard 2299, binary `exec` 2307, export and notice 2520–2529. Nine zero counts, no registry or profile matches. Source references are driver reads and tests. Launchd variables unset. No binary cache override found, verifier takes `os.Environ()`. Effective Go default `~/Library/Caches/go-build`. | Confirmed for installed config and inspected binary source |
| V25 | Other early exits and separate recovery script. | `sed -n '1717,1731p;1771,1786p;1794,1814p;1850,1864p;2272,2294p;2328,2336p' tools/launchd/mission-control.sh`<br>`for p in ~/Library/LaunchAgents/dev.ailang.mission-*.plist; do printf '%s ' "${p##*/}"; /usr/libexec/PlistBuddy -c 'Print :ProgramArguments' "$p" \| rg -o '(mission-control\|[^ /]+recovery[^ /]*\|mission-recover[^ /]*)\.sh'; done`<br>`rg -n 'GOCACHE\|mission-control.sh\|launchctl' tools/launchd/mission-recovery.sh` | Config print 1726, idle 1777/1781/1801/1808/1859, memory 2280 and refusal 2333 exit before 2520. V6 and V16 locate overlap and dry run. Seven driver jobs and two recovery jobs. Recovery `launchctl kickstart` at 95 and no cache assignment. | Confirmed |
| V26 | Reclamation arithmetic from controller snapshots. | `awk 'BEGIN {kept=2.62+1.74+4.03+1.29+1.34+0.73; printf "retained=%.2f GB, estimated reclaimed=%.2f GB (%.1f GiB), du delta=%.1f GiB\n", kept,42.5-kept,(42.5-kept)*1e9/2^30,(41779044-12176512)/2^20}'` | `retained=11.75 GB, estimated reclaimed=30.75 GB (28.6 GiB), du delta=28.2 GiB` | Confirmed arithmetic on supplied measurements |
| V27 | Notice cadence: titles carry the UTC date and a same-day duplicate refusal counts as delivered, so a repeated `mission-gocache` notice arrives at most once per day. (Controller, round-2 carve-out.) | `grep -n '^_mc_notice_title()' -A3 tools/launchd/mission-control.sh`<br>`grep -n '^_mc_notice_suppressed()' -A4 tools/launchd/mission-control.sh`<br>`grep -n 'NOTIFY_TIMEOUT=' tools/launchd/mission-control.sh` | `printf '%s [%s]' "$1" "$(printf '%s' "$2" \| cut -c1-10)"` (202–203); `*"duplicate message exists"*) return 0` with the comment "the caller must count it delivered and must NOT spool it" (211–213); `NOTIFY_TIMEOUT="${MISSION_NOTIFY_TIMEOUT:-30}"` (985), each send bounded by `_mc_bounded`. | Confirmed |
| V28 | The ticket's low free space was not caused by the cache: the cache was flat while free space moved by about 36 GiB. (Controller, round-2 carve-out.) | `grep -h 'mission GOCACHE:' /tmp/ailang-mission-*.log \| sed -E 's/^\[([^]]*)\].*= ([0-9?]+) GB/\1 \2/' \| sort \| awk '$1>="2026-12-10"'` | 37 GB at 12-11 15:08 and 17:38; 38 GB at 19:08–23:08; 39 GB at 12-12 00:10–07:19; 11 GB at 07:28 after the trim. Ticket (12-11 21:10Z): 59 GiB free. Controller `df -k` 12-12 06:23Z: 94.8 GiB free, cache 39.8 GiB. | Confirmed: the swing is outside the cache, so no floor trigger |
| V29 | Deletion budget: the trial's full sequence took 10 seconds for 42,579 unlinks. (Controller, round-2 carve-out; a paraphrase of fable's request to time a copied cache, using the live trial instead.) | Controller trial log (iteration 193 evidence `trim.log`): `date -u` stamps around `df -k`, `du -sk`, a count, the `-delete` pass, then `df -k` and `du -sk` again | `before 2026-12-12T06:23:03Z` … `find rc=0` … `after 2026-12-12T06:23:13Z` | Confirmed (one sample; the bounded watchdog still applies) |
| V30 | No other disk-space monitor or cleanup exists in the driver tree or the rig's other LaunchAgents. (Controller, round-2 carve-out.) | `rg -n '\bdf -\|disk' tools/launchd/mission-control.sh`<br>`grep -cE '\bdf -\|disk' tools/launchd/rig-watchdog.sh tools/launchd/rig-watchdog-reconcile.sh tools/launchd/nightly-eval.sh`<br>`ls ~/Library/LaunchAgents \| grep -i ailang`<br>`git show --stat 74c1768e5 ecc81d3c4` | mission-control.sh: comment lines 2516, 2528, 2533 only (no `df` call); the three scripts: 0 each; `dev.ailang.rig-gate` runs `ailang rig-gate` (an ollama proxy); 74c1768e5 added the GOCACHE export and notice, ecc81d3c4 is skills/docs only. | Confirmed |

V13 scratch-only fixture command.

```bash
/bin/bash <<'BASH'
set -e
f=$(mktemp -d)
trap 'rm -f "$f"/h{47,49,60,71,73} "$f"/m{4319,4320,4321}; rmdir "$f"' EXIT
now=$(date +%s)
for h in 47 49 60 71 73; do TZ=UTC touch -t "$(date -u -r "$((now-3600*h))" +%Y%m%d%H%M.%S)" "$f/h$h"; done
for query in '-mtime +2' '-mtime +1' '-mmin +4320'; do
  set -- $query
  printf '%s: ' "$query"
  /usr/bin/find -P "$f" -name 'h*' -type f "$@" -exec basename {} \; | sort | paste -sd ' ' -
done
for m in 4319 4320 4321; do TZ=UTC touch -t "$(date -u -r "$((now-60*m-30))" +%Y%m%d%H%M.%S)" "$f/m$m"; done
/usr/bin/find -P "$f" -name 'm*' -type f -mmin +4320 -exec basename {} \; | sort
BASH
```

## Quorum log

Round 1 **BLOCKED**. Kimi and GLM absent or unreachable. Both reviewers below returned **REJECT**.

- **claude-fable-5-2** questioned executable resolution and day rounding. This revision pins `/usr/bin/find -mmin +4320`, verifies the 72-hour cutoff, and recomputes reclamation from the controller's hour bands.
- **gemini-4-neon** identified the unverified binary bypass. This revision traces the installed routes, records the writer and bypass inventory, and makes binary migration a separate change.

Round 2 **BLOCKED**, same seats, kimi and GLM again unreachable. Both objections landed on one
surface, the new 100 GiB free-space floor (the round-1 surfaces were not re-raised).

- **claude-fable-5-2**: the floor is not caused or curable by the trim and would fire repeatedly; no cooldown or reclaimable-bytes precondition; notice dedup and the 60-second budget unverified. Its proposed fix includes: "If V28 shows the cache did not cause the ticket's breach, drop the floor trigger entirely."
- **gemini-4-neon**: the floor drives a full pass and a notice on every fire even when other consumers cause the pressure; `_mc_notify` cadence unverified; the lock descriptor must not leak to the watchdog.

Disposition: the narrow-refinement carve-out (Gate 2). Every objection carried a concrete reviewer fix and none disputed the direction (age trim in the driver). The controller applied them: V28 measured that the cache did not cause the breach, so the floor trigger is dropped as fable's fix prescribes (this also removes gemini's floor cases); V27 verifies the notice cadence; V29 records the measured budget; step 2 closes the lock descriptor for bounded children; TST-GOCACHE-02/03 are rewritten for the cap-only trigger and TST-GOCACHE-10 is added. Gemini's request to look for other disk monitors is V30: none exists. No third quorum round was run.

