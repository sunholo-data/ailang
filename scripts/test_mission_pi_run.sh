#!/usr/bin/env bash
# test_mission_pi_run.sh — prove each verdict of scripts/mission_pi_run.sh actually fires.
#
# Every case stubs `pi` on PATH so no model is called and no dollars are spent. The
# suite deliberately includes a case for EACH exit code: a guard that has never fired
# on a positive is not evidence the guard works, which is the exact trap the pi lane's
# previous `stopReason` assertion fell into (it passed on 0 of 4 real failures).

set -u
HERE=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P) || exit 1
# shellcheck source=tools/launchd/lib/test-tmp.sh
. "$HERE/../tools/launchd/lib/test-tmp.sh" || exit 1
SUT="$HERE/mission_pi_run.sh"
TMP=$(mc_test_mktemp_d mission-pi-run) || exit 1
trap 'rm -rf "$TMP"' EXIT
# Role scope must only inspect a fresh synthetic HOME, including startup controls.
export HOME="$TMP/home" ZDOTDIR="$TMP/home/zdot" CODEX_HOME="$TMP/home/.codex"
unset BASH_ENV ENV AILANG_SECRETS_LANE
mkdir -p "$HOME/.config/ailang" "$ZDOTDIR" "$CODEX_HOME"
: > "$HOME/.config/ailang/secrets.env"

mkdir -p "$TMP/node_modules/@anthropic-ai/sandbox-runtime"
echo '{}' > "$TMP/node_modules/@anthropic-ai/sandbox-runtime/package.json"
MISSION_PI_SANDBOX_NODE_MODULES="$TMP/node_modules"
MISSION_PI_SANDBOX_STAGE_PARENT="$TMP"
MISSION_PI_CLAUDE_TMP_DIR="$TMP/claude"
export MISSION_PI_SANDBOX_NODE_MODULES MISSION_PI_SANDBOX_STAGE_PARENT MISSION_PI_CLAUDE_TMP_DIR

MISSION_PI_POLL_SECONDS=1; export MISSION_PI_POLL_SECONDS
field() { jq -r ".$2" "$1"; } # field <verdict-file> <key>

PASS=0; FAIL=0
check() { # check <name> <expected-rc> <actual-rc> <expected-verdict> <verdict-file>
  got_v=$(sed -n 's/.*"verdict": "\([^"]*\)".*/\1/p' "$5" 2>/dev/null)
  if [ "$2" = "$3" ] && [ "$4" = "$got_v" ]; then
    echo "  PASS: $1 (rc=$3 verdict=$got_v)"; PASS=$((PASS+1))
  else
    echo "  FAIL: $1 — expected rc=$2/$4, got rc=$3/${got_v:-<none>}"; FAIL=$((FAIL+1))
  fi
}

mkstub() { # mkstub <script-body> -> writes a `pi` stub and prepends it to PATH
  mkdir -p "$TMP/bin"
  { echo '#!/usr/bin/env bash'; echo 'cat >/dev/null'; echo ': > "$PI_SANDBOX_READY_FILE"'; echo "$1"; } > "$TMP/bin/pi"
  chmod +x "$TMP/bin/pi"
  PATH="$TMP/bin:$PATH"; export PATH
}

mkrepo() { # mkrepo <dir> <dirty|clean|dirty-untracked>
  rm -rf "$1"; mkdir -p "$1"; git -C "$1" init -q
  echo base > "$1/f.txt"; git -C "$1" add -A
  git -C "$1" -c user.email=t@t -c user.name=t commit -qm base
  [ "$2" = "dirty" ] && echo changed > "$1/f.txt"
  [ "$2" = "dirty-untracked" ] && echo u0 > "$1/u.txt"
  [ "$2" = "dirty-symlink" ] && { ln -s /nonexistent/x "$1/aaa"; echo u0 > "$1/zz.txt"; }
  [ "$2" = "dirty-nested" ] && { mkdir "$1/aaa"; git -C "$1/aaa" init -q; echo u0 > "$1/zz.txt"; }
  return 0
}

echo "TEST 1: happy path -> ok (rc 0)"
mkstub 'echo work > work.txt; printf "%s\n" "{\"type\":\"tool_execution_end\"}" "{\"type\":\"agent_end\"}"'
mkrepo "$TMP/wt1" dirty; echo "do the thing" > "$TMP/d1.txt"
"$SUT" --model m --directive "$TMP/d1.txt" --workdir "$TMP/wt1" --out "$TMP/o1.ndjson" \
       --max-seconds 30 --stall-seconds 10 >/dev/null 2>&1
check "happy path" 0 $? ok "$TMP/o1.ndjson.verdict.json"

echo "TEST 2: pi succeeds but changes nothing -> empty_worktree (rc 10)"
mkstub 'printf "%s\n" "{\"type\":\"tool_execution_end\"}" "{\"type\":\"agent_end\"}"'
mkrepo "$TMP/wt2" clean; echo d > "$TMP/d2.txt"
"$SUT" --model m --directive "$TMP/d2.txt" --workdir "$TMP/wt2" --out "$TMP/o2.ndjson" \
       --max-seconds 30 --stall-seconds 10 >/dev/null 2>&1
check "empty worktree" 10 $? empty_worktree "$TMP/o2.ndjson.verdict.json"

echo "TEST 3: reasoning-only stream -> reasoning_stall (rc 11)"
# The measured failure: message_update flows continuously, nothing else ever does.
mkstub 'while :; do printf "{\"type\":\"message_update\",\"n\":%s}\n" "$RANDOM"; sleep 0.05; done'
mkrepo "$TMP/wt3" clean; echo d > "$TMP/d3.txt"
"$SUT" --model m --directive "$TMP/d3.txt" --workdir "$TMP/wt3" --out "$TMP/o3.ndjson" \
       --max-seconds 60 --stall-seconds 6 --verdict "$TMP/v3.json" >/dev/null 2>&1
check "reasoning stall" 11 $? reasoning_stall "$TMP/v3.json"
SNAP_LINES=$(wc -l < "$TMP/o3.ndjson.snapshot.ndjson" 2>/dev/null | tr -d ' ')
BANK_BYTES=$(wc -c < "$TMP/o3.ndjson" 2>/dev/null | tr -d ' ')
SNAP_EVERY="${MISSION_PI_SNAP_EVERY:-50}"
if [ "${SNAP_LINES:-0}" -ge 1 ] && [ "${SNAP_LINES:-0}" -le "$SNAP_EVERY" ] && [ "${BANK_BYTES:-1}" -eq 0 ]; then
  echo "  PASS: message_update filtered (banked=${BANK_BYTES}B) and snapshot bounded (${SNAP_LINES} line)"; PASS=$((PASS+1))
else
  echo "  FAIL: filter leaked — banked=${BANK_BYTES}B snapshot=${SNAP_LINES} lines"; FAIL=$((FAIL+1))
fi

echo "TEST 4: silent stream -> stream_dead (rc 12)"
mkstub 'sleep 300'
mkrepo "$TMP/wt4" clean; echo d > "$TMP/d4.txt"
"$SUT" --model m --directive "$TMP/d4.txt" --workdir "$TMP/wt4" --out "$TMP/o4.ndjson" \
       --max-seconds 60 --stall-seconds 6 >/dev/null 2>&1
check "stream dead" 12 $? stream_dead "$TMP/o4.ndjson.verdict.json"

echo "TEST 4b: silent while a tool call is OPEN -> tool_hang (rc 18), not stream_dead"
# Regression pin, 2026-09-29: three executor runs sat in a hung `ailang messages list`
# and were banked as the model's stream_dead.
mkstub 'printf "{\"type\":\"tool_execution_start\",\"toolName\":\"bash\",\"args\":{\"command\":\"ailang messages list --unread\"}}\n"; sleep 300'
mkrepo "$TMP/wt4b" clean; echo d > "$TMP/d4b.txt"
"$SUT" --model m --directive "$TMP/d4b.txt" --workdir "$TMP/wt4b" --out "$TMP/o4b.ndjson" \
       --max-seconds 60 --stall-seconds 6 >/dev/null 2>&1
check "tool hang" 18 $? tool_hang "$TMP/o4b.ndjson.verdict.json"
if jq -e '.hung_tool | test("ailang messages list")' "$TMP/o4b.ndjson.verdict.json" >/dev/null 2>&1; then
  echo "  PASS: verdict names the hung command"; PASS=$((PASS+1))
else
  echo "  FAIL: hung_tool missing from verdict"; FAIL=$((FAIL+1))
fi

echo "TEST 5: progress keeps the clock alive past the stall bound (no false positive)"
# The guard must NOT fire on a slow-but-working run, or it just re-creates the old
# 300 MB ceiling in a new costume.
mkstub 'echo work > work.txt; for i in 1 2 3 4 5 6 7 8; do printf "{\"type\":\"tool_execution_end\",\"i\":%s}\n" "$i"; sleep 2; done; printf "{\"type\":\"agent_end\"}\n"'
mkrepo "$TMP/wt5" dirty; echo d > "$TMP/d5.txt"
"$SUT" --model m --directive "$TMP/d5.txt" --workdir "$TMP/wt5" --out "$TMP/o5.ndjson" \
       --max-seconds 90 --stall-seconds 6 >/dev/null 2>&1
check "slow-but-working run survives" 0 $? ok "$TMP/o5.ndjson.verdict.json"

echo "TEST 5b: pi children run as an unattended mission stage"
# The session-protocol gate waives the inbox call only when AILANG_MISSION_STAGE is set;
# without it every sandboxed role blocks on an unreachable message store (2026-09-29).
mkstub 'printf "%s" "${AILANG_MISSION_STAGE:-unset}" > stage_marker.txt; printf "{\"type\":\"agent_end\"}\n"'
mkrepo "$TMP/wt5b" clean; echo d > "$TMP/d5b.txt"
"$SUT" --model m --directive "$TMP/d5b.txt" --workdir "$TMP/wt5b" --out "$TMP/o5b.ndjson" \
       --max-seconds 30 --stall-seconds 10 >/dev/null 2>&1
if [ "$(cat "$TMP/wt5b/stage_marker.txt" 2>/dev/null)" = "1" ]; then
  echo "  PASS: pi child sees AILANG_MISSION_STAGE=1"; PASS=$((PASS+1))
else
  echo "  FAIL: pi child AILANG_MISSION_STAGE=$(cat "$TMP/wt5b/stage_marker.txt" 2>/dev/null || echo '<no marker>')"; FAIL=$((FAIL+1))
fi

echo "TEST 6: pi runs INSIDE --workdir, not the caller's cwd"
# Regression pin. Caught live 2026-08-26: a real run reported 4 tool executions and 0
# changed files because pi edited the caller's cwd while the git assertion read
# --workdir. A guard asserting on a directory the model never touched is worse than no
# guard — it reports empty_worktree for good work, and would report ok for none.
mkstub 'pwd > cwd_marker.txt; printf "{\"type\":\"agent_end\"}\n"'
mkrepo "$TMP/wt7" clean; echo d > "$TMP/d7.txt"
( cd "$TMP" && "$SUT" --model m --directive "$TMP/d7.txt" --workdir "$TMP/wt7" \
       --out "$TMP/o7.ndjson" --max-seconds 30 --stall-seconds 10 ) >/dev/null 2>&1
if [ -f "$TMP/wt7/cwd_marker.txt" ]; then
  echo "  PASS: pi ran in the worktree ($(cat "$TMP/wt7/cwd_marker.txt"))"; PASS=$((PASS+1))
else
  echo "  FAIL: pi ran outside --workdir; marker not in worktree"; FAIL=$((FAIL+1))
fi
# ...and the run it just did must therefore register as real work.
check "worktree write is seen by the verdict" 0 0 ok "$TMP/o7.ndjson.verdict.json"

echo "TEST 7: bad arguments -> launch_failed (rc 14)"
"$SUT" --model m --directive /nonexistent/nope --workdir "$TMP" --out "$TMP/o6.ndjson" >/dev/null 2>&1
[ $? -eq 14 ] && { echo "  PASS: missing directive rejected"; PASS=$((PASS+1)); } \
              || { echo "  FAIL: missing directive not rejected"; FAIL=$((FAIL+1)); }

# Pre-dirty worktree arms (ticket pi-runner:verdict-blind-to-commits-and-predirty). A tree that is
# already dirty at launch must not read ok unless pi changed it; TEST 1 and TEST 5 used to pass only
# because of that hole.
run_pd() { # run_pd <n> <repo-mode> <stub-body> -> runs the SUT, sets PDRC and PDV
  mkstub "$3"
  mkrepo "$TMP/pd$1" "$2"; echo d > "$TMP/dpd$1.txt"
  "$SUT" --model m --directive "$TMP/dpd$1.txt" --workdir "$TMP/pd$1" --out "$TMP/opd$1.ndjson" \
         --max-seconds 30 --stall-seconds 10 >/dev/null 2>&1
  PDRC=$?; PDV="$TMP/opd$1.ndjson.verdict.json"
}
expect_field() { # expect_field <name> <verdict-file> <key> <want>
  got=$(field "$2" "$3")
  if [ "$got" = "$4" ]; then echo "  PASS: $1 ($3=$got)"; PASS=$((PASS+1))
  else echo "  FAIL: $1 — $3 expected $4, got $got"; FAIL=$((FAIL+1)); fi
}

echo "TEST 8.1: pre-dirty + no-op pi -> empty_worktree (rc 10)"
run_pd 1 dirty ':'
check "pre-dirty no-op" 10 $PDRC empty_worktree "$PDV"
expect_field "pre-dirty no-op predirty_files" "$PDV" predirty_files 1
expect_field "pre-dirty no-op changed_since_start" "$PDV" worktree_changed_since_start false
V1="$PDV"

echo "TEST 8.2: pre-dirty + new untracked file -> ok"
run_pd 2 dirty 'echo n > new.txt'
check "pre-dirty new file" 0 $PDRC ok "$PDV"
expect_field "pre-dirty new file changed_since_start" "$PDV" worktree_changed_since_start true

echo "TEST 8.3: pre-dirty + further edit to the already-dirty file -> ok"
run_pd 3 dirty 'echo changed2 > f.txt'
check "pre-dirty further edit" 0 $PDRC ok "$PDV"
expect_field "J: arm 1 predirty_files" "$V1" predirty_files 1
expect_field "J: arm 3 predirty_files" "$PDV" predirty_files 1
expect_field "J: arm 3 changed_since_start" "$PDV" worktree_changed_since_start true

echo "TEST 8.4: clean + no-op pi (control) -> empty_worktree"
run_pd 4 clean ':'
check "clean no-op" 10 $PDRC empty_worktree "$PDV"
expect_field "clean no-op predirty_files" "$PDV" predirty_files 0

echo "TEST 8.5: clean + committing pi (control) -> ok via commits"
run_pd 5 clean 'echo c > f.txt; git add f.txt; git -c user.email=t@t -c user.name=t commit -qm c'
check "clean commit" 0 $PDRC ok "$PDV"
expect_field "clean commit commits_since_start" "$PDV" commits_since_start 1
expect_field "clean commit changed_since_start" "$PDV" worktree_changed_since_start false

echo "TEST 8.6: pre-dirty untracked file edited in place -> ok"
run_pd 6 dirty-untracked 'echo u1 > u.txt'
check "untracked edit" 0 $PDRC ok "$PDV"

echo "TEST 8.7: pre-dirty + pi reverts the dirty edit -> ok (decision: the tree did change)"
run_pd 7 dirty 'git checkout -- f.txt'
check "revert of pre-dirty edit" 0 $PDRC ok "$PDV"
expect_field "revert worktree_changed_files" "$PDV" worktree_changed_files 0
expect_field "revert predirty_files" "$PDV" predirty_files 1

# The fingerprint must hash entries git cannot (dangling symlink, nested repo) without losing the
# files that sort after them. Killing mutation for 8.8: restore the batched
# `git ls-files -o -z | xargs -0 git hash-object --` line (aborts at `aaa`, zz.txt never hashed).
echo "TEST 8.8: unhashable untracked entry + in-place edit of a later untracked file -> ok"
run_pd 8 dirty-symlink 'echo u1 > zz.txt'
check "unhashable symlink + edit" 0 $PDRC ok "$PDV"
expect_field "unhashable symlink changed_since_start" "$PDV" worktree_changed_since_start true

echo "TEST 8.9: unhashable untracked entry + no-op pi (control) -> empty_worktree"
run_pd 9 dirty-symlink ':'
check "unhashable symlink no-op" 10 $PDRC empty_worktree "$PDV"
expect_field "unhashable symlink no-op changed_since_start" "$PDV" worktree_changed_since_start false

echo "TEST 8.10: nested repo entry + in-place edit of a later untracked file -> ok"
run_pd 10 dirty-nested 'echo u1 > zz.txt'
check "nested repo + edit" 0 $PDRC ok "$PDV"

echo "TEST 8.11: nested repo entry + no-op pi (control) -> empty_worktree"
run_pd 11 dirty-nested ':'
check "nested repo no-op" 10 $PDRC empty_worktree "$PDV"

# Untracked-file batching (ticket slow:pi-run-untracked-fingerprint:per-file-hash). A process per
# untracked file kept the wrapper hashing for 15+ minutes after pi settled over 97k evaluator files.
# Function-level arms: the fingerprint helpers are lifted out of the SUT and run against scratch
# trees, with a `git` shim on PATH that counts `hash-object` processes and, on request, makes the
# `--stdin-paths` batch fail or answer short. No arm reads a clock.
sed -E -n '/^(fp_[a-z_]+|worktree_fingerprint)\(\) \{/,/^\}/p' "$SUT" > "$TMP/fp.sh"
REAL_GIT=$(command -v git)
mkdir -p "$TMP/gshim"
cat > "$TMP/gshim/git" <<SHIM
#!/bin/bash
[ "\$1" = hash-object ] && echo x >> "\$FP_SHIM_COUNT"
if [ "\$1" = hash-object ] && [ "\$2" = --stdin-paths ]; then
  case "\${FP_SHIM_MODE:-}" in
    short)  "$REAL_GIT" "\$@" | sed '\$d'; exit 0 ;;                # rc 0, one answer missing
    lie)    "$REAL_GIT" "\$@" | sed '\$s/.*/0000/'; exit 1 ;;       # right count, rc 1
    revoke) chmod 000 "\$FP_SHIM_REVOKE"; exec "$REAL_GIT" "\$@" ;;  # unreadable after classify
  esac
fi
exec "$REAL_GIT" "\$@"
SHIM
chmod +x "$TMP/gshim/git"
fp() { # fp <dir> [shim-mode] -> fingerprint on stdout; hash-object count in $TMP/fp.count
  : > "$TMP/fp.count"
  # shellcheck disable=SC2016 # $1/$2 belong to the child bash
  PATH="$TMP/gshim:$PATH" FP_SHIM_COUNT="$TMP/fp.count" FP_SHIM_MODE="${2:-}" \
    "$BASH" -c '. "$1" && worktree_fingerprint "$2"' fp "$TMP/fp.sh" "$1"
}
fpcount() { wc -l < "$TMP/fp.count" | tr -d ' '; }
ok() { echo "  PASS: $1"; PASS=$((PASS+1)); }
bad() { echo "  FAIL: $1"; FAIL=$((FAIL+1)); }
moves() { # moves <name> <dir> <file> -> the fingerprint must change when <file> is rewritten
  _a=$(fp "$2"); printf 'edited %s\n' "$RANDOM$RANDOM" >> "$2/$3"; _b=$(fp "$2")
  if [ -n "$_a" ] && [ "$_a" != "$_b" ]; then ok "$1"; else bad "$1 (fingerprint did not move)"; fi
}
same_as_ref() { # same_as_ref <name> <dir> <shim-mode> -> the shimmed fingerprint equals the true one
  _r=$(fp "$2"); _s=$(fp "$2" "$3")
  if [ -n "$_r" ] && [ "$_r" = "$_s" ]; then ok "$1"; else bad "$1 (shim $3 changed the fingerprint)"; fi
}
manyfiles() { # manyfiles <dir> <n>
  _i=1; while [ "$_i" -le "$2" ]; do echo "u$_i" > "$1/f$_i.txt"; _i=$((_i+1)); done
}

echo "TEST 9.1: 200 untracked files are hashed by a bounded number of git processes"
mkrepo "$TMP/fp1" clean; manyfiles "$TMP/fp1" 200
fp "$TMP/fp1" >/dev/null; N=$(fpcount)
if [ "$N" -le 3 ]; then ok "200 files -> $N hash-object processes"; else bad "200 files -> $N hash-object processes (want <= 3)"; fi

echo "TEST 9.2: each entry the batch cannot take costs exactly one process, batchable ones none"
# Per-entry: dangling + live symlink, nested repo, newline / leading-quote / trailing-CR names,
# unreadable file. Batch + final digest = 2. Pins the classification, not just a bound.
mkrepo "$TMP/fp2" clean; manyfiles "$TMP/fp2" 50
ln -s /nonexistent/x "$TMP/fp2/dang"; ln -s f1.txt "$TMP/fp2/live"
mkdir "$TMP/fp2/nest"; git -C "$TMP/fp2/nest" init -q
echo n > "$TMP/fp2/$(printf 'nl\nname')"; echo q > "$TMP/fp2/\"q\""; echo c > "$TMP/fp2/cr$(printf '\r')"
WANT=8
if [ "$(id -u)" != 0 ]; then echo s > "$TMP/fp2/secret"; chmod 000 "$TMP/fp2/secret"; WANT=9; fi
fp "$TMP/fp2" >/dev/null; N=$(fpcount)
if [ "$N" = "$WANT" ]; then ok "mixed tree -> $N hash-object processes"; else bad "mixed tree -> $N hash-object processes (want $WANT)"; fi
chmod 644 "$TMP/fp2/secret" 2>/dev/null

echo "TEST 9.3: unhashable entries keep a stand-in that moves, and hide nothing after them"
mkrepo "$TMP/fp3" clean; ln -s /nonexistent/x "$TMP/fp3/aaa"
mkdir "$TMP/fp3/bbb"; git -C "$TMP/fp3/bbb" init -q; manyfiles "$TMP/fp3" 20; echo z > "$TMP/fp3/zz.txt"
moves "regular file sorting after unhashable entries" "$TMP/fp3" zz.txt
moves "regular file in the middle of the batch" "$TMP/fp3" f7.txt
A=$(fp "$TMP/fp3"); rm "$TMP/fp3/aaa"; ln -s /nonexistent/y "$TMP/fp3/aaa"; B=$(fp "$TMP/fp3")
if [ "$A" != "$B" ]; then ok "retargeted dangling symlink moves"; else bad "retargeted dangling symlink did not move"; fi
A=$(fp "$TMP/fp3"); echo n > "$TMP/fp3/bbb/n.txt"; git -C "$TMP/fp3/bbb" add n.txt
git -C "$TMP/fp3/bbb" -c user.email=t@t -c user.name=t commit -qm n; B=$(fp "$TMP/fp3")
if [ "$A" != "$B" ]; then ok "commit inside nested repo moves"; else bad "commit inside nested repo did not move"; fi

echo "TEST 9.4: names the batch would misread still have their bytes hashed"
# --stdin-paths splits on newline, C-unquotes a leading quote and drops a trailing CR; the decoy
# siblings are what such a misread would hash instead.
mkrepo "$TMP/fp4" clean; manyfiles "$TMP/fp4" 5
echo n > "$TMP/fp4/$(printf 'nl\nname')"; echo d > "$TMP/fp4/nl"; echo d > "$TMP/fp4/name"
echo q > "$TMP/fp4/\"q\""; echo d > "$TMP/fp4/q"
echo c > "$TMP/fp4/cr$(printf '\r')"; echo d > "$TMP/fp4/cr"
moves "newline in the name" "$TMP/fp4" "$(printf 'nl\nname')"
moves "leading double quote" "$TMP/fp4" '"q"'
moves "trailing carriage return" "$TMP/fp4" "cr$(printf '\r')"

echo "TEST 9.5: an unchanged tree fingerprints the same twice"
A=$(fp "$TMP/fp2"); B=$(fp "$TMP/fp2")
if [ -n "$A" ] && [ "$A" = "$B" ]; then ok "deterministic over a mixed tree"; else bad "two fingerprints of an unchanged tree differ"; fi

echo "TEST 9.6: a batch that answers short is redone entry by entry (same fingerprint)"
mkrepo "$TMP/fp6" clean; manyfiles "$TMP/fp6" 5; ln -s /nonexistent/x "$TMP/fp6/aaa"
same_as_ref "5-file batch, rc 0, one answer missing" "$TMP/fp6" short
mkrepo "$TMP/fp6b" clean; manyfiles "$TMP/fp6b" 1
same_as_ref "1-file batch, rc 0, no answer" "$TMP/fp6b" short

echo "TEST 9.7: a batch that exits non-zero is not trusted even at the right line count"
same_as_ref "5-file batch, rc 1" "$TMP/fp6" lie

echo "TEST 9.8: a file made unreadable between classification and hashing hides nothing"
if [ "$(id -u)" != 0 ]; then
  mkrepo "$TMP/fp8" clean; manyfiles "$TMP/fp8" 5; echo m > "$TMP/fp8/m.txt"; echo z > "$TMP/fp8/zz.txt"
  export FP_SHIM_REVOKE="$TMP/fp8/m.txt"
  A=$(fp "$TMP/fp8" revoke); RA=$?; chmod 644 "$TMP/fp8/m.txt"; echo z2 > "$TMP/fp8/zz.txt"
  B=$(fp "$TMP/fp8" revoke); RB=$?; chmod 644 "$TMP/fp8/m.txt"; unset FP_SHIM_REVOKE
  if [ "$RA$RB" = 00 ] && [ -n "$A" ] && [ "$A" != "$B" ]; then ok "edit after the revoked file still moves"
  else bad "revoked file hid a later edit (rc=$RA/$RB)"; fi
else
  echo "  SKIP: running as root, chmod 000 does not revoke read"
fi

echo "TEST 9.9: a --workdir below the top level still hashes in one batch"
mkrepo "$TMP/fp9" clean; mkdir "$TMP/fp9/sub"; manyfiles "$TMP/fp9/sub" 50
fp "$TMP/fp9/sub" >/dev/null; N=$(fpcount)
if [ "$N" -le 3 ]; then ok "subdirectory: $N hash-object processes"; else bad "subdirectory: $N hash-object processes (want <= 3)"; fi
moves "subdirectory edit moves" "$TMP/fp9/sub" f9.txt
same_as_ref "subdirectory, batch answers short" "$TMP/fp9/sub" short

echo "TEST 9.11: a --workdir whose path below the top level has a newline still sees in-place edits"
# The batch reads prefix+name, so a newline in the PREFIX splits every line; the judge of iteration
# 207 measured an in-place edit going unseen there while the per-file code saw it.
mkrepo "$TMP/fp11" clean; NLD="$TMP/fp11/$(printf 'sub\ndir')"; mkdir "$NLD"; manyfiles "$NLD" 3
moves "edit under a newline-named subdirectory moves" "$NLD" f2.txt

echo "TEST 9.10: end to end, a no-op run over 200 untracked files spawns a bounded number of hashes"
mkstub ':'
mkrepo "$TMP/fp10" clean; manyfiles "$TMP/fp10" 200; echo d > "$TMP/dfp10.txt"; : > "$TMP/fp.count"
PATH="$TMP/gshim:$PATH" FP_SHIM_COUNT="$TMP/fp.count" "$SUT" --model m --directive "$TMP/dfp10.txt" \
  --workdir "$TMP/fp10" --out "$TMP/ofp10.ndjson" --max-seconds 30 --stall-seconds 10 >/dev/null 2>&1
check "200 untracked, no-op pi" 10 $? empty_worktree "$TMP/ofp10.ndjson.verdict.json"
N=$(fpcount)
if [ "$N" -le 6 ]; then ok "whole run: $N hash-object processes"; else bad "whole run: $N hash-object processes (want <= 6)"; fi

echo
echo "passed=$PASS failed=$FAIL"
[ "$FAIL" -eq 0 ]
