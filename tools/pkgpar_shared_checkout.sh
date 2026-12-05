#!/bin/bash
# pkgpar_shared_checkout.sh — M-PKG-PARALLEL-AGENTS acceptance run (Sprint 3 M7).
#
# Three agents share ONE git checkout, each holding a lease on its own package:
#   A owns base  — its live tree is RED (a type error) for the whole run, except
#                  once, halfway, when it writes a green change (twice = x*3),
#                  checkpoints it, and goes red again.
#   B owns core  — loop: lock --refresh-checkpoints, edit, check, pkg checkpoint.
#   C owns app   — loop: lock --refresh-checkpoints, check, run.
# core -> base and app -> core are resolve = "checkpoint" dependencies.
#
# Pass bar: 0 hard failures for B and C; A's red tree never publishes; C never
# prints A's new result (45) before A's checkpoint exists, and does after.
# Finally B and C `pkg commit` concurrently: each commit holds only its package.
#
# Usage: tools/pkgpar_shared_checkout.sh [seconds=120]   (AILANG_BIN to pick a binary)
# bash 3.2 compatible (the rig's /bin/bash). Exit 0 = bar met.
set -u
DUR=${1:-120}
BIN=${AILANG_BIN:-ailang}
W=$(mktemp -d "${TMPDIR:-/tmp}/pkgpar.XXXXXX")
export AILANG_CHECKPOINT_ROOT="$W/store" AILANG_QUIET_WARNINGS=1
LOG="$W/logs"
mkdir -p "$LOG" "$W/repo/base" "$W/repo/core" "$W/repo/app"
R="$W/repo"

manifest() { # name module dep effects
	printf '[package]\nname = "%s"\nversion = "0.1.0"\nedition = "1"\n[exports]\nmodules = ["%s"]\n' "$1" "$2"
	[ -n "$3" ] && printf '[dependencies]\n"%s" = { path = "../%s", resolve = "checkpoint" }\n' "$3" "${3#pp/}"
	printf '[effects]\nmax = [%s]\n' "$4"
}
put() { printf '%b' "$2" >"$1.tmp.$$" && mv "$1.tmp.$$" "$1"; } # atomic, like an editor
BASE_GREEN='module pp/base/util\nexport pure func twice(x: int) -> int = x * 2\n'
BASE_NEW='module pp/base/util\nexport pure func twice(x: int) -> int = x * 3\n'
BASE_RED='module pp/base/util\nexport pure func twice(x: int) -> int = "red"\n'
CORE='module pp/core/calc\nimport pkg/pp/base/util (twice)\nexport pure func quad(x: int) -> int = twice(twice(x))\n'
APP='module pp/app/main\nimport std/io (println)\nimport pkg/pp/core/calc (quad)\nexport func main() -> () ! {IO} = println(show(quad(5)))\n'

manifest pp/base pp/base/util "" "" >"$R/base/ailang.toml"
manifest pp/core pp/core/calc pp/base "" >"$R/core/ailang.toml"
manifest pp/app pp/app/main pp/core '"IO"' >"$R/app/ailang.toml"
put "$R/base/util.ail" "$BASE_GREEN"
put "$R/core/calc.ail" "$CORE"
put "$R/app/main.ail" "$APP"
git -C "$R" init -q && git -C "$R" -c user.name=t -c user.email=t@t add -A && git -C "$R" -c user.name=t -c user.email=t@t commit -qm init

setup() { (cd "$R/$1" && shift && "$BIN" "$@") >>"$LOG/setup.log" 2>&1 || { echo "setup failed: $*"; cat "$LOG/setup.log"; exit 2; }; }
setup base pkg claim . --agent A
setup core pkg claim . --agent B
setup app pkg claim . --agent C
setup base pkg checkpoint --agent A
setup core lock
setup core pkg checkpoint --agent B
setup app lock
STOP=$(($(date +%s) + DUR))
HALF=$(($(date +%s) + DUR / 2))

# run <agent> <pkgdir> <cmd...>: count, keep rc + output per failure.
run() {
	local who=$1 dir=$2
	shift 2
	echo 1 >>"$LOG/$who.cmds"
	(cd "$R/$dir" && "$BIN" "$@") >"$LOG/$who.out.$$" 2>"$LOG/$who.err.$$"
	local rc=$?
	if [ $rc -ne 0 ]; then
		{ echo "== rc=$rc: $*"; cat "$LOG/$who.err.$$"; } >>"$LOG/$who.fail"
	fi
	return $rc
}

agent_a() {
	local done_new=0
	while [ "$(date +%s)" -lt "$STOP" ]; do
		if [ $done_new -eq 0 ] && [ "$(date +%s)" -ge "$HALF" ]; then
			put "$R/base/util.ail" "$BASE_NEW"
			if run A base pkg checkpoint --agent A; then touch "$W/A_CHECKPOINTED"; else echo 1 >>"$LOG/A.hard"; fi
			done_new=1
		fi
		put "$R/base/util.ail" "$BASE_RED"
		# A red tree must never publish.
		if run A base pkg checkpoint --agent A; then echo 1 >>"$LOG/A.red_published"; else echo 1 >>"$LOG/A.refused"; fi
		rm -f "$LOG/A.fail" # refusals are expected; keep the log small
		sleep 0.2
	done
}

agent_b() {
	local i=0
	while [ "$(date +%s)" -lt "$STOP" ]; do
		i=$((i + 1))
		run B core lock --refresh-checkpoints || echo 1 >>"$LOG/B.hard"
		put "$R/core/calc.ail" "$CORE""export pure func k() -> int = $((i % 2))\n"
		run B core check --package . || echo 1 >>"$LOG/B.hard"
		run B core pkg checkpoint --agent B || echo 1 >>"$LOG/B.hard"
	done
}

agent_c() {
	while [ "$(date +%s)" -lt "$STOP" ]; do
		local seen=0
		[ -f "$W/A_CHECKPOINTED" ] && seen=1
		run C app lock --refresh-checkpoints || echo 1 >>"$LOG/C.hard"
		run C app check --package . || echo 1 >>"$LOG/C.hard"
		if run C app run --caps IO --entry main main.ail; then
			out=$(tr -d '[:space:]' <"$LOG/C.out.$$")
			case "$out" in
			20) echo 1 >>"$LOG/C.saw_old" ;;
			45) echo 1 >>"$LOG/C.saw_new"; [ $seen -eq 0 ] && echo "45 before A checkpointed" >>"$LOG/C.early" ;;
			*) echo "unexpected output: $out" >>"$LOG/C.wrong" ;;
			esac
		else
			echo 1 >>"$LOG/C.hard"
		fi
	done
}

agent_a &
agent_b &
agent_c &
wait

# Concurrent pkg commit by B and C: each commit holds only its own package.
put "$R/core/NOTES.ail" 'module pp/core/notes\n'
put "$R/app/NOTES.ail" 'module pp/app/notes\n'
git -C "$R" add -A core/NOTES.ail app/NOTES.ail
(cd "$R/core" && "$BIN" pkg commit -m "B: core notes" --agent B >>"$LOG/commit.log" 2>&1) &
(cd "$R/app" && "$BIN" pkg commit -m "C: app notes" --agent C >>"$LOG/commit.log" 2>&1) &
wait
commit_bad=0
for c in "B: core notes:core/" "C: app notes:app/"; do
	msg=${c%:*}
	dir=${c##*:}
	sha=$(git -C "$R" log --format=%H --grep="^$msg\$" -1)
	files=$(git -C "$R" show --name-only --format= "$sha" 2>/dev/null)
	case "$files" in "$dir"*) ;; *) commit_bad=1 ;; esac
	for f in $files; do case "$f" in "$dir"*) ;; *) commit_bad=1 ;; esac; done
done

n() { [ -f "$LOG/$1" ] && wc -l <"$LOG/$1" | tr -d ' ' || echo 0; }
echo "workspace: $W"
echo "commands: A=$(n A.cmds) B=$(n B.cmds) C=$(n C.cmds)"
echo "A: red checkpoints refused=$(n A.refused) red published=$(n A.red_published) checkpointed new=$([ -f "$W/A_CHECKPOINTED" ] && echo yes || echo no) hard=$(n A.hard)"
echo "B: hard failures=$(n B.hard)"
echo "C: hard failures=$(n C.hard) saw old(20)=$(n C.saw_old) saw new(45)=$(n C.saw_new) early=$(n C.early) wrong=$(n C.wrong)"
echo "checkpoints of core: $(cd "$R/core" && "$BIN" pkg checkpoints --json 2>/dev/null | grep -c '"seq"')"
echo "pkg commit: $([ $commit_bad -eq 0 ] && echo 'each commit held only its package' || echo 'BAD — see git log')"

fail=0
[ "$(n B.hard)" -eq 0 ] && [ "$(n C.hard)" -eq 0 ] || fail=1
[ "$(n A.red_published)" -eq 0 ] && [ "$(n A.hard)" -eq 0 ] && [ -f "$W/A_CHECKPOINTED" ] || fail=1
[ "$(n C.early)" -eq 0 ] && [ "$(n C.wrong)" -eq 0 ] && [ "$(n C.saw_new)" -gt 0 ] && [ "$(n C.saw_old)" -gt 0 ] || fail=1
[ $commit_bad -eq 0 ] || fail=1
if [ $fail -eq 0 ]; then echo "PASS"; else
	echo "FAIL"
	for f in B.fail C.fail C.early C.wrong; do [ -f "$LOG/$f" ] && { echo "--- $f"; head -30 "$LOG/$f"; }; done
fi
exit $fail
