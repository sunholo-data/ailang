#!/bin/bash
# Fleet idle pre-check (M-HARNESS-MISSION-LOOP M4): zero open tickets exits before any probe;
# open tickets proceed; an unreadable count yields loudly; other missions never run it.
# Exercise the fleet fingerprint and its integration with the shared driver blocks.
set -uo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
DRIVER="$HERE/mission-control.sh"
# shellcheck source=tools/launchd/lib/test-tmp.sh disable=SC1091
. "$HERE/lib/test-tmp.sh" || exit 1
T=$(mc_test_mktemp_d fleet-idle) || exit 1
trap 'rm -rf "$T"' EXIT
fail() { echo "FAIL $*" >&2; exit 1; }

count_precheck() {
  block=$(awk '/--- FLEET IDLE PRE-CHECK START ---/{on=1} on{print} /--- FLEET IDLE PRE-CHECK END ---/{exit}' "$DRIVER")
  [ -n "$block" ] || fail "extraction"
  case "$block" in *'exit 0'*) ;; *) fail "block never exits" ;; esac

  # The extracted block references these through eval.
  # shellcheck disable=SC2034,SC2329
  run() {  # MISSION_NAME stub_rc stub_out → prints "EXIT <rc> CALLS <n> | log…" or "FELLTHROUGH …"
    ( MISSION_NAME="$1"; STUB_RC="$2"; STUB_OUT="$3"; CALLS=0; LOGS=""
      export STATE_DIR="$T/state" AILANG_STATE_DIR="$T/slots" IDLE_STATE_DIR="$T/state"
      AILANG_MISSION_WORK_ITEM=""
      log() { LOGS="$LOGS|$*"; }
      _mc_bounded() { CALLS=$((CALLS+1)); MC_BOUNDED_OUT="$STUB_OUT"; return "$STUB_RC"; }
      exit() { echo "EXIT ${1:-0} CALLS $CALLS $LOGS"; builtin exit 0; }
      eval "$block"
      echo "FELLTHROUGH CALLS $CALLS $LOGS" )
  }
  out=$(run fleet 0 "0");          case "$out" in "EXIT 0 CALLS 1 |fleet: no open tickets"*) ;; *) fail "idle: $out" ;; esac
  out=$(run fleet 0 "2");          case "$out" in "FELLTHROUGH CALLS 1 |fleet: 2 open"*) ;; *) fail "open work did not proceed: $out" ;; esac
  out=$(run fleet 1 "unknown mission subcommand"); case "$out" in "EXIT 0 CALLS 1 |fleet: cannot count"*) ;; *) fail "failed read: $out" ;; esac
  out=$(run fleet 0 "");           case "$out" in "EXIT 0 CALLS 1 |fleet: cannot count"*) ;; *) fail "empty output treated as a count: $out" ;; esac
  out=$(run world 0 "0");          case "$out" in "FELLTHROUGH CALLS 0 "*) ;; *) fail "non-fleet mission ran the check: $out" ;; esac
  echo 'PASS fleet idle pre-check: 0 → idle exit, N → proceeds, unreadable → loud yield, other missions skip'

  # Placement: below the kill switch, above the first probe and the notice drain.
  ln_kill=$(grep -n 'kill switch present' "$DRIVER" | head -1 | cut -d: -f1)
  ln_idle=$(grep -n 'FLEET IDLE PRE-CHECK START' "$DRIVER" | cut -d: -f1)
  ln_drain=$(grep -n '^_mc_drain_notices$' "$DRIVER" | head -1 | cut -d: -f1)
  ln_probe=$(grep -n '^_an_probed=":"' "$DRIVER" | head -1 | cut -d: -f1)
  [ "$ln_kill" -lt "$ln_idle" ] && [ "$ln_idle" -lt "$ln_drain" ] && [ "$ln_idle" -lt "$ln_probe" ] \
    || fail "placement kill=$ln_kill idle=$ln_idle drain=$ln_drain probe=$ln_probe"
  grep -q '    fleet)  echo 1680 ;;' "$DRIVER" || fail "fleet has no boot-offset arm (it would join the boot stampede)"
  echo 'PASS placement: after the kill switch, before the drain and every probe; boot offset set'
}

BIN="$T/bin"
FIX="$T/fixtures"
BASE="$T/base"
STATE="$T/state"
PENDING="$STATE/mission-fleet-idle-fingerprint.pending"
RECORD="$STATE/mission-fleet-idle-fingerprint"
PRS_FIX="$HERE/testdata/idle-fingerprint-fleet"
TIP=$(printf '%040d' 1)
NEXT=$(printf '%040d' 2)
NEWEST=$(printf '%040d' 3)
mkdir -p "$BIN" "$FIX" "$BASE" "$STATE" "$T/home" "$T/tmp" "$T/work" || fail 'fixture directories'

write_shims() {
  cat >"$BIN/git" <<'STUB'
#!/bin/bash
printf '%s\n' git >>"$FIX/reads" || exit 9
[ "${READS_DISABLED:-0}" = 0 ] || exit 8
[ "$#" -ge 3 ] && [ "$1" = -C ] && [ "$2" = "$TEST_WORK" ] || exit 9
shift 2
case "$#:$*" in
  '4:fetch -q origin +refs/heads/dev:refs/remotes/origin/dev')
    if [ -f "$FIX/fetch-error" ]; then
      echo 'stray fetch stdout'
      echo 'simulated fetch failure' >&2
      exit 1
    fi ;;
  '2:rev-parse origin/dev') head -1 "$FIX/history" ;;
  "2:show $(head -1 "$FIX/history"):design_docs/fleet-mission.md") cat "$FIX/charter" ;;
  "4:rev-list --first-parent --max-count=8 $(head -1 "$FIX/history")") cat "$FIX/history" ;;
  *) printf 'unexpected git argv: %s\n' "$*" >&2; exit 9 ;;
esac
STUB
  cat >"$BIN/gh" <<'STUB'
#!/bin/bash
printf '%s\n' gh >>"$FIX/reads" || exit 9
[ "${READS_DISABLED:-0}" = 0 ] || exit 8
case "$#:$*" in
  '2:api repos/example/fleet/branches/dev/protection/required_status_checks') cat "$FIX/protection" ;;
  '10:pr list --repo example/fleet --state open --json number,headRefName --limit 1000')
    [ -f "$FIX/prs-error" ] && { echo 'simulated pr list failure' >&2; exit 1; }
    cat "$FIX/prs" ;;
  '3:api --paginate repos/example/fleet/issues/99/comments?per_page=100') cat "$FIX/comments.99" ;;
  '3:api --paginate repos/example/fleet/issues/100/comments?per_page=100') cat "$FIX/comments.100" ;;
  '3:api --paginate repos/example/fleet/commits/'*'/check-runs?filter=latest&per_page=100')
    sha=${3#repos/example/fleet/commits/}; sha=${sha%%/*}
    [[ "$sha" =~ ^[0-9a-f]{40}$ ]] &&
      [ "$3" = "repos/example/fleet/commits/$sha/check-runs?filter=latest&per_page=100" ] || exit 9
    printf '%s\n' "$sha" >>"$FIX/check-reads"
    cat "$FIX/checks.$sha" ;;
  *) printf 'unexpected gh argv: %s\n' "$*" >&2; exit 9 ;;
esac
STUB
  cat >"$BIN/ailang" <<'STUB'
#!/bin/bash
printf '%s\n' ailang >>"$FIX/reads" || exit 9
[ "${READS_DISABLED:-0}" = 0 ] || exit 8
case "$#:$*" in
  '4:mission ticket open --json')
    echo 'Observatory warning on stderr' >&2
    cat "$FIX/tickets" ;;
  '8:messages list --unread --inbox mission-fleet --json --limit 1000')
    [ "$AILANG_STORAGE_MESSAGING/$AILANG_MESSAGES_PROJECT" = gcp/ailang-multivac ] || exit 9
    cat "$FIX/inbox" ;;
  *) printf 'unexpected ailang argv: %s\n' "$*" >&2; exit 9 ;;
esac
STUB
  chmod +x "$BIN/git" "$BIN/gh" "$BIN/ailang" || fail 'shim permissions'
}

write_base() {
  write_shims
  printf '%s\n' "$TIP" >"$BASE/history"
  cat >"$BASE/charter" <<'DOC'
| D-OUTSIDE | OPEN | ignored |
<!-- decision-ledger:start -->
| ID | STATUS | Decision |
| D-FLEET-1 | OPEN | pending ruling |
| D-FLEET-2 | RESOLVED | resolved ruling |
<!-- decision-ledger:end -->
DOC
  cat >"$BASE/tickets" <<'JSON'
[
  {"signature":"stall:gate-3","slots_lost":2,"last_seen":"2026-12-01T04:05:06Z"},
  {"signature":"failed:lint \"strict\"","slots_lost":1,"last_seen":"2026-12-02T03:04:05Z"}
]
JSON
  printf '%s\n' '[{"message_id":"ticket-4"},{"message_id":"notice-9"}]' >"$BASE/inbox"
  cat >"$BASE/comments.99" <<'JSON'
[{"id":11,"user":{"login":"markedmondson1234"},"updated_at":"2026-12-01T09:00:00Z"}]
[{"id":12,"user":{"login":"fleet-bot"},"updated_at":"2026-12-01T09:00:00Z"},{"id":13,"user":{"login":"Reviewer"},"updated_at":"2026-12-01T10:00:00Z"}]
JSON
  printf '%s\n' '[]' >"$BASE/comments.100"
  # Real `gh pr list` bytes (testdata/idle-fingerprint-fleet/PROVENANCE). The base has an
  # open fleet PR, so every arm below keeps exercising the required-check rows.
  cp "$PRS_FIX/prs-fleet.json" "$BASE/prs" || fail 'PR fixture'
  # Conflicting app bindings are deliberately ignored. The required names are exact.
  printf '%s\n' '{"contexts":["test","checks"],"checks":[{"context":"test","app_id":999}]}' >"$BASE/protection"
  cat >"$BASE/checks.$TIP" <<'JSON'
{"total_count":4,"check_runs":[{"id":1,"name":"test","status":"completed","conclusion":"neutral","app":{"id":1}},{"id":2,"name":"checks","status":"completed","conclusion":"success"}]}
{"total_count":4,"check_runs":[{"id":3,"name":"test","status":"completed","conclusion":"skipped"},{"id":4,"name":"checks","status":"completed","conclusion":"failure","app":{"id":2}}]}
JSON
}

reset_fixtures() {
  rm -f "$FIX/"* "$STATE/"*
  cp "$BASE/"* "$FIX/" || fail 'reset fixture files'
  printf '%s\n' 99 >"$STATE/mission-fleet-gh-issue"
}

fp() {
  env -i HOME="$T/home" TMPDIR="$T/tmp" PATH="$BIN:$PATH" LC_ALL=C \
    FIX="$FIX" TEST_WORK="$T/work" READS_DISABLED="${READS_DISABLED:-0}" \
    IDLE_STATE_DIR="$STATE" MISSION_WORKDIR="$T/work" MISSION_NAME=fleet \
    MISSION_REPO=example/fleet MISSION_DOC=design_docs/fleet-mission.md \
    MISSION_DIRECTIVE_AUTHORS='MarkEdmondson1234, reviewer ' \
    MISSION_GH_ISSUE="${TEST_ISSUE:-}" MISSION_FIRE_ID="${TEST_FIRE:-}" \
    AILANG_STORAGE_MESSAGING=local AILANG_MESSAGES_PROJECT=hostile-project \
    /bin/bash "$HERE/lib/idle-fingerprint.sh" "$@"
}

read_good() {
  local out
  out=$(fp "$@" 2>"$T/stderr") || fail "Fleet helper — positive read failed: $(cat "$T/stderr")"
  [ ! -s "$T/stderr" ] || fail "Fleet helper — success emitted stderr: $(cat "$T/stderr")"
  printf '%s\n' "$out"
}

assert_changed() {
  local out
  out=$(read_good) || exit 1
  [ "${out%% *}" != "${good%% *}" ] || fail "Fleet helper — $1 did not move the digest"
}

assert_unchanged() {
  local out
  out=$(read_good) || exit 1
  [ "$out" = "$good" ] || fail "Fleet helper — $1 changed the fingerprint: $out"
}

assert_refused() {
  local case_name="$1" diagnostic="$2" rc=0
  shift 2
  fp "$@" >"$T/stdout" 2>"$T/stderr" || rc=$?
  [ "$rc" -ne 0 ] || fail "Fleet helper — $case_name was accepted: $(cat "$T/stdout")"
  [ ! -s "$T/stdout" ] || fail "Fleet helper — $case_name emitted stdout"
  grep -Fq "$diagnostic" "$T/stderr" || fail "Fleet helper — $case_name gave the wrong diagnostic: $(cat "$T/stderr")"
}

rewrite() {
  jq "$2" "$FIX/$1" >"$T/rewrite" || fail "rewrite $1"
  mv "$T/rewrite" "$FIX/$1" || fail "replace $1"
}

stable_order() {
  local suffix='tickets=2 ledger=2 open=1 directives=2 inbox=2 required=2 red=1'
  local expected
  expected=$(printf '%s\n' 'ledger D-FLEET-1:OPEN' 'ledger D-FLEET-2:RESOLVED' \
    'directive 11:2026-12-01T09:00:00Z' 'directive 13:2026-12-01T10:00:00Z' \
    'ticket ["stall:gate-3",2,"2026-12-01T04:05:06Z"]' \
    'ticket ["failed:lint \"strict\"",1,"2026-12-02T03:04:05Z"]' \
    'inbox ticket-4' 'inbox notice-9' 'required ["checks","red"]' 'required ["test","green"]' \
    | LC_ALL=C sort | shasum -a 256 | awk '{print $1}') || fail 'expected digest'
  fp >"$T/stdout" 2>"$T/stderr" || fail "Fleet helper — stable read failed: $(cat "$T/stderr")"
  if ! cmp -s "$T/stdout" <(printf '%s %s\n' "$expected" "$suffix"); then
    fail "Fleet helper — stable output differed: $(cat "$T/stdout")"
  fi
  assert_unchanged 'identical read'
  rewrite tickets reverse
  rewrite inbox reverse
  jq -sc 'reverse[] | reverse' "$BASE/comments.99" >"$FIX/comments.99" || fail 'reordered comments'
  jq -sc 'reverse[] | .check_runs |= reverse' "$BASE/checks.$TIP" >"$FIX/checks.$TIP" || fail 'reordered check pages'
  rewrite protection '.contexts |= reverse'
  assert_unchanged 'reordered fixtures'
}

ticket_rows() {
  rewrite tickets '. + [{signature:"new",slots_lost:1,last_seen:"2026-12-02T00:00:00Z"}]'
  assert_changed 'ticket add'
  cp "$BASE/tickets" "$FIX/tickets"
  rewrite tickets '.[1:]'
  assert_changed 'ticket remove'
  cp "$BASE/tickets" "$FIX/tickets"
  rewrite tickets '.[0].slots_lost += 1'
  assert_changed 'ticket slots'
  cp "$BASE/tickets" "$FIX/tickets"
  rewrite tickets '.[0].last_seen = "2026-12-02T00:00:00Z"'
  assert_changed 'ticket last-seen'
}

ledger_directive_inbox() {
  sed 's/D-FLEET-1 | OPEN/D-FLEET-1 | RESOLVED/' "$BASE/charter" >"$FIX/charter"
  assert_changed 'ledger OPEN to RESOLVED'
  cp "$BASE/charter" "$FIX/charter"
  printf '%s\n' '[{"id":14,"user":{"login":"REVIEWER"},"updated_at":"2026-12-02T01:00:00Z"}]' >>"$FIX/comments.99"
  assert_changed 'allowlisted directive add'
  sed 's/01T10:/02T10:/' "$BASE/comments.99" >"$FIX/comments.99"
  assert_changed 'allowlisted directive edit'
  cp "$BASE/comments.99" "$FIX/comments.99"
  printf '%s\n' '[{"id":15,"user":{"login":"another-bot"},"updated_at":"2026-12-02T01:00:00Z"}]' >>"$FIX/comments.99"
  assert_unchanged 'non-allowlisted comment'
  printf '%s\n' 99 >"$STATE/mission-fleet-gh-issue-prev"
  assert_unchanged 'same predecessor issue'
  printf '%s\n' 100 >"$STATE/mission-fleet-gh-issue-prev"
  assert_unchanged 'empty predecessor issue'
  printf '%s\n' '[{"id":16,"user":{"login":"Reviewer"},"updated_at":"2026-12-02T01:00:00Z"}]' >"$FIX/comments.100"
  assert_changed 'predecessor directive'
  printf '%s\n' 99 >"$STATE/mission-fleet-gh-issue-prev"
  rm "$STATE/mission-fleet-gh-issue"
  TEST_ISSUE=100 assert_changed 'configured issue plus predecessor'
  TEST_ISSUE=99 assert_unchanged 'configured issue without a current pointer file'
  printf '%s\n' 99 >"$STATE/mission-fleet-gh-issue"
  rm "$STATE/mission-fleet-gh-issue-prev"
  rewrite inbox '. + [{message_id:"non-ticket-reply"}]'
  assert_changed 'non-ticket unread ID'
}

required_transitions() {
  local now
  sed 's/"neutral"/"cancelled"/' "$BASE/checks.$TIP" >"$FIX/checks.$TIP"
  assert_changed 'required green to red'
  now=$(read_good) || exit 1
  case "$now" in *' required=2 red=2') ;; *) fail "Fleet helper — expected two red contexts: $now" ;; esac
  sed 's/"neutral"/"success"/' "$BASE/checks.$TIP" >"$FIX/checks.$TIP"
  good="$now" assert_changed 'required red back to green with other red held'
  assert_unchanged 'restored required green'
  rewrite protection '.contexts += ["build (Bash 3.2)"]'
  jq -c '.total_count = 5 | if .check_runs[0].id == 1 then
    .check_runs += [{id:5,name:"build (Bash 3.2)",status:"completed",conclusion:"success"}] else . end' \
    "$FIX/checks.$TIP" >"$T/rewrite" || fail 'roster fixture'
  mv "$T/rewrite" "$FIX/checks.$TIP" || fail 'replace roster fixture'
  assert_changed 'required roster addition'
  now=$(read_good) || exit 1
  case "$now" in *' required=3 red=1') ;; *) fail "Fleet helper — expected three required contexts: $now" ;; esac
}

busy_tip() {
  local now
  # The nearest two tips have no "test" and a pending sibling alongside a completed
  # "checks" run. A similarly named failed run is irrelevant.
  printf '%s\n' "$NEWEST" "$NEXT" "$TIP" >"$FIX/history"
  cat >"$FIX/checks.$NEXT" <<'JSON'
{"total_count":3,"check_runs":[{"id":5,"name":"checks","status":"in_progress","conclusion":null},{"id":6,"name":"checks","status":"completed","conclusion":"success"},{"id":7,"name":"test (extra)","status":"completed","conclusion":"failure"}]}
JSON
  cp "$FIX/checks.$NEXT" "$FIX/checks.$NEWEST"
  : >"$FIX/check-reads"
  assert_unchanged 'busy tip with standing red'
  cmp -s "$FIX/check-reads" "$FIX/history" || fail 'Fleet helper — busy tip did not read all three tips in order'
  jq -c '.total_count += 1 | if .check_runs[0].id == 1 then
    .check_runs += [{id:8,name:"SonarCloud Code Analysis",status:"completed",conclusion:"failure"}] else . end' \
    "$BASE/checks.$TIP" >"$FIX/checks.$NEWEST" || fail 'SonarCloud fixture'
  assert_unchanged 'busy tip completed with same verdicts plus a non-required red'
  printf '%s\n' "$NEXT" "$TIP" >"$FIX/history"
  cp "$FIX/checks.$NEWEST" "$FIX/checks.$NEXT"
  : >"$FIX/check-reads"
  assert_unchanged 'dev SHA alone'
  cmp -s "$FIX/check-reads" <(printf '%s\n' "$NEXT") || fail 'Fleet helper — completed tip read unused history'
  printf '%s\n' "$NEWEST" "$NEXT" "$TIP" >"$FIX/history"
  cat >"$FIX/checks.$NEWEST" <<'JSON'
{"total_count":2,"check_runs":[{"id":9,"name":"test","status":"completed","conclusion":"timed_out"},{"id":10,"name":"checks","status":"queued","conclusion":null}]}
JSON
  now=$(read_good) || exit 1
  case "$now" in *' required=2 red=2') ;; *) fail "Fleet helper — verdicts were not resolved per context: $now" ;; esac
  # Judge round 1 (iteration 162): with a GREEN older verdict, a pending run read as
  # resolved would turn "checks" red, so the standing-red fixture above cannot see it.
  sed 's/"failure"/"success"/' "$BASE/checks.$TIP" >"$FIX/checks.$TIP" || fail 'green tip fixture'
  printf '%s\n' "$TIP" >"$FIX/history"
  good=$(read_good) || exit 1
  case "$good" in *' required=2 red=0') ;; *) fail "Fleet helper — expected an all-green tip: $good" ;; esac
  printf '%s\n' "$NEWEST" "$NEXT" "$TIP" >"$FIX/history"
  cat >"$FIX/checks.$NEXT" <<'JSON'
{"total_count":2,"check_runs":[{"id":11,"name":"checks","status":"in_progress","conclusion":null},{"id":12,"name":"checks","status":"completed","conclusion":"success"}]}
JSON
  cp "$FIX/checks.$NEXT" "$FIX/checks.$NEWEST" || fail 'green busy tip fixture'
  assert_unchanged 'busy tip over a green older tip'
}

read_refusals() {
  local malformed n
  touch "$FIX/fetch-error"
  assert_refused 'failed dev fetch' 'fetch failed: simulated fetch failure'
  rm "$FIX/fetch-error"
  rm "$FIX/tickets"
  assert_refused 'ticket nonzero exit' 'ticket read failed'
  for malformed in '[' 'null' '[] []' '[0]' \
    '[{"signature":"","slots_lost":1,"last_seen":"x"}]' \
    '[{"signature":"a","slots_lost":0,"last_seen":"x"}]' \
    '[{"signature":"a","slots_lost":1.5,"last_seen":"x"}]' \
    '[{"signature":"a","slots_lost":"1","last_seen":"x"}]' \
    '[{"signature":"a","slots_lost":1,"last_seen":""}]' \
    '[{"signature":"a","slots_lost":1,"last_seen":"x"},{"signature":"a","slots_lost":2,"last_seen":"y"}]'; do
    printf '%s\n' "$malformed" >"$FIX/tickets"
    assert_refused "malformed tickets $malformed" 'ticket JSON unparseable'
  done
  printf '%s\n' '[]' >"$FIX/tickets"
  case "$(read_good)" in *' tickets=0 ledger=2 open=1 directives=2 inbox=2 required=2 red=1') ;; *)
    fail 'Fleet helper — empty ticket array did not succeed with tickets=0' ;;
  esac
  cp "$BASE/tickets" "$FIX/tickets"
  rm "$FIX/protection"
  assert_refused 'protection API error' 'required status checks read failed'
  for malformed in '{"contexts":[]}' '{"contexts":[" " ]}' '{"contexts":["test","test"]}' \
    '{"contexts":[null]}' '{} {}'; do
    printf '%s\n' "$malformed" >"$FIX/protection"
    assert_refused "invalid protection $malformed" 'required status checks unparseable'
  done
  cp "$BASE/protection" "$FIX/protection"
  rm "$FIX/checks.$TIP"
  assert_refused 'check API error' 'check-runs read failed'
  for malformed in '{}' '{"total_count":1,"check_runs":[]}' \
    '{"total_count":1,"check_runs":[{"id":1,"name":"checks","status":"completed","conclusion":null}]}' \
    '{"total_count":2,"check_runs":[{"id":1,"name":"checks","status":"completed","conclusion":"failure"},{"id":1,"name":"test","status":"completed","conclusion":"success"}]}'; do
    printf '%s\n' "$malformed" >"$FIX/checks.$TIP"
    assert_refused "malformed check runs $malformed" 'check-runs unparseable'
  done
  : >"$FIX/history"
  : >"$FIX/check-reads"
  for n in 1 2 3 4 5 6 7 8; do
    printf '%040d\n' "$n" >>"$FIX/history"
    printf '%s\n' '{"total_count":0,"check_runs":[]}' >"$FIX/checks.$(printf '%040d' "$n")"
  done
  assert_refused 'required context unresolved after eight tips' 'required contexts unresolved'
  cmp -s "$FIX/check-reads" "$FIX/history" || fail 'Fleet helper — exhausted context did not read eight tips in order'
  printf '%s\n' "$TIP" invalid >"$FIX/history"
  assert_refused 'malformed history' 'dev history malformed'
  cp "$BASE/history" "$BASE/checks.$TIP" "$FIX/"
  rm "$FIX/charter"
  assert_refused 'failed ledger read' 'charter read failed'
  printf '%s\n' '| D-FLEET-1 | OPEN | outside markers |' >"$FIX/charter"
  assert_refused 'missing ledger block' 'decision ledger malformed'
  cat "$BASE/charter" "$BASE/charter" >"$FIX/charter"
  assert_refused 'duplicated ledger block' 'decision ledger malformed'
  cp "$BASE/charter" "$FIX/charter"
  rm "$FIX/comments.99"
  assert_refused 'failed directive read' 'comments on #99 failed'
  cp "$BASE/comments.99" "$FIX/comments.99"
  printf '%s\n' invalid >"$STATE/mission-fleet-gh-issue-prev"
  assert_refused 'malformed predecessor pointer' 'bookkeeping gh-issue is non-numeric'
  rm "$STATE/mission-fleet-gh-issue-prev"
  rm "$FIX/inbox"
  assert_refused 'failed inbox read' 'inbox read failed'
  cp "$BASE/inbox" "$FIX/inbox"
  assert_unchanged 'restored positive control'
}

pr_gate() {
  local open gated now
  open="$good"
  # Fixture anti-vacuity: the non-fleet list must hold PRs, the fleet list a fleet head.
  jq -e 'length > 0 and all(.[]; .headRefName | startswith("fleet/") | not)' "$PRS_FIX/prs-nonfleet.json" >/dev/null \
    && jq -e 'any(.[]; .headRefName | startswith("fleet/"))' "$PRS_FIX/prs-fleet.json" >/dev/null \
    || fail 'Fleet helper — PR fixtures no longer show the shapes this arm needs'
  cp "$PRS_FIX/prs-nonfleet.json" "$FIX/prs"
  : >"$FIX/reads"; : >"$FIX/check-reads"
  gated=$(read_good) || exit 1
  case "$gated" in *' inbox=2 required=gated') ;; *) fail "Fleet helper — no fleet PR did not read as gated: $gated" ;; esac
  [ "${gated%% *}" != "${open%% *}" ] || fail 'Fleet helper — gated and open-PR states hashed alike'
  [ ! -s "$FIX/check-reads" ] || fail 'Fleet helper — gated state read check-runs'
  [ "$(grep -c '^gh$' "$FIX/reads")" -eq 2 ] || fail "Fleet helper — gated state made other than 2 gh reads (comments + pr list): $(paste -sd, "$FIX/reads")"
  good="$gated"
  # With no fleet PR open, nothing about dev's checks or roster moves the digest.
  sed 's/"neutral"/"cancelled"/' "$BASE/checks.$TIP" >"$FIX/checks.$TIP"
  rm "$FIX/protection"
  assert_unchanged 'dev red while no fleet PR is open'
  cp "$PRS_FIX/prs-empty.json" "$FIX/prs"
  assert_unchanged 'real empty PR list'
  # The constant row is the hashed state: expected digest computed independently.
  now=$(printf '%s\n' 'ledger D-FLEET-1:OPEN' 'ledger D-FLEET-2:RESOLVED' \
    'directive 11:2026-12-01T09:00:00Z' 'directive 13:2026-12-01T10:00:00Z' \
    'ticket ["stall:gate-3",2,"2026-12-01T04:05:06Z"]' \
    'ticket ["failed:lint \"strict\"",1,"2026-12-02T03:04:05Z"]' \
    'inbox ticket-4' 'inbox notice-9' 'required-gated no-open-fleet-pr' \
    | LC_ALL=C sort | shasum -a 256 | awk '{print $1}') || fail 'gated digest'
  [ "${gated%% *}" = "$now" ] || fail "Fleet helper — gated digest is not the constant-row digest: $gated"
  # A fleet PR opening wakes; with it, the dev red now counts.
  cp "$BASE/protection" "$FIX/protection"
  jq -cs 'add' "$PRS_FIX/prs-nonfleet.json" "$PRS_FIX/prs-fleet.json" >"$FIX/prs" || fail 'mixed PR list'
  now=$(read_good) || exit 1
  case "$now" in *' required=2 red=2') ;; *) fail "Fleet helper — open fleet PR did not restore required rows: $now" ;; esac
  # Fail OPEN: every bad PR read refuses instead of producing the constant row.
  touch "$FIX/prs-error"
  assert_refused 'PR list nonzero exit' 'open PR read failed: simulated pr list failure'
  rm "$FIX/prs-error"
  : >"$FIX/prs"
  assert_refused 'empty PR list output' 'open PR list unparseable'
  for malformed in 'null' '{}' '[] []' '[{"number":1}]' '[{"number":0,"headRefName":"fleet/x"}]' \
    '[{"number":1.5,"headRefName":"fleet/x"}]' '[{"number":1,"headRefName":""}]' \
    '[{"number":1,"headRefName":"a"},{"number":1,"headRefName":"fleet/b"}]'; do
    printf '%s\n' "$malformed" >"$FIX/prs"
    assert_refused "malformed PR list $malformed" 'open PR list unparseable'
  done
  jq -c '[range(1000) as $i | {number: ($i + 1), headRefName: "other/\($i)"}]' "$PRS_FIX/prs-empty.json" >"$FIX/prs" \
    || fail 'truncated PR fixture'
  assert_refused 'PR list at --limit' 'hit --limit 1000'
  rm "$FIX/prs"
  assert_refused 'PR fixture absent (shim nonzero)' 'open PR read failed'
}

snapshot_promotion() {
  local before start stamp after promoted
  before=$(date +%s)
  start=$(TEST_FIRE=fire-start read_good --snapshot) || exit 1
  after=$(date +%s)
  [ "$start" = "$good" ] && [ -f "$PENDING" ] && [ ! -e "$RECORD" ] || fail 'Fleet helper — snapshot start state'
  start=$(head -1 "$PENDING")
  stamp=${start##* at=}
  case "$stamp" in ''|*[!0-9]*) fail "Fleet helper — snapshot timestamp malformed: $start" ;; esac
  if [ "$stamp" -lt "$before" ] || [ "$stamp" -gt "$after" ] \
    || [ "$start" != "$good fire=fire-start at=$stamp" ]; then
    fail "Fleet helper — snapshot payload differed: $start"
  fi
  TEST_FIRE=other-fire assert_refused 'record from another fire' 'snapshot is not from this fire' --record
  [ -f "$PENDING" ] && [ ! -e "$RECORD" ] || fail 'Fleet helper — wrong fire changed state'
  rewrite tickets '.[0].slots_lost += 1'
  assert_changed 'mid-fire ticket delta'
  : >"$FIX/reads"
  promoted=$(TEST_FIRE=fire-start read_good --record) || exit 1
  cmp -s "$FIX/reads" <(printf 'ailang\n') || fail 'Fleet helper — promotion did not read exactly once from ailang'
  if [ "$promoted" != "$start" ] || [ -e "$PENDING" ] || ! cmp -s "$RECORD" <(printf '%s\n' "$start"); then
    fail 'Fleet helper — promotion did not preserve the start snapshot'
  fi
  assert_changed 'ticket delta after promotion'
  TEST_FIRE=failed-fire READS_DISABLED=1 assert_refused 'failed snapshot' 'fetch failed' --snapshot
  if [ -e "$PENDING" ] || ! cmp -s "$RECORD" <(printf '%s\n' "$start"); then
    fail 'Fleet helper — failed snapshot changed state'
  fi
}

run_helper_arm() {
  local arm="$1" label="$2" good
  if [ -n "$selected" ] && [ "$selected" != "$arm" ]; then return 0; fi
  reset_fixtures
  good=$(read_good) || exit 1
  "$arm"
  printf 'PASS Fleet helper — %s\n' "$label"
  arms=$((arms + 1))
}

extract_driver_block() {
  awk -v marker="$1" '
    $0 == "# --- " marker " START ---" { inside=1 }
    inside { print }
    $0 == "# --- " marker " END ---" { exit }
  ' "$DRIVER"
}

assert_driver_order() {
  local pattern line previous=0
  for pattern in "$@"; do
    line=$(grep -nE "$pattern" "$DRIVER" | cut -d: -f1)
    [[ "$line" =~ ^[0-9]+$ ]] || fail "Fleet driver — missing or repeated placement marker: $pattern"
    [ "$line" -gt "$previous" ] || fail "Fleet driver — out-of-order marker at line $line: $pattern"
    previous=$line
  done
}

run_driver_precheck() (
  local age="$1" record
  export STATE_DIR="$T/driver-state" AILANG_STATE_DIR="$T/driver-slots" IDLE_STATE_DIR="$T/driver-slots"
  export MISSION_NAME="${TEST_MISSION:-fleet}" MISSION_DRY_RUN="${TEST_DRY_RUN:-0}"
  export AILANG_MISSION_WORK_ITEM="${TEST_WORK_ITEM:-}"
  # Used by the extracted driver blocks.
  # shellcheck disable=SC2034
  local MC_DRIVER_ROOT="$HERE/../.." TRANSIENT_RETRIES=3 MISSION_ATTEMPT=2
  record="$STATE_DIR/mission-$MISSION_NAME-idle-fingerprint"
  mkdir -p "$STATE_DIR" "$AILANG_STATE_DIR" || fail 'Fleet driver — pre-check directories'
  rm -f "$STATE_DIR/"* "$AILANG_STATE_DIR/"* || fail 'Fleet driver — pre-check cleanup'
  : >"$calls" || fail 'Fleet driver — pre-check trace'
  printf '%s at=%s\n' "$hash" "${TEST_AT-$((now-age))}" >"$record" || fail 'Fleet driver — seed record'

  # Invoked by the extracted blocks.
  # shellcheck disable=SC2329
  date() {
    if [ "$*" = '+%s' ]; then printf '%s\n' "$now"; else command date "$@"; fi
  }
  # shellcheck disable=SC2329
  log() { printf '%s\n' "$*"; }
  # shellcheck disable=SC2329,SC2034
  _mc_bounded() {
    case "$#:$*" in
      '6:60 ailang mission ticket open --count')
        echo count >>"$calls"
        MC_BOUNDED_OUT="${TEST_COUNT:-2}"
        return 0 ;;
      "3:180 /bin/bash $MC_DRIVER_ROOT/tools/launchd/lib/idle-fingerprint.sh")
        [ "$IDLE_STATE_DIR" = "$STATE_DIR" ] || fail 'Fleet driver — pre-check state seam'
        [ -z "$(cat)" ] || fail 'Fleet driver — pre-check stdin was not EOF'
        echo fingerprint >>"$calls"
        MC_BOUNDED_OUT="${TEST_OUTPUT-$hash}"
        return "${TEST_RC:-0}" ;;
      *) fail "Fleet driver — unexpected pre-check argv: $*" ;;
    esac
  }
  eval "$count_block"
  eval "$shared_block"
  echo "FELLTHROUGH rescreen=$MC_RESCREEN age_d=${MC_RESCREEN_AGE_D:-none}"
) <<< 'unexpected driver input'

assert_precheck() {
  local label="$1" age="$2" flow="$3" expected_calls="$4" kept="$5" message="$6"
  local out trace record slot flow_seen=exit kept_seen=no
  out=$(run_driver_precheck "$age") || fail "Fleet driver — $label exited nonzero: $out"
  trace=$(paste -sd , "$calls")
  record="$T/driver-state/mission-${TEST_MISSION:-fleet}-idle-fingerprint"
  slot="$T/driver-slots/mission-fleet-slot-verdicts.log"
  [[ "$out" != *FELLTHROUGH* ]] || flow_seen=fallthrough
  if [ "$flow_seen" = fallthrough ] && [[ "$out" != *"FELLTHROUGH rescreen=${TEST_WANT_RESCREEN:-0} "* ]]; then
    fail "Fleet driver — $label: expected rescreen=${TEST_WANT_RESCREEN:-0}: $out"
  fi
  [ ! -f "$record" ] || kept_seen=yes
  if [ "$flow_seen/$trace/$kept_seen" != "$flow/$expected_calls/$kept" ] || [[ "$out" != *"$message"* ]]; then
    fail "Fleet driver — $label: expected $flow/$expected_calls/record=$kept and '$message', got $flow_seen/$trace/record=$kept_seen: $out"
  fi
  if [ "$kept" = yes ]; then
    cmp -s "$record" <(printf '%s at=%s\n' "$hash" "${TEST_AT-$((now-age))}") || fail "Fleet driver — $label changed the record"
  fi
  [ ! -e "$T/driver-state/mission-fleet-slot-verdicts.log" ] || fail "Fleet driver — $label wrote to the fallback slot directory"
  if [ "$flow_seen" = exit ] && [[ "$message" == 'nothing changed'* ]]; then
    [ -f "$slot" ] && [ "$(wc -l <"$slot")" -eq 1 ] \
      && grep -Eq '^[0-9TZ:-]+ verdict=IDLE rc=0 attempt=2/3 elapsed_s=0 stamps=0 controller=none$' "$slot" \
      || fail "Fleet driver — $label did not append exactly one IDLE row to the selected slot log"
  else
    [ ! -e "$slot" ] || fail "Fleet driver — $label wrote a slot verdict"
  fi
}

driver_precheck() {
  local count_block shared_block hash changed now=1800000000 calls="$T/driver-calls"
  assert_driver_order '^if \[ -f "\$KILL_SWITCH" \]; then$' \
    '^# --- FLEET IDLE PRE-CHECK START ---$' '^# --- FLEET IDLE PRE-CHECK END ---$' \
    '^# --- TRIAGE IDLE PRE-CHECK START ---$' '^# --- TRIAGE IDLE PRE-CHECK END ---$' \
    '^# --- MISSION IDLE PRE-CHECK START ---$' '^# --- MISSION IDLE PRE-CHECK END ---$' \
    '^_mc_drain_notices$' '^_an_probed='
  count_block=$(extract_driver_block 'FLEET IDLE PRE-CHECK')
  shared_block=$(extract_driver_block 'MISSION IDLE PRE-CHECK')
  hash=$(printf '%064d' 1)
  changed=$(printf '%064d' 2)

  assert_precheck 'match / IDLE row' 1 exit count,fingerprint yes 'nothing changed since the last no-pick fire'
  TEST_OUTPUT="$changed" assert_precheck change 1 fallthrough count,fingerprint no 'inputs changed'
  TEST_RC=1 TEST_OUTPUT='simulated read failure' \
    assert_precheck 'failed read' 1 fallthrough count,fingerprint no 'rc=1: simulated read failure'
  TEST_OUTPUT='not a fingerprint' \
    assert_precheck 'unreadable fingerprint' 1 fallthrough count,fingerprint no 'cannot read idle fingerprint'
  # D-FLEET-54 = A: a fleet record lives 7 days; an expired one is still read.
  assert_precheck 'fleet record past 24 h still idles' 86401 exit count,fingerprint yes 'nothing changed since the last no-pick fire'
  assert_precheck 'fleet record at exactly 7 days idles' 604800 exit count,fingerprint yes 'nothing changed since the last no-pick fire'
  TEST_WANT_RESCREEN=1 assert_precheck 'expired + unchanged = re-screen, record kept' 604801 fallthrough count,fingerprint yes 're-screen fire, not a full fire'
  TEST_WANT_RESCREEN=1 TEST_AT=garbled assert_precheck 'garbled at= expires to a re-screen' 1 fallthrough count,fingerprint yes 're-screen fire'
  # A future-dated at= (negative age) must expire past BOTH bounds, not just the product one.
  TEST_WANT_RESCREEN=1 TEST_AT=$((now + 3600)) assert_precheck 'future at= expires to a re-screen' 1 fallthrough count,fingerprint yes 're-screen fire'
  TEST_OUTPUT="$changed" assert_precheck 'expired + changed = full fire' 604801 fallthrough count,fingerprint no 'inputs changed'
  TEST_RC=1 TEST_OUTPUT='simulated read failure' \
    assert_precheck 'expired + failed read = full fire' 604801 fallthrough count,fingerprint no 'cannot read idle fingerprint'
  TEST_MISSION=world assert_precheck 'product expiry stays 24 h, unread' 86401 fallthrough '' no 'idle record expired'
  TEST_COUNT=0 assert_precheck 'zero precedes expiry' 604801 exit count yes 'no open tickets'
  out=$(TEST_WANT_RESCREEN=1 run_driver_precheck 691200) || fail 'Fleet driver — age_d run'
  [[ "$out" == *'FELLTHROUGH rescreen=1 age_d=8' ]] || fail "Fleet driver — re-screen age in days: $out"
  out=$(TEST_AT=garbled run_driver_precheck 1) || fail 'Fleet driver — garbled age_d run'
  [[ "$out" == *'FELLTHROUGH rescreen=1 age_d=7' ]] || fail "Fleet driver — garbled record age not clamped to 7 days: $out"
  TEST_MISSION=triage assert_precheck 'triage exclusion' 1 fallthrough '' yes ''
  TEST_WORK_ITEM=item-1 assert_precheck 'work-item exclusion' 1 fallthrough '' yes ''
  TEST_DRY_RUN=1 assert_precheck 'dry-run exclusion' 1 fallthrough count yes ''
  echo 'PASS Fleet driver — match / change / expiry / failure'
  echo 'PASS Fleet driver — zero precedence / exclusions'
  echo 'PASS Fleet driver — 7-day fleet expiry, re-screen flag, product 24 h'
}

# --- Re-screen fire (D-FLEET-54 = A, part 3) ---------------------------------------------
fn_block() { awk -v f="$1" '$0 == f "() {" { on=1 } on { print } on && /^}$/ { exit }' "$DRIVER"; }

# shellcheck disable=SC2016 # literal driver text / subshell-scoped fixtures
driver_rescreen_select() {
  local fns select_block out
  fns="$(grep -E '^MC_RESCREEN_(MODEL|BUDGET)=' "$DRIVER")
$(fn_block _mc_set_controller)
$(fn_block _mc_select_rescreen)"
  [ "$(grep -c . <<<"$fns")" -gt 20 ] || fail 'Fleet re-screen — function extraction'
  select_block=$(extract_driver_block 'IDLE RESCREEN SELECT')
  [ -n "$select_block" ] || fail 'Fleet re-screen — select block extraction'
  # shellcheck disable=SC2329,SC2034
  pick() (
    log() { printf 'LOG %s\n' "$*"; }
    _mc_is_demoted() { [ "${DEMOTED:-}" = "$1" ]; }
    _mc_ration_refuses() { [ "${OVER:-}" = "$1" ]; }
    _mc_probe() { printf 'PROBE %s\n' "$1"; return "${PROBE_RC:-0}"; }
    eval "$fns"
    if _mc_select_rescreen; then echo "OK $CONTROLLER_ID $CONTROLLER_PROVIDER $MODEL"; else echo "NO"; fi
  )
  out=$(pick); [ "$out" = $'PROBE claude-sonnet-5-6\nOK claude:claude-sonnet-5-6 claude claude-sonnet-5-6' ] \
    || fail "Fleet re-screen — healthy pick: $out"
  out=$(DEMOTED=claude:claude-sonnet-5-6 pick); [[ "$out" == *unavailable* && "$out" != *PROBE* && "$out" == *NO ]] \
    || fail "Fleet re-screen — demoted rung probed or picked: $out"
  out=$(OVER=claude:claude-sonnet-5-6 pick); [[ "$out" == *unavailable* && "$out" != *PROBE* && "$out" == *NO ]] \
    || fail "Fleet re-screen — over-ration rung probed or picked: $out"
  for rc in 1 2 75; do
    out=$(PROBE_RC=$rc pick); [[ "$out" == *"probe failed (rc=$rc)"* && "$out" == *NO ]] \
      || fail "Fleet re-screen — failed probe rc=$rc picked: $out"
  done
  # The select block: launch shrinks the bound and the attempts; fallback leaves a full fire.
  # shellcheck disable=SC2329,SC2034
  sel() (
    STATE_DIR="$T/rs-state"; MISSION_NAME=fleet; MC_RESCREEN="$1"; HARD_TIMEOUT="${2:-21600}"
    TRANSIENT_RETRIES=3; EXEC_ONCE_FILE="$T/rs-once"; MC_RESCREEN_BUDGET=1200; CONTROLLER_ID=claude:claude-sonnet-5-6
    mkdir -p "$STATE_DIR"; echo rec >"$STATE_DIR/mission-fleet-idle-fingerprint"
    log() { printf 'LOG %s\n' "$*"; }
    _mc_select_rescreen() { echo SELECT; return "${SEL_RC:-0}"; }
    eval "$select_block"
    kept=no; [ ! -f "$STATE_DIR/mission-fleet-idle-fingerprint" ] || kept=yes
    echo "R=$MC_RESCREEN T=$HARD_TIMEOUT N=$TRANSIENT_RETRIES once=$EXEC_ONCE_FILE tools=${MC_CLAUDE_TOOL_ARGS[*]-none} kept=$kept"
  )
  out=$(sel 1); [[ "$out" == *SELECT*"R=1 T=1200 N=1 once=/dev/null/rescreen tools=--disallowedTools Agent,Edit,Write,NotebookEdit kept=no" ]] \
    || fail "Fleet re-screen — launch state: $out"
  out=$(sel 1 600); [[ "$out" == *"R=1 T=600 "* ]] || fail "Fleet re-screen — a lower MISSION_TIMEOUT was raised: $out"
  out=$(SEL_RC=1 sel 1); [[ "$out" == *'proceeding with a full fire'*"R=0 T=21600 N=3 once=$T/rs-once tools=none kept=no" ]] \
    || fail "Fleet re-screen — fallback did not leave a normal full fire: $out"
  out=$(sel 0); [ "$out" = "R=0 T=21600 N=3 once=$T/rs-once tools=none kept=yes" ] || fail "Fleet re-screen — inert block acted: $out"
  grep -q '^if \[ "\${MC_RESCREEN:-0}" != 1 \] && ! select_model; then$' "$DRIVER" \
    || fail 'Fleet re-screen — the normal walk is not skipped for a launched re-screen'
  assert_driver_order 'previous iteration still running .*; exit 0$' '^MEM_MIN_AVAIL_MB=' \
    '^# --- IDLE RESCREEN SELECT START ---$' '^# --- IDLE RESCREEN SELECT END ---$' '^# --- REFUSAL NOTICE START ---$' \
    '^if \[ -f "\$EXEC_ONCE_FILE" \]; then$' '^# --- PROMPT ROLE SENTENCE END ---$' \
    '^# --- IDLE RESCREEN PROMPT START ---$' '^# --- IDLE RESCREEN PROMPT END ---$' '^  CONTROLLER_PID=\$!$' \
    '^# --- IDLE RESCREEN VERDICT START ---$' '^# --- IDLE RESCREEN VERDICT END ---$' '^# --- SLOT VERDICT START ---$'
  # shellcheck disable=SC2016,SC1003
  grep -Fq '      ${MC_CLAUDE_TOOL_ARGS[@]+"${MC_CLAUDE_TOOL_ARGS[@]}"} \' "$DRIVER" || fail 'Fleet re-screen — claude launch lacks the tool args'
  echo 'PASS Fleet re-screen — sonnet pick through demotion/ration/probe; launch bound; fallback; placement'
}

# shellcheck disable=SC2016 # literal driver text / subshell-scoped fixtures
driver_rescreen_prompt() {
  local block full=FULL-PROMPT out
  block=$(extract_driver_block 'IDLE RESCREEN PROMPT')
  # shellcheck disable=SC2034
  out=$(MC_RESCREEN=1 HARD_TIMEOUT=1200 REPO=/r MISSION_DOC=design_docs/fleet-mission.md MC_RESCREEN_AGE_D=8 \
    PROMPT="$full" /bin/bash -uc "$block"$'\nprintf "%s" "$PROMPT"') || fail 'Fleet re-screen — prompt eval'
  for want in 'hard 1200-second budget' 'do not spawn agents' 'do not edit, commit or push' \
    'is any open fleet ticket now workable' 'design_docs/fleet-mission-log.md' "--since='9 days ago'" \
    'RESCREEN-VERDICT: NO' 'RESCREEN-VERDICT: YES' '8 days ago'; do
    [[ "$out" == *"$want"* ]] || fail "Fleet re-screen — prompt lacks '$want': $out"
  done
  [[ "$out" != *SKILL.md* && "$out" != *"$full"* ]] || fail 'Fleet re-screen — prompt still carries the full iteration'
  [ "$(printf '%s' "$out" | grep -c '^RESCREEN-VERDICT:')" -eq 0 ] || fail 'Fleet re-screen — the prompt itself holds a parseable verdict line'
  [ "${#out}" -lt 3000 ] || fail "Fleet re-screen — prompt is ${#out} bytes"
  out=$(MC_RESCREEN=0 PROMPT="$full" /bin/bash -uc "$block"$'\nprintf "%s" "$PROMPT"')
  [ "$out" = "$full" ] || fail 'Fleet re-screen — prompt replaced on a full fire'
  echo 'PASS Fleet re-screen — scoped prompt, no skill, no parseable verdict, full fires untouched'
}

# shellcheck disable=SC2030,SC2031,SC1003 # literal driver text / subshell-scoped fixtures
driver_rescreen_verdict() {
  local block out good calls="$T/rs-calls"
  block=$(extract_driver_block 'IDLE RESCREEN VERDICT')
  # shellcheck disable=SC2329,SC2034
  verdict() (
    STATE_DIR="$STATE"; LOG="$T/rs-log"; MISSION_NAME=fleet
    MC_RESCREEN="${R:-1}"; RC="${RCV:-0}"; logpos=2
    local MC_DRIVER_ROOT="$HERE/../.."
    printf 'old line\n%s\n' "${BEFORE:-old}" >"$LOG"; printf '%s' "$1" >>"$LOG"
    : >"$calls"
    log() { printf 'LOG %s\n' "$*"; }
    _mc_bounded() {
      [ "$#" -eq 4 ] && [ "$1" = 120 ] && [ "$2" = /bin/bash ] \
        && [ "$3" = "$MC_DRIVER_ROOT/tools/launchd/lib/idle-fingerprint.sh" ] && [ "$4" = --record ] \
        || fail "Fleet re-screen — unexpected record argv: $*"
      [ "$IDLE_STATE_DIR" = "$STATE_DIR" ] || fail 'Fleet re-screen — record state seam'
      [ -z "$(cat)" ] || fail 'Fleet re-screen — record stdin was not EOF'
      echo record >>"$calls"
      if [ -n "${FAKE_RC:-}" ]; then MC_BOUNDED_OUT='simulated record failure'; return "$FAKE_RC"; fi
      MC_BOUNDED_OUT=$(TEST_FIRE=fire-rs fp "$4" 2>&1)
    }
    eval "$block"
    echo "V=${_mc_rescreen_verdict:-none} calls=$(paste -sd, "$calls")"
  ) < /dev/null
  reset_fixtures
  good=$(TEST_FIRE=fire-rs read_good --snapshot) || exit 1
  out=$(verdict $'text\nRESCREEN-VERDICT: NO\n')
  [[ "$out" == *'re-screen NO — idle record refreshed'*'V=RESCREEN-NO calls=record' ]] && [ -f "$RECORD" ] && [ ! -e "$PENDING" ] \
    || fail "Fleet re-screen — NO did not promote this fire's snapshot: $out"
  [ "$(head -1 "$RECORD" | sed 's/ fire=.*//')" = "$good" ] || fail 'Fleet re-screen — record is not the start snapshot'
  out=$(FAKE_RC=1 verdict 'RESCREEN-VERDICT: NO'); [[ "$out" == *'--record failed (rc=1: simulated record failure)'*'V=RESCREEN-NO-UNRECORDED calls=record' ]] \
    || fail "Fleet re-screen — failed record: $out"
  out=$(verdict 'RESCREEN-VERDICT: YES stall:gate-3 - #9 merged'); [[ "$out" == *'YES ( stall:gate-3 - #9 merged)'*'next scheduled fire runs in full'*'V=RESCREEN-YES calls=' ]] \
    || fail "Fleet re-screen — YES: $out"
  out=$(verdict $'RESCREEN-VERDICT: NO\nRESCREEN-VERDICT: NO'); [[ "$out" == *'gave 2 verdict lines'*'V=RESCREEN-UNCLEAR calls=' ]] \
    || fail "Fleet re-screen — a repeated verdict was not counted: $out"
  # shellcheck disable=SC2016 # a literal backtick-quoted verdict is one of the refused shapes
  for bad in '' 'no verdict here' $'RESCREEN-VERDICT: NO\nRESCREEN-VERDICT: YES x' $'RESCREEN-VERDICT: YES x\nRESCREEN-VERDICT: NO' \
    $'I weighed RESCREEN-VERDICT: YES first.\nRESCREEN-VERDICT: NO' '  RESCREEN-VERDICT: NO' '`RESCREEN-VERDICT: NO`' \
    'RESCREEN-VERDICT: NO, probably' 'RESCREEN-VERDICT: NOPE' 'RESCREEN-VERDICT: YESTERDAY'; do
    out=$(verdict "$bad"); [[ "$out" == *'V=RESCREEN-UNCLEAR calls=' ]] || fail "Fleet re-screen — unclear verdict '$bad' was taken: $out"
  done
  out=$(BEFORE='RESCREEN-VERDICT: NO' verdict 'output of this attempt'); [[ "$out" == *'V=RESCREEN-UNCLEAR calls=' ]] \
    || fail "Fleet re-screen — a verdict before this attempt's log offset was taken: $out"
  out=$(RCV=143 verdict 'RESCREEN-VERDICT: NO'); [[ "$out" == *'exited rc=143'*'V=none calls=' ]] || fail "Fleet re-screen — killed fire recorded: $out"
  out=$(R=0 verdict 'RESCREEN-VERDICT: NO'); [ "$out" = 'V=none calls=' ] || fail "Fleet re-screen — full fire parsed a verdict: $out"
  echo 'PASS Fleet re-screen — NO promotes the start snapshot via --record; YES / unclear / killed write none'
}

driver_rescreen_slot() {
  local block nblock out
  block=$(extract_driver_block 'SLOT VERDICT')
  nblock=$(extract_driver_block 'SLOT NOTIFY')
  [ -n "$block" ] && [ -n "$nblock" ] || fail 'Fleet re-screen — slot block extraction'
  # shellcheck disable=SC2329,SC2034
  slot() (
    _mc_slot_state="$T/rs-slots"; MISSION_NAME=fleet; RC="$1"; MC_PAUSED=0; START_EPOCH=$(date +%s)
    TRANSIENT_RETRIES=1; MISSION_ATTEMPT=1; CONTROLLER_ID=claude:claude-sonnet-5-6
    MC_RESCREEN="${R:-1}"; _mc_rescreen_verdict="${2:-}"; LOG=/dev/null; MISSION_REPO=x; MISSION_GH_ISSUE=1; MSG_FROM=x
    rm -rf "$_mc_slot_state"; mkdir -p "$_mc_slot_state"
    printf '1\t2026-12-13T00:00:00Z\tfired\t1\t\n' >"$_mc_slot_state/mission-fleet-heartbeat"
    log() { :; }
    _mc_bounded() { echo "NOTIFY $*"; }
    eval "$block"; eval "$nblock"
    sed 's/^[^ ]* //' "$_mc_slot_state/mission-fleet-slot-verdicts.log"
  )
  out=$(slot 0 RESCREEN-NO); [[ "$out" == 'verdict=RESCREEN-NO rc=0 attempt=1/1 '*' controller=claude:claude-sonnet-5-6' ]] \
    || fail "Fleet re-screen — slot row for NO: $out"
  out=$(slot 0 RESCREEN-UNCLEAR); [[ "$out" == 'verdict=RESCREEN-UNCLEAR '* && "$out" != *NOTIFY* ]] || fail "Fleet re-screen — unclear notified or misfiled: $out"
  out=$(slot 143 ''); [[ "$out" == 'verdict=RESCREEN-KILLED_at=fired rc=143 '* && "$out" != *NOTIFY* ]] || fail "Fleet re-screen — killed slot row: $out"
  out=$(R=0 slot 0 ''); [[ "$out" == *NOTIFY*'verdict=DIED-PRE-GATE-0 '* ]] || fail "Fleet re-screen — full-fire slot semantics changed: $out"
  echo 'PASS Fleet re-screen — slot rows RESCREEN-*, never a REAPED notice; full fires unchanged'
}

# shellcheck disable=SC2016 # literal driver text / subshell-scoped fixtures
driver_rescreen_model_file() {
  local block out
  block=$(awk '/^PREV_MODEL=\$\(cat "\$LAST_MODEL_FILE"/ { on=1 } on { print } on && /^fi$/ { exit }' "$DRIVER")
  [[ "$block" == *'> "$LAST_MODEL_FILE"'* ]] || fail 'Fleet re-screen — model-change block extraction'
  # shellcheck disable=SC2329,SC2034
  mf() (
    LAST_MODEL_FILE="$T/rs-model-last"; echo claude:claude-opus-5-6 >"$LAST_MODEL_FILE"
    CONTROLLER_ID=claude:claude-sonnet-5-6; MODEL_WHY=x; MC_RESCREEN="$1"; MISSION_ROUTING_NOTE=""
    log() { :; }
    eval "$block"
    echo "$(cat "$LAST_MODEL_FILE") note=${MISSION_ROUTING_NOTE:-none}"
  )
  out=$(mf 1); [ "$out" = 'claude:claude-opus-5-6 note=none' ] || fail "Fleet re-screen — re-screen rewrote the last-model file: $out"
  out=$(mf 0); [[ "$out" == 'claude:claude-sonnet-5-6 note=controller '* ]] || fail "Fleet re-screen — full-fire model change lost: $out"
  echo 'PASS Fleet re-screen — the last-model file keeps the full-fire controller'
}

driver_rescreen_loop() {
  local block out
  block=$(awk '$0 == "attempt=1" { on=1 } on { print } on && $0 == "done" { exit }' "$DRIVER")
  [[ "$block" == *'RUNTIME BUCKET LIMIT'* ]] || fail 'Fleet re-screen — retry loop extraction'
  # shellcheck disable=SC2329,SC2034
  loop() (
    LOG="$T/rs-loop.log"; : >"$LOG"; MC_RESCREEN="$1"; RUNTIME_QUOTA_SIG='bucket spent'; RUNTIME_QUOTA_REWALKS=4
    TRANSIENT_RETRIES=1; TRANSIENT_SIG=never; CONTROLLER_ID=claude:claude-sonnet-5-6; MC_DEMOTED=""; MC_PAUSED=0; RUNS=0
    log() { :; }; _mc_demote() { :; }
    _mc_run_once() { RUNS=$((RUNS+1)); echo 'bucket spent' >>"$LOG"; return 1; }
    select_model() { echo WALK; CONTROLLER_ID=codex:other; return 0; }
    _mc_notify() { echo PAUSE-NOTICE; }
    eval "$block"
    echo "runs=$RUNS paused=$MC_PAUSED"
  )
  out=$(loop 1); [ "$out" = 'runs=1 paused=0' ] || fail "Fleet re-screen — spent bucket re-walked or paused: $out"
  out=$(loop 0); [[ "$out" == *WALK* ]] || fail "Fleet re-screen — full-fire re-walk lost: $out"
  echo 'PASS Fleet re-screen — a spent bucket ends the re-screen: no re-walk, no PAUSE notice'
}

run_driver_snapshot() (
  export STATE_DIR="$STATE" AILANG_STATE_DIR="$T/snapshot-slots" IDLE_STATE_DIR="$T/snapshot-slots"
  export MISSION_NAME="$1" AILANG_MISSION_WORK_ITEM="${2:-}" MISSION_FIRE_ID=fire-driver
  # Used by the extracted driver block.
  # shellcheck disable=SC2034
  local MC_DRIVER_ROOT="$HERE/../.."
  local pending="$STATE_DIR/mission-$MISSION_NAME-idle-fingerprint.pending"
  echo stale >"$pending" || fail 'Fleet driver — seed stale pending'
  # shellcheck disable=SC2329
  log() { printf '%s\n' "$*"; }
  # shellcheck disable=SC2329,SC2034
  _mc_bounded() {
    [ "$#" -eq 4 ] && [ "$1" = 180 ] && [ "$2" = /bin/bash ] \
      && [ "$3" = "$MC_DRIVER_ROOT/tools/launchd/lib/idle-fingerprint.sh" ] && [ "$4" = --snapshot ] \
      || fail "Fleet driver — unexpected snapshot argv: $*"
    [ "$IDLE_STATE_DIR" = "$STATE_DIR" ] || fail 'Fleet driver — snapshot state seam'
    [ "$MISSION_FIRE_ID" = fire-driver ] || fail 'Fleet driver — snapshot fire ID seam'
    [ -z "$(cat)" ] || fail 'Fleet driver — snapshot stdin was not EOF'
    [ ! -e "$pending" ] || fail 'Fleet driver — stale pending survived until snapshot'
    MC_BOUNDED_OUT=$(TEST_FIRE="$MISSION_FIRE_ID" fp "$4" 2>&1)
  }
  eval "$snapshot_block"
) <<< 'unexpected driver input'

driver_snapshot() {
  local snapshot_block out good before stamp after
  assert_driver_order '^if \[ -f "\$PIDFILE" \]; then$' 'previous iteration still running .*; exit 0$' \
    'log "DRY RUN ok:.*; exit 0$' '^MISSION_FIRE_ID=' \
    '^# --- MISSION IDLE SNAPSHOT START ---$' '^# --- MISSION IDLE SNAPSHOT END ---$' \
    '^  if \[ "\$CONTROLLER_PROVIDER" = "codex" \]; then$' '^  CONTROLLER_PID=\$!$'
  snapshot_block=$(extract_driver_block 'MISSION IDLE SNAPSHOT')
  reset_fixtures
  good=$(read_good) || exit 1
  before=$(date +%s)
  out=$(run_driver_snapshot fleet) || fail "Fleet driver — snapshot positive exited nonzero: $out"
  after=$(date +%s)
  [[ "$out" == "fleet: idle snapshot taken for fire-driver ($good)" ]] && [ -f "$PENDING" ] \
    || fail "Fleet driver — snapshot positive: expected a new pending file for fire-driver, got '${out:-no snapshot log}' (pending: $(cat "$PENDING" 2>/dev/null))"
  stamp=$(head -1 "$PENDING" | sed -n 's/.* at=\([0-9][0-9]*\)$/\1/p')
  [[ "$stamp" =~ ^[0-9]{1,10}$ ]] && [ "$stamp" -ge "$before" ] && [ "$stamp" -le "$after" ] \
    && cmp -s <(head -1 "$PENDING") <(printf '%s fire=fire-driver at=%s\n' "$good" "$stamp") \
    || fail 'Fleet driver — snapshot positive payload did not match the fire, inputs and timestamp'

  out=$(READS_DISABLED=1 run_driver_snapshot fleet) || fail "Fleet driver — snapshot failure exited nonzero: $out"
  [[ "$out" == *'no idle snapshot this fire'*'cannot be recorded' ]] && [ ! -e "$PENDING" ] \
    || fail "Fleet driver — snapshot failure kept a pending file or lost its diagnostic: $out"
  out=$(run_driver_snapshot triage) || fail "Fleet driver — triage snapshot exclusion exited nonzero: $out"
  [ -z "$out" ] && cmp -s "$STATE/mission-triage-idle-fingerprint.pending" <(printf 'stale\n') \
    || fail "Fleet driver — snapshot ran for triage: $out"
  out=$(run_driver_snapshot fleet item-1) || fail "Fleet driver — work-item snapshot exclusion exited nonzero: $out"
  [ -z "$out" ] && cmp -s "$PENDING" <(printf 'stale\n') || fail "Fleet driver — snapshot ran for a work item: $out"
  echo 'PASS Fleet driver — snapshot'
}

case "$#:${1:-}" in
  0:) selected=; count_precheck ;;
  2:--helper) selected="$2"; [ -n "$selected" ] || fail 'empty helper arm' ;;
  2:--driver)
    case "$2" in
      precheck) driver_precheck ;;
      rescreen) write_base; driver_rescreen_select; driver_rescreen_prompt; driver_rescreen_verdict; driver_rescreen_slot; driver_rescreen_model_file; driver_rescreen_loop ;;
      snapshot) write_base; driver_snapshot ;;
      *) fail "unknown driver arm: $2" ;;
    esac
    exit 0 ;;
  *) fail 'usage: test_mission_fleet_idle.sh [--helper arm | --driver precheck|snapshot|rescreen]' ;;
esac
write_base
arms=0
run_helper_arm stable_order 'stable and order-independent'
run_helper_arm ticket_rows 'ticket add / remove / slots / last-seen'
run_helper_arm ledger_directive_inbox 'ledger / directive / inbox'
run_helper_arm required_transitions 'required red / green / roster'
run_helper_arm busy_tip 'busy tip and non-required red'
run_helper_arm read_refusals 'read refusals / empty ticket array'
run_helper_arm snapshot_promotion 'snapshot promotion'
run_helper_arm pr_gate 'required checks gated on an open fleet PR'
[ "$arms" -gt 0 ] || fail "unknown helper arm: $selected"
if [ -z "$selected" ]; then
  driver_precheck
  driver_snapshot
  driver_rescreen_select
  driver_rescreen_prompt
  driver_rescreen_verdict
  driver_rescreen_slot
  driver_rescreen_model_file
  driver_rescreen_loop
fi
