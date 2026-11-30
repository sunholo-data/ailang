# Fleet iteration 155 · Retry the driver-pin fetch on a ref-lock race

Base `40f2fc8c0` · Stapledon iteration 131 · `driver:pin-fetch-ref-lock-race`

## Design

1. Retry once after `sleep 1` only when the current failed attempt's `PIN_BOUNDED_OUT` contains `cannot lock ref` and its rc is other than 124.
2. Give each attempt the full `AILANG_DRIVER_FETCH_TIMEOUT` budget (T, default 120 seconds), so one helper pass can spend up to `2T + 1s` in fetch budgets and backoff, or about `2T + 5s` allowing up to one poll interval and one TERM grace second per attempt, plus command overhead.
3. Emit one stderr line when the retry succeeds and include the attempt count and ref-lock cause in the final STALE reason when it fails, preserving the exact current reason on any terminal first attempt.
4. The gate-refresh recursion fetches again with the same policy if the sourced ref contains this fix, so the ordinary two-pass path can spend up to `4T + 10s` on fetches including watchdog overhead, with further refresh passes possible under the existing logic if the target keeps moving.
5. The driver after `exec` hits `AILANG_DRIVER_PINNED` and returns before fetching, and stderr carries the retry trace across both boundaries without a new environment variable.

## Helper edit

In `tools/launchd/lib/pin-root.sh`, replace the CONTRACT timeout row with the two rows below and add the stderr row after `PIN_NOTE`. The driver logs the success note at `mission-control.sh:1268` and branches on `PIN_STATUS` and numeric drift/age. Keep those fields and the success note format. The trace goes to launchd's stderr destination.

```bash
#         AILANG_DRIVER_FETCH_TIMEOUT per-attempt fetch budget, seconds (default 120)
#                                     one retry after 1s on a ref-lock failure
#         stderr      reports a successful fetch retry
```

Replace the fetch and its two failure branches at base lines 187–192 with this Bash 3.2 block. Reuse the existing watchdog.

```bash
  # driver:pin-fetch-ref-lock-race: concurrent fetches in linked worktrees moved
  # the shared origin/dev ref between Git's initial read and its locked update.
  local fetch_attempt=1 fetch_retry_note=""
  while :; do
    rc=0
    _pin_bounded "$fetch_s" git -C "$src" fetch --quiet origin || rc=$?
    [ "$rc" -ne 0 ] || break
    [ "$rc" -ne 124 ] || break
    [ "$fetch_attempt" -lt 2 ] || break
    [[ "${PIN_BOUNDED_OUT:-}" == *"cannot lock ref"* ]] || break
    sleep 1
    fetch_attempt=$((fetch_attempt + 1))
  done
  if [ "$fetch_attempt" -gt 1 ]; then
    fetch_retry_note=" after $fetch_attempt attempts (ref-lock race)"
  fi
  if [ "$rc" -eq 124 ]; then
    _pin_stale "git fetch origin exceeded ${fetch_s}s${fetch_retry_note} in $src"; return 1
  elif [ "$rc" -ne 0 ]; then
    _pin_stale "git fetch origin failed (rc=$rc)${fetch_retry_note} in $src: $(printf '%s' "${PIN_BOUNDED_OUT:-}" | tail -c 200 | tr '\n' ' ')"; return 1
  fi
  if [ "$fetch_attempt" -gt 1 ]; then
    printf 'driver pin fetch: git fetch origin succeeded%s in %s\n' "$fetch_retry_note" "$src" >&2
  fi
```

## Pin lab and mutations

In `tools/launchd/test_pin_root.sh`, move fake `HOME` initialization to just after `T` normalization and export `TMPDIR="$T/tmp"` there before any helper runs. Create those directories and enter `$T` before Git setup. Retain the existing Git identity/config isolation, unset inherited Git repository/index/object/config overrides and pin bypass settings (`AILANG_DRIVER_PIN`, `AILANG_DRIVER_SKIP_ONBOARD_CHECK`, `AILANG_DRIVER_FETCH_TIMEOUT`), and set `GIT_ALLOW_PROTOCOL=file` and `GIT_TEMPLATE_DIR="$T/git-template"` with an empty template directory. Keep all lab writes in `$T`, including the watchdog and gate-refresh temp files. The fake driver exercises the real helper and re-exec with a lab clone, without invoking the live mission driver, state directory, or real clone. Keep §4 and its four assertions verbatim (arm d).

Append §17 before the totals, reusing §15's `REAL_GIT`. Seed `AILANG_DRIVER_PIN_GATE_REFRESHED="$FETCH_TARGET"` only in the three arm subprocesses to isolate one fetch pass while exercising the real driver re-exec on success. The preceding suite already exercises the normal refresh hop.

```bash
echo "== 17. fetch retries only a ref-lock race =="
FETCH_TARGET=$(git -C "$T/seed" rev-parse --verify dev) || exit 1
mkdir -p "$T/shimFetch"
cat > "$T/shimFetch/git" <<EOF
#!/bin/bash
REAL_GIT="$REAL_GIT"
if [ "\$#" -eq 5 ] && [ "\$1" = -C ] && [ "\$2" = "$T/clone" ] &&
   [ "\$3" = fetch ] && [ "\$4" = --quiet ] && [ "\$5" = origin ]; then
  printf 'x\n' >> "$T/fetch-count"
  calls=\$(wc -l < "$T/fetch-count")
  if [ "\$calls" -le "\$PINLAB_FAIL_FIRST" ]; then
    case "\$PINLAB_FETCH_MODE" in
      lock) printf '%s\n' "error: cannot lock ref 'refs/remotes/origin/dev': is at aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa but expected bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" >&2; exit 1 ;;
      fatal) printf '%s\n' 'fatal: unable to access lab origin' >&2; exit 128 ;;
    esac
  fi
fi
exec "\$REAL_GIT" "\$@"
EOF
chmod +x "$T/shimFetch/git"

run_fetch_arm() {
  : > "$T/fetch-count"
  PATH="$T/shimFetch:$PATH" PINLAB_FETCH_MODE="$1" PINLAB_FAIL_FIRST="$2" \
    AILANG_DRIVER_PIN_GATE_REFRESHED="$FETCH_TARGET" AILANG_DRIVER_FETCH_TIMEOUT=20 \
    /bin/bash "$DRV" 2>&1
}
fetch_calls() { wc -l < "$T/fetch-count" | tr -d '[:space:]'; }

RETRY_A=$(run_fetch_arm lock 1)
checkline "17a: recovered ref-lock race pins" "$RETRY_A" "STATUS=pinned"
checkeq "17a: recovered race uses exactly two fetches" "$(fetch_calls)" "2"
check "17a: successful retry is visible" "$RETRY_A" "driver pin fetch: git fetch origin succeeded after 2 attempts (ref-lock race)"

# Fail all allowed attempts and one extra so an excess-retry mutant terminates.
RETRY_B=$(run_fetch_arm lock 3)
checkline "17b: persistent ref-lock race is STALE" "$RETRY_B" "STATUS=STALE"
check "17b: reason names retry and lock error" "$RETRY_B" "NOTE=git fetch origin failed (rc=1) after 2 attempts (ref-lock race) in $T/clone: error: cannot lock ref"
checkeq "17b: persistent race uses exactly two fetches" "$(fetch_calls)" "2"
checkline "17b: driver still ran on the working tree" "$RETRY_B" "MARKER=STALE-CONTENT"

RETRY_C=$(run_fetch_arm fatal 1)
checkline "17c: non-lock failure is STALE" "$RETRY_C" "STATUS=STALE"
checkeq "17c: original failure reason is retained" "$(printf '%s\n' "$RETRY_C" | sed -n '/^NOTE=/p')" "NOTE=git fetch origin failed (rc=128) in $T/clone: fatal: unable to access lab origin"
checkeq "17c: non-lock failure uses exactly one fetch" "$(fetch_calls)" "1"
checkno "17c: non-lock failure has no retry trace" "$RETRY_C" "driver pin fetch:"
```

For each controller mutation, use a fresh scratch tree under `$T` with `test_pin_root.sh` and `mission-control.sh` at their normal relative paths and redirect the selected `sed` output to that tree's `tools/launchd/lib/pin-root.sh`. `$H` is the pristine implemented helper. Run the copied suite with `TMPDIR="$T"` so both the source gate and the committed lab gate get the mutant. Verify one changed line and a successful `bash -n` before counting the named assertion failure as a kill.

| Single-line mutation | Must fail |
| --- | --- |
| `sed 's/"\$fetch_attempt" -lt 2/"$fetch_attempt" -lt 1/' "$H"` | 17a pinned status |
| `sed '/== \*"cannot lock ref"\*/s/.*/    :/' "$H"` | 17c exact fetch count |
| `sed 's/"\$fetch_attempt" -lt 2/"$fetch_attempt" -lt 3/' "$H"` | 17b exact fetch count |
| `sed "/printf 'driver pin fetch: git fetch origin succeeded/s/.*/    :/" "$H"` | 17a visible trace |

## Consumer audit and release note

- **Update** `tools/launchd/lib/pin-root.sh:191` to add the retry context only after a retry.
- **Keep** `tools/launchd/test_pin_root.sh:164` as the original §4 check.
- **Keep** `tools/launchd/nightly-eval.sh:108` as its independent abort message.
- **Keep** `tools/launchd/mission-control.sh:1242` (historical comment) and `:1264` (live failure log).
- **Keep** `docs/sprint-retros/iter337-pi-runner-consumer-census.txt:32` and `:33` (two matches each, recorded historical output). Neither mission skill tree has a hit.

The executor changes only the helper, its test, and `changelogs/unreleased/2026-11-30-pin-fetch-ref-lock-retry.md`. The shared source copy runs before the target-ref helper can load, so first-pass protection takes effect when the controller's rollout reaches that source copy.

```markdown
### Fixed — Driver pins retry a fetch ref-lock race (2026-11-30)

Concurrent mission fetches can update the shared origin/dev ref while a driver pin fetch is in progress. The pin retries once after one second when Git reports a ref-lock failure, logs a successful retry, and reports the retry in the stale-pin reason if it fails.

This fixes the ticket driver:pin-fetch-ref-lock-race.
```

## Executor gates

1. `/bin/bash tools/launchd/test_pin_root.sh` → rc 0, `128 passed, 0 failed` (117 base + 11).
2. Four mutation runs above → each KILLED by its named assertion, suite rc 1. The pristine suite must pass.
3. `shellcheck -S error tools/launchd/lib/pin-root.sh tools/launchd/test_pin_root.sh` → rc 0. Full `shellcheck -f gcc` on both must have no new finding versus base, comparing by code and source expression after line shifts. Base helper rows 169, 170 (SC2034), 227 (SC1090). Base test rows 6 (SC2034), 51 and 104 (SC2164), 282 (SC1090), 310 (SC2034), 354 and 446 (SC2016).
4. `/bin/bash -n tools/launchd/lib/pin-root.sh` and `/bin/bash -n tools/launchd/test_pin_root.sh` → both rc 0.
5. `make check-changelog` → rc 0.
6. Controller outside sandbox runs `make test-launchd-drivers` → rc 0. Label a permission or socket denial **UNINFORMATIVE UNDER SANDBOX**.
