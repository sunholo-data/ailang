# Fleet iteration 178 · idle fingerprint acknowledgements

Stapledon’s iteration 150 snapshot had `inbox=1` and hash `53d704cd…`. Iteration 151 ran with `inbox=0` and hash `3ba48fc5…`, with the other reported counts and head unchanged. The controller measured about 25 minutes for the extra record-only fire.

## Design

`--snapshot` atomically writes the existing first line followed by the exact C-sorted hash rows in the same pending file. After verifying the saved rows against their digest, `--record` retains every saved non-inbox row byte for byte and retains only saved inbox IDs still unread in one fresh pinned query, so any new unread ID or other mid-fire change stays eligible to wake the next fire. It hashes the resulting sorted rows, updates `inbox=`, preserves `fire=` and `at=`, atomically writes just the record line, and removes pending. An inbox read or validation failure or a legacy rowless pending file warns and promotes line 1 verbatim with rc 0, while a digest mismatch exits nonzero before writing the record. Fleet uses the same path and pinned `mission-fleet` inbox, which its controller leaves unread, so the normal fleet result is unchanged.

The scope is Bash 3.2 and BSD tools with jq, using the existing environment variables, Go code, and bare-read and summary formats.

Measured format edge case. The existing jq validator accepts the synthetic ID `a\ninbox b` with an embedded newline. It encodes as two rows, so if the next unread ID is the distinct ID `a`, the retained rows and live rows both equal `inbox a\n`, and the arrival is missed. Ordinary CLI sends use generated single-line IDs. Keep the requested validation and row format for this ticket.

## Helper edits

In `tools/launchd/lib/idle-fingerprint.sh`, replace lines 1–11 with this header.

```bash
#!/bin/bash
# driver:idle-fire-writes-full-block-report — three entry points:
#   bare        the driver's MISSION IDLE PRE-CHECK compares this with the record.
#   --snapshot  before the controller starts, save the fingerprint line and
#               its sorted input rows in the pending file keyed by MISSION_FIRE_ID.
#   --record    at the end of an eligible no-pick fire, verify the saved rows,
#               drop saved inbox IDs no longer unread, and retain all other rows.
#               New unread IDs and other mid-fire changes wake the next fire.
#               Warn and promote line 1 as-is if the inbox read fails or rows are absent.
#               A saved-row digest mismatch is fatal. Bare/snapshot read failures print
#               no fingerprint and exit nonzero. Bash 3.2 + BSD tools + jq.
```

Remove `record=0; [ "$mode" = read ] || record=1`. Move the temporary directory and EXIT trap above the record branch, after fire-ID validation, and put the following there. Remove the old inbox block and put `read_inbox || exit 1` at its call site. Keep the product/fleet input collectors and their required-variable/tool checks after the record branch.

```bash
tmp=$(mktemp -d -t idle-fp) || die 'mktemp failed'
trap 'rm -rf "$tmp"; if [ "$mode" != read ]; then rm -f "$fp_file.tmp.$$" "$pend_file.tmp.$$"; fi' EXIT

hash_rows() {
  local sum
  sum=$(shasum -a 256 <"$1" | awk '{print $1}') || return 1
  [[ "$sum" =~ ^[0-9a-f]{64}$ ]] || return 1
  printf '%s\n' "$sum"
}

read_inbox() {
  # Capture CLI diagnostics separately. A nil empty slice is JSON null.
  # Pin the store for both launchd and controller callers. A full page can be truncated.
  local LIMIT=1000 inbox_project="${AILANG_MESSAGES_PROJECT:-ailang-multivac}"
  [ "$fleet" -eq 0 ] || inbox_project=ailang-multivac
  env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT="$inbox_project" \
    ailang messages list --unread --inbox "mission-$name" --json --limit "$LIMIT" \
    >"$tmp/inbox.json" 2>"$tmp/err" \
    || { echo "inbox read failed: $(tail -1 "$tmp/err")" >&2; return 1; }
  n_in=$(jq -ers 'if length==1 and (.[0]==null or (.[0]|type)=="array") then .[0] // []
      | if all(.[]; (.message_id|type)=="string" and (.message_id|length)>0) then .
        else error("missing message_id") end
      else error("not an inbox array/null") end | length' \
    "$tmp/inbox.json" 2>"$tmp/err") \
    || { echo "inbox JSON unparseable: $(tail -1 "$tmp/err")" >&2; return 1; }
  [ "$n_in" -lt "$LIMIT" ] || { echo "inbox list hit --limit $LIMIT (truncates silently)" >&2; return 1; }
  jq -r '. // [] | .[] | "inbox \(.message_id)"' "$tmp/inbox.json" >"$tmp/inbox" 2>"$tmp/err" \
    || { echo "inbox IDs unparseable: $(tail -1 "$tmp/err")" >&2; return 1; }
}
```

Insert this after the record branch’s existing timestamp validation and before its `mkdir`. Leave its atomic one-line writer and pending removal in place. `FILENAME == ARGV[1]` also handles a zero-row unread file.

```bash
  tail -n +2 "$pend_file" >"$tmp/rows" || die "cannot read snapshot rows from $pend_file"
  if [ -s "$tmp/rows" ]; then
    original=$(hash_rows "$tmp/rows") || die 'cannot hash snapshot rows'
    [ "$original" = "${snap%% *}" ] || die 'snapshot rows do not match fingerprint'
    if read_inbox 2>"$tmp/inbox-error"; then
      LC_ALL=C awk 'FILENAME == ARGV[1] { unread[$0] = 1; next }
        $0 !~ /^inbox / || ($0 in unread) { print }' "$tmp/inbox" "$tmp/rows" \
        | LC_ALL=C sort >"$tmp/kept" || die 'cannot filter snapshot rows'
      hash=$(hash_rows "$tmp/kept") || die 'cannot hash retained snapshot rows'
      kept=$(LC_ALL=C awk '/^inbox / { count++ } END { print count+0 }' "$tmp/kept") \
        || die 'cannot count retained inbox rows'
      summary=$(printf '%s\n' "${snap#* }" | sed -E "s/ inbox=[0-9]+ / inbox=$kept /") || die 'cannot update snapshot summary'
      snap="$hash $summary"
    else
      printf 'idle-fingerprint: warning: %s; promoting snapshot unchanged\n' "$(tail -1 "$tmp/inbox-error")" >&2
    fi
  else
    echo 'idle-fingerprint: warning: snapshot has no rows; promoting snapshot unchanged' >&2
  fi
```

Replace the final hash pipeline and validation with these two lines. Keep summary assembly and stdout unchanged.

```bash
LC_ALL=C sort "$tmp/head" "$tmp/ledger" "$tmp/directives" "$tmp/inbox" "$tmp/red" "$tmp/nightly" "$tmp/tickets" "$tmp/required" >"$tmp/rows" || die 'sort failed'
hash=$(hash_rows "$tmp/rows") || die 'hash failed'
```

Within the existing snapshot branch, replace the write block after `mkdir`.

```bash
  if ! { { printf '%s fire=%s at=%s\n' "$line" "$fire" "$(date +%s)" && cat "$tmp/rows"; } >"$pend_file.tmp.$$" \
    && mv "$pend_file.tmp.$$" "$pend_file"; }; then die "cannot write $pend_file"; fi
```

## Fixture and mutations

Use the existing `fp`/`hash`, `reset_stub`, `$S/mail` and `$TMP/herr` in `tools/launchd/test_mission_idle_fingerprint.sh`. Keep the extracted driver, wrong-fire, dynamic and atomic failure arms. Start each added case with clean fixture record/pending paths and reset stubs, and keep the default-state check after the added arms. In successes check the one-line file against stdout via `cmp -s "$file" <(printf '%s\n' "$rec")` and check pending removal. Inspect stderr before the next `fp` overwrites it.

- **h, snapshot format.** Replace the existing fire-1 pending format and stdout comparisons with comparisons against `start=$(head -1 "$pend")`. Check the existing regex against that line and strip its suffix to compare with both snapshot stdout and the pre-change bare line. Check that `tail -n +2 "$pend"` is nonempty, C-sorted, and hashes to the first field of `start`.
- **c, non-inbox change.** Keep the existing fire-1 product commit and push to fixture main with empty mail. Assert the live hash moves and both the record digest and printed digest equal the snapshot digest. Keep the exact existing failure `FAIL record recomputed instead of promoting the snapshot`.
- **b, new unread ID.** Before a, snapshot with empty mail and then stage `[{"message_id":"msg-new"}]`. Require the record hash to equal the snapshot hash and differ from the next bare hash. Use `FAIL record absorbed a mid-fire inbox arrival`.
- **a and d, acknowledgement and kept count.** Snapshot with `msg-keep` and `msg-ack`, then leave only `msg-keep` unread. Compare hashes alone first and require the record hash to equal the next bare hash and differ from the snapshot hash. Use `FAIL acknowledged inbox ID kept record awake`. Then check ` inbox=1 ` and equality of the exact saved `fire=`/`at=` suffix. Use `FAIL record inbox count did not match kept rows` for the count check.
- **e, failed or invalid fresh read.** Snapshot nonempty mail and save its first line. Repeat on fresh cases with `STUB_MAIL_FAIL=1`, a missing ID (`[{}]`), and the existing jq 1,000-row fixture. Require rc 0, identical saved line on stdout and on disk, pending gone, and a stderr warning with `inbox read failed: mail failed`, `inbox JSON unparseable:`, or `inbox list hit --limit 1000` respectively.
- **f, legacy.** Replace a fresh pending file with its first line only inside the fixture. Require rc 0, identical line on stdout and on disk, pending gone, and the stderr warning `snapshot has no rows`.
- **g, corrupt rows.** Append `inbox forged` to a multi-line snapshot in a clean case. Require nonzero rc, empty stdout, no record, pending retained, and `snapshot rows do not match fingerprint` on stderr. Use `FAIL corrupt snapshot rows were accepted` for the rc/output/record check.

Append these five entries to the existing mutation list. Each line is a `case` arm. Retain the existing `cmp -s` guard for every edited mutant and verify the first `FAIL` matches `expected_fail`.

```bash
promote-unchanged) sed '/^      snap="\$hash /s/.*/      : "$hash" "$summary"/' "$HELPER" >"$TMP/helper"; expected_fail='FAIL acknowledged inbox ID kept record awake' ;;
inbox-union) sed '/in unread) { print }/s@.*{ print }@        { print; seen[$0]=1 } END { for (row in unread) if (!(row in seen)) print row }@' "$HELPER" >"$TMP/helper"; expected_fail='FAIL record absorbed a mid-fire inbox arrival' ;;
drop-non-inbox) sed '/in unread) { print }/s/!~/~/' "$HELPER" >"$TMP/helper"; expected_fail='FAIL record recomputed instead of promoting the snapshot' ;;
keep-inbox-count) sed '/^      summary=.*sed -E/s/.*/      summary=${snap#* }; : "$kept"/' "$HELPER" >"$TMP/helper"; expected_fail='FAIL record inbox count did not match kept rows' ;;
skip-row-check) sed '/snapshot rows do not match fingerprint/s/\[ .* \]/true/' "$HELPER" >"$TMP/helper"; expected_fail='FAIL corrupt snapshot rows were accepted' ;;
```

Re-anchor `store-pin` to `sed 's/^[[:space:]]*env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT="[^"]*" \\$/  \\/'` and `nightly-omit` to `sed '/^LC_ALL=C sort "\$tmp\/head"/s/ "\$tmp\/nightly"//'`. The existing `limit`, fire-mode, fire-ID and other anchors still match.

An in-memory reconstruction passed Bash 3.2 parsing and ShellCheck. BSD sed changed the helper for each new and re-anchored mutation, and the other 26 helper sed expressions still applied. The row probes confirmed intersection, empty unread input, and preservation of non-inbox row bytes. The executor verifies the kill counts end to end.

The downstream `tools/launchd/test_mission_fleet_idle.sh` has two whole-pending comparisons. In `snapshot_promotion`, use `start=$(head -1 "$PENDING")` and compare `start` with the formatted first line. In `driver_snapshot`, extract `stamp` from `head -1 "$PENDING"` and compare `head -1 "$PENDING"` against the expected first line. Keep the exact stale sentinel comparisons. For promotion, remove `READS_DISABLED=1` only from the successful `--record` and replace the empty read-log check with `cmp -s "$FIX/reads" <(printf 'ailang\n')`. That checks exactly one inbox call with the existing argv/project checks and rules out any Git, GitHub or ticket reread. Keep the fixture’s mid-fire ticket delta and one-line record assertions.

## Prose and changelog

Use this replacement for the two promotion lines in `.claude/skills/mission-control/resources/gate-5-retro.md` and its identical `.agents/skills/mission-control/resources/gate-5-retro.md` mirror.

> It records the snapshot the driver took before you started (keyed by `MISSION_FIRE_ID`), dropping only saved inbox IDs that are no longer unread. New unread IDs and other mid-fire changes, including attended rulings, still wake the next fire. If the inbox read fails or the snapshot predates row storage, it warns and promotes the original line.

The executor edits the `.claude` copy and the controller applies the identical hunk to the protected `.agents` copy. `rg -n --hidden -e 'idle-fingerprint' -e '--record' docs` returned zero hits. The driver uses pending only for existence and cleanup.

Create `changelogs/unreleased/2026-12-06-idle-fingerprint-record-drops-acked-inbox.md` with this content.

```markdown
### Fixed — Acknowledged inbox messages no longer trigger an extra mission fire (2026-12-06)

The idle fingerprint now drops inbox IDs acknowledged during a no-pick fire. New unread messages and other mid-fire input changes still wake the next fire.

Ticket signature is idle-fingerprint:controller-inbox-ack-rewakes-next-fire.
```

## Gates

1. `/bin/bash tools/launchd/test_mission_idle_fingerprint.sh` → rc 0 with three PASS lines.
2. `/bin/bash tools/launchd/test_mission_idle_fingerprint.sh --mutations` → rc 0 with 39 KILLED (34 existing + 5 new), zero survivors, and all specified first failures matched.
3. `shellcheck -x -s bash tools/launchd/lib/idle-fingerprint.sh tools/launchd/test_mission_idle_fingerprint.sh` → rc 0.
4. `make check-changelog` → rc 0.

The controller runs `make test-launchd-drivers` and mission dry-runs outside the sandbox. Use `AILANG_DRIVER_PINNED=worktree-test` and `MISSION_DRY_RUN=1` with disposable home, worktree and log paths. Require suite rc 0 and rc 0 with `DRY RUN ok` before snapshot/promotion, with healthy and degraded lane results for the corresponding dry-runs. All state assertions observe disposable fixtures and the real `$HOME/.ailang/state` stays untouched. Report any sandbox permission/socket denial as `UNINFORMATIVE UNDER SANDBOX`.
