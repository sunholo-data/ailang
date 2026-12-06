#!/bin/bash
# driver:idle-fire-writes-full-block-report — extracted block + real local Git, stub APIs.
# All state (including HOME and Git config) is private to this worktree-local mktemp.
# The extracted block invokes these functions/variables through eval; subshell
# isolation and literal mutation strings are intentional.
# shellcheck disable=SC2030,SC2031,SC2034,SC2329,SC2016
set -uo pipefail
HERE=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P) || exit 1
# shellcheck source=tools/launchd/lib/test-tmp.sh
. "$HERE/lib/test-tmp.sh" || exit 1
ROOT=$(cd "$HERE/../.." && pwd)
DRIVER=${IDLE_TEST_DRIVER:-$HERE/mission-control.sh}
HELPER=${IDLE_TEST_HELPER:-$HERE/lib/idle-fingerprint.sh}
fail() { echo "FAIL $*" >&2; exit 1; }
TMP=$(mc_test_mktemp_d .mission-idle-fingerprint "$ROOT") || exit 1
trap 'rm -rf "$TMP"' EXIT
export HOME="$TMP/home" TMPDIR="$TMP/tmp" IDLE_STATE_DIR="$TMP/state"
export AILANG_STATE_DIR="$TMP/slots" STATE_DIR="$IDLE_STATE_DIR"
mkdir -p "$HOME" "$TMPDIR" "$STATE_DIR" "$AILANG_STATE_DIR"
unset MISSION_DRY_RUN MISSION_FIRE_ID
# Ambient scope guards/config must never turn a fixture into a write to the host repo.
for key in $(env | sed -n 's/^\(GIT_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$key"; done
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=idle-test GIT_AUTHOR_EMAIL=idle@invalid
export GIT_COMMITTER_NAME=idle-test GIT_COMMITTER_EMAIL=idle@invalid
export LC_ALL=C
case "${1:-}" in
  --mutations)
    /bin/bash "$0" >"$TMP/control" 2>&1 || { cat "$TMP/control"; fail 'pristine control'; }
    for mutant in excludes exclude-root-verification exclude-dd-verification exclude-dd-broad exclude-record-eval exclude-evaluations-broad exclude-record-eval-no-suffix exclude-record-eval-any-mission exclude-record-eval-any-verdict exclude-record-any-dir wrong-record keep-changed fail-closed age limit pending store-pin dry-run fire-check record-as-snapshot snapshot-keeps-stale nightly-omit nightly-all-comments widen narrow nopr nouniq nowhole idonly \
        nightly-targets-use-id nightly-targets-omit-set nightly-targets-omit-kind nightly-targets-ignore-count nightly-targets-unsorted \
        promote-unchanged inbox-union drop-non-inbox keep-inbox-count skip-row-check; do
      cp "$DRIVER" "$TMP/driver"; cp "$HELPER" "$TMP/helper"
      expected_fail=''
      mutation_target=helper
      case "$mutant" in
        excludes) sed '/:(exclude)/d' "$HELPER" >"$TMP/helper" ;;
        exclude-root-verification) sed '/(exclude)verification\//d' "$HELPER" >"$TMP/helper" ;;
        exclude-dd-verification) sed '/(exclude)design_docs\/verification\//d' "$HELPER" >"$TMP/helper" ;;
        exclude-dd-broad) sed 's|(exclude)design_docs/verification/${name}-iter\*|(exclude)design_docs/verification/*|' "$HELPER" >"$TMP/helper" ;;
        exclude-record-eval)
          sed '\|:(exclude)\.ailang/state/evaluations/eval_MISSION-ITER-\*_record\.json|d' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL record-only evaluation JSON commit moved hash'
          ;;
        exclude-evaluations-broad)
          sed 's|:(exclude)\.ailang/state/evaluations/eval_MISSION-ITER-\*_record\.json|:(exclude).ailang/state/evaluations/*|' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL ordinary evaluation JSON commit did not move hash'
          ;;
        exclude-record-eval-no-suffix)
          sed 's|:(exclude)\.ailang/state/evaluations/eval_MISSION-ITER-\*_record\.json|:(exclude).ailang/state/evaluations/eval_MISSION-ITER-*|' "$HELPER" >"$TMP/helper" || fail "mutant $mutant sed failed"
          expected_fail='FAIL MISSION-ITER round evaluation JSON commit did not move hash'
          ;;
        exclude-record-eval-any-mission)
          sed 's|:(exclude)\.ailang/state/evaluations/eval_MISSION-ITER-\*_record\.json|:(exclude).ailang/state/evaluations/eval_*_record.json|' "$HELPER" >"$TMP/helper" || fail "mutant $mutant sed failed"
          expected_fail='FAIL non-MISSION-ITER record evaluation JSON commit did not move hash'
          ;;
        exclude-record-eval-any-verdict)
          sed 's|:(exclude)\.ailang/state/evaluations/eval_MISSION-ITER-\*_record\.json|:(exclude).ailang/state/evaluations/eval_MISSION-ITER-*_*.json|' "$HELPER" >"$TMP/helper" || fail "mutant $mutant sed failed"
          expected_fail='FAIL MISSION-ITER round evaluation JSON commit did not move hash'
          ;;
        exclude-record-any-dir)
          sed 's|:(exclude)\.ailang/state/evaluations/eval_MISSION-ITER-\*_record\.json|:(exclude)*_record.json|' "$HELPER" >"$TMP/helper" || fail "mutant $mutant sed failed"
          expected_fail='FAIL non-MISSION-ITER record evaluation JSON commit did not move hash'
          ;;
        wrong-record) mutation_target=driver; sed 's|_mi_file="$STATE_DIR/mission-${MISSION_NAME}-idle-fingerprint"|_mi_file="$STATE_DIR/mission-wrong-idle-fingerprint"|' "$DRIVER" >"$TMP/driver" ;;
        keep-changed) mutation_target=driver; awk '/rm -f "\$_mi_file" # changed/{next} {print}' "$DRIVER" >"$TMP/driver" ;;
        fail-closed) mutation_target=driver; sed '/# failed read consumed/a\
      exit 0
' "$DRIVER" >"$TMP/driver" ;;
        age) mutation_target=driver; sed 's/"$_mi_age" -gt 86400/"$_mi_age" -gt 999999999/' "$DRIVER" >"$TMP/driver" ;;
        limit) sed 's/\[ "$n_in" -lt "$LIMIT" \]/true/' "$HELPER" >"$TMP/helper" ;;
        store-pin) sed 's/^[[:space:]]*env AILANG_STORAGE_MESSAGING=gcp AILANG_MESSAGES_PROJECT="[^"]*" \\$/  \\/' "$HELPER" >"$TMP/helper" ;;
        dry-run) mutation_target=driver; sed 's/ && \[ "${MISSION_DRY_RUN:-0}" != 1 \]; then/; then/' "$DRIVER" >"$TMP/driver" ;;
        fire-check) sed 's/\*" fire=$fire at="\*) ;;/*) ;;/' "$HELPER" >"$TMP/helper" ;;
        record-as-snapshot) sed 's/1:--record) mode=record ;;/1:--record) mode=snapshot ;;/' "$HELPER" >"$TMP/helper" ;;
        snapshot-keeps-stale) mutation_target=driver; awk '/^  rm -f "\$STATE_DIR\/mission-\$\{MISSION_NAME\}-idle-fingerprint.pending"$/ && !done {done=1; next} {print}' "$DRIVER" >"$TMP/driver" ;;
        pending) sed 's/\["failure", "timed_out", "cancelled", "action_required", "startup_failure"\]/["failure", "timed_out", "cancelled", "action_required", "startup_failure", null]/' "$HELPER" >"$TMP/helper" ;;
        nightly-omit)
          sed '/^LC_ALL=C sort "\$tmp\/head"/s/ "\$tmp\/nightly"//' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL nightly failure comment did not move hash'
          ;;
        nightly-all-comments)
          sed '/map(select(\.body | startswith("The nightly ")))/d' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL nightly triage comment moved hash'
          ;;
        widen)
          sed '/map(select(\.body | startswith/s/startswith("The nightly ")/startswith("The ")/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL nightly triage comment moved hash'
          ;;
        narrow)
          sed '/map(select(\.body | startswith/s/startswith("The nightly ")/startswith("The nightly make test")/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL nightly golden failure comment did not move hash'
          ;;
        nopr)
          sed '/select(has("pull_request") | not)/d' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL nightly pull request triggered a comments read'
          ;;
        nouniq)
          sed 's/ or (map(\.id)|unique|length)!=$expected//' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL nightly duplicate comment id was accepted'
          ;;
        nowhole)
          sed 's/def whole: type=="number" and \. == floor;/def whole: true;/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL nightly fractional issue number was accepted'
          ;;
        idonly)
          sed '/"nightly comment:/s/:\\(\.id)//' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL nightly replaced report did not move hash'
          ;;
        nightly-targets-use-id)
          sed 's/if \$targets != null then/if false then/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL repeated nightly target set moved hash'
          ;;
        nightly-targets-omit-set)
          sed 's/(\$targets | unique)/[]/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL changed nightly target set did not move hash'
          ;;
        nightly-targets-omit-kind)
          sed 's/\[\$kind, (\$targets | unique)\]/[($targets | unique)]/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL different nightly kind with same targets did not move hash'
          ;;
        nightly-targets-ignore-count)
          sed 's/if (\$targets | length) == (.count | tonumber) then/if true then/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL mismatched nightly target count did not move hash'
          ;;
        nightly-targets-unsorted)
          sed 's/(\$targets | unique)/($targets | reduce .[] as $t ([]; if index($t) == null then . + [$t] else . end))/' "$HELPER" >"$TMP/helper"
          expected_fail='FAIL reordered nightly target set moved hash'
          ;;
        promote-unchanged) sed '/^      snap="\$hash /s/.*/      : "$hash" "$summary"/' "$HELPER" >"$TMP/helper"; expected_fail='FAIL acknowledged inbox ID kept record awake' ;;
        inbox-union) sed '/in unread) { print }/s@.*{ print }@        { print; seen[$0]=1 } END { for (row in unread) if (!(row in seen)) print row }@' "$HELPER" >"$TMP/helper"; expected_fail='FAIL record absorbed a mid-fire inbox arrival' ;;
        drop-non-inbox) sed '/in unread) { print }/s/!~/~/' "$HELPER" >"$TMP/helper"; expected_fail='FAIL record recomputed instead of promoting the snapshot' ;;
        keep-inbox-count) sed '/^      summary=.*sed -E/s/.*/      summary=${snap#* }; : "$kept"/' "$HELPER" >"$TMP/helper"; expected_fail='FAIL record inbox count did not match kept rows' ;;
        skip-row-check) sed '/snapshot rows do not match fingerprint/s/\[ .* \]/true/' "$HELPER" >"$TMP/helper"; expected_fail='FAIL corrupt snapshot rows were accepted' ;;
      esac
      if [ "$mutation_target" = helper ]; then
        if cmp -s "$HELPER" "$TMP/helper"; then fail "mutant $mutant sed did not apply"; fi
      elif cmp -s "$DRIVER" "$TMP/driver"; then
        fail "mutant $mutant unchanged"
      fi
      IDLE_TEST_DRIVER="$TMP/driver" IDLE_TEST_HELPER="$TMP/helper" /bin/bash "$0" >"$TMP/mutant.log" 2>&1
      rc=$?
      if [ "$rc" -eq 0 ] || ! grep -q '^FAIL ' "$TMP/mutant.log"; then
        cat "$TMP/mutant.log"; fail "$mutant survived or fixture failed"
      fi
      first_fail=$(sed -n '/^FAIL /{p;q;}' "$TMP/mutant.log")
      if [ -n "$expected_fail" ] && [ "$first_fail" != "$expected_fail" ]; then
        cat "$TMP/mutant.log"; fail "$mutant expected '$expected_fail', got '$first_fail'"
      fi
      echo "MUTATION $mutant KILLED: $first_fail"
    done
    exit 0 ;;
  '') ;;
  *) exit 2 ;;
esac
block=$(awk '/--- MISSION IDLE PRE-CHECK START ---/{on=1} on{print} /--- MISSION IDLE PRE-CHECK END ---/{exit}' "$DRIVER")
[ -n "$block" ] || fail extraction
H1=$(printf '%064d' 0); H2=$(printf '%064d' 1)
NOW=$(date +%s)
run() { # mission rc output record [work-item]
  ( export MISSION_NAME="$1" AILANG_MISSION_WORK_ITEM="${5:-}"
    STUB_RC=$2; STUB_OUT=$3; CALLS=0; LOGS=""
    export STATE_DIR="$TMP/block-$RANDOM" IDLE_STATE_DIR="$TMP/block-$RANDOM"
    IDLE_STATE_DIR=$STATE_DIR
    export AILANG_STATE_DIR="$STATE_DIR/slots"
    mkdir -p "$STATE_DIR" "$AILANG_STATE_DIR"
    f="$STATE_DIR/mission-${MISSION_NAME}-idle-fingerprint"
    [ -z "$4" ] || printf '%s\n' "$4" >"$f"
    if [ -n "${SEED_ROWS:-}" ]; then
      i=0; while [ "$i" -lt "$SEED_ROWS" ]; do echo "old-row $i"; i=$((i+1)); done \
        >"$AILANG_STATE_DIR/mission-${MISSION_NAME}-slot-verdicts.log"
    fi
    MC_DRIVER_ROOT=/nonexistent; TRANSIENT_RETRIES=3
    log() { LOGS="$LOGS|$*"; }
    _mc_bounded() {
      [ "$1" = 180 ] && [ "$2" = /bin/bash ] && [ "$3" = /nonexistent/tools/launchd/lib/idle-fingerprint.sh ] || fail 'bounded helper command'
      [ ! -t 0 ] && [ -z "$(cat)" ] || fail 'helper stdin not EOF'
      [ "${IDLE_STATE_DIR:-}" = "$STATE_DIR" ] || fail 'helper state seam'
      CALLS=$((CALLS+1)); MC_BOUNDED_OUT="$STUB_OUT"; return "$STUB_RC"
    }
    result() {
      kept=no; [ ! -f "$f" ] || kept=yes
      rows=0; slot="$AILANG_STATE_DIR/mission-${MISSION_NAME}-slot-verdicts.log"
      [ ! -f "$slot" ] || rows=$(wc -l <"$slot" | tr -d ' ')
      echo "$1 CALLS=$CALLS kept=$kept rows=$rows $LOGS"
      [ ! -f "$slot" ] || cat "$slot"
    }
    exit() { result "EXIT ${1:-0}"; builtin exit 0; }
    eval "$block"
    result FELLTHROUGH
  ) < /dev/null
}
out=$(run world 0 "noise
$H1 head=1234567" "$H1 at=$NOW")
case "$out" in 'EXIT 0 CALLS=1 kept=yes rows=1 '* ) ;; *) fail "unchanged: $out";; esac
printf '%s\n' "$out" | grep -Eq '^[0-9TZ:-]+ verdict=IDLE rc=0 attempt=1/3 elapsed_s=0 stamps=0 controller=none$' || fail "IDLE layout: $out"
out=$(SEED_ROWS=250 run world 0 "$H1" "$H1 at=$NOW")
case "$out" in 'EXIT 0 CALLS=1 kept=yes rows=200 '*) ;; *) fail "slot history not trimmed to 200: $(printf '%s' "$out" | head -1)";; esac
out=$(MISSION_DRY_RUN=1 run world 0 "$H1" "$H1 at=$NOW")
case "$out" in 'FELLTHROUGH CALLS=0 kept=yes rows=0 '*) ;; *) fail "dry run touched the idle record: $out";; esac
out=$(run world 0 "$H2" "$H1 at=$NOW")
case "$out" in 'FELLTHROUGH CALLS=1 kept=no rows=0 '*changed*) ;; *) fail "changed: $out";; esac
out=$(run world 0 "$H1" '')
case "$out" in 'FELLTHROUGH CALLS=0 kept=no rows=0 '*) ;; *) fail "no record: $out";; esac
for at in "$((NOW-86401))" garbled '' 999999999999999999999999999999999999999; do
  out=$(run world 0 "$H1" "$H1 at=$at")
  case "$out" in 'FELLTHROUGH CALLS=0 kept=no rows=0 '*expired*) ;; *) fail "expired ($at): $out";; esac
done
out=$(run world 0 "$H1" "$H1 missing-timestamp")
case "$out" in 'FELLTHROUGH CALLS=0 kept=no rows=0 '*expired*) ;; *) fail "missing at: $out";; esac
for kind in error timeout empty garbage hash-error; do
  rc=0; val=''
  case "$kind" in
    error) rc=1; val='idle-fingerprint: HTTP 502';;
    timeout) rc=124; val='timed out';;
    garbage) val='not-a-hash';;
    hash-error) rc=1; val="$H1";;
  esac
  out=$(run world "$rc" "$val" "$H1 at=$NOW")
  case "$out" in 'FELLTHROUGH CALLS=1 kept=no rows=0 '*cannot\ read*proceeding*) ;; *) fail "failed read $kind: $out";; esac
  case "$out" in *"rc=$rc"*"$val"*) ;; *) fail "lost failure diagnostic: $out";; esac
done
for m in triage world; do
  wi=''; [ "$m" != world ] || wi=item-1
  out=$(run "$m" 0 "$H1" "$H1 at=$NOW" "$wi")
  case "$out" in 'FELLTHROUGH CALLS=0 kept=yes rows=0 '*) ;; *) fail "excluded $m/$wi: $out";; esac
done
ln_kill=$(grep -n 'kill switch present' "$DRIVER" | head -1 | cut -d: -f1)
ln_tr=$(grep -n 'TRIAGE IDLE PRE-CHECK END' "$DRIVER" | cut -d: -f1)
ln_idle=$(grep -n 'MISSION IDLE PRE-CHECK START' "$DRIVER" | cut -d: -f1)
ln_drain=$(grep -n '^_mc_drain_notices$' "$DRIVER" | head -1 | cut -d: -f1)
ln_probe=$(grep -n '^_an_probed=":"' "$DRIVER" | head -1 | cut -d: -f1)
[ "$ln_kill" -lt "$ln_tr" ] && [ "$ln_idle" -eq "$((ln_tr+2))" ] && [ "$ln_idle" -lt "$ln_drain" ] && [ "$ln_idle" -lt "$ln_probe" ] || fail placement
echo 'PASS driver arms, slot layout, stdin EOF, state seam and placement'

# Fire-start snapshot (evaluator finding, iteration 91): the record must be the inputs the
# controller STARTED from, so the snapshot block runs once per fire before the controller.
sblock=$(awk '/--- MISSION IDLE SNAPSHOT START ---/{on=1} on{print} /--- MISSION IDLE SNAPSHOT END ---/{exit}' "$DRIVER")
[ -n "$sblock" ] || fail 'snapshot extraction'
snap() { # mission rc write(yes|no) [work-item]
  ( export MISSION_NAME="$1" AILANG_MISSION_WORK_ITEM="${4:-}" MISSION_FIRE_ID=fire-9
    STUB_RC=$2; WRITE=$3; CALLS=0; LOGS=""
    STATE_DIR="$TMP/snap-$RANDOM"; mkdir -p "$STATE_DIR"
    pf="$STATE_DIR/mission-${MISSION_NAME}-idle-fingerprint.pending"
    echo stale >"$pf"
    MC_DRIVER_ROOT=/nonexistent
    log() { LOGS="$LOGS|$*"; }
    _mc_bounded() {
      [ "$1" = 180 ] && [ "$2" = /bin/bash ] && [ "$3" = /nonexistent/tools/launchd/lib/idle-fingerprint.sh ] \
        && [ "$4" = --snapshot ] || fail 'snapshot argv'
      [ ! -t 0 ] && [ -z "$(cat)" ] || fail 'snapshot stdin not EOF'
      [ "${IDLE_STATE_DIR:-}" = "$STATE_DIR" ] || fail 'snapshot state seam'
      [ "$(cat "$pf" 2>/dev/null)" != stale ] || fail 'stale pending not cleared before the snapshot'
      CALLS=$((CALLS+1)); [ "$WRITE" != yes ] || echo "$H1 fire=fire-9 at=1" >"$pf"
      MC_BOUNDED_OUT="$H1 x"; return "$STUB_RC"
    }
    eval "$sblock"
    has=no; [ ! -f "$pf" ] || has=yes
    echo "CALLS=$CALLS pending=$has $LOGS" ) < /dev/null
}
out=$(snap world 0 yes)
case "$out" in 'CALLS=1 pending=yes |world: idle snapshot taken for fire-9'*) ;; *) fail "snapshot ok: $out";; esac
out=$(snap world 1 yes)
case "$out" in 'CALLS=1 pending=no '*'cannot be recorded'*) ;; *) fail "failed snapshot kept a pending: $out";; esac
out=$(snap world 0 no)
case "$out" in 'CALLS=1 pending=no '*'cannot be recorded'*) ;; *) fail "rc0 without a file: $out";; esac
out=$(snap triage 0 yes)
case "$out" in 'CALLS=0 pending=yes '*) ;; *) fail "snapshot ran for triage: $out";; esac
out=$(snap world 0 yes item-1)
case "$out" in 'CALLS=0 pending=yes '*) ;; *) fail "snapshot ran for a work item: $out";; esac
ln_snap=$(grep -n 'MISSION IDLE SNAPSHOT START' "$DRIVER" | cut -d: -f1)
ln_dry=$(grep -n 'log "DRY RUN ok:' "$DRIVER" | head -1 | cut -d: -f1)
ln_pid=$(grep -n '> "\$PIDFILE"' "$DRIVER" | head -1 | cut -d: -f1)
ln_fire=$(grep -n '^MISSION_FIRE_ID=' "$DRIVER" | head -1 | cut -d: -f1)
ln_ctl=$(grep -n 'CONTROLLER_PID=\$!' "$DRIVER" | head -1 | cut -d: -f1)
[ -n "$ln_snap" ] && [ "$ln_dry" -lt "$ln_snap" ] && [ "$ln_pid" -lt "$ln_snap" ] && [ "$ln_fire" -lt "$ln_snap" ] \
  && [ "$ln_snap" -lt "$ln_ctl" ] || fail "snapshot placement dry=$ln_dry pid=$ln_pid fire=$ln_fire snap=$ln_snap ctl=$ln_ctl"
echo 'PASS fire-start snapshot: argv, stdin EOF, stale cleared, failures leave none, exclusions, placement'

# Real Git fixture. Git mutations below are ONLY inside this disposable repository.
REAL_GIT=$(command -v git); export REAL_GIT
BIN="$TMP/bin"; S="$TMP/stubs"; mkdir -p "$BIN" "$S"
export STUB_DIR="$S" MISSION_NAME=world MISSION_REPO=example/world
export MISSION_DOC=design_docs/world-mission.md MISSION_WORKDIR="$TMP/work"
export MISSION_DIRECTIVE_AUTHORS=' MarkEdmondson1234 , second-author '
"$REAL_GIT" init -q --bare "$TMP/origin" || fail 'bare init'
"$REAL_GIT" clone -q "$TMP/origin" "$MISSION_WORKDIR" 2>"$TMP/git.err" || fail clone
"$REAL_GIT" -C "$MISSION_WORKDIR" symbolic-ref HEAD refs/heads/dev
mkdir -p "$MISSION_WORKDIR/design_docs"
charter() {
  cat >"$MISSION_WORKDIR/$MISSION_DOC" <<DOC
<!-- decision-ledger:start -->
| ID | STATUS | Decision | Evidence |
| D-WORLD-1 | $1 | a ruling | evidence |
<!-- decision-ledger:end -->
DOC
}
commit() {
  "$REAL_GIT" -C "$MISSION_WORKDIR" add . || fail 'fixture add'
  "$REAL_GIT" -C "$MISSION_WORKDIR" -c core.hooksPath=/dev/null commit -qm fixture || fail 'fixture commit'
  "$REAL_GIT" -C "$MISSION_WORKDIR" -c core.hooksPath=/dev/null push -q origin HEAD:dev || fail 'fixture push'
}
charter OPEN; echo product >"$MISSION_WORKDIR/product.txt"; commit
"$REAL_GIT" -C "$MISSION_WORKDIR" symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/dev
cat >"$BIN/git" <<'STUB'
#!/bin/bash
case "$*" in *' fetch '*) [ -z "${STUB_FETCH_FAIL:-}" ] || { echo 'fetch failed' >&2; exit 1; };; esac
exec "$REAL_GIT" "$@"
STUB
cat >"$BIN/gh" <<'STUB'
#!/bin/bash
[ -z "${STUB_GH_FAIL:-}" ] || { echo 'HTTP 502' >&2; exit 1; }
case "$*" in
  'api --paginate repos/example/world/issues/99/comments?per_page=100') cat "$STUB_DIR/comments";;
  'api repos/example/world/commits/'*'/check-runs --paginate') echo "$2" >"$STUB_DIR/checks_path"; cat "$STUB_DIR/checks";;
  'api --paginate repos/example/world/issues?state=open&labels=nightly-rig&per_page=100')
    [ "${STUB_NIGHTLY_FAIL:-}" != issues ] || { echo 'HTTP 502' >&2; exit 1; }
    cat "$STUB_DIR/nightly-issues";;
  'api --paginate repos/example/world/issues/392/comments?per_page=100'|'api --paginate repos/example/world/issues/392.5/comments?per_page=100')
    [ "${STUB_NIGHTLY_FAIL:-}" != comments ] || { echo 'HTTP 502' >&2; exit 1; }
    cat "$STUB_DIR/nightly-comments";;
  *) echo "unexpected gh $*" >&2; exit 9;;
esac
STUB
cat >"$BIN/ailang" <<'STUB'
#!/bin/bash
[ "$*" = 'messages list --unread --inbox mission-world --json --limit 1000' ] || { echo "unexpected ailang $*" >&2; exit 9; }
# The reader (launchd bash driver) and the writer (controller zsh) inherit different stores; the
# helper must pin the canonical one itself or the two hash different inboxes.
[ "${AILANG_STORAGE_MESSAGING:-}" = gcp ] && [ -n "${AILANG_MESSAGES_PROJECT:-}" ] \
  || { echo "store not pinned: ${AILANG_STORAGE_MESSAGING:-unset}" >&2; exit 8; }
[ -z "${STUB_MAIL_FAIL:-}" ] || { echo 'mail failed' >&2; exit 1; }
echo 'warning only on stderr' >&2
cat "$STUB_DIR/mail"
STUB
chmod +x "$BIN/git" "$BIN/gh" "$BIN/ailang"
export PATH="$BIN:$PATH"
# Hostile caller store: what the launchd driver would pass if anything set it, or local.
export AILANG_STORAGE_MESSAGING=local; unset AILANG_MESSAGES_PROJECT
reset_stub() {
  echo '[]' >"$S/comments"; echo '[]' >"$S/mail"
  echo '{"total_count":0,"check_runs":[]}' >"$S/checks"
  echo '[]' >"$S/nightly-issues"; echo '[]' >"$S/nightly-comments"
  echo 99 >"$STATE_DIR/mission-world-gh-issue"
}
fp() { /bin/bash "$HELPER" "$@" 2>"$TMP/herr"; }
hash() { fp | cut -d' ' -f1; }
bad() {
  out=$(fp "$@"); rc=$?
  [ "$rc" -ne 0 ] && [ -z "$out" ] || fail "${BAD_READ_FAIL:-failed read accepted rc=$rc: $out}"
  [ -s "$TMP/herr" ] || fail 'no failure diagnostic'
}
reset_stub
base=$(fp) || fail "good helper: $(cat "$TMP/herr")"
printf '%s\n' "$base" | grep -Eq '^[0-9a-f]{64} head=[0-9a-f]{7} ledger=1 open=1 directives=0 inbox=0 red=0$' || fail "format: $base"
h0=${base%% *}
legacy_head=$("$REAL_GIT" -C "$MISSION_WORKDIR" rev-parse HEAD) || fail 'legacy head read'
legacy_hash=$(printf 'head %s\nledger D-WORLD-1:OPEN\n' "$legacy_head" | LC_ALL=C sort | shasum -a 256 | awk '{print $1}') || fail 'legacy hash read'
[ "$h0" = "$legacy_hash" ] || fail 'empty nightly issues changed the legacy hash'
[ ! -f "$STATE_DIR/mission-world-idle-fingerprint" ] || fail 'bare run wrote record'

nightly_issue() {
  printf '[{"number":392,"comments":%s,"body":"%s"}]\n' "$1" "$2" >"$S/nightly-issues"
}
opening='The nightly make test (rig/full) failed on main at 78f390c0.'
nightly_issue 0 "$opening"
nightly_open=$(hash) || fail "new nightly issue read: $(cat "$TMP/herr")"
jq -nc '[range(100) | {id:(.+1),body:"Earlier triage",user:{login:"sunholo-voight-kampff"}}]' >"$S/nightly-page1" || fail 'nightly first page fixture'
report='{"id":7210499888,"body":"The nightly make test (rig/full) failed on main at 468ceb97.","user":{"login":"sunholo-voight-kampff"}}'
triage='{"id":7211245483,"body":"Triage from mission iteration 123.","user":{"login":"sunholo-voight-kampff"}}'
fix_note='{"id":7211245484,"body":"The fix for the last red night is in #490.","user":{"login":"sunholo-voight-kampff"}}'
golden='{"id":7211245485,"body":"The nightly make golden (rig/golden) failed on main at e0e0a697.","user":{"login":"sunholo-voight-kampff"}}'
nightly_issue 101 "$opening"
{ cat "$S/nightly-page1"; printf '[%s]\n' "$report"; } >"$S/nightly-comments"
nightly_red=$(hash) || fail "nightly failure read: $(cat "$TMP/herr")"
[ "$nightly_red" != "$nightly_open" ] || fail 'nightly failure comment did not move hash'
nightly_issue 103 "$opening"
{ cat "$S/nightly-page1"; printf '[%s,%s,%s]\n' "$report" "$triage" "$fix_note"; } >"$S/nightly-comments"
nightly_triage=$(hash) || fail "nightly triage read: $(cat "$TMP/herr")"
[ "$nightly_triage" = "$nightly_red" ] || fail 'nightly triage comment moved hash'
nightly_issue 104 "$opening"
{ cat "$S/nightly-page1"; printf '[%s,%s,%s,%s]\n' "$report" "$triage" "$fix_note" "$golden"; } >"$S/nightly-comments"
nightly_golden=$(hash) || fail "nightly golden failure read: $(cat "$TMP/herr")"
[ "$nightly_golden" != "$nightly_triage" ] || fail 'nightly golden failure comment did not move hash'

jq -c '. + [{number:393,comments:0,body:null,pull_request:{},labels:[{name:"nightly-rig"}]}]' \
  "$S/nightly-issues" >"$S/nightly-with-pr" || fail 'nightly pull request fixture'
mv "$S/nightly-with-pr" "$S/nightly-issues" || fail 'stage nightly pull request fixture'
nightly_pr_output=$(fp); rc=$?
if grep -Fq 'unexpected gh api --paginate repos/example/world/issues/393/comments?per_page=100' "$TMP/herr"; then
  fail 'nightly pull request triggered a comments read'
fi
[ "$rc" -eq 0 ] || fail "nightly issue with pull request read: $(cat "$TMP/herr")"
nightly_with_pr=${nightly_pr_output%% *}
[ "$nightly_with_pr" = "$nightly_golden" ] || fail 'nightly pull request moved hash'
replacement=$(jq -c '.id += 1' <<<"$report") || fail 'nightly replacement report fixture'
{ cat "$S/nightly-page1"; printf '[%s,%s,%s,%s]\n' "$replacement" "$triage" "$fix_note" "$golden"; } >"$S/nightly-comments"
nightly_replaced=$(hash) || fail "nightly replacement report read: $(cat "$TMP/herr")"
[ "$nightly_replaced" != "$nightly_with_pr" ] || fail 'nightly replaced report did not move hash'
[ "$nightly_open" != "$h0" ] || fail 'new nightly issue did not move hash'
reset_stub
nightly_closed=$(hash) || fail 'closed nightly issue read'
[ "$nightly_closed" = "$h0" ] && [ "$nightly_closed" != "$nightly_red" ] || fail 'closing nightly issue did not restore legacy hash'

reset_stub; STUB_NIGHTLY_FAIL=issues bad
for broken in 'not json' '{}' ''; do
  reset_stub; printf '%s' "$broken" >"$S/nightly-issues"; bad
done
reset_stub; echo '[{"comments":0,"body":null}]' >"$S/nightly-issues"; bad
reset_stub
printf '[{"number":392.5,"comments":0,"body":"%s"}]\n' "$opening" >"$S/nightly-issues"
BAD_READ_FAIL='nightly fractional issue number was accepted' bad
reset_stub; nightly_issue -1 "$opening"
BAD_READ_FAIL='nightly negative comment count was accepted' bad
grep -Fq 'invalid nightly issue fields' "$TMP/herr" || fail "nightly negative comment count diagnostic: $(cat "$TMP/herr")"
reset_stub; nightly_issue 1.5 "$opening"
printf '[%s]\n' "$report" >"$S/nightly-comments"
BAD_READ_FAIL='nightly fractional comment count was accepted' bad
grep -Fq 'invalid nightly issue fields' "$TMP/herr" || fail "nightly fractional comment count diagnostic: $(cat "$TMP/herr")"
reset_stub; nightly_issue 1 "$opening"; STUB_NIGHTLY_FAIL=comments bad
for broken in 'not json' '{}' ''; do
  reset_stub; nightly_issue 1 "$opening"; printf '%s' "$broken" >"$S/nightly-comments"; bad
done
reset_stub; nightly_issue 1 "$opening"; echo '[{"id":1}]' >"$S/nightly-comments"; bad
reset_stub; nightly_issue 101 "$opening"; cp "$S/nightly-page1" "$S/nightly-comments"; bad
grep -Fq 'incomplete or changed comment list' "$TMP/herr" || fail "nightly comment total diagnostic: $(cat "$TMP/herr")"
reset_stub; nightly_issue 2 "$opening"
printf '[%s,%s]\n' "$report" "$report" >"$S/nightly-comments"
BAD_READ_FAIL='nightly duplicate comment id was accepted' bad
grep -Fq 'incomplete or changed comment list' "$TMP/herr" || fail "nightly duplicate comment id diagnostic: $(cat "$TMP/herr")"
reset_stub; nightly_issue 0 'Changed producer format'; bad
grep -Fq 'no report starts with The nightly' "$TMP/herr" || fail "nightly report format diagnostic: $(cat "$TMP/herr")"

real_nightly_comment() {
  local id="$1"
  jq -ce --argjson id "$id" '.[] | select(.id == $id)' "$HERE/idle-fingerprint-nightly-392.json"
}
stage_real_nightly() {
  jq -nc --argjson count "$#" '[{number:392, comments:$count, body:null}]' \
    >"$S/nightly-issues" || fail 'stage real nightly issue'
  jq -nc '$ARGS.positional' --jsonargs "$@" \
    >"$S/nightly-comments" || fail 'stage real nightly comments'
}

full_reference=$(real_nightly_comment 7427131313) || fail 'load real nightly full-suite reference'
full_latest=$(real_nightly_comment 7452115521) || fail 'load real nightly latest full-suite report'
stage_real_nightly "$full_reference"
full_reference_hash=$(hash) || fail "nightly full-suite reference read: $(cat "$TMP/herr")"

stage_real_nightly "$full_latest" "$full_reference"
full_repeated_hash=$(hash) || fail "nightly repeated full-suite read: $(cat "$TMP/herr")"
[ "$full_repeated_hash" = "$full_reference_hash" ] || fail 'repeated nightly target set moved hash'

full_reordered=$(jq -ce '.body |= (split("\n") | map(
    if startswith("Failing targets (2): ") then
      split(": ") | .[1] |= (split(" ") | reverse | join(" ")) | join(": ")
    else . end) | join("\n"))' <<<"$full_latest") || fail 'reorder nightly targets'
stage_real_nightly "$full_reordered" "$full_reference"
full_reordered_hash=$(hash) || fail "nightly reordered full-suite read: $(cat "$TMP/herr")"
[ "$full_reordered_hash" = "$full_reference_hash" ] || fail 'reordered nightly target set moved hash'

seven_targets=$(real_nightly_comment 7210499888) || fail 'load real nightly seven-target report'
seven_targets=$(jq -ce '.id = 7452115522' <<<"$seven_targets") || fail 'set nightly seven-target report id'
stage_real_nightly "$seven_targets" "$full_latest" "$full_reference"
seven_targets_hash=$(hash) || fail "nightly seven-target report read: $(cat "$TMP/herr")"
[ "$seven_targets_hash" != "$full_reference_hash" ] || fail 'changed nightly target set did not move hash'

golden_report=$(real_nightly_comment 6731400466) || fail 'load real nightly golden report'
golden_variant=$(jq -ce --argjson golden "$golden_report" '
  .id = 7452115522 | .body |= (split("\n") | .[0] = ($golden.body | split("\n")[0]) | join("\n"))
' <<<"$full_latest") || fail 'set nightly golden report kind'
stage_real_nightly "$full_latest"
full_latest_hash=$(hash) || fail "nightly latest full-suite read: $(cat "$TMP/herr")"
stage_real_nightly "$full_latest" "$golden_variant"
golden_appended_hash=$(hash) || fail "nightly appended golden report read: $(cat "$TMP/herr")"
[ "$golden_appended_hash" != "$full_latest_hash" ] || fail 'new nightly report kind did not move hash'

stage_real_nightly "$golden_variant"
golden_alone_hash=$(hash) || fail "nightly golden report read: $(cat "$TMP/herr")"
[ "$golden_alone_hash" != "$full_latest_hash" ] || fail 'different nightly kind with same targets did not move hash'

targetless=$(real_nightly_comment 6752091715) || fail 'load real nightly targetless report'
targetless=$(jq -ce '.id = 7452115522' <<<"$targetless") || fail 'set nightly targetless report id'
stage_real_nightly "$full_latest" "$targetless"
targetless_hash=$(hash) || fail "nightly targetless report read: $(cat "$TMP/herr")"
[ "$targetless_hash" != "$full_reference_hash" ] || fail 'latest targetless nightly report did not move hash'
targetless_repeat=$(jq -ce '.id = 7452115523' <<<"$targetless") || fail 'set repeated nightly targetless report id'
stage_real_nightly "$full_latest" "$targetless" "$targetless_repeat"
targetless_repeat_hash=$(hash) || fail "nightly repeated targetless report read: $(cat "$TMP/herr")"
[ "$targetless_repeat_hash" != "$targetless_hash" ] || fail 'repeated targetless nightly report did not move hash'

wrong_count=$(jq -ce '.id = 7452115522 | .body |= (split("\n") | map(
  sub("^Failing targets \\(2\\): "; "Failing targets (3): ")) | join("\n"))' <<<"$full_latest") \
  || fail 'change nightly target count'
stage_real_nightly "$full_latest" "$wrong_count"
wrong_count_hash=$(hash) || fail "nightly mismatched count read: $(cat "$TMP/herr")"
[ "$wrong_count_hash" != "$full_latest_hash" ] || fail 'mismatched nightly target count did not move hash'
[ "$wrong_count_hash" = "$targetless_hash" ] || fail 'mismatched count did not use nightly report identity'

repeated_target=$(jq -ce '.body |= (split("\n") | map(
    if startswith("Failing targets (2): ") then
      split(": ") | .[0] = "Failing targets (3)"
      | .[1] |= (split(" ") | . + [.[0]] | join(" ")) | join(": ")
    else . end) | join("\n"))' <<<"$full_latest") || fail 'repeat a nightly target'
stage_real_nightly "$repeated_target"
repeated_target_hash=$(hash) || fail "nightly repeated target read: $(cat "$TMP/herr")"
[ "$repeated_target_hash" = "$full_latest_hash" ] || fail 'duplicate nightly target moved hash'

repeated_line=$(jq -ce '.id = 7452115522 | .body |= (split("\n") | map(
  if startswith("Failing targets (2): ") then ., . else . end) | join("\n"))' <<<"$full_latest") \
  || fail 'repeat the nightly target line'
stage_real_nightly "$full_latest" "$repeated_line"
repeated_line_hash=$(hash) || fail "nightly repeated target line read: $(cat "$TMP/herr")"
[ "$repeated_line_hash" = "$targetless_hash" ] || fail 'duplicate target lines did not use nightly report identity'

stage_real_opening() {
  jq -nc --argjson count "$1" --argjson report "$full_reference" \
    '[{number:392, comments:$count, body:$report.body}]' >"$S/nightly-issues" || fail 'stage real nightly opening report'
}
stage_real_nightly
stage_real_opening 0
real_opening_hash=$(hash) || fail "nightly opening report read: $(cat "$TMP/herr")"
[ "$real_opening_hash" = "$full_reference_hash" ] || fail 'opening nightly target set differed from comment'
stage_real_nightly "$full_latest"
stage_real_opening 1
real_opening_with_comment_hash=$(hash) || fail "nightly opening report with comment read: $(cat "$TMP/herr")"
[ "$real_opening_with_comment_hash" = "$full_reference_hash" ] || fail 'later nightly report with same targets moved opening hash'
reset_stub

# Exercise the record exclusions using commits in a real origin.
echo log >"$MISSION_WORKDIR/design_docs/world-mission-log.md"; commit
[ "$(hash)" = "$h0" ] || fail 'record-only design doc commit moved hash'
mkdir -p "$MISSION_WORKDIR/verification/world-iter9"
echo record >"$MISSION_WORKDIR/verification/world-iter9/x.txt"; commit
[ "$(hash)" = "$h0" ] || fail 'record-only verification commit moved hash'
mkdir -p "$MISSION_WORKDIR/design_docs/verification/world-iter9"
echo record >"$MISSION_WORKDIR/design_docs/verification/world-iter9/x.txt"; commit
[ "$(hash)" = "$h0" ] || fail 'record-only design_docs/verification commit moved hash'
# Negative control: only THIS mission's -iter dirs are records; a sibling dir is not.
mkdir -p "$MISSION_WORKDIR/design_docs/verification/world-notes"
echo note >"$MISSION_WORKDIR/design_docs/verification/world-notes/x.txt"; commit
hn=$(hash); [ -n "$hn" ] && [ "$hn" != "$h0" ] || fail 'non-iter design_docs/verification commit did not move hash'
h0=$hn
mkdir -p "$MISSION_WORKDIR/.ailang/state/evaluations"
echo '{}' >"$MISSION_WORKDIR/.ailang/state/evaluations/eval_MISSION-ITER-9_record.json"; commit
hr=$(hash) || fail "record evaluation fingerprint read: $(cat "$TMP/herr")"
[ "$hr" = "$h0" ] || fail 'record-only evaluation JSON commit moved hash'
# Red checks are read on the branch TIP (which a record-only merge moves), not on head=.
tip=$("$REAL_GIT" -C "$MISSION_WORKDIR" rev-parse origin/dev)
grep -q "/commits/$tip/check-runs" "$S/checks_path" || fail "check-runs not read on the branch tip ($tip): $(cat "$S/checks_path")"
# An ordinary sprint verdict is a wake input.
echo '{}' >"$MISSION_WORKDIR/.ailang/state/evaluations/eval_M-FOO_round_1.json"; commit
hn=$(hash) || fail "ordinary evaluation fingerprint read: $(cat "$TMP/herr")"
[ -n "$hn" ] && [ "$hn" != "$h0" ] || fail 'ordinary evaluation JSON commit did not move hash'
h0=$hn
echo '{}' >"$MISSION_WORKDIR/.ailang/state/evaluations/eval_MISSION-ITER-9_round_1.json"; commit
hn=$(hash) || fail "MISSION-ITER round evaluation fingerprint read: $(cat "$TMP/herr")"
[ -n "$hn" ] && [ "$hn" != "$h0" ] || fail 'MISSION-ITER round evaluation JSON commit did not move hash'
h0=$hn

echo '{}' >"$MISSION_WORKDIR/.ailang/state/evaluations/eval_M-FOO_record.json"; commit
hn=$(hash) || fail "non-MISSION-ITER record evaluation fingerprint read: $(cat "$TMP/herr")"
[ -n "$hn" ] && [ "$hn" != "$h0" ] || fail 'non-MISSION-ITER record evaluation JSON commit did not move hash'
h0=$hn
echo changed >>"$MISSION_WORKDIR/product.txt"; commit
h1=$(hash); [ -n "$h1" ] && [ "$h1" != "$h0" ] || fail 'non-record head did not move hash'
# Charter is read from origin, never the working tree; ledger-only record commits still wake.
charter RESOLVED
[ "$(hash)" = "$h1" ] || fail 'working tree charter read'
commit
base=$(fp); h0=${base%% *}
[ "$h0" != "$h1" ] && [[ "$base" = *'ledger=1 open=0'* ]] || fail 'ledger flip did not move hash'
echo '[{"id":1,"user":{"login":"bot"},"updated_at":"t1"}]' >"$S/comments"
[ "$(hash)" = "$h0" ] || fail 'non-allowlisted comment moved hash'
printf '%s\n%s\n' '[]' '[{"id":2,"user":{"login":"second-author"},"updated_at":"t1"}]' >"$S/comments"
h1=$(hash); [ -n "$h1" ] && [ "$h1" != "$h0" ] || fail 'allowlisted directive did not move hash'
sed 's/t1/t2/' "$S/comments" >"$S/edit"; mv "$S/edit" "$S/comments"
[ "$(hash)" != "$h1" ] || fail 'directive edit did not move hash'
reset_stub; echo '[{"message_id":"msg-1","id":"internal-1"}]' >"$S/mail"
[ "$(hash)" != "$h0" ] || fail 'unread mail did not move hash'
reset_stub; echo '[{"message_id":"msg-1"}]' >"$S/mail"; ha=$(hash)
echo '[{"message_id":"msg-2"}]' >"$S/mail"
[ "$(hash)" != "$ha" ] || fail 'inbox id swap (same count) did not move hash'
reset_stub; echo null >"$S/mail"
[ "$(hash)" = "$h0" ] || fail 'empty nil slice rejected'
reset_stub
for conclusion in failure timed_out cancelled action_required startup_failure; do
  printf '{"total_count":1,"check_runs":[{"name":"ci","conclusion":"%s"}]}\n' "$conclusion" >"$S/checks"
  [ "$(hash)" != "$h0" ] || fail "red $conclusion did not move hash"
done
for conclusion in null '"success"' '"skipped"' '"neutral"'; do
  printf '{"total_count":1,"check_runs":[{"name":"ci","conclusion":%s}]}\n' "$conclusion" >"$S/checks"
  [ "$(hash)" = "$h0" ] || fail "green/pending $conclusion moved hash"
done
reset_stub
STUB_FETCH_FAIL=1 bad; STUB_GH_FAIL=1 bad; STUB_MAIL_FAIL=1 bad
for part in comments checks mail; do
  for broken in 'not json' '{}' ''; do
    reset_stub; echo "$broken" >"$S/$part"; bad
  done
done
reset_stub; jq -n '[range(1000) | {message_id:(tostring)}]' >"$S/mail"; bad
reset_stub; MISSION_DIRECTIVE_AUTHORS=' , ' bad
reset_stub; rm "$STATE_DIR/mission-world-gh-issue"; bad
reset_stub; echo '99oops' >"$STATE_DIR/mission-world-gh-issue"; bad
for marker in start end; do
  reset_stub; echo "<!-- decision-ledger:$marker -->" >"$MISSION_WORKDIR/$MISSION_DOC"; commit; bad
done
echo 'charter without ledger' >"$MISSION_WORKDIR/$MISSION_DOC"; commit
fp | grep -q 'ledger=0 open=0' || fail 'absent ledger is not zero rows'
# Missing symbolic ref uses origin/dev; a present origin/HEAD selects its own branch.
"$REAL_GIT" -C "$MISSION_WORKDIR" symbolic-ref --delete refs/remotes/origin/HEAD
fp >/dev/null || fail 'origin/dev fallback'
"$REAL_GIT" -C "$MISSION_WORKDIR" -c core.hooksPath=/dev/null push -q origin HEAD:main
"$REAL_GIT" -C "$MISSION_WORKDIR" symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main
fp >/dev/null || fail 'origin/HEAD main branch'
# Observe the default state path; never seed it to manufacture an unchanged assertion.
observe_default() {
  if [ -e "$HOME/.ailang/state" ]; then find "$HOME/.ailang/state" -type f -exec shasum -a 256 {} \; | sort; else echo absent; fi
}
before=$(observe_default)
file="$STATE_DIR/mission-world-idle-fingerprint"; pend="$file.pending"
reset_stub
fp --record >/dev/null; rc=$?
[ "$rc" -ne 0 ] && [ ! -f "$file" ] || fail 'record without a fire id'
MISSION_FIRE_ID=fire-1 fp --record >/dev/null; rc=$?
[ "$rc" -ne 0 ] && [ ! -f "$file" ] || fail 'record without a snapshot'
fp --snapshot >/dev/null; rc=$?
[ "$rc" -ne 0 ] && [ ! -f "$pend" ] || fail 'snapshot without a fire id'
bare=$(fp) || fail "pre-snapshot read: $(cat "$TMP/herr")"
snapline=$(MISSION_FIRE_ID=fire-1 fp --snapshot) || fail "snapshot: $(cat "$TMP/herr")"
[ ! -f "$file" ] || fail 'snapshot wrote the record'
start=$(head -1 "$pend") || fail 'read snapshot first line'
printf '%s\n' "$start" | grep -Eq '^[0-9a-f]{64} head=.* fire=fire-1 at=[0-9]+$' || fail "pending format: $start"
[ "${start% fire=*}" = "$snapline" ] && [ "$snapline" = "$bare" ] || fail 'pending differs from output'
tail -n +2 "$pend" >"$TMP/snapshot-rows" || fail 'read snapshot rows'
[ -s "$TMP/snapshot-rows" ] || fail 'snapshot rows empty'
LC_ALL=C sort -c "$TMP/snapshot-rows" || fail 'snapshot rows unsorted'
rows_hash=$(shasum -a 256 <"$TMP/snapshot-rows" | awk '{print $1}') || fail 'hash snapshot rows'
[ "$rows_hash" = "${start%% *}" ] || fail 'snapshot rows do not hash to its first line'
MISSION_FIRE_ID=fire-2 fp --record >/dev/null; rc=$?
[ "$rc" -ne 0 ] && [ ! -f "$file" ] && [ -f "$pend" ] || fail 'another fire recorded this snapshot'
# The evaluator's race: an input that changes DURING the fire must wake the next one.
snaph=${snapline%% *}
echo mid-fire >>"$MISSION_WORKDIR/product.txt"; commit
# origin/HEAD points at main since the branch-choice arms above.
"$REAL_GIT" -C "$MISSION_WORKDIR" -c core.hooksPath=/dev/null push -q origin HEAD:main || fail 'fixture push main'
live=$(hash) || fail "mid-fire read: $(cat "$TMP/herr")"
[ "$live" != "$snaph" ] || fail 'mid-fire change did not move the live hash'
rec=$(MISSION_FIRE_ID=fire-1 fp --record) || fail "record: $(cat "$TMP/herr")"
[ "${rec%% *}" = "$snaph" ] && [ "$(cut -d' ' -f1 "$file")" = "$snaph" ] || fail 'record recomputed instead of promoting the snapshot'
cmp -s "$file" <(printf '%s\n' "$rec") || fail 'promoted record differs from stdout'
[ ! -f "$pend" ] || fail 'promoted snapshot left pending'
grep -Eq ' fire=fire-1 at=[0-9]+$' "$file" || fail 'record timestamp'

# A newly unread message stays eligible to wake the next fire.
rm -f "$file" "$pend"
reset_stub
snapline=$(MISSION_FIRE_ID=fire-arrival fp --snapshot) || fail "arrival snapshot: $(cat "$TMP/herr")"
printf '%s\n' '[{"message_id":"msg-new"}]' >"$S/mail"
rec=$(MISSION_FIRE_ID=fire-arrival fp --record) || fail "arrival record: $(cat "$TMP/herr")"
live=$(hash) || fail "arrival read: $(cat "$TMP/herr")"
[ "${rec%% *}" = "${snapline%% *}" ] && [ "${rec%% *}" != "$live" ] || fail 'record absorbed a mid-fire inbox arrival'
cmp -s "$file" <(printf '%s\n' "$rec") && [ ! -e "$pend" ] || fail 'arrival promotion state'

# An acknowledged ID drops out while the still-unread ID and fire metadata stay.
rm -f "$file" "$pend"
reset_stub
printf '%s\n' '[{"message_id":"msg-keep"},{"message_id":"msg-ack"}]' >"$S/mail"
MISSION_FIRE_ID=fire-ack fp --snapshot >/dev/null || fail "ack snapshot: $(cat "$TMP/herr")"
start=$(head -1 "$pend") || fail 'read ack snapshot first line'
printf '%s\n' '[{"message_id":"msg-keep"}]' >"$S/mail"
rec=$(MISSION_FIRE_ID=fire-ack fp --record) || fail "ack record: $(cat "$TMP/herr")"
live=$(hash) || fail "ack read: $(cat "$TMP/herr")"
[ "${rec%% *}" = "$live" ] && [ "${rec%% *}" != "${start%% *}" ] || fail 'acknowledged inbox ID kept record awake'
[[ "$rec" == *' inbox=1 '* ]] || fail 'record inbox count did not match kept rows'
[[ "$rec" == *" fire=${start##* fire=}" ]] || fail 'record changed the snapshot fire or timestamp'
cmp -s "$file" <(printf '%s\n' "$rec") && [ ! -e "$pend" ] || fail 'ack promotion state'

for read_case in command json limit; do
  rm -f "$file" "$pend"
  reset_stub
  printf '%s\n' '[{"message_id":"msg-keep"}]' >"$S/mail"
  MISSION_FIRE_ID=fire-fallback fp --snapshot >/dev/null || fail "fallback snapshot: $(cat "$TMP/herr")"
  start=$(head -1 "$pend") || fail 'read fallback snapshot first line'
  mail_fail=''
  case "$read_case" in
    command) mail_fail=1; warning='inbox read failed: mail failed' ;;
    json) printf '%s\n' '[{}]' >"$S/mail"; warning='inbox JSON unparseable:' ;;
    limit)
      jq -n '[range(1000) | {message_id:(tostring)}]' >"$S/mail" || fail 'stage inbox limit'
      warning='inbox list hit --limit 1000'
      ;;
  esac
  rec=$(STUB_MAIL_FAIL="$mail_fail" MISSION_FIRE_ID=fire-fallback fp --record) || fail "$read_case fallback: $(cat "$TMP/herr")"
  [ "$rec" = "$start" ] && cmp -s "$file" <(printf '%s\n' "$rec") && [ ! -e "$pend" ] || fail "$read_case fallback promotion state"
  grep -Fq "idle-fingerprint: warning: $warning" "$TMP/herr" || fail "$read_case fallback warning: $(cat "$TMP/herr")"
done

rm -f "$file" "$pend"
reset_stub
MISSION_FIRE_ID=fire-legacy fp --snapshot >/dev/null || fail "legacy snapshot: $(cat "$TMP/herr")"
start=$(head -1 "$pend") || fail 'read legacy snapshot first line'
printf '%s\n' "$start" >"$pend" || fail 'stage rowless snapshot'
rec=$(MISSION_FIRE_ID=fire-legacy fp --record) || fail "legacy record: $(cat "$TMP/herr")"
[ "$rec" = "$start" ] && cmp -s "$file" <(printf '%s\n' "$rec") && [ ! -e "$pend" ] || fail 'legacy promotion state'
grep -Fq 'idle-fingerprint: warning: snapshot has no rows' "$TMP/herr" || fail "legacy warning: $(cat "$TMP/herr")"

rm -f "$file" "$pend"
reset_stub
MISSION_FIRE_ID=fire-corrupt fp --snapshot >/dev/null || fail "corrupt-case snapshot: $(cat "$TMP/herr")"
printf '%s\n' 'inbox forged' >>"$pend" || fail 'stage corrupt snapshot rows'
MISSION_FIRE_ID=fire-corrupt fp --record >"$TMP/record-stdout"; rc=$?
[ "$rc" -ne 0 ] && [ ! -s "$TMP/record-stdout" ] && [ ! -e "$file" ] || fail 'corrupt snapshot rows were accepted'
[ -f "$pend" ] || fail 'corrupt snapshot was removed'
grep -Fq 'snapshot rows do not match fingerprint' "$TMP/herr" || fail "corrupt snapshot diagnostic: $(cat "$TMP/herr")"
rm -f "$pend"

[ "$before" = "$(observe_default)" ] || fail 'default HOME state was written'
# Re-record against the current inputs for the dynamic seam below.
MISSION_FIRE_ID=fire-3 fp --snapshot >/dev/null || fail 're-snapshot'
MISSION_FIRE_ID=fire-3 fp --record >/dev/null || fail 're-record'
# Dynamic seam: the actual helper writes a record, then the extracted driver calls
# that helper through its real argv and reads the same file. Test both slot dirs.
mkdir -p "$TMP/driver-root/tools/launchd/lib"
cp "$HELPER" "$TMP/driver-root/tools/launchd/lib/idle-fingerprint.sh"
for slots in consolidated fallback; do
  out=$(
    MC_DRIVER_ROOT="$TMP/driver-root"; TRANSIENT_RETRIES=3
    export AILANG_MISSION_WORK_ITEM=''
    [ "$slots" != fallback ] || unset AILANG_STATE_DIR
    CALLS=0
    log() { :; }
    _mc_bounded() { shift; CALLS=$((CALLS+1)); MC_BOUNDED_OUT=$("$@" 2>&1); }
    exit() { echo "SEAM EXIT ${1:-0} CALLS=$CALLS"; builtin exit 0; }
    eval "$block"
    echo 'SEAM FELLTHROUGH'
  )
  [ "$out" = 'SEAM EXIT 0 CALLS=1' ] || fail "dynamic $slots seam: $out"
  slot_dir=${AILANG_STATE_DIR:-$STATE_DIR}
  [ "$slots" != fallback ] || slot_dir=$STATE_DIR
  grep -q 'verdict=IDLE rc=0' "$slot_dir/mission-world-slot-verdicts.log" || fail "$slots slot state path"
done
old=$(cat "$file"); STUB_GH_FAIL=1 MISSION_FIRE_ID=fire-4 bad --snapshot
[ "$(cat "$file")" = "$old" ] && [ ! -f "$pend" ] || fail 'failed snapshot clobbered the record or left a pending'
for m in triage ''; do
  out=$(MISSION_NAME="$m" fp); rc=$?
  [ "$rc" -eq 2 ] && [ -z "$out" ] || fail "refusal $m: rc=$rc"
done
for args in '--bad' '--record extra' '--snapshot extra'; do
  # Deliberate splitting exercises the two-argument usage refusal.
  # shellcheck disable=SC2086
  fp $args >/dev/null; rc=$?
  [ "$rc" -eq 2 ] || fail "usage $args: rc=$rc"
done
echo 'PASS helper sections, exclusions, failed reads, branch choice, atomic record and refusals'
