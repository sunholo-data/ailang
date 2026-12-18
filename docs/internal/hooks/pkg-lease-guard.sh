#!/bin/bash
# pkg-lease-guard.sh — a PreToolUse hook template that keeps an agent's file
# writes inside the package it has leased (M-PKG-PARALLEL-AGENTS C3).
#
# Leases are advisory records (`ailang pkg claim | release | claims`). This
# hook is how an agent harness honours them; AILANG itself does not enforce
# them. It is a TEMPLATE: copy it, review it, install it per agent.
#
# What it blocks (exit 2, reason on stderr — Claude Code shows the reason to
# the model and cancels the tool call):
#   1. a write into a package that another agent holds a live lease on;
#   2. when this agent holds at least one live lease in the checkout, a write
#      outside the files its leased package(s) own.
# Ownership is the nearest enclosing ailang.toml: a package owns its directory
# minus every nested package (packages/<child>/ belongs to the child). A file
# under no ailang.toml is outside every package, so rule 2 blocks it too;
# allow such paths with PKG_LEASE_GUARD_ALLOW. Anything else is allowed,
# including every write by an agent that holds no lease.
#
# Environment:
#   AILANG_AGENT_ID        this agent's ID, the same one passed to
#                          `ailang pkg claim --agent`. Unset: rule 2 is off,
#                          and every live lease counts as another agent's.
#   PKG_LEASE_GUARD_ALLOW  optional ':'-separated absolute path prefixes that
#                          are always writable (scratch dirs, changelog dir).
#   AILANG_BIN             the ailang binary (default: ailang on PATH).
#
# Requires jq or python3 to read JSON. With neither, or when
# `ailang pkg claims` fails, the hook blocks and says why: a guard that cannot
# decide does not silently allow.
#
# Install (Claude Code), in the agent's .claude/settings.json:
#   {
#     "hooks": {
#       "PreToolUse": [{
#         "matcher": "Edit|Write|MultiEdit|NotebookEdit",
#         "hooks": [{ "type": "command",
#                     "command": "AILANG_AGENT_ID=agent-a /abs/path/pkg-lease-guard.sh" }]
#       }]
#     }
#   }
# then `ailang pkg claim <pkg> --agent agent-a` before editing, and
# `ailang pkg commit -m <msg> --agent agent-a` to commit only that package.
#
# pi: pi has no shell PreToolUse hook. Install the same check as a pi
# extension that, on a tool_call for its edit/write tools, pipes
#   {"tool_name":"Write","tool_input":{"file_path":"<path>"},"cwd":"<cwd>"}
# into this script and blocks the call (returning the stderr text) when it
# exits 2. The decision logic stays here, in one place.
#
# Compatible with macOS bash 3.2: no associative arrays, no ${v,,}.

set -u

AILANG_BIN="${AILANG_BIN:-ailang}"
AGENT="${AILANG_AGENT_ID:-}"

block() {
	echo "pkg-lease-guard: $*" >&2
	exit 2
}

input=$(cat)

# json_query <json> <program>: run a small query with jq, else python3.
# Programs: tool, path, cwd (hook input); holder <dir>, mine <agent> (claims).
json_query() {
	_json=$1
	_what=$2
	_arg=${3:-}
	if command -v jq >/dev/null 2>&1; then
		case "$_what" in
		tool) printf '%s' "$_json" | jq -r '.tool_name // empty' ;;
		path) printf '%s' "$_json" | jq -r '.tool_input.file_path // .tool_input.notebook_path // empty' ;;
		cwd) printf '%s' "$_json" | jq -r '.cwd // empty' ;;
		holder) printf '%s' "$_json" | jq -r --arg d "$_arg" '.[] | select(.live and .package_dir == $d) | .agent' ;;
		mine) printf '%s' "$_json" | jq -r --arg a "$_arg" '.[] | select(.live and .agent == $a) | .package_dir' ;;
		esac
		return $?
	fi
	if command -v python3 >/dev/null 2>&1; then
		printf '%s' "$_json" | python3 -c '
import json, sys
what, arg = sys.argv[1], sys.argv[2]
d = json.load(sys.stdin)
ti = d.get("tool_input", {}) if isinstance(d, dict) else {}
if what == "tool": print(d.get("tool_name", ""))
elif what == "path": print(ti.get("file_path") or ti.get("notebook_path") or "")
elif what == "cwd": print(d.get("cwd", ""))
elif what == "holder":
    for l in d:
        if l.get("live") and l.get("package_dir") == arg: print(l.get("agent", ""))
elif what == "mine":
    for l in d:
        if l.get("live") and l.get("agent") == arg: print(l.get("package_dir", ""))
' "$_what" "$_arg"
		return $?
	fi
	block "needs jq or python3 to read the tool call; install one, or remove this hook"
}

tool=$(json_query "$input" tool) || block "could not parse the hook input"
case "$tool" in
Edit | Write | MultiEdit | NotebookEdit) ;;
*) exit 0 ;;
esac

file=$(json_query "$input" path) || block "could not parse the hook input"
[ -n "$file" ] || exit 0
case "$file" in
/*) ;;
*)
	base=$(json_query "$input" cwd)
	[ -n "$base" ] || base=$PWD
	file="$base/$file"
	;;
esac

# The nearest existing directory, symlinks resolved (lease records store
# resolved package directories).
start=$(dirname "$file")
while [ ! -d "$start" ]; do
	start=$(dirname "$start")
done
start=$(cd "$start" && pwd -P) || block "cannot resolve $(dirname "$file")"

# Nearest enclosing ailang.toml = the owning package.
owner=""
d=$start
while :; do
	if [ -f "$d/ailang.toml" ]; then
		owner=$d
		break
	fi
	[ "$d" = "/" ] && break
	d=$(dirname "$d")
done

# stderr kept apart: the binary may log startup notices there.
errf=$(mktemp "${TMPDIR:-/tmp}/pkg-lease-guard.XXXXXX") || block "mktemp failed"
claims=$("$AILANG_BIN" pkg claims --json "$start" 2>"$errf")
rc=$?
errtxt=$(cat "$errf")
rm -f "$errf"
[ $rc -eq 0 ] || block "\`ailang pkg claims --json $start\` failed (exit $rc): $errtxt"

if [ -n "$owner" ]; then
	holders=$(json_query "$claims" holder "$owner") || block "could not parse \`ailang pkg claims --json\`"
	old_ifs=$IFS
	IFS='
'
	for h in $holders; do
		if [ "$h" != "$AGENT" ]; then
			block "$file is in the package at $owner, which is leased to $h. Edit only the package you claimed (\`ailang pkg claims\` lists the leases)."
		fi
	done
	IFS=$old_ifs
fi

[ -n "$AGENT" ] || exit 0
mine=$(json_query "$claims" mine "$AGENT") || block "could not parse \`ailang pkg claims --json\`"
[ -n "$mine" ] || exit 0

if [ -n "$owner" ]; then
	# Newline-separated list; package dirs may hold spaces, so no word split.
	old_ifs=$IFS
	IFS='
'
	for m in $mine; do
		if [ "$m" = "$owner" ]; then
			IFS=$old_ifs
			exit 0
		fi
	done
	IFS=$old_ifs
fi

if [ -n "${PKG_LEASE_GUARD_ALLOW:-}" ]; then
	old_ifs=$IFS
	IFS=:
	for prefix in $PKG_LEASE_GUARD_ALLOW; do
		case "$file" in
		"$prefix"/* | "$prefix") IFS=$old_ifs; exit 0 ;;
		esac
	done
	IFS=$old_ifs
fi

where="in no package"
[ -n "$owner" ] && where="in the package at $owner"
block "$file is $where, outside the package(s) $AGENT has claimed: $(echo "$mine" | tr '\n' ' '). Claim that package first (\`ailang pkg claim <pkg> --agent $AGENT\`), or release yours."
