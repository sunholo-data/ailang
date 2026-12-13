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
set -uo pipefail
mode="read"
case "$#:${1:-}" in
  0:) ;;
  1:--snapshot) mode=snapshot ;;
  1:--record) mode=record ;;
  *) echo 'usage: idle-fingerprint.sh [--snapshot|--record]' >&2; exit 2 ;;
esac
name="${MISSION_NAME:-}"
fleet=0
case "$name" in
  fleet) fleet=1 ;;
  ''|triage) echo 'idle-fingerprint: MISSION_NAME must name a product or fleet mission' >&2; exit 2 ;;
esac
die() { echo "idle-fingerprint: $*" >&2; exit 1; }
repo="${MISSION_REPO:-}"
work="${MISSION_WORKDIR:-}"
doc="${MISSION_DOC:-}"
state_dir="${IDLE_STATE_DIR:-$HOME/.ailang/state}"
fp_file="$state_dir/mission-${name}-idle-fingerprint"
pend_file="$fp_file.pending"
fire="${MISSION_FIRE_ID:-}"
if [ "$mode" != read ]; then
  printf '%s' "$fire" | grep -Eq '^[A-Za-z0-9._-]+$' \
    || die "MISSION_FIRE_ID unset or malformed: --$mode is keyed to the driver's fire"
fi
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

if [ "$mode" = record ]; then
  [ -f "$pend_file" ] || die "no snapshot for this fire ($pend_file absent): the driver takes it before the controller starts"
  snap=$(head -1 "$pend_file") || die "cannot read $pend_file"
  case "$snap" in
    *" fire=$fire at="*) ;;
    *) die "the snapshot is not from this fire ($fire); not recording another fire's inputs" ;;
  esac
  printf '%s' "${snap%% *}" | grep -Eq '^[0-9a-f]{64}$' || die "snapshot has no fingerprint"
  printf '%s' "$snap" | grep -Eq ' at=[0-9]+$' || die "snapshot has no timestamp"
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
  mkdir -p "$state_dir" || die "cannot create $state_dir"
  if ! { printf '%s\n' "$snap" >"$fp_file.tmp.$$" && mv "$fp_file.tmp.$$" "$fp_file"; }; then
    rm -f "$fp_file.tmp.$$"; die "cannot write $fp_file"
  fi
  rm -f "$pend_file"
  printf '%s\n' "$snap"
  exit 0
fi
[ -n "$repo" ] && [ -n "$work" ] && [ -n "$doc" ] || die 'MISSION_REPO, MISSION_WORKDIR and MISSION_DOC are required'
for tool in git gh jq ailang; do command -v "$tool" >/dev/null 2>&1 || die "$tool not on PATH"; done

if [ "$fleet" -eq 1 ]; then
  git -C "$work" fetch -q origin +refs/heads/dev:refs/remotes/origin/dev >/dev/null 2>"$tmp/err" \
    || die "fetch failed: $(tail -1 "$tmp/err")"
  tip=$(git -C "$work" rev-parse origin/dev 2>"$tmp/err") || die "tip read failed: $(tail -1 "$tmp/err")"
  [[ "$tip" =~ ^([0-9a-f]{40}|[0-9a-f]{64})$ ]] || die 'tip read returned no commit'
  charter_ref="$tip"
  : >"$tmp/head"
else
  # A missing origin/HEAD (symbolic-ref rc=1) alone falls back to origin/dev. A bad
  # repository or other read error is not a missing ref and must not silently fall back.
  branch_ref=$(git -C "$work" symbolic-ref --quiet --short refs/remotes/origin/HEAD 2>"$tmp/err"); rc=$?
  case "$rc" in
    0) case "$branch_ref" in origin/?*) branch=${branch_ref#origin/} ;; *) die "unexpected origin/HEAD: $branch_ref" ;; esac ;;
    1)
      git -C "$work" show-ref --verify --quiet refs/remotes/origin/HEAD; rc=$?
      [ "$rc" -eq 1 ] || die 'origin/HEAD exists but is not a symbolic ref'
      branch=dev ;;
    *) die "origin/HEAD read failed: $(tail -1 "$tmp/err")" ;;
  esac
  git -C "$work" fetch -q origin "$branch" 2>"$tmp/err" || die "fetch failed: $(tail -1 "$tmp/err")"
  tip=$(git -C "$work" rev-parse "origin/$branch" 2>"$tmp/err") || die "tip read failed: $(tail -1 "$tmp/err")"
  # Keep the exclusions on their own lines. Skip the charter/log, this mission's
  # per-iteration verification records in either verification directory, and
  # the record-only MISSION-ITER judge verdicts. Ledger status changes still wake
  # the mission through the separate ledger read.
  head_sha=$(git -C "$work" log -1 --format=%H "origin/$branch" -- . \
    ":(exclude)design_docs/${name}-mission*" \
    ":(exclude)verification/${name}-iter*" \
    ":(exclude)design_docs/verification/${name}-iter*" \
    ':(exclude).ailang/state/evaluations/eval_MISSION-ITER-*_record.json' \
    2>"$tmp/err") || die "head read failed: $(tail -1 "$tmp/err")"
  printf '%s' "$head_sha" | grep -Eq '^[0-9a-f]{40,64}$' || die 'head read returned no commit'
  printf 'head %s\n' "$head_sha" >"$tmp/head"
  charter_ref="origin/$branch"
fi
git -C "$work" show "$charter_ref:$doc" >"$tmp/charter" 2>"$tmp/err" || die "charter read failed: $(tail -1 "$tmp/err")"
# Same first/second-cell and D-row parsing as scripts/mission_decisions.sh.
# Fleet requires the block. Partial, repeated and reversed markers always fail.
awk -F '|' -v fleet="$fleet" '
  function trim(s) { gsub(/^[[:space:]]+|[[:space:]]+$/, "", s); return s }
  /<!-- decision-ledger:start -->/ { starts++; if (inside || ends) bad=1; inside=1; next }
  /<!-- decision-ledger:end -->/ { ends++; if (!inside) bad=1; inside=0; next }
  inside && $0 ~ /^\|[[:space:]]*D-/ {
    id=trim($2); status=trim($3)
    if (seen[id]++ || (status != "OPEN" && status != "RESOLVED")) bad=1
    printf "ledger %s:%s\n", id, status
  }
  END { if (bad || starts != ends || starts > 1 || (fleet && starts != 1)) exit 1 }
' "$tmp/charter" >"$tmp/ledger" || die 'decision ledger malformed (markers/ID/status)'

issue_file="$state_dir/mission-${name}-gh-issue"
if [ "$fleet" -eq 1 ] && [ -n "${MISSION_GH_ISSUE:-}" ]; then
  bk="$MISSION_GH_ISSUE"
else
  [ -f "$issue_file" ] || die 'bookkeeping gh-issue file absent'
  bk=$(cat "$issue_file") || die 'cannot read bookkeeping gh-issue file'
fi
issues=("$bk")
if [ "$fleet" -eq 1 ]; then
  [[ "$bk" =~ ^[0-9]+$ ]] || die 'bookkeeping gh-issue is non-numeric'
  if [ -e "$issue_file-prev" ] || [ -L "$issue_file-prev" ]; then
    [ -f "$issue_file-prev" ] || die 'previous bookkeeping gh-issue is not a regular file'
    prev=$(cat "$issue_file-prev") || die 'cannot read previous bookkeeping gh-issue file'
    [[ "$prev" =~ ^[0-9]+$ ]] || die 'previous bookkeeping gh-issue is non-numeric'
    [ "$prev" = "$bk" ] || issues+=("$prev")
  fi
else
  printf '%s' "$bk" | grep -Eq '^[0-9]+$' || die 'bookkeeping gh-issue is non-numeric'
fi
# Set-but-empty is refused, as scripts/mission_directives.sh refuses it: a loop that has
# quietly stopped seeing its human must not read as a human who stopped commenting.
if [ "${MISSION_DIRECTIVE_AUTHORS+set}" = set ] && [ -z "$(printf '%s' "$MISSION_DIRECTIVE_AUTHORS" | tr -d ' ,')" ]; then
  die 'MISSION_DIRECTIVE_AUTHORS is set but empty'
fi
authors="${MISSION_DIRECTIVE_AUTHORS:-MarkEdmondson1234}"
# Same allowlist parsing and paginated jq as triage; report comments by the loop
# are not directive authors. Validate shape before interpolation can hide missing data.
for issue in "${issues[@]}"; do
  gh api --paginate "repos/$repo/issues/$issue/comments?per_page=100" \
    >"$tmp/comments.json" 2>"$tmp/err" || die "gh api comments on #$issue failed: $(tail -1 "$tmp/err")"
  jq -es --argjson fleet "$fleet" 'length>0 and all(.[]; type=="array" and all(.[];
      (.id|type)=="number" and (.user.login|type)=="string" and (.updated_at|type)=="string"
      and ($fleet==0 or ((.id | .>0 and .==floor) and (.user.login|length)>0 and (.updated_at|length)>0))))' \
    "$tmp/comments.json" >/dev/null 2>"$tmp/err" || die "comments on #$issue unparseable: $(tail -1 "$tmp/err")"
  jq -rs --arg a "$authors" --argjson fleet "$fleet" '
      def login: if $fleet==1 then ascii_downcase else . end;
      ($a | split(",") | map(gsub("^ +| +$"; "") | login)) as $who
      | add // [] | .[] | select((.user.login | login) as $l | $who | index($l))
      | "directive \(.id):\(.updated_at)"' \
    "$tmp/comments.json" 2>"$tmp/err" || die "comments on #$issue unparseable: $(tail -1 "$tmp/err")"
done >"$tmp/directives" || die 'cannot stage directive rows'

read_inbox || exit 1

fleet_tickets() {
  ailang mission ticket open --json >"$tmp/tickets.json" 2>"$tmp/err" \
    || die "ticket read failed: $(tail -1 "$tmp/err")"
  jq -rs '
    def nonempty: type=="string" and length>0;
    if length==1 and (.[0]|type)=="array" then .[0] else error("expected one ticket array") end
    | if all(.[]; type=="object" and (.signature|nonempty)
        and (.slots_lost|type=="number" and .>=1 and .==floor) and (.last_seen|nonempty))
        and (map(.signature)|unique|length)==length
      then .[] | "ticket \([.signature,.slots_lost,.last_seen] | tojson)"
      else error("invalid or duplicate ticket fields") end' \
    "$tmp/tickets.json" >"$tmp/tickets" 2>"$tmp/err" || die "ticket JSON unparseable: $(tail -1 "$tmp/err")"
}

# D-FLEET-54 = A: dev's required checks are a fleet input only while a fleet PR is open.
# "Other than the fire's own record PR" holds by timing: the pre-check runs before the fire
# and --snapshot before its controller, so neither can see a record PR this fire opens, and
# --record reads no PRs. An EARLIER fire's record PR left open counts. A failed, empty or
# truncated list dies (fail OPEN): it must never yield the constant row.
fleet_open_prs() {
  local LIMIT=1000
  gh pr list --repo "$repo" --state open --json number,headRefName --limit "$LIMIT" \
    >"$tmp/prs.json" 2>"$tmp/err" || die "open PR read failed: $(tail -1 "$tmp/err")"
  n_fleet_prs=$(jq -ers --argjson limit "$LIMIT" '
    if length==1 and (.[0]|type)=="array" then .[0] else error("expected one PR array") end
    | if length>=$limit then error("PR list hit --limit \($limit) (truncates silently)")
      elif all(.[]; type=="object" and (.number|type=="number" and .>0 and .==floor)
          and (.headRefName|type=="string" and length>0)) and (map(.number)|unique|length)==length
      then map(select(.headRefName|startswith("fleet/")))|length
      else error("invalid PR fields") end' "$tmp/prs.json" 2>"$tmp/err") \
    || die "open PR list unparseable: $(tail -1 "$tmp/err")"
}

fleet_required() {
  local sha
  gh api "repos/$repo/branches/dev/protection/required_status_checks" >"$tmp/protection.json" 2>"$tmp/err" \
    || die "required status checks read failed: $(tail -1 "$tmp/err")"
  jq -ecs '
    if length==1 and (.[0]|type)=="object" then .[0].contexts else error("expected one protection object") end
    | if type=="array" and length>0 and all(.[]; type=="string" and test("[^[:space:]]"))
        and (unique|length)==length
      then map({context:., verdict:null}) else error("invalid required contexts") end' \
    "$tmp/protection.json" >"$tmp/verdicts.json" 2>"$tmp/err" \
    || die "required status checks unparseable: $(tail -1 "$tmp/err")"

  git -C "$work" rev-list --first-parent --max-count=8 "$tip" >"$tmp/history" 2>"$tmp/err" \
    || die "dev history read failed: $(tail -1 "$tmp/err")"
  LC_ALL=C awk -v tip="$tip" '
    (NR==1 && ("sha:" $0)!=("sha:" tip)) || length($0)!=length(tip) || /[^0-9a-f]/ || seen[$0]++ { exit 1 }
    END { if (NR<1 || NR>8) exit 1 }
  ' "$tmp/history" || die 'dev history malformed'

  # Resolve each context independently. A completed sibling cannot settle a
  # context while any matching run on the same tip is still pending.
  while IFS= read -r sha; do
    if jq -e 'all(.[]; .verdict!=null)' "$tmp/verdicts.json" >/dev/null; then break; fi
    gh api --paginate "repos/$repo/commits/$sha/check-runs?filter=latest&per_page=100" \
      >"$tmp/checks.json" 2>"$tmp/err" || die "check-runs read failed for $sha: $(tail -1 "$tmp/err")"
    jq -ecs --slurpfile verdicts "$tmp/verdicts.json" '
      def green: .=="success" or .=="neutral" or .=="skipped";
      def valid_conclusion: green or
        IN("action_required", "cancelled", "failure", "stale", "startup_failure", "timed_out");
      def valid_run:
        type=="object" and (.id|type=="number" and .>0 and .==floor)
        and (.name|type=="string" and length>0) and has("conclusion")
        and (if .status=="completed" then (.conclusion|valid_conclusion)
          else (.status|IN("in_progress", "pending", "queued", "requested", "waiting")) and .conclusion==null end);
      if length>0 and all(.[]; type=="object" and (.total_count|type)=="number"
          and (.check_runs|type)=="array" and all(.check_runs[]; valid_run))
        then . else error("invalid check-run pages") end
      | (map(.check_runs) | add) as $runs
      | ($runs|length) as $count
      | if any(.[]; .total_count!=$count) or ($runs|map(.id)|unique|length)!=$count
        then error("incomplete or duplicate check runs") else $runs end
      | group_by(.name) | INDEX(.[0].name) as $by_name
      | $verdicts[0] | map(
          if .verdict!=null then . else
            ($by_name[.context] // []) as $matches
            | if ($matches|length)>0 and all($matches[]; .status=="completed")
              then .verdict = (if all($matches[]; .conclusion|green) then "green" else "red" end)
              else . end
          end)' "$tmp/checks.json" >"$tmp/verdicts.next" 2>"$tmp/err" \
      || die "check-runs unparseable for $sha: $(tail -1 "$tmp/err")"
    mv "$tmp/verdicts.next" "$tmp/verdicts.json" || die 'cannot stage required verdicts'
  done <"$tmp/history"
  jq -r '
    if all(.[]; .verdict!=null) then .[] | "required \([.context,.verdict] | tojson)"
    else error("unresolved: " + (map(select(.verdict==null).context) | join(", "))) end' \
    "$tmp/verdicts.json" >"$tmp/required" 2>"$tmp/err" \
    || die "required contexts unresolved after dev lookback: $(tail -1 "$tmp/err")"
}

if [ "$fleet" -eq 1 ]; then
  fleet_tickets
  fleet_open_prs
  if [ "$n_fleet_prs" -gt 0 ]; then
    fleet_required
  else
    printf '%s\n' 'required-gated no-open-fleet-pr' >"$tmp/required" || die 'cannot stage gated required row'
  fi
  : >"$tmp/red"
  : >"$tmp/nightly"
else
  : >"$tmp/tickets"
  : >"$tmp/required"

  # Check the TIP, even when it is a record-only commit. Only red conclusions wake;
  # pending -> success does not. Paginated API objects can be consecutive JSON values.
  gh api "repos/$repo/commits/$tip/check-runs" --paginate \
    >"$tmp/checks.json" 2>"$tmp/err" || die "gh check-runs failed: $(tail -1 "$tmp/err")"
  jq -rs 'if length>0 and all(.[]; type=="object" and (.total_count|type)=="number"
        and (.check_runs|type)=="array" and all(.check_runs[];
          (.name|type)=="string" and has("conclusion") and (.conclusion==null or (.conclusion|type)=="string")))
      then .[] | .check_runs[]
        | select(.conclusion as $c | ["failure", "timed_out", "cancelled", "action_required", "startup_failure"] | index($c))
        | "red \(.name):\(.conclusion)"
      else error("not check-runs objects") end' \
    "$tmp/checks.json" >"$tmp/red" 2>"$tmp/err" || die "check-runs unparseable: $(tail -1 "$tmp/err")"

  # The rig can post red on an older SHA. Hash the open incident and the latest
  # report per kind by target set, with report identity for missing or invalid lists.
  gh api --paginate "repos/$repo/issues?state=open&labels=nightly-rig&per_page=100" \
    >"$tmp/nightly-issues.json" 2>"$tmp/err" || die "nightly-rig issues read failed: $(tail -1 "$tmp/err")"
  jq -rs '
    def whole: type=="number" and . == floor;
    if length==0 or any(.[]; type!="array") then error("expected issue pages") else add end
    | if any(.[]; type!="object") then error("expected issue objects") else .[] end
    | select(has("pull_request") | not)
    | if (.number | whole and .>0) and (.comments | whole and .>=0)
        and has("body") and (.body==null or (.body|type)=="string")
      then "\(.number)\t\(.comments)\t\((.body // "") | tojson)"
      else error("invalid nightly issue fields") end' \
    "$tmp/nightly-issues.json" >"$tmp/nightly-issues" 2>"$tmp/err" \
    || die "nightly-rig issues unparseable: $(tail -1 "$tmp/err")"

  while IFS=$'\t' read -r issue comment_count opening_report; do
    printf '%s\n' "$opening_report" >"$tmp/nightly-opening.json" || die 'cannot stage nightly-rig issue body'
    gh api --paginate "repos/$repo/issues/$issue/comments?per_page=100" \
      >"$tmp/nightly-comments.json" 2>"$tmp/err" || die "nightly-rig #$issue comments read failed: $(tail -1 "$tmp/err")"
    jq -rs --arg issue "$issue" --argjson expected "$comment_count" \
      --slurpfile opening "$tmp/nightly-opening.json" '
      def report_kind:
        .body | split("\n")[0] | sub(" at [0-9A-Fa-f]+\\.$"; "");
      def target_list:
        [.body | split("\n")[] | capture("^Failing targets \\((?<count>[0-9]+)\\): (?<names>.+)$")]
        | if length == 1 then
            .[0] | (.names | split(" ") | map(select(length > 0))) as $targets
            | if ($targets | length) == (.count | tonumber) then $targets else null end
          else null end;
      if length==0 or any(.[]; type!="array") then error("expected comment pages") else add end
      | if any(.[]; type!="object" or (.id|type)!="number" or (.id|.<=0 or .!=floor) or (.body|type)!="string")
        then error("invalid nightly comment fields") else . end
      | if length!=$expected or (map(.id)|unique|length)!=$expected
        then error("incomplete or changed comment list") else . end
      | map(select(.body | startswith("The nightly ")))
      | . + [$opening[0] | select(startswith("The nightly ")) | {id: 0, body: .}]
      | if length>0 then
          "nightly issue:\($issue)",
          (group_by(report_kind)[] | max_by(.id)
            | report_kind as $kind
            | target_list as $targets
            | if $targets != null then
                "nightly targets:\($issue):\([$kind, ($targets | unique)] | tojson)"
              elif .id == 0 then "nightly body:\($issue)"
              else "nightly comment:\($issue):\(.id)" end)
        else error("no report starts with The nightly ") end' \
      "$tmp/nightly-comments.json" 2>"$tmp/err" \
      || die "nightly-rig #$issue comments invalid: $(tail -1 "$tmp/err")"
  done <"$tmp/nightly-issues" >"$tmp/nightly" || die 'cannot stage nightly-rig rows'
fi

n_ledger=$(grep -c . "$tmp/ledger"); n_open=$(grep -c ':OPEN$' "$tmp/ledger")
n_dir=$(grep -c . "$tmp/directives")
LC_ALL=C sort "$tmp/head" "$tmp/ledger" "$tmp/directives" "$tmp/inbox" "$tmp/red" "$tmp/nightly" "$tmp/tickets" "$tmp/required" >"$tmp/rows" || die 'sort failed'
hash=$(hash_rows "$tmp/rows") || die 'hash failed'
if [ "$fleet" -eq 1 ]; then
  n_tickets=$(grep -c . "$tmp/tickets")
  if [ "$n_fleet_prs" -gt 0 ]; then
    required="required=$(grep -c . "$tmp/required") red=$(grep -c ',"red"\]$' "$tmp/required")"
  else
    required='required=gated'
  fi
  line="$hash tickets=$n_tickets ledger=$n_ledger open=$n_open directives=$n_dir inbox=$n_in $required"
else
  n_red=$(grep -c . "$tmp/red")
  line="$hash head=${head_sha:0:7} ledger=$n_ledger open=$n_open directives=$n_dir inbox=$n_in red=$n_red"
fi
if [ "$mode" = snapshot ]; then
  # at= stays LAST: the driver's expiry parse anchors on it.
  mkdir -p "$state_dir" || die "cannot create $state_dir"
  if ! { { printf '%s fire=%s at=%s\n' "$line" "$fire" "$(date +%s)" && cat "$tmp/rows"; } >"$pend_file.tmp.$$" \
    && mv "$pend_file.tmp.$$" "$pend_file"; }; then die "cannot write $pend_file"; fi
fi
printf '%s\n' "$line"
