#!/bin/bash
set -euo pipefail

repo_root=$(CDPATH='' cd -- "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)
# shellcheck source=tools/launchd/lib/test-tmp.sh
. "$repo_root/tools/launchd/lib/test-tmp.sh"
T=$(mc_test_mktemp_d mission-weekly-opener) || exit 1
trap 'rm -rf -- "$T"' EXIT

if ! awk '
  /^[[:space:]]*# --- WEEKLY OPENER START ---[[:space:]]*$/ {
    if (stage != 0) exit 1
    stage = 1
    next
  }
  /^[[:space:]]*# --- WEEKLY OPENER END ---[[:space:]]*$/ {
    if (stage != 1) exit 1
    stage = 2
    next
  }
  stage == 1 {
    print
    if ($0 ~ /[^[:space:]]/) nonblank = 1
  }
  END { if (stage != 2 || !nonblank) exit 1 }
' "$repo_root/.claude/skills/mission-control/resources/gate-5-retro.md" > "$T/opener.sh" ||
  [ ! -s "$T/opener.sh" ]; then
  printf '%s\n' 'FAIL: weekly opener markers missing, out of order, duplicated, or block empty' >&2
  exit 1
fi

passed=0

fail() {
  printf 'FAIL %s: %s\n' "$arm" "$1" >&2
  exit 1
}

pass() {
  printf 'PASS %s\n' "$arm"
  passed=$((passed + 1))
}

fixture() {
  local path=$1 mode=$2 copy=$3
  [ "$mode" != - ] || return 0
  mkdir -p "$(dirname "$path")" || fail "create $copy fixture directory"
  {
    printf 'mode = "%s"\nmarker = "REPORT-FROM-%s"\n' "$mode" "$copy" &&
      cat <<'PYTHON'
import os
import sys

if mode == "old" and sys.argv[1:] == ["--help"]:
    print("usage: mission-weekly-report.py --mission NAME")
    sys.exit(0)
if len(sys.argv) != 3 or sys.argv[1] != "--mission":
    sys.exit(3)

mission = sys.argv[2]
scratch = os.environ["TMPDIR"]
if mode == "good":
    try:
        with open(os.path.join(scratch, marker), "x"):
            pass
    except FileExistsError:
        print("DUPLICATE-GENERATION")
    else:
        print(marker)
elif mode == "old":
    if mission not in ("v1", "world", "motoko"):
        sys.exit(1)
    print(marker)
elif mode == "bad-bytes":
    print("BAD")
    sys.exit(1)
elif mode == "witness":
    wk = os.path.join(scratch, "wk-" + mission + ".md")
    witness = os.path.join(scratch, "witness")
    try:
        if os.path.samefile(wk, witness):
            sys.exit(2)
        os.unlink(witness)
        os.link(wk, witness)
    except OSError:
        sys.exit(3)
    sys.exit(1)
elif mode != "empty":
    sys.exit(3)
PYTHON
  } > "$path" || fail "write $copy fixture"
}

run_arm() {
  arm=$1
  local block=$2 mission=$3 gh_status=$4 rc=0
  shift 4
  dir="$T/$arm"
  wk="$dir/t/wk-$mission.md"
  pin_reporter="$dir/pin/tools/mission-weekly-report.py"
  local_reporter=tools/mission-weekly-report.py
  ailang_reporter="$dir/home/dev/sunholo-data/ailang/tools/mission-weekly-report.py"
  motoko_reporter="$dir/home/dev/sunholo-data/ailang-motoko/tools/mission-weekly-report.py"

  mkdir -p "$dir"/{home,pin,repo,t,bin} || fail 'create scratch directories'
  fixture "$pin_reporter" "$1" PIN
  fixture "$dir/repo/$local_reporter" "$2" LOCAL
  fixture "$ailang_reporter" "$3" AILANG
  fixture "$motoko_reporter" "$4" MOTOKO
  if [ "$arm" = f ]; then
    printf 'STALE\n' > "$wk" || fail 'preseed stale report'
    ln "$wk" "$dir/t/witness" || fail 'hard-link stale report'
  fi

  {
    cat <<'BASH' && printf 'exit %s\n' "$gh_status"
#!/bin/bash
set -eu
printf '%s\n' "$@" >> "$TMPDIR/gh.argv"
[[ $# -eq 7 && $6 == --body-file && $7 == "$TMPDIR/wk-$MISSION_NAME.md" ]] || exit 2
cp "$7" "$TMPDIR/gh.body"
BASH
  } > "$dir/bin/gh" || fail 'write gh stub'
  chmod +x "$dir/bin/gh" || fail 'make gh stub executable'

  local env_args=(HOME="$dir/home" TMPDIR="$dir/t" PATH="$dir/bin:$PATH" MISSION_NAME="$mission")
  expected_repo=sunholo-data/ailang
  if [ "$arm" != d ]; then
    env_args+=(MISSION_DRIVER_ROOT="$dir/pin")
  fi
  if [ "$arm" = a ]; then
    expected_repo=fixture/weekly
    env_args+=(MISSION_REPO="$expected_repo")
  fi

  (
    cd -- "$dir/repo" || exit 1
    /usr/bin/env -i "${env_args[@]}" /bin/bash -e -u -o pipefail "$block"
  ) > "$dir/stdout" 2> "$dir/stderr" || rc=$?
  [ "$rc" -eq 0 ] || fail "opener returned $rc (expected 0)"
}

expect_post() {
  printf '%s\n' issue comment '<new>' --repo "$expected_repo" --body-file "$wk" > "$dir/expected.argv" ||
    fail 'write expected gh arguments'
  cmp -s "$dir/expected.argv" "$dir/t/gh.argv" || fail 'gh arguments differ from the expected single post'
  printf '%s\n' "$1" > "$dir/expected.body" || fail 'write expected gh body'
  cmp -s "$dir/expected.body" "$dir/t/gh.body"
}

expect_exhaustion() {
  [ ! -e "$dir/t/gh.argv" ] || fail 'gh was called after exhausting the candidates'
  printf 'NO capable weekly report for stapledon — tried: [%s rc=1, bytes=0] [%s rc=%s, bytes=0] [%s rc=1, bytes=%s] [%s rc=1, bytes=0] — skipping (non-fatal)\n' \
    "$pin_reporter" "$local_reporter" "$1" "$ailang_reporter" "$2" "$motoko_reporter" > "$dir/expected.stdout" ||
    fail 'write expected exhaustion diagnostic'
  cmp -s "$dir/expected.stdout" "$dir/stdout" || fail 'exhaustion diagnostic differs from the expected line'
}

run_arm a "$T/opener.sh" stapledon 0 good - good old
expect_post REPORT-FROM-PIN || fail 'expected body from pinned reporter'
pass

run_arm b "$T/opener.sh" stapledon 0 old good good old
expect_post REPORT-FROM-LOCAL || fail 'expected body from repo-local reporter'
pass

run_arm c "$T/opener.sh" stapledon 0 empty - good good
expect_post REPORT-FROM-AILANG || fail 'expected body from AILANG checkout'
pass

run_arm d "$T/opener.sh" v1 0 - - - old
expect_post REPORT-FROM-MOTOKO || fail 'expected body from motoko checkout'
pass

run_arm e "$T/opener.sh" stapledon 0 old empty bad-bytes old
expect_exhaustion 0 4
pass

run_arm f "$T/opener.sh" stapledon 0 witness witness witness witness
expect_exhaustion 1 0
pass

run_arm g "$T/opener.sh" stapledon 1 good - - -
expect_post REPORT-FROM-PIN || fail 'expected pinned body at gh despite posting failure'
grep -Fxq 'weekly report generated but did not post (non-fatal) — rotation continues' "$dir/stdout" ||
  fail 'missing non-fatal posting diagnostic'
pass

arm=h
sed 's|^\([[:space:]]*\)if \[ "\$rc" -eq 0 \] \&\& \[ -s "\$WK" \]; then$|\1if python3 "$c" --help 2>\&1 \| grep -q -- "--mission"; then|' \
  "$T/opener.sh" > "$T/mutant.sh" || fail 'write mutant'
mutation_rc=0
cmp -s "$T/opener.sh" "$T/mutant.sh" || mutation_rc=$?
[ "$mutation_rc" -eq 1 ] || fail "mutant comparison returned $mutation_rc (expected 1)"
/bin/bash -n "$T/mutant.sh" || fail 'mutant syntax check'
run_arm h "$T/mutant.sh" stapledon 0 old good good old
body_rc=0
expect_post REPORT-FROM-LOCAL || body_rc=$?
[ "$body_rc" -eq 1 ] || fail "mutant body comparison returned $body_rc (expected 1)"
[ -f "$dir/t/gh.body" ] && [ ! -s "$dir/t/gh.body" ] || fail 'mutant did not post an empty body'
printf '%s\n' 'MUTANT RED b: expected REPORT-FROM-LOCAL, got empty body'
pass

printf '%s passed, 0 failed\n' "$passed"
