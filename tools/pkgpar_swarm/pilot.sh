#!/bin/bash
# pilot.sh: the swarm-escalation pilot (m-pkg-swarm-escalation-experiment, P0).
#
#   tools/pkgpar_swarm/pilot.sh A <run-id> [stages=1,2,3]   one frontier agent, whole repo
#   tools/pkgpar_swarm/pilot.sh D <run-id> [stages=1,2,3]   frontier lead + cheap package agents
#                                                          with the escalation gate, in layers
#   tools/pkgpar_swarm/pilot.sh F <run-id> [stages=1,2,3]   as D, interfaces first: the lead writes
#                                                          the signatures and contracts with todo
#                                                          bodies; every package agent then runs at once
#   tools/pkgpar_swarm/pilot.sh M <run-id> [stages=1,2,3]   the lead chooses, every round: solo (it does
#                                                          the work), parallel (as F) or layered (as D)
# Task: PILOT_TASK (default inventory) selects task-<name>/: base/ (one package per directory),
# requests/r<k>.md (cumulative), optional requests/r<k>.new (new packages: "name: dep dep"),
# oracle.py (grade|visible <stage> <program-dir>) and task.sh (NS, APP, hints).
# Output: $PKGPAR_OUT (default ~/.ailang/state/pkgpar-pilot)/<run-id>-<arm>/
#   receipts.jsonl (one usage receipt per agent run), stage<k>/stage.json, summary.json, log.
#
# Every agent runs under a generated sandbox-exec profile (tools/pkgpar_confinement_probe.sh
# proved these per executor): workers write only their package and its own store entries; the
# lead writes nothing in the workspace; nobody may read this repository (the oracle and the
# reference solution live here). Arm A writes the whole repo. Subscription lanes only: agents get
# an allowlisted environment (AGENT_ENV below), so no API key reaches them or their shells.
#
# Pilot deviations from the design, recorded in the doc: bash harness here, not the
# maintenance-bench orchestrator; receipts are a JSONL here, not the ledger; no git commits;
# T0/T2 (Ollama Cloud) are out of quota, so the ladder is haiku -> luna -> opus.
#
# Local lanes: `pi:<ollama-model>` runs pi against the rig's Ollama (through the rig gate on
# 127.0.0.1:11434) with the lean lane AILANG 12B was trained and evaluated on: the lean system
# prompt (read from internal/executor/pi/lean.go), tools read,bash,edit,write, no skills, context
# files or extensions, and the ft-compact-v1 teaching prompt at the top of the message in place of
# "run `ailang prompt`" (whose 27k-token output does not fit a 16k context). For example:
#   PILOT_TASK=chess PILOT_LADDER="pi:marked/ailang-gemma-4-12b claude:claude-haiku-5-5 claude:claude-opus-5-5" \
#     tools/pkgpar_swarm/pilot.sh F chess-12b-1
# Any pi lane takes the rig lock for the whole run (PILOT_RIG_LOCK=wait, the default, asks the
# holder to yield for up to PILOT_YIELD_SECS (10800) and queues behind it; nowait exits 3 if the rig is busy) and passes its lease to the gate.
# A pi attempt is capped at PILOT_PI_SECS (default 300), not PILOT_ATTEMPT_SECS: the point of a
# cheap tier is to fail fast and escalate. PILOT_TIER_SECS="300 1800 1800" sets every tier's cap.
# PILOT_MAX_TURNS does not reach pi (it has no turn limit); the time cap bounds it instead.
# `motoko:<ollama-model>` runs motoko headless with profile PILOT_MOTOKO_PROFILE (default ollama_12b)
# from the checkout PILOT_MOTOKO_REPO (default ~/dev/mk-12b), the setup AILANG 12B v1.1.0 was
# trained and measured in: the ft-compact-v1 teaching prompt in the system role (motoko reads it
# from its workdir, the package), the brief as the task. It shares the pi lane's time cap and lock.
# Motoko runs at the repository root (the 12B writes repo-relative paths) with a per-attempt copy
# of the profile whose SolverJudge checks this package's done-state; motoko_clean still removes any
# .motoko/ or .motoko_system.md that lands inside a package and re-checkpoints without it.
# PILOT_OLLAMA_URL (default http://127.0.0.1:11434, the rig gate) points both local lanes at
# another ollama, e.g. a private 4-slot 16k-context server for parallel workers.
# bash 3.2 compatible.
set -u
ARM=${1:?arm A, D, F or M}
case $ARM in A | D | F | M) ;; *) echo "arm must be A, D, F or M" >&2; exit 2 ;; esac
RUN=${2:?run id}
STAGES=${3:-1,2,3}
HERE=$(cd "$(dirname "$0")" && pwd -P)
TASK=$HERE/task-${PILOT_TASK:-inventory}
[ -f "$TASK/task.sh" ] || { echo "no task at $TASK" >&2; exit 2; }
. "$TASK/task.sh"
REPO_ROOT=$(cd "$HERE/../.." && pwd -P)
BIN=${AILANG_BIN:-$(command -v ailang)}
BIN=$(cd "$(dirname "$BIN")" && pwd -P)/$(basename "$BIN")
case $BIN in "$REPO_ROOT"/*) echo "AILANG_BIN must live outside the repo (agents cannot read the repo)" >&2; exit 2 ;; esac

LEAD=${PILOT_LEAD:-claude:claude-opus-5-5}
SOLO=${PILOT_SOLO:-claude:claude-opus-5-5}
LADDER=${PILOT_LADDER:-"claude:claude-haiku-5-5 codex:gpt-6-luna claude:claude-opus-5-5"}
ATTEMPT_SECS=${PILOT_ATTEMPT_SECS:-1800}
PI_SECS=${PILOT_PI_SECS:-300}
TIER_SECS=${PILOT_TIER_SECS:-}
PI_CTX=${PILOT_PI_CTX:-16384}
PI_MAX_TOKENS=${PILOT_PI_MAX_TOKENS:-8192}
PI_PROMPT_VERSION=${PILOT_PI_PROMPT_VERSION:-ft-compact-v1}
OLLAMA_URL=${PILOT_OLLAMA_URL:-http://127.0.0.1:11434}
LOCAL_CONCURRENCY=${PILOT_LOCAL_CONCURRENCY:-4}
MOTOKO_REPO=${PILOT_MOTOKO_REPO:-$HOME/dev/mk-12b}
MOTOKO_PROFILE=${PILOT_MOTOKO_PROFILE:-ollama_12b}
MAX_TURNS=${PILOT_MAX_TURNS:-60}
STAGE_SECS=${PILOT_STAGE_SECS:-7200}
ROUNDS=${PILOT_ROUNDS:-3}
# Clause 4 & Clause 2 opt-in switches (default off / 1 so existing invocations behave identically):
#   PILOT_INLINE_IFACE=1  pre-inject compact signatures + requires/ensures contracts of direct deps
#   PILOT_INLINE_SELF=1   pre-inject this package's current .ail interface & todo stubs
#   PILOT_BEST_OF_N=2|4   sample up to N independent tier-0 local candidates (motoko/pi/mock) before escalating
#   PILOT_SAMPLE_ALL_G=1  Clause 2 harvest mode: sample all N=BEST_OF_N tier-0 candidates from identical
#                         starting checkpoint (no early exit on candidate 1 pass), snapshot per-candidate
#                         verify/test/source/session artifacts + rollouts_index.jsonl, then promote first win
BEST_OF_N=${PILOT_BEST_OF_N:-1}
SAMPLE_ALL_G=${PILOT_SAMPLE_ALL_G:-0}
INLINE_IFACE=${PILOT_INLINE_IFACE:-0}
INLINE_IFACE_MAX_CHARS=${PILOT_INLINE_IFACE_MAX_CHARS:-8000}
INLINE_SELF=${PILOT_INLINE_SELF:-0}
INLINE_SELF_MAX_CHARS=${PILOT_INLINE_SELF_MAX_CHARS:-10000}
case $BEST_OF_N in '' | *[!0-9]* | 0) echo "PILOT_BEST_OF_N must be a positive integer (>= 1)" >&2; exit 2 ;; esac
case $SAMPLE_ALL_G in 0 | 1) ;; *) echo "PILOT_SAMPLE_ALL_G must be 0 or 1" >&2; exit 2 ;; esac
# arm M: what the lead optimises when it chooses a mode
OBJECTIVE=${PILOT_OBJECTIVE:-balanced}
case $OBJECTIVE in cost | speed | balanced) ;; *) echo "PILOT_OBJECTIVE must be cost, speed or balanced" >&2; exit 2 ;; esac

OUT=${PKGPAR_OUT:-$HOME/.ailang/state/pkgpar-pilot}/$RUN-$ARM
[ -e "$OUT" ] && { echo "$OUT exists; pick another run id" >&2; exit 2; }
mkdir -p "$OUT/ws/bin" "$OUT/ws/tmp"
OUT=$(cd "$OUT" && pwd -P)
W=$OUT/ws
R=$W/repo
RECEIPTS=$OUT/receipts.jsonl
LOG=$OUT/log
export AILANG_CHECKPOINT_ROOT=$W/store AILANG_QUIET_WARNINGS=1
ln -s "$BIN" "$W/bin/ailang"
export PATH="$W/bin:$PATH"
DARWIN_TMP=$(cd "$(getconf DARWIN_USER_TEMP_DIR)" && pwd -P)
LIB="python3 $HERE/pilotlib.py"
ORACLE="python3 $TASK/oracle.py"
export AILANG_BIN=$BIN
log() { echo "$(date +%H:%M:%S) $*" | tee -a "$LOG" >&2; }
now() { date +%s; }
q() { "$@" >/dev/null 2>&1; }

# ---------- local (pi or motoko + Ollama) lanes ----------
PI_MODELS="" MK_MODELS=""
for l in $LEAD $SOLO $LADDER; do
	case $l in pi:*) case " $PI_MODELS " in *" ${l#pi:} "*) ;; *) PI_MODELS="$PI_MODELS ${l#pi:}" ;; esac ;; esac
	case $l in motoko:*) case " $MK_MODELS " in *" ${l#motoko:} "*) ;; *) MK_MODELS="$MK_MODELS ${l#motoko:}" ;; esac ;; esac
done
if [ -n "$PI_MODELS$MK_MODELS" ]; then
	for m in $PI_MODELS $MK_MODELS; do
		OLLAMA_HOST=$OLLAMA_URL q ollama show "$m" || { echo "a local lane names $m, which the ollama at $OLLAMA_URL does not have (ollama pull $m)" >&2; exit 2; }
	done
	mkdir -p "$W/pi"
	if [ -n "$PI_MODELS" ]; then
		command -v pi >/dev/null || { echo "a pi lane is configured but pi is not on PATH" >&2; exit 2; }
		$LIB pi-models "$W/pi/models.json" "$PI_CTX" "$PI_MAX_TOKENS" "$OLLAMA_URL" $PI_MODELS || exit 2
		PI_SYSTEM=$($LIB lean-prompt "$REPO_ROOT/pkg/executor/pi/lean.go") || exit 2
	fi
	if [ -n "$MK_MODELS" ]; then
		[ -x "$MOTOKO_REPO/scripts/run-agent.sh" ] || { echo "a motoko lane is configured but $MOTOKO_REPO has no scripts/run-agent.sh" >&2; exit 2; }
		[ -f "$MOTOKO_REPO/.motoko/config/$MOTOKO_PROFILE/config.json" ] || { echo "motoko profile $MOTOKO_PROFILE not in $MOTOKO_REPO" >&2; exit 2; }
		log "motoko lanes ($MK_MODELS ): $MOTOKO_REPO @ $(git -C "$MOTOKO_REPO" rev-parse --short HEAD)$(git -C "$MOTOKO_REPO" diff --quiet || echo '+local'), profile $MOTOKO_PROFILE"
	fi
	"$BIN" prompt --version "$PI_PROMPT_VERSION" >"$W/pi/teaching.md" 2>"$W/pi/teaching.err" && [ -s "$W/pi/teaching.md" ] ||
		{ echo "ailang prompt --version $PI_PROMPT_VERSION failed: $(head -3 "$W/pi/teaching.err")" >&2; exit 2; }
	. "$REPO_ROOT/tools/launchd/rig-lock.sh"
	case ${PILOT_RIG_LOCK:-wait} in
	wait)
		# Ask the holder to step aside (M-RIG-LOCK-YIELD): a background filler otherwise keeps the
		# lock for hours and wins every gap a poller could take. The marker names this process, so
		# it expires if the pilot dies; the EXIT trap clears it and hands the GPU back.
		rig_lock_request_yield pkgpar-pilot "${PILOT_YIELD_SECS:-10800}" ||
			echo "$(date +%H:%M:%S) another handoff is in force; queueing behind it" >&2
		echo "$(date +%H:%M:%S) local lanes ($PI_MODELS$MK_MODELS ): waiting for the rig lock" >&2
		rig_lock_acquire wait pkgpar-pilot
		trap 'rig_lock_clear_yield pkgpar-pilot; rig_lock_release_owned' EXIT
		;;
	nowait) rig_lock_acquire nowait pkgpar-pilot || { echo "the rig is busy (lock: $(cat "$RIG_LOCK_DIR/holder" 2>/dev/null))" >&2; exit 3; } ;;
	*) echo "PILOT_RIG_LOCK must be wait or nowait" >&2; exit 2 ;;
	esac
	if [ "$OLLAMA_URL" != "http://127.0.0.1:11434" ]; then
		for rm_m in $(curl -sS --max-time 5 -H "X-Rig-Lease: ${AILANG_RIG_LEASE:-}" http://127.0.0.1:11434/api/ps 2>/dev/null |
			python3 -c 'import json,sys
try:
 d=json.load(sys.stdin)
 for m in d.get("models") or []:
  n=m.get("name","")
  if n and "embed" not in n.lower(): print(n)
except Exception: pass'); do
			log "evicting resident :11434 model $rm_m before $OLLAMA_URL run"
			curl -sS --max-time 10 -H "X-Rig-Lease: ${AILANG_RIG_LEASE:-}" -H "Content-Type: application/json" \
				-d "{\"model\":\"$rm_m\",\"keep_alive\":0}" http://127.0.0.1:11434/api/generate >/dev/null 2>&1 || true
		done
	fi
fi

# ---------- setup ----------
cp -R "$TASK/base" "$R"
pkgs() { $LIB waves "$R" "$APP" | tr '\n' ' '; } # every package, dependencies first
# arm A: one agent, one tree, ordinary live path dependencies
strip_cp() { [ "$ARM" = A ] && sed -i '' 's/, resolve = "checkpoint"//' "$1/ailang.toml"; return 0; }
for p in $(pkgs); do strip_cp "$R/$p"; done
git -C "$R" init -q
git -C "$R" -c user.name=pilot -c user.email=pilot@local add -A
git -C "$R" -c user.name=pilot -c user.email=pilot@local commit -qm base
# setup_pkg <dir>: lock, and in arms D and F checkpoint, so any failed attempt has a state to roll back to
setup_pkg() {
	(cd "$R/$1" && q ailang lock)
	if [ "$ARM" != A ]; then (cd "$R/$1" && q ailang pkg checkpoint --agent setup) || { log "setup checkpoint failed: $1"; exit 2; }; fi
}
for p in $(pkgs); do setup_pkg "$p"; done
ST=""
[ "$ARM" != A ] && ST=$(ls -d "$W/store"/*/ | head -1) && ST=${ST%/}

# new_packages <k>: create the skeletons request k names (requests/r<k>.new: "name: dep dep")
new_packages() {
	local f=$TASK/requests/r$1.new name deps d
	[ -f "$f" ] || return 0
	while IFS=: read -r name deps; do
		[ -n "$name" ] || continue
		[ -d "$R/$name" ] && continue
		mkdir -p "$R/$name"
		{
			printf '[package]\nname = "%s/%s"\nversion = "0.1.0"\nedition = "1"\n[exports]\nmodules = ["%s/%s/%s"]\n[dependencies]\n' "$NS" "$name" "$NS" "$name" "$name"
			for d in $deps; do printf '"%s/%s" = { path = "../%s", resolve = "checkpoint" }\n' "$NS" "$d" "$d"; done
			printf '[effects]\nmax = []\n'
		} >"$R/$name/ailang.toml"
		printf 'module %s/%s/%s\n\n-- A new package for request %s; see the request.\n' "$NS" "$name" "$name" "$1" >"$R/$name/$name.ail"
		strip_cp "$R/$name"
		setup_pkg "$name"
		log "stage $1: new package $name (depends on$deps)"
	done <"$f"
}

# ---------- sandbox profile ----------
# profile <file> <executor> <writable path...>
profile() {
	local f=$1 exe=$2 s
	shift 2
	{
		echo '(version 1)'
		echo '(allow default)'
		echo "(deny file-read* (subpath \"$REPO_ROOT\"))"
		echo '(deny file-write*)'
		# Shells write heredoc temp files to /tmp whatever TMPDIR says (bash 3.2, zsh), and some
		# tools use the per-user Darwin temp dir: allow both, then close this run's whole output
		# directory again (later rules win), then open only the agent's own paths below.
		echo "(allow file-write* (subpath \"/private/tmp\") (subpath \"$DARWIN_TMP\"))"
		echo "(deny file-write* (subpath \"$OUT\"))"
		echo '(allow file-write*'
		for s in "$@"; do
			case $s in \(*) echo "  $s" ;; *) echo "  (subpath \"$s\")" ;; esac
		done
		echo "  (subpath \"$W/tmp\")"
		case $exe in
		claude)
			for s in "$HOME/.claude" "$HOME/Library/Caches/claude-cli-nodejs" "$HOME/.cache"; do echo "  (subpath \"$s\")"; done
			for s in "$HOME/.claude.json" "$HOME/.claude.json.backup" "$HOME/.claude.json.lock"; do echo "  (literal \"$s\")"; done
			echo "  (regex #\"^/private/tmp/claude-$(id -u)/-\") (regex #\"^/private/tmp/claude-[0-9a-f]+-cwd\$\")"
			;;
		codex) echo "  (subpath \"$HOME/.codex\") (subpath \"$HOME/.cache\")" ;;
		pi) echo "  (subpath \"$W/pi\") (subpath \"$HOME/.pi\") (subpath \"$HOME/.cache\")" ;;
		motoko) echo "  (subpath \"$MOTOKO_REPO/.motoko\") (subpath \"$R/.motoko\") (subpath \"$HOME/.bun\") (subpath \"$HOME/.cache\")" ;;
		esac
		echo '  (literal "/dev/null") (literal "/dev/zero") (literal "/dev/tty") (literal "/dev/dtracehelper") (subpath "/dev/fd"))'
	} >"$f"
}

# An agent that may schedule its own wake-up waits for it: run 6, a Haiku package agent finished
# in about a minute, scheduled one, and the attempt took 670 s. Nothing in a pilot run waits.
NO_WAIT_TOOLS="ScheduleWakeup,CronCreate,CronDelete,CronList,Monitor,RemoteTrigger"

# Agents start from an allowlisted environment, never the harness's: the session that launches a
# run holds API keys (OPENAI_API_KEY, OPENROUTER_API_KEY, ...), and a denylist of two names left the
# rest readable by every agent shell. ZDOTDIR points at an empty directory so the shells agents
# start (codex runs each command as `zsh -lc`) do not re-source ~/.zshenv, which exports them
# again. Measured 2026-12-06: before, a codex agent's shell saw 15 secrets; after, none.
mkdir -p "$W/zdot"
AGENT_ENV=(env -i HOME="$HOME" USER="$USER" LOGNAME="${LOGNAME:-$USER}" SHELL=/bin/zsh TERM=dumb
	LANG=en_US.UTF-8 PATH="$PATH" TMPDIR="$W/tmp" ZDOTDIR="$W/zdot"
	AILANG_CHECKPOINT_ROOT="$AILANG_CHECKPOINT_ROOT" AILANG_QUIET_WARNINGS=1)
# claude authenticates with the subscription token when the session has one (the keychain login
# may have expired); Claude Code does not pass it on to the agent's shell.
CLAUDE_ENV=("${AGENT_ENV[@]}")
[ -n "${CLAUDE_CODE_OAUTH_TOKEN:-}" ] && CLAUDE_ENV+=(CLAUDE_CODE_OAUTH_TOKEN="$CLAUDE_CODE_OAUTH_TOKEN")

# run_agent <tag> <exe:model> <cwd> <prompt-file> <meta-json-extra> <writable...>
# Prints the outcome; the reply is in $OUT/agents/<tag>.txt
run_agent() {
	local tag=$1 lane=$2 cwd=$3 pf=$4 extra=$5
	shift 5
	local exe=${lane%%:*} model=${lane#*:} d=$OUT/agents t0 rc secs=${RUN_SECS:-$ATTEMPT_SECS}
	case $exe in pi | motoko) [ -z "${RUN_SECS:-}" ] && secs=$PI_SECS ;; esac
	mkdir -p "$d"
	profile "$d/$tag.sb" "$exe" "$@"
	t0=$(now)
	case $exe in
	claude)
		(cd "$cwd" && "${CLAUDE_ENV[@]}" python3 "$HERE/timeout.py" "$secs" \
			sandbox-exec -f "$d/$tag.sb" claude -p --model "$model" --setting-sources project,local \
			--disallowed-tools "$NO_WAIT_TOOLS" --dangerously-skip-permissions --output-format json --max-turns "$MAX_TURNS" "$(cat "$pf")" \
			</dev/null >"$d/$tag.raw" 2>"$d/$tag.err")
		;;
	codex)
		# codex gives its shell commands only what its shell_environment_policy allows (inherit =
		# "core" on this machine drops every AILANG_*) plus the config's own `set` table (which here
		# injects a Claude token): replace that table with exactly what agents need.
		(cd "$cwd" && "${AGENT_ENV[@]}" python3 "$HERE/timeout.py" "$secs" \
			sandbox-exec -f "$d/$tag.sb" codex exec --model "$model" --sandbox danger-full-access \
			--skip-git-repo-check --ephemeral --json \
			-c "shell_environment_policy.set={AILANG_CHECKPOINT_ROOT=\"$AILANG_CHECKPOINT_ROOT\", AILANG_QUIET_WARNINGS=\"1\", TMPDIR=\"$W/tmp\", ZDOTDIR=\"$W/zdot\", CLAUDE_CODE_OAUTH_TOKEN=\"\"}" \
			"$(cat "$pf")" \
			</dev/null >"$d/$tag.raw" 2>"$d/$tag.err")
		;;
	pi)
		# The lean lane (internal/executor/pi/args.go, MinimalHarnessContext): the teaching prompt
		# goes ahead of the task in the message, as eval-suite's pi executor sends it (pi.go), and
		# the "run ailang prompt" sentence is swapped for one that points at it.
		pi_prompt "$pf" >"$pf.pi"
		(cd "$cwd" && "${AGENT_ENV[@]}" PI_CODING_AGENT_DIR="$W/pi" AILANG_RIG_LEASE="${AILANG_RIG_LEASE:-none}" \
			python3 "$HERE/timeout.py" "$secs" \
			sandbox-exec -f "$d/$tag.sb" pi --mode json -p --no-session --model "ollama/$model" \
			--system-prompt "$PI_SYSTEM" --no-skills --no-prompt-templates --no-context-files --no-extensions \
			--no-builtin-tools --tools read,bash,edit,write "$(cat "$pf.pi")" \
			</dev/null >"$d/$tag.raw" 2>"$d/$tag.err")
		;;
	motoko)
		# eval-suite's motoko executor (internal/executor/motoko/motoko.go): headless, its own
		# session id and compile cache, kernel-picked env-server port; the teaching in the system role.
		# The workdir is the repository root, not the package: the 12B writes repo-relative paths
		# (it wrote san/san.ail inside san/ in the first run). Each attempt gets its own profile, a
		# copy of $MOTOKO_PROFILE whose SolverJudge runs this package's done-check (no todo body
		# left, `ailang check --package .` passes, HEAD moved off the attempt's starting checkpoint)
		# instead of "every .ail in the workspace compiles", which todo bodies pass.
		local mkprof="pk-$tag" mksys="$R/.motoko_system_$tag.md" mkfile
		mkdir -p "$R/.motoko/config"
		rm -rf "$R/.motoko/config/$mkprof"
		cp -R "$MOTOKO_REPO/.motoko/config/$MOTOKO_PROFILE" "$R/.motoko/config/$mkprof"
		[ -f "$R/.motoko/model-catalog.json" ] || cp "$MOTOKO_REPO/.motoko/model-catalog.json" "$R/.motoko/model-catalog.json"
		{
			echo '#!/bin/bash'
			echo "cd \"$R/$MK_PKG\" || exit 2"
			echo "if t=\$(grep -rn 'unreachable(\"todo' --include='*.ail' .); then echo 'Not done: package $MK_PKG still has todo bodies. Replace each with working code:'; printf '%s\n' \"\$t\" | head -10; exit 1; fi"
			echo "if ! out=\$(ailang check --package . 2>&1); then echo 'Not done: ailang check --package . fails in $MK_PKG:'; printf '%s\n' \"\$out\" | grep -v '^20[0-9][0-9]/' | tail -20; exit 1; fi"
			echo "if grep -q '${MK_BEFORE#sha256:}' \"$ST/$NS/$MK_PKG/HEAD\" 2>/dev/null; then echo 'Not done: the package compiles but is not checkpointed. Run ailang pkg checkpoint --agent $tag in $MK_PKG (BashExec with cmd ailang, args [\"pkg\", \"checkpoint\", \"--agent\", \"$tag\", \"$MK_PKG\"]).'; exit 1; fi"
			echo 'echo ok'
		} >"$R/.motoko/config/$mkprof/verify.sh"
		python3 -c 'import json,sys; p=sys.argv[1]; d=json.load(open(p)); d["verify_command"]="bash "+sys.argv[2]; json.dump(d,open(p,"w"))' \
			"$R/.motoko/config/$mkprof/ailang_tools.json" "$R/.motoko/config/$mkprof/verify.sh"
		cp "$W/pi/teaching.md" "$mksys"
		mkfile=$(cd "$R/$MK_PKG" && ls *.ail 2>/dev/null | head -1)
		{
			pi_prompt_body "$pf"
			printf '\nYour workspace is the repository root, %s: tool paths are relative to it, so your package'"'"'s files are %s/<file> (for example %s/%s).\n' "$R" "$MK_PKG" "$MK_PKG" "${mkfile:-$MK_PKG.ail}"
		} >"$pf.mk"
		(cd "$R" && "${AGENT_ENV[@]}" MODEL="ollama/$model" MOTOKO_HEADLESS=1 MOTOKO_CONFIG="$mkprof" \
			MOTOKO_REPO="$MOTOKO_REPO" MOTOKO_SESSION_ID="session_$RUN-$tag" AILANG_CACHE_DIR="$W/tmp/mkcache-$tag" \
			SYSTEM_MD="$mksys" ENV_PORT=0 WORKDIR="$R" AILANG_OLLAMA_MAX_TOKENS="$PI_MAX_TOKENS" \
			AILANG_OLLAMA_V1_STREAM=1 OLLAMA_HOST="$OLLAMA_URL" AILANG_RIG_LEASE="${AILANG_RIG_LEASE:-}" \
			python3 "$HERE/timeout.py" "$secs" \
			sandbox-exec -f "$d/$tag.sb" "$MOTOKO_REPO/scripts/run-agent.sh" --headless "$(cat "$pf.mk")" \
			</dev/null >"$d/$tag.out" 2>"$d/$tag.err")
		rc=$?
		mkdir -p "$OUT/motoko_sessions"
		if [ -f "$MOTOKO_REPO/.motoko/logfile/session_$RUN-$tag.jsonl" ]; then
			cp "$MOTOKO_REPO/.motoko/logfile/session_$RUN-$tag.jsonl" "$d/$tag.raw" 2>/dev/null
			cp "$MOTOKO_REPO/.motoko/logfile/session_$RUN-$tag.jsonl" "$OUT/motoko_sessions/session_$RUN-$tag.jsonl" 2>/dev/null
		fi
		cp "$R/.motoko/config/$mkprof/verify.sh" "$d/$tag.verify.sh"
		rm -rf "$mksys" "$R/.motoko/config/$mkprof"
		(exit $rc)
		;;
	mock) # harness self-test: <model> is a script run as bash <script> <prompt-file>, same sandbox
		(cd "$cwd" && "${AGENT_ENV[@]}" python3 "$HERE/timeout.py" "$secs" \
			sandbox-exec -f "$d/$tag.sb" /bin/bash "$model" "$pf" </dev/null >"$d/$tag.raw" 2>"$d/$tag.err")
		;;
	esac
	rc=$?
	$LIB receipt "$exe" "$d/$tag.raw" "$d/$tag.txt" "$RECEIPTS" \
		"{\"arm\":\"$ARM\",\"run\":\"$RUN\",\"tag\":\"$tag\",\"model\":\"$model\",\"rc\":$rc,\"seconds\":$(($(now) - t0)),\"start\":$t0$extra}"
}

AILANG_NOTE_PI="This is an AILANG project. AILANG is a programming language you probably do not know: the AILANG reference at the top of this message teaches the syntax and the standard library, so do not run \`ailang prompt\`. Check a package with \`ailang check --package .\` inside its directory."
# pi_prompt <prompt-file>: the message a pi lane gets (see run_agent)
pi_prompt() {
	cat "$W/pi/teaching.md"
	printf '\n\n'
	pi_prompt_body "$1"
}
# pi_prompt_body <prompt-file>: the task with the "run ailang prompt" sentence swapped (motoko has the teaching in its system role)
pi_prompt_body() {
	local line
	while IFS= read -r line || [ -n "$line" ]; do
		if [ "$line" = "$AILANG_NOTE" ]; then printf '%s\n' "$AILANG_NOTE_PI"; else printf '%s\n' "$line"; fi
	done <"$1"
}
AILANG_NOTE="This is an AILANG project. AILANG is a programming language you probably do not know: before writing any code, run \`ailang prompt\` and read its output, which teaches the syntax and the standard library. Check a package with \`ailang check --package .\` inside its directory."
LAYOUT="" # set per stage: packages can appear
set_layout() {
	LAYOUT="$($LIB layout "$R" "$APP") $RUN_HINT"
	case $ARM in F | M) write_stubsync ;; esac
	return 0
}

# Arm F's lead edits interfaces across packages, but dependents resolve their dependencies from
# checkpoints, so a stub is visible downstream only once it is checkpointed. stubsync does that
# dependencies first (which also keeps a diamond consistent) and stops at the first package that
# does not compile. The lead runs it as a tool; the harness runs it again after the lead.
write_stubsync() {
	{
		echo '#!/bin/bash'
		echo "# stubsync: checkpoint every package, dependencies first, so each builds against the others' current code."
		echo "for p in $(pkgs); do"
		echo "	cd \"$R/\$p\" || exit 2"
		echo '	ailang lock --refresh-checkpoints >/dev/null 2>&1'
		echo '	if ! out=$(ailang check --package . 2>&1); then echo "== $p does not compile:"; printf "%s\n" "$out" | grep -v "^20[0-9][0-9]/" | tail -25; exit 1; fi'
		echo '	if ! out=$(ailang pkg checkpoint --agent lead-stubs 2>&1); then echo "== $p: checkpoint refused:"; printf "%s\n" "$out" | tail -10; exit 1; fi'
		echo 'done'
		echo 'echo "stubsync: every package compiles and is checkpointed"'
	} >"$W/bin/stubsync"
	chmod +x "$W/bin/stubsync"
}
# todos [dir]: the .ail files still holding a todo body
todos() { grep -rl 'unreachable("todo' "${1:-$R}" --include='*.ail' 2>/dev/null; }

visible() { $ORACLE visible "$1" "$R/$APP" >"$2" 2>&1; }

# stage_record <k> <t0> <rounds> <visible-ok> <extra-json>
stage_record() {
	local k=$1 t0=$2 rounds=$3 vis=$4 extra=$5 g
	$ORACLE grade "$k" "$R/$APP" >"$OUT/stage$k/hidden.json" 2>&1
	g=$?
	echo "{\"stage\":$k,\"seconds\":$(($(now) - t0)),\"rounds\":$rounds,\"visible_pass\":$vis,\"hidden_pass\":$([ $g -eq 0 ] && echo true || echo false)$extra}" >"$OUT/stage$k/stage.json"
	log "stage $k: hidden $([ $g -eq 0 ] && echo PASS || echo FAIL), visible $vis, $(($(now) - t0)) s, $rounds round(s)"
}

# ---------- arm A ----------
arm_a_stage() {
	local k=$1 t0 r pf note="" vis=false
	t0=$(now)
	for r in $(seq 1 "$ROUNDS"); do
		[ $(($(now) - t0)) -ge "$STAGE_SECS" ] && break
		pf=$OUT/stage$k/solo-r$r.prompt
		{
			echo "You are working alone on an AILANG monorepo at $R. $LAYOUT You may edit any package."
			echo "$AILANG_NOTE"
			echo "Implement the request below. $VERIFY_HINT"
			[ -n "$note" ] && printf '\nYour previous attempt at this request is in the tree, but the example output was wrong:\n%s\n' "$note"
			printf '\n%s\n' "$(cat "$TASK/requests/r$k.md")"
		} >"$pf"
		log "stage $k round $r: solo $SOLO"
		run_agent "s$k-solo-r$r" "$SOLO" "$R" "$pf" ",\"stage\":$k,\"role\":\"solo\",\"round\":$r" "$R" >/dev/null
		if visible "$k" "$OUT/stage$k/visible-r$r.txt"; then vis=true; break; fi
		note=$(head -c 3000 "$OUT/stage$k/visible-r$r.txt")
	done
	stage_record "$k" "$t0" "$r" "$vis" ""
}

# ---------- arm D ----------
head_digest() { python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["checkpoint_digest"])' "$ST/$NS/$1/HEAD" 2>/dev/null; }
rsync_keep() { local f; for f in $ROLLBACK_KEEP; do printf -- '--exclude %s ' "$f"; done; }
diff_keep() { local f; for f in $ROLLBACK_KEEP; do printf -- '-x %s ' "$f"; done; }

# rollback <pkg> <digest>: make the package directory equal its checkpoint (TST-SWARMX-02 shape)
rollback() {
	local src=$ST/$NS/$1/${2#sha256:}
	[ -d "$src" ] || { log "rollback: no checkpoint dir for $1 $2"; return 1; }
	# shellcheck disable=SC2046
	rsync -a --delete --exclude CHECKPOINT.json --exclude .ailang $(rsync_keep) "$src/" "$R/$1/"
	# shellcheck disable=SC2046
	if diff -rq -x CHECKPOINT.json -x .ailang $(diff_keep) "$src" "$R/$1" >/dev/null; then return 0; fi
	log "rollback: $1 differs from its checkpoint after restore"
	return 1
}

# revert <pkg> <digest>: a refused checkpoint must leave no trace. Restore the files AND move
# HEAD back: checkpointing content already in the store re-promotes that checkpoint.
revert() {
	rollback "$1" "$2" || return 1
	(cd "$R/$1" && q ailang pkg checkpoint --agent harness-revert)
	[ "$(head_digest "$1")" = "$2" ] && return 0
	echo "harness_error: HEAD of $1 did not return to $2" >>"$OUT/HARNESS_ERROR"
	return 1
}

# motoko_clean <pkg> <digest-before> <agent-id>: motoko writes .motoko/ and its system prompt into its
# workdir, so a checkpoint the agent made holds them. Restore that checkpoint, drop them, and
# checkpoint the same code again (or, with no checkpoint, just drop them). Prints a harness_error.
motoko_clean() {
	local p=$1 before=$2 id=$3 h
	h=$(head_digest "$p")
	if [ "$h" != "$before" ] && { [ -e "$ST/$NS/$p/${h#sha256:}/.motoko" ] || [ -e "$ST/$NS/$p/${h#sha256:}/.motoko_system.md" ]; }; then
		rollback "$p" "$h" >/dev/null || { echo "harness_error: motoko_clean could not restore $p" | tee -a "$OUT/HARNESS_ERROR"; return 1; }
		rm -rf "$R/$p/.motoko" "$R/$p/.motoko_system.md"
		(cd "$R/$p" && q ailang pkg checkpoint --agent "$id") || { echo "harness_error: motoko_clean re-checkpoint of $p failed" | tee -a "$OUT/HARNESS_ERROR"; return 1; }
	else
		rm -rf "$R/$p/.motoko" "$R/$p/.motoko_system.md"
	fi
}

# capture_rollout <k> <round> <pkg> <tier> <cand> <max_c> <lane> <id> <before> <after>
# Snapshots per-candidate source, strict Z3 package verification, and package tests into
# $OUT/stage<k>/rollouts/<id>/ and appends a row to $OUT/rollouts_index.jsonl for
# `tools/pkgpar_swarm/clause2_rollout_harvest.ail` (Symbiosis Clause 2).
capture_rollout() {
	local k=$1 rd=$2 p=$3 i=$4 cand=$5 max_c=$6 lane=$7 id=$8 before=$9 after=${10}
	local rdir="$OUT/stage$k/rollouts/$id" moved=false has_todo=false chk_ok=false sess_rel task_slug
	mkdir -p "$rdir"
	if [ "$after" != "$before" ]; then
		moved=true
		rollback "$p" "$after" >/dev/null 2>&1 || true
	fi
	$LIB self-stubs "$R" "$p" 200000 >"$rdir/source.ail" 2>/dev/null || true
	[ -n "$(todos "$R/$p")" ] && has_todo=true
	if [ "$moved" = true ] && (cd "$R/$p" && q ailang check --package .); then
		chk_ok=true
	elif [ "$moved" = false ] && [ "$MODE" = parallel ] && [ "$has_todo" = false ] && (cd "$R/$p" && q ailang check --package .); then
		chk_ok=true
	fi
	(cd "$R/$p" && ailang verify --package . --strict --json >"$rdir/verify_strict.json" 2>"$rdir/verify_strict.err") || true
	(cd "$R/$p" && ailang test --allow-skips --json --package . >"$rdir/test.json" 2>"$rdir/test.err") || true
	sess_rel="agents/$id.raw"
	[ -f "$OUT/motoko_sessions/session_$RUN-$id.jsonl" ] && sess_rel="motoko_sessions/session_$RUN-$id.jsonl"
	task_slug=$(basename "$TASK" | sed 's/^task-//')
	$LIB index-rollout "$OUT/rollouts_index.jsonl" \
		"task_id=pkgpar_${task_slug}_s${k}_r${rd}_${p}" \
		"rollout_id=$id" \
		"stage=$k" \
		"round=$rd" \
		"package=$p" \
		"tier=$i" \
		"candidate=$cand" \
		"best_of_n=$max_c" \
		"model=${lane#*:}" \
		"executor=${lane%%:*}" \
		"prompt_version=$PI_PROMPT_VERSION" \
		"context_limit_tokens=$PI_CTX" \
		"check_passed=$chk_ok" \
		"has_todo_stub=$has_todo" \
		"checkpoint_moved=$moved" \
		"prompt_path=stage$k/$id.prompt" \
		"source_path=stage$k/rollouts/$id/source.ail" \
		"verify_json_path=stage$k/rollouts/$id/verify_strict.json" \
		"test_json_path=stage$k/rollouts/$id/test.json" \
		"session_jsonl_path=$sess_rel"
}

# attempt <k> <round> <pkg> <tier-index> [candidate=1] [max-candidates=1]: one package agent; prints ok | <reason>
attempt() {
	local k=$1 rd=$2 p=$3 i=$4 cand=${5:-1} max_c=${6:-1} lane id before after cls pf brief note dep dep_if self_src
	lane=$(echo $LADDER | cut -d' ' -f$((i + 1)))
	local RUN_SECS=""
	[ -n "$TIER_SECS" ] && RUN_SECS=$(echo $TIER_SECS | cut -d' ' -f$((i + 1)))
	id="$RUN-s$k-r$rd-$p-t$i"
	[ "$max_c" -gt 1 ] && id="$id-c$cand"
	brief=$(cat "$OUT/stage$k/brief-$p.txt")
	note=$(cat "$OUT/stage$k/note-$p.txt" 2>/dev/null)
	before=$(head_digest "$p")
	(cd "$R/$p" && q ailang lock --refresh-checkpoints)
	(cd "$R/$p" && q ailang pkg claim . --agent "$id")
	pf=$OUT/stage$k/$id.prompt
	{
		echo "You are one of several agents working in parallel on an AILANG monorepo at $R, each owning one package. $LAYOUT"
		echo "You own the package in $R/$p and may edit files only there; the other packages are read-only to you (you can read them). Do only your package's part, as your brief says."
		[ "$MODE" = parallel ] && echo "The lead has already written this change's interface: every new or changed exported type, signature and contract, with the body \`unreachable(\"todo: ...\")\` wherever code is still missing. Replace every todo body in your package with working code. You may add private helpers and new exports, but do not change or remove an exported signature or contract that exists now: that is a breaking change and is refused. The other packages' agents are filling in their own todo bodies at the same time as you, so a call into a dependency may still stop at a todo: write your code against its signature and contract, and do not wait for it. Do not run \`ailang lock --refresh-checkpoints\` yourself: your lock already holds the interface you build against, other packages may be half-way through checkpointing, and the harness refreshes every package once all agents finish."
		echo "$AILANG_NOTE"
		echo "Your dependencies resolve from checkpoints, and \`ailang lock --refresh-checkpoints\` has already picked up their latest ones. When your package is done, \`ailang check --package .\` must pass, and every requires/ensures in it must hold: the harness proves them with Z3 and refuses a body it refutes, and \`ailang verify <file>\` shows you the same check with a counterexample; then run \`ailang pkg checkpoint --agent $id\` in $R/$p. Your work counts only if that command succeeds."
		if [ "$INLINE_IFACE" = 1 ]; then
			dep_if=$($LIB dep-ifaces "$R" "$p" "$BIN" "$INLINE_IFACE_MAX_CHARS" 2>/dev/null)
			[ -n "$dep_if" ] && printf '\nDependency interfaces (compact signatures and requires/ensures contracts — use these exact types and contracts without guessing):\n```ailang\n%s\n```\n' "$dep_if"
		fi
		if [ "$INLINE_SELF" = 1 ]; then
			self_src=$($LIB self-stubs "$R" "$p" "$INLINE_SELF_MAX_CHARS" 2>/dev/null)
			[ -n "$self_src" ] && printf '\nYour package files in %s/ (current signatures, contracts, and todo stubs):\n```ailang\n%s\n```\n' "$p" "$self_src"
		fi
		printf '\nYour brief:\n%s\n' "$brief"
		[ -n "$note" ] && printf '\nAn earlier attempt at this package failed, and its edits were discarded:\n%s\n' "$note"
		printf '\nThe overall request, for context:\n%s\n' "$(cat "$TASK/requests/r$k.md")"
	} >"$pf"
	MK_PKG=$p MK_BEFORE=$before # read by the motoko lane (attempt runs in its own subshell)
	run_agent "$id" "$lane" "$R/$p" "$pf" ",\"stage\":$k,\"role\":\"worker\",\"round\":$rd,\"package\":\"$p\",\"tier\":$i,\"candidate\":$cand,\"best_of_n\":$max_c" \
		"$R/$p" "$ST/$NS/$p" "(regex #\"^$ST/leases/$NS/$p\\.json\")" >/dev/null
	case $lane in motoko:*) motoko_clean "$p" "$before" "$id" || return ;; esac
	(cd "$R/$p" && q ailang pkg release . --agent "$id")
	after=$(head_digest "$p")
	[ "${SAMPLE_ALL_G:-0}" = 1 ] && capture_rollout "$k" "$rd" "$p" "$i" "$cand" "$max_c" "$lane" "$id" "$before" "$after"
	# parallel mode: the work is the todo bodies, so a package with none left that compiles
	# needed no change (measured: Sonnet run, request 3, the lead briefed an untouched board)
	if [ "$after" = "$before" ] && [ "$MODE" = parallel ] && [ -z "$(todos "$R/$p")" ] && (cd "$R/$p" && q ailang check --package .); then
		rollback "$p" "$before" >/dev/null
		echo ok
		return
	fi
	if [ "$after" = "$before" ]; then
		echo "no green checkpoint (model ${lane#*:}). The package's state when it stopped: $( (cd "$R/$p" && ailang check --package . 2>&1) | grep -v '^20[0-9][0-9]/' | tail -15)"
		rollback "$p" "$before" >/dev/null
		return
	fi
	if [ "$MODE" != layered ] && [ -n "$(todos "$R/$p")" ]; then
		echo "left todo bodies (model ${lane#*:}): $(grep -rn 'unreachable("todo' "$R/$p" --include='*.ail' | head -5 | tr '\n' ' ')"
		revert "$p" "$before" >/dev/null
		return
	fi
	# A contract is part of the interface, and the registry validator refuses a package with one
	# Z3 refutes (PUB006). `pkg quality` runs the validator's own checks locally in under a second,
	# so a body that breaks its requires/ensures is refused here, with the counterexample.
	if refuted=$(cd "$R/$p" && ailang pkg quality --json --no-run . 2>/dev/null | python3 -c 'import json,sys; print(json.load(sys.stdin)["contracts"].get("counterexample") or 0)') && [ "$refuted" != 0 ]; then
		echo "contract refuted by Z3 (model ${lane#*:}): $( (cd "$R/$p" && for f in *.ail; do ailang verify "$f" 2>&1 | grep -A6 VIOLATION; done) | grep -v '^20[0-9][0-9]/' | head -20 | tr '\n' ' ')"
		revert "$p" "$before" >/dev/null
		return
	fi
	# the change's class, read in a package that depends on it directly (none: nothing can break)
	dep=$($LIB dependent "$R" "$p")
	if [ -n "$dep" ]; then
		(cd "$R/$dep" && ailang lock --refresh-checkpoints --dry-run --json >"$OUT/stage$k/$id.class.json" 2>"$OUT/stage$k/$id.class.err")
		if ! cls=$($LIB class "$OUT/stage$k/$id.class.json" "$NS/$p"); then
			# never read a missing report as "not breaking", and never charge it to the model
			echo "harness_error: class check for $p failed ($(tail -2 "$OUT/stage$k/$id.class.err" | tr '\n' ' '))" | tee -a "$OUT/HARNESS_ERROR"
			return
		fi
		if [ "$cls" = C ] && ! grep -qx "$p" "$OUT/stage$k/approved.txt" 2>/dev/null; then
			echo "unapproved breaking change (class C) by model ${lane#*:}: $(python3 -c 'import json,sys;d=json.load(open(sys.argv[1]));print([e.get("removed") for e in d["dependencies"] if e["name"]==sys.argv[2]])' "$OUT/stage$k/$id.class.json" "$NS/$p")"
			revert "$p" "$before" >/dev/null
			return
		fi
	fi
	rollback "$p" "$after" >/dev/null # drop edits made after the checkpoint
	echo ok
}

# escalate <k> <round> <pkg> <start-tier>: climb the ladder; records the tier that succeeded.
# When PILOT_BEST_OF_N > 1 and tier 0 is a local/mock lane (motoko/pi/mock), runs up to N
# independent candidates on tier 0 against the same starting checkpoint:
#   - PILOT_SAMPLE_ALL_G=0 (default Clause 4 inference mode): stops at the first candidate that
#     clears all deterministic gates (checkpoint, no todo, Z3 contracts, non-breaking).
#   - PILOT_SAMPLE_ALL_G=1 (Clause 2 full-group harvest mode, Z3-verified in
#     `clause2_selftrain_rules.ail::{fullGroupShouldContinue,selectGroupWinnerCandidate}`):
#     samples all N candidates from identical starting checkpoint $grp_before so k/N zero-variance
#     groups (4/4) are observed, then promotes the first passing checkpoint to HEAD.
escalate() {
	local k=$1 rd=$2 p=$3 i=$4 n lane exe max_c c tag_id res sample_all grp_before win_cand win_digest cand_after
	sample_all=${SAMPLE_ALL_G:-0}
	n=$(echo $LADDER | wc -w | tr -d ' ')
	while [ "$i" -lt "$n" ]; do
		lane=$(echo $LADDER | cut -d' ' -f$((i + 1)))
		exe=${lane%%:*}
		max_c=1
		if [ "$i" -eq 0 ] && [ "$BEST_OF_N" -gt 1 ]; then
			case $exe in motoko | pi | mock) max_c=$BEST_OF_N ;; esac
		fi
		grp_before=""
		win_cand=0
		win_digest=""
		if [ "$sample_all" = 1 ] && [ "$max_c" -gt 1 ]; then
			grp_before=$(head_digest "$p")
		fi
		c=1
		res=""
		while [ "$c" -le "$max_c" ]; do
			tag_id="$RUN-s$k-r$rd-$p-t$i"
			[ "$max_c" -gt 1 ] && tag_id="$tag_id-c$c"
			res=$(attempt "$k" "$rd" "$p" "$i" "$c" "$max_c")
			if [ "$max_c" -gt 1 ]; then
				log "stage $k round $rd: $p tier $i cand $c/$max_c -> ${res:0:120}"
			else
				log "stage $k round $rd: $p tier $i -> ${res:0:120}"
			fi
			echo "{\"stage\":$k,\"round\":$rd,\"package\":\"$p\",\"tier\":$i,\"candidate\":$c,\"best_of_n\":$max_c,\"result\":$(printf '%s' "$res" | python3 -c 'import json,sys;print(json.dumps(sys.stdin.read()))')}" >>"$OUT/escalations.jsonl"
			if [ "$res" = ok ]; then
				if [ "$sample_all" = 1 ] && [ "$max_c" -gt 1 ]; then
					cand_after=$(head_digest "$p")
					if [ "$win_cand" -eq 0 ]; then
						win_cand=$c
						win_digest=$cand_after
					fi
					if [ "$c" -lt "$max_c" ] && [ -n "$grp_before" ] && [ "$cand_after" != "$grp_before" ]; then
						revert "$p" "$grp_before" >/dev/null || { echo FAIL >"$OUT/stage$k/tier-$p.txt"; return 1; }
					fi
				else
					echo "$i" >"$OUT/stage$k/tier-$p.txt"
					return 0
				fi
			fi
			case $res in harness_error*) echo FAIL >"$OUT/stage$k/tier-$p.txt"; return 1 ;; esac
			# parallel mode: the lead wrote the interface. Models of every tier have rejected the same
			# lead-written signature (runs 3 and 5), so the refusal goes back to the lead, who may
			# change the interface or insist; the package then restarts at the cheapest tier.
			case $res in "unapproved breaking change"*)
				if [ "$MODE" = parallel ]; then
					{
						printf 'Package %s: its agent (tier %s) changed the interface you wrote, and the change was refused: %s\n' "$p" "$i" "$res"
						python3 -c 'import json,sys
d=[e for e in json.load(open(sys.argv[1]))["dependencies"] if e["name"]==sys.argv[2]]
for e in d: print("Your signatures it removed or changed:", "; ".join(e.get("removed") or []) or "none"); print("What it wrote instead:", "; ".join(e.get("added") or []) or "none")' "$OUT/stage$k/$tag_id.class.json" "$NS/$p" 2>/dev/null
						printf 'What the agent said at the end:\n%s\n\n' "$(tail -c 1500 "$OUT/agents/$tag_id.txt" 2>/dev/null)"
					} >"$OUT/stage$k/dispute-$p.txt"
					echo DISPUTE >"$OUT/stage$k/tier-$p.txt"
					return 1
				fi
				;;
			esac
			c=$((c + 1))
		done
		if [ "$win_cand" -gt 0 ]; then
			if [ -n "$win_digest" ] && [ "$win_digest" != "$(head_digest "$p")" ]; then
				revert "$p" "$win_digest" >/dev/null || { echo FAIL >"$OUT/stage$k/tier-$p.txt"; return 1; }
			fi
			echo "$i" >"$OUT/stage$k/tier-$p.txt"
			return 0
		fi
		printf '%s\n' "$res" | head -c 3000 >"$OUT/stage$k/note-$p.txt"
		i=$((i + 1))
	done
	echo FAIL >"$OUT/stage$k/tier-$p.txt"
	return 1
}

# lead <k> <round> <prompt-extra>: writes briefs and approvals; returns 1 if no usable JSON
lead() {
	local k=$1 rd=$2 extra=$3 p names layers
	local pf=$OUT/stage$k/lead-r$rd.prompt tag="s$k-lead-r$rd"
	names=$(pkgs | sed 's/ *$//; s/ /, /g')
	if [ "$ARM" = M ] || [ "$ARM" = F ]; then
		lead_write "$k" "$rd" "$names" "$extra"
		return
	fi
	layers=$($LIB waves "$R" "$APP" | sed 's/ / and /g' | tr '\n' ';' | sed 's/;$//; s/;/; then /g')
	[ "$ARM" = F ] && layers="all of them at the same time; the interface written in round 1 is checkpointed"
	{
		echo "You are the lead of a team of package agents changing an AILANG monorepo at $R. Read it; you cannot edit files. $LAYOUT"
		echo "$AILANG_NOTE"
		echo "Each package agent sees only its brief and the request. Agents run in layers, in this order: $layers (packages in one layer run in parallel). A dependent builds against the checkpoint its dependency produced in an earlier layer, so a brief must state the exact exported names, types and signatures the package must provide, and those it may use from its dependencies. Write briefs only for packages that must change. A package you do not brief is re-checkpointed automatically against its dependencies' new checkpoints; if it no longer compiles against them, it needed a brief. A change that removes or changes an exported signature is a breaking change and is refused unless you approve it for that package."
		printf '%s\n' "$extra"
		echo "Reply with only a JSON object: {\"briefs\": {\"<package>\": \"<brief>\", ...}, \"approve_breaking\": [\"<package>\", ...]}. Package names are $names."
		printf '\nThe request:\n%s\n' "$(cat "$TASK/requests/r$k.md")"
	} >"$pf"
	log "stage $k round $rd: lead $LEAD"
	run_agent "$tag" "$LEAD" "$R" "$pf" ",\"stage\":$k,\"role\":\"lead\",\"round\":$rd" >/dev/null
	$LIB leadjson "$OUT/agents/$tag.txt" "$OUT/stage$k/lead-r$rd.json" || { log "lead reply has no JSON object"; return 1; }
	take_briefs "$k" "$rd"
}

# take_briefs <k> <round>: approvals and briefs from the lead's JSON; todo-r<round>.txt lists the briefed
take_briefs() {
	local k=$1 rd=$2 p
	$LIB get "$OUT/stage$k/lead-r$rd.json" '"\n".join(d.get("approve_breaking", []))' >>"$OUT/stage$k/approved.txt"
	$LIB get "$OUT/stage$k/lead-r$rd.json" "' '.join(sorted(set(d.get('briefs', {})) - set('$(pkgs)'.split())))" | grep . | sed 's/^/lead briefed unknown packages (ignored): /' | while read -r l; do log "$l"; done
	: >"$OUT/stage$k/todo-r$rd.txt"
	for p in $(pkgs); do
		$LIB get "$OUT/stage$k/lead-r$rd.json" "d.get('briefs', {}).get('$p', '')" >"$OUT/stage$k/brief-$p.next"
		if [ -s "$OUT/stage$k/brief-$p.next" ] && [ "$(cat "$OUT/stage$k/brief-$p.next")" != "" ]; then
			mv "$OUT/stage$k/brief-$p.next" "$OUT/stage$k/brief-$p.txt"
			echo "$p" >>"$OUT/stage$k/todo-r$rd.txt"
		else rm -f "$OUT/stage$k/brief-$p.next"; fi
	done
}

# lead_write <k> <round> <names> <extra>: a lead that may edit the packages. Arm F, round 1: it
# writes the interface (types, signatures, contracts, todo bodies). Arm M, every round: it first
# chooses a mode: solo (it does the work itself), parallel (the interface, then every briefed
# package at once) or layered (briefs only, packages in dependency layers). Its edits are
# checkpointed with stubsync; the harness re-runs stubsync and gives the lead one more call if it
# fails. Sets $OUT/stage<k>/mode-r<round>.txt. Returns 1 if there is nothing usable.
lead_write() {
	local k=$1 rd=$2 names=$3 extra=$4 res mode
	local pf=$OUT/stage$k/lead-r$rd.prompt tag="s$k-lead-r$rd"
	{
		echo "You are the lead of a team of package agents changing an AILANG monorepo at $R. $LAYOUT"
		echo "$AILANG_NOTE"
		if [ "$ARM" = M ]; then
			echo "You decide how this round's work is done, and you may edit any package. Choose one mode:"
			echo "- solo: you make the whole change yourself, and brief no one."
			echo "- parallel: you write the change's interface (below), then every package you brief fills in its own todo bodies, all at the same time."
			echo "- layered: you edit nothing and only brief; package agents run in dependency layers ($($LIB waves "$R" "$APP" | sed 's/ / and /g' | tr '\n' ';' | sed 's/;$//; s/;/; then /g')), each building against the checkpoints of the layers before."
			echo "Package agents run a cheaper, slower model than you, about a twentieth of your price per token; your own work is the most expensive part of the team's cost, and agents that run at the same time save wall-clock time."
			case $OBJECTIVE in
			cost) echo "The team's objective is the lowest cost. Wall-clock time does not matter, as long as the request is done right." ;;
			speed) echo "The team's objective is the shortest wall-clock time to a correct result. Cost does not matter." ;;
			balanced) echo "Choose the mode that gets this request right at the lowest cost and time." ;;
			esac
		else
			echo "You design the change and write its interface; package agents write the code, all at the same time."
		fi
		echo "Writing an interface: add or change every exported type, function signature and contract (requires/ensures) the change needs, and give every NEW function the body \`unreachable(\"todo: <what it must do>\")\` (\`unreachable: string -> a\` type-checks anywhere). Type definitions and constants are interface: write them in full. Contracts are checked: after each package agent finishes, the harness proves its requires/ensures with Z3 and refuses a body Z3 refutes, so an ensures that says what a function must return (a range, a length, a relation to its inputs) is a brief that checks itself. Never replace a working body with a todo: where an existing function must change, keep its body and either put a todo only in the new branch (for example \`if <new case> then unreachable(\"todo: ...\") else <the existing code>\`) or leave the body as it is and say in that package's brief what must change. Do not write the new bodies yourself: the package agents do."
		echo "Dependents build against their dependencies' checkpoints, not their files. If you edit anything, run \`stubsync\` (on your PATH) afterwards: it checkpoints every package, dependencies first, and stops at the first one that does not compile. Your edits count only once stubsync succeeds."
		printf '%s\n' "$extra"
		if [ "$ARM" = M ]; then
			echo "Then reply with only a JSON object: {\"mode\": \"solo\" | \"parallel\" | \"layered\", \"briefs\": {\"<package>\": \"<brief>\", ...}, \"approve_breaking\": [\"<package>\", ...]}. Brief only packages that must change (none in solo mode). Each package agent sees only its brief, the request and the code. In layered mode a brief must state the exact exported names, types and signatures the package must provide and may use; a change that removes or changes an exported signature is refused unless you approve it for that package. In parallel mode a package agent may not change an exported signature or contract you wrote. Package names are $names."
		else
			echo "Then reply with only a JSON object: {\"briefs\": {\"<package>\": \"<brief>\", ...}}, one brief for each package with todo bodies to fill in or bodies to change. Each package agent sees only its brief, the request and the code: say what its bodies must do beyond what the signatures and contracts already say. A package agent may not change an exported signature or contract you wrote. Package names are $names."
		fi
		printf '\nThe request:\n%s\n' "$(cat "$TASK/requests/r$k.md")"
	} >"$pf"
	log "stage $k round $rd: lead $LEAD (writes)"
	run_agent "$tag" "$LEAD" "$R" "$pf" ",\"stage\":$k,\"role\":\"lead\",\"round\":$rd" "$R" "$W/store" >/dev/null
	$LIB leadjson "$OUT/agents/$tag.txt" "$OUT/stage$k/lead-r$rd.json" 2>/dev/null
	if ! res=$("$W/bin/stubsync" 2>&1) || [ ! -f "$OUT/stage$k/lead-r$rd.json" ]; then
		log "stage $k: the lead's edits do not compile or its reply has no JSON; one more lead call"
		{
			printf 'Your round is not finished. stubsync says:\n%s\n\n' "$res"
			echo "Fix it, run stubsync until it succeeds, and reply with only the JSON object."
			echo
			cat "$pf"
		} >"$pf.fix"
		run_agent "$tag-fix" "$LEAD" "$R" "$pf.fix" ",\"stage\":$k,\"role\":\"lead\",\"round\":$rd" "$R" "$W/store" >/dev/null
		$LIB leadjson "$OUT/agents/$tag-fix.txt" "$OUT/stage$k/lead-r$rd.json" 2>/dev/null
		res=$("$W/bin/stubsync" 2>&1) || { log "stage $k: the lead's edits still do not compile: $(printf '%s' "$res" | head -3 | tr '\n' ' ')"; return 1; }
		[ -f "$OUT/stage$k/lead-r$rd.json" ] || { log "lead reply has no JSON object"; return 1; }
	fi
	mode=parallel
	[ "$ARM" = M ] && mode=$($LIB get "$OUT/stage$k/lead-r$rd.json" "d.get('mode', '')")
	case $mode in solo | parallel | layered) ;; *)
		log "stage $k round $rd: lead chose no valid mode ($mode); running it as layered"
		mode=layered ;;
	esac
	echo "$mode" >"$OUT/stage$k/mode-r$rd.txt"
	log "stage $k round $rd: mode $mode; todo bodies in: $(todos | sed "s#^$R/##; s#/.*##" | sort -u | tr '\n' ' ')"
	take_briefs "$k" "$rd"
}

# cascade <k> <pkg...>: bring each package (dependencies first) onto its dependencies' latest
# checkpoints: refresh the lock and, if it changed, re-checkpoint with no agent. A package that
# no longer compiles needed a brief: its errors go to $OUT/stage<k>/cascade.txt; returns 1.
cascade() {
	local k=$1 p st
	shift
	for p in "$@"; do
		(cd "$R/$p" && ailang lock --refresh-checkpoints --dry-run --json >"$OUT/stage$k/cascade-$p.json" 2>"$OUT/stage$k/cascade-$p.err")
		st=$($LIB stale "$OUT/stage$k/cascade-$p.json") || {
			echo "harness_error: cascade dry run for $p failed: $st $(tail -2 "$OUT/stage$k/cascade-$p.err" | tr '\n' ' ')" | tee -a "$OUT/HARNESS_ERROR" >&2
			return 1
		}
		[ "$st" = current ] && continue
		cp "$R/$p/ailang.lock" "$OUT/stage$k/cascade-$p.lock"
		(cd "$R/$p" && q ailang lock --refresh-checkpoints)
		if (cd "$R/$p" && q ailang pkg checkpoint --agent harness-cascade); then
			log "stage $k: cascade re-checkpointed $p"
			continue
		fi
		# keep the package on the lock its HEAD was built with, so the next round sees it stale again
		cp "$OUT/stage$k/cascade-$p.lock" "$R/$p/ailang.lock"
		log "stage $k: cascade: $p no longer compiles against its dependencies' new checkpoints"
		printf 'Package %s was not briefed, and no longer compiles against its dependencies'"'"' new checkpoints:\n%s\n' "$p" \
			"$( (cd "$R/$p" && ailang check --package . 2>&1) | grep -v '^20[0-9][0-9]/' | tail -12)" >>"$OUT/stage$k/cascade.txt"
		return 1
	done
}

arm_d_stage() {
	local k=$1 t0 rd vis=false wave waves w p start ok extra="" done_pkgs tiers
	t0=$(now)
	for rd in $(seq 1 "$ROUNDS"); do
		[ $(($(now) - t0)) -ge "$STAGE_SECS" ] && break
		lead "$k" "$rd" "$extra" || break
		MODE=layered
		[ "$ARM" = F ] && MODE=parallel
		[ -f "$OUT/stage$k/mode-r$rd.txt" ] && MODE=$(cat "$OUT/stage$k/mode-r$rd.txt")
		ok=true done_pkgs=""
		rm -f "$OUT/stage$k/cascade.txt"
		waves=$($LIB waves "$R" "$APP")
		[ "$MODE" = layered ] || waves=$(pkgs) # an interface is checkpointed: every package agent at once
		for w in $(seq 1 "$(printf '%s\n' "$waves" | wc -l | tr -d ' ')"); do
			wave=$(printf '%s\n' "$waves" | sed -n "${w}p")
			# every package below this layer must sit on its dependencies' latest checkpoints first
			cascade "$k" $done_pkgs || { ok=false; break; }
			for p in $wave; do
				grep -qx "$p" "$OUT/stage$k/todo-r$rd.txt" || continue
				start=0
				if [ -f "$OUT/stage$k/tier-$p.txt" ]; then # redo: one tier above the last success
					start=$(cat "$OUT/stage$k/tier-$p.txt")
					case $start in FAIL) start=99 ;; DISPUTE) start=0 ;; *) start=$((start + 1)) ;; esac
				fi
				if [ -n "$PI_MODELS$MK_MODELS" ] && [ "$LOCAL_CONCURRENCY" -gt 0 ]; then
					while [ "$(jobs -p | wc -l | tr -d ' ')" -ge "$LOCAL_CONCURRENCY" ]; do sleep 1; done
				fi
				escalate "$k" "$rd" "$p" "$start" &
			done
			wait
			[ -f "$OUT/HARNESS_ERROR" ] && { log "HARNESS ERROR, run invalid: $(cat "$OUT/HARNESS_ERROR")"; $LIB summary "$OUT" >/dev/null; exit 3; }
			done_pkgs="$done_pkgs $wave"
		done
		$ok && { cascade "$k" $done_pkgs || ok=false; }
		[ -f "$OUT/HARNESS_ERROR" ] && { log "HARNESS ERROR, run invalid: $(cat "$OUT/HARNESS_ERROR")"; $LIB summary "$OUT" >/dev/null; exit 3; }
		for p in $(pkgs); do
			[ "$(cat "$OUT/stage$k/tier-$p.txt" 2>/dev/null)" = FAIL ] && { ok=false; log "stage $k: $p failed at the top of the ladder"; }
		done
		disputes=$(cat "$OUT/stage$k"/dispute-*.txt 2>/dev/null)
		rm -f "$OUT/stage$k"/dispute-*.txt
		[ -n "$disputes" ] && { ok=false; log "stage $k round $rd: interface disputed by $(printf '%s\n' "$disputes" | grep -o '^Package [a-z0-9_]*' | cut -d' ' -f2 | tr '\n' ' ')"; }
		if [ -z "$disputes" ] && visible "$k" "$OUT/stage$k/visible-r$rd.txt"; then vis=true; break; fi
		[ -n "$disputes" ] && visible "$k" "$OUT/stage$k/visible-r$rd.txt"
		extra=$(printf '\nThis is integration round %s. The briefs so far ran, but the result is wrong.\n%s\nThe program'"'"'s answers to the request'"'"'s example:\n%s\nPackages that changed in earlier rounds, and the ladder tier that succeeded (0 is the cheapest, FAIL means every tier failed): %s\n%s\nGive new briefs only for the packages that must redo work. A package you name is redone one tier higher, except a disputed one, which restarts at tier 0.\n' \
			"$((rd + 1))" "$(cat "$OUT/stage$k/cascade.txt" 2>/dev/null)" "$(head -c 3000 "$OUT/stage$k/visible-r$rd.txt")" \
			"$(for p in $(pkgs); do [ -f "$OUT/stage$k/tier-$p.txt" ] && printf '%s=%s ' "$p" "$(cat "$OUT/stage$k/tier-$p.txt")"; done)" \
			"$([ -n "$disputes" ] && printf '\nPackage agents disputed the interface you wrote (DISPUTE above). If an agent is right, change the interface yourself, run stubsync, and brief the package again. If it is not, brief it again and say why the interface stands.\n%s\n' "$disputes")")
	done
	tiers=$(for p in $(pkgs); do [ -f "$OUT/stage$k/tier-$p.txt" ] && printf '"%s":"%s",' "$p" "$(cat "$OUT/stage$k/tier-$p.txt")"; done | sed 's/,$//')
	stage_record "$k" "$t0" "$rd" "$vis" ",\"tiers\":{$tiers}"
}

LANG_VER=$("$BIN" version 2>/dev/null | head -1)
HARNESS_PROFILE="default"
if [ -n "$MK_MODELS" ]; then
	HARNESS_PROFILE="motoko:$MOTOKO_PROFILE"
elif [ -n "$PI_MODELS" ]; then
	HARNESS_PROFILE="pi:lean"
fi
$LIB provenance "$OUT/run_provenance.json" \
	"language_version=$LANG_VER" \
	"prompt_version=$PI_PROMPT_VERSION" \
	"harness_profile=$HARNESS_PROFILE" \
	"arm=$ARM" \
	"run=$RUN" \
	"task=$(basename "$TASK")" \
	"stages=$STAGES" \
	"lead=$LEAD" \
	"ladder=$LADDER" \
	"best_of_n=$BEST_OF_N" \
	"sample_all_g=$SAMPLE_ALL_G" \
	"inline_iface=$INLINE_IFACE" \
	"inline_self=$INLINE_SELF" \
	"local_concurrency=$LOCAL_CONCURRENCY"
log "pilot arm $ARM run $RUN task $(basename "$TASK") stages $STAGES; ailang $BIN ($LANG_VER); out $OUT; best_of_n=$BEST_OF_N sample_all_g=$SAMPLE_ALL_G inline_iface=$INLINE_IFACE inline_self=$INLINE_SELF"
[ "$ARM" = M ] && log "objective $OBJECTIVE; lead $LEAD; ladder $LADDER"
for k in $(echo "$STAGES" | tr ',' ' '); do
	mkdir -p "$OUT/stage$k"
	new_packages "$k"
	set_layout
	if [ "$ARM" = A ]; then arm_a_stage "$k"; else arm_d_stage "$k"; fi
done
$LIB summary "$OUT" | tee -a "$LOG"
