# Fleet iteration 184 — weekly opener lookup

Base `b79857dc7` · stapledon iteration 153 · one slot · no blockers.

Keep the Gate 5 opener inline and bracket it with extraction markers. Try the driver pin, repo-local copy, AILANG checkout, then motoko checkout, and accept the first per-mission invocation that returns zero and produces a nonempty file. Post that file once and let rotation continue after either generation exhaustion or a posting error. Add one Bash 3.2 regression suite to `LAUNCHD_SUITES` and ship a changelog fragment. The controller syncs the `.agents` mirror before running the full suite.

**Repository audit.** `rg -n --hidden 'mission-weekly-report' .claude .agents docs tools make scripts` locates the lookup only in Gate 5 and its byte-identical mirror. The harness upgrade runbook describes the report's cadence and content. The driver exports `MISSION_DRIVER_ROOT`, and the generator reads `missions/*.toml` from its checkout (`tools/mission-weekly-report.py:30–66`). Existing Gate 5 tests check mirror parity, inbox commands, and the heartbeat stamp. Property (b)'s reference to three paths and three missions is stale. Arm (f)'s no-post observation alone cannot detect removal of `rm -f` because the `>` at Gate 5 line 217 already truncates the file. The fixture below checks the unlink through the diagnostic from each attempted generator.

## 1. Gate 5 edit

In `.claude/skills/mission-control/resources/gate-5-retro.md`, replace the fenced block at rotation step 2.

**Before**

````markdown
      ```bash
      # CAPABILITY check, not an existence check — see (d). First copy that actually
      # supports --mission wins; checkouts lag independently.
      RPT=""
      for c in tools/mission-weekly-report.py \
               "$HOME/dev/sunholo-data/ailang-motoko/tools/mission-weekly-report.py" \
               "$HOME/dev/sunholo-data/ailang/tools/mission-weekly-report.py"; do
        [ -f "$c" ] && python3 "$c" --help 2>&1 | grep -q -- '--mission' && { RPT="$c"; break; }
      done
      if [ -n "$RPT" ]; then
        python3 "$RPT" --mission "$MISSION_NAME" > "/tmp/wk-$MISSION_NAME.md" 2>/dev/null \
          && gh issue comment "<new>" --repo "${MISSION_REPO:-sunholo-data/ailang}" \
               --body-file "/tmp/wk-$MISSION_NAME.md" \
          || echo "weekly report generated but did not post (non-fatal) — rotation continues"
      else
        echo "NO --mission-capable weekly report found in any checkout — skipping (non-fatal)"
      fi
      ```
````

**After**

````markdown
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
````

Replace properties (b) and (d) with the following text. Preserve (a), (c), their surrounding text, and the existing property order.

````markdown
      **(b) The `$HOME` fallbacks cover missions such as Ailang World with no repo-local copy.**
      The generator reads its checkout's mission registry and uses the workdirs it declares.
      A shared generator avoids a separate copy in every mission repo (the drivers were already
      233 lines adrift as of 2026-08-12).
      **(d) CAPABILITY, NOT EXISTENCE.** A copy must generate a nonempty report and return zero for
      the current mission: in stapledon iteration 153, the motoko copy passed `--help` and failed
      `--mission stapledon` with rc 1 and 0 B. Try the driver pin first because rig missions run
      the shared `origin/dev` driver and its checkout carries the corresponding mission registry.
````

## 2. Regression suite and Make wiring

Create `scripts/test_mission_weekly_opener.sh` under Fleet Authority's `scripts/test_mission_*` rule. Use this structure:

1. Use `#!/bin/bash` and `set -euo pipefail`. Resolve the repo root from `${BASH_SOURCE[0]}`. Source `tools/launchd/lib/test-tmp.sh` with its ShellCheck source directive, allocate `T=$(mc_test_mktemp_d mission-weekly-opener) || exit 1`, and trap `rm -rf -- "$T"` on `EXIT`.
2. Read the canonical Markdown with `awk`. Match `^[[:space:]]*# --- WEEKLY OPENER START ---[[:space:]]*$` and its `END` counterpart as whole lines. Require exactly one START followed by one END and at least one nonblank line between them. Print lines between them verbatim into `$T/opener.sh`. On any awk error or empty extraction, print `FAIL: weekly opener markers missing, out of order, duplicated, or block empty` to stderr and exit 1.
3. Give each run a fresh `$T/<arm>` with `home`, `pin`, `repo`, `t`, and `bin`. Fixture `P` lives at `pin/tools/mission-weekly-report.py`, `L` at `repo/tools/mission-weekly-report.py`, `A` at `home/dev/sunholo-data/ailang/tools/mission-weekly-report.py`, and `M` at the matching `ailang-motoko` path. Create each fixture on demand. Run from `repo` with `env -i`, `HOME=<arm>/home`, `TMPDIR=<arm>/t`, `PATH=<arm>/bin:$PATH`, `MISSION_NAME` from the row, and `MISSION_DRIVER_ROOT=<arm>/pin` except in (d). Pass `MISSION_REPO=fixture/weekly` only in (a). Run `/bin/bash -e -u -o pipefail "$block"`, capture stdout and stderr separately under `<arm>`, and explicitly capture the status with `rc=0; (...) >"$out" 2>"$err" || rc=$?`.
4. Generate tiny Python fixtures by mode. `good` prints one line, `REPORT-FROM-PIN`, `REPORT-FROM-LOCAL`, `REPORT-FROM-AILANG`, or `REPORT-FROM-MOTOKO`. On each good generation create a per-copy sentinel in `TMPDIR` via exclusive create and print `DUPLICATE-GENERATION` on subsequent calls so a second run cannot pass the body comparison. `old` prints help containing `--mission` when asked, serves `v1`, `world`, and `motoko` with its marker, and exits 1 with empty stdout for any other mission. `empty` exits 0 without output. `bad-bytes` prints `BAD\n` and exits 1. `witness` uses the filesystem check in (f).
5. Install an executable `bin/gh` stub. Append `printf '%s\n' "$@"` to `$TMPDIR/gh.argv` so extra calls fail the exact comparison. Validate seven arguments, `$6` equal to `--body-file`, and `$7` equal to `$TMPDIR/wk-$MISSION_NAME.md` before copying `$7` to `$TMPDIR/gh.body`. Exit with the row's configured status, baked into the stub. Compare the entire argv file against one argument per line (`issue`, `comment`, `<new>`, `--repo`, expected repo, `--body-file`, exact WK). Compare the entire body file against the expected marker plus newline. No-post means no argv record was created.

All original runs must return 0. `—` means the fixture file is absent. Diagnostics for (e) and (f) each require one stdout line naming the mission, with the indicated `[path rc=N, bytes=N]` entries in candidate order and `skipping (non-fatal)` on that same line. For `L`, match the literal relative path `tools/mission-weekly-report.py`.

| Arm and mission | P / L / A / M fixtures | Observations |
|---|---|---|
| (a) stapledon | good / — / good / old | One post to `fixture/weekly` containing `REPORT-FROM-PIN`. Reproduces the ticket's absent repo-local copy and stale motoko checkout. |
| (b) stapledon | old / good / good / old | One post to `sunholo-data/ailang` containing `REPORT-FROM-LOCAL`. |
| (c) stapledon | empty / — / good / good | One default-repo post containing `REPORT-FROM-AILANG`. |
| (d) v1 | — / — / — / old | Omit `MISSION_DRIVER_ROOT` from `env -i`. One default-repo post containing `REPORT-FROM-MOTOKO`. |
| (e) stapledon | old / empty / bad-bytes / old | No post. One diagnostic with P `1,0`, L `0,0`, A `1,4`, M `1,0`. |
| (f) stapledon | witness / witness / witness / witness | Preseed WK with `STALE` and hard-link it as `$TMPDIR/witness`. Each generator checks `os.path.samefile` on WK and the witness. It exits 2 with no stdout if they share an inode. Otherwise it replaces the witness with a hard link to current WK and exits 1 with no stdout. No post and one diagnostic with `1,0` for all four candidates prove each attempt recreated WK. |
| (g) stapledon | good / — / — / — | Stub exits 1. Exact default-repo argv and `REPORT-FROM-PIN` were recorded. Stdout includes `weekly report generated but did not post (non-fatal) — rotation continues`. |
| (h) stapledon | fresh replay of (b) | Apply the mutation below. The same (b) post assertion must fail on an empty body after argv and rc are confirmed correct. |

Apply the mutation only to the extracted scratch copy. Require `cmp -s` to return 1 (different), and `/bin/bash -n "$T/mutant.sh"` to return 0 before replaying (b).

```bash
sed 's|^\([[:space:]]*\)if \[ "\$rc" -eq 0 \] \&\& \[ -s "\$WK" \]; then$|\1if python3 "$c" --help 2>\&1 \| grep -q -- "--mission"; then|' \
  "$T/opener.sh" > "$T/mutant.sh"
```

The mutant restores the help-grep selection predicate. Arm (b) goes red because the stale pin advertises the flag, gets selected, and supplies an empty body. Print `MUTANT RED b: expected REPORT-FROM-LOCAL, got empty body`, then count (h) as one pass. Print one `PASS` per satisfied arm and end with `8 passed, 0 failed` on success. A setup or assertion failure prints the arm and failed observation and exits 1.

In `make/test.mk`, insert this exact tab-indented line in `LAUNCHD_SUITES` immediately after `scripts/test_mission_gate0_self_notices.sh`:

```make
	scripts/test_mission_weekly_opener.sh \
```

## 3. Changelog fragment

Create `changelogs/unreleased/2026-12-08-weekly-opener-per-mission-capability.md` with this content:

```markdown
### Fixed — Weekly mission openers use a reporter that can generate the mission digest

Weekly thread rotation tries the pinned driver first and falls back when a reporter fails or produces an empty digest. In stapledon iteration 153, a stale motoko checkout advertised `--mission` but produced no report for stapledon. Exhausted lookups now log the attempted paths, exit codes, and output sizes while rotation continues.

The ticket signature is `skill:weekly-report-lookup-picks-copy-without-mission`.
```

## 4. Gates and handoff

| Owner | Gate | Expected observation |
|---|---|---|
| Executor | `/bin/bash scripts/test_mission_weekly_opener.sh` | rc 0 and `8 passed, 0 failed`. The embedded mutation reports `MUTANT RED b` after `cmp` returns 1. |
| Executor | `bash -n scripts/test_mission_weekly_opener.sh` | rc 0. |
| Executor | `shellcheck scripts/test_mission_weekly_opener.sh` | rc 0, zero findings. |
| Executor | `make check-changelog` | rc 0, fragment check passes. |
| Executor | `/bin/bash tools/launchd/test_agents_skills_sync.sh` | Expected rc 1 for mirror drift in `mission-control` until the controller copies the edited resource. |
| Controller | `cp .claude/skills/mission-control/resources/gate-5-retro.md .agents/skills/mission-control/resources/gate-5-retro.md`, then `cmp` those paths and rerun `/bin/bash tools/launchd/test_agents_skills_sync.sh` | `cmp` is silent with rc 0 and the mirror suite returns 0. |
| Controller, outside sandbox | `make test-launchd-drivers` | rc 0, the weekly opener suite is discovered and passes, and the launchd summary reports Bash 3.2 syntax OK. |
| Controller, outside sandbox | Driver wiring dry-runs for `stapledon`, `fleet`, and `v1`. In the controller's disposable driver fixture with a fake HOME, probe stubs and log paths under scratch, use `AILANG_DRIVER_PINNED=worktree-test MISSION_WORKDIR="$lab/repo" MISSION_PROFILE="$mission" MISSION_DRY_RUN=1 /bin/bash "$lab/tools/launchd/mission-control.sh"`. Populate each fake profile with its matching `MISSION_NAME`. | Each returns 0 and prints `DRY RUN ok: mission=<name>` with healthy probe fixtures. The driver exits before Gate 5, so opener acceptance comes from the extracted-block suite. |

Record any gate stopped by a permission or socket denial as `UNINFORMATIVE UNDER SANDBOX`. The opener suite's evidence comes from process statuses, captured stdout, and stub records inside its disposable directory. Controller owns Git operations.
