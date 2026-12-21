#!/bin/bash
# Bash 3.2. Source for mc_agy_directive or run this file. No agy call.
# Lint the raw role directive, never the preamble (it names forbidden roots).
mc_agy_directive() {
  local op=${1-} ws= model= file= route=subscription root gc gm
  local idle_minutes=10
  local -a ack=()
  local usage='usage: agy-directive.sh preamble|lint --workspace ABS --model MODEL [--allow-exec ABS ...] [FILE for lint]'
  if [ "$#" -gt 0 ]; then shift; fi
  while [ "$#" -ge 2 ]; do
    case "$1" in
      --workspace) ws=$2 ;;
      --model) model=$2 ;;
      --allow-exec) [[ $op = lint && $2 = /* && $2 != / ]] || break; ack+=("$2") ;;
      *) break ;;
    esac
    shift 2
  done
  if [[ $op = lint && $# = 1 && $1 != -* ]]; then
    file=$1
    [[ -f $file && -r $file ]] || { echo "agy-directive: unreadable $file" >&2; return 2; }
  elif [[ $op != preamble || $# != 0 ]]; then
    echo "$usage" >&2; return 2
  fi
  root=${AILANG_AGY_HOME_ROOT:-${HOME-}/.ailang/state/agy}
  if [[ $ws != /* || $root != /* || -z $model || $model = -* || $model = agy:* ||
        ( -z ${HOME-} && -z ${AILANG_AGY_HOME_ROOT-} ) ]]; then
    echo "$usage (absolute home root required)" >&2; return 2
  fi
  case "$model" in api/*) route=apikey ;; esac
  if command -v go >/dev/null 2>&1; then
    gc=$(GOTOOLCHAIN=local go env GOCACHE) && gm=$(GOTOOLCHAIN=local go env GOMODCACHE) || {
      echo 'agy-directive: go env failed' >&2; return 2
    }
  else
    gc=${GOCACHE-}; gm=${GOMODCACHE-}
  fi
  # Resolve existing symlinks even for a not-yet-created tmp or checkpoint.
  python3 -I -B -S - "$op" "$ws" "$root/$route/tmp" "$gc" "$gm" "$file" "$idle_minutes" ${ack[@]+"${ack[@]}"} <<'PY'
import os, re, sys

op, workspace, temp, gc, gm, file, idle_minutes, *allowed = sys.argv[1:]
def physical(path):
    return os.path.realpath(os.path.normpath(path))

ws, tmp = physical(workspace), physical(temp)
caches = [physical(p) for p in (gc, gm) if p.startswith("/")]
roots = [ws, tmp] + caches
if "/" in roots or any("\n" in p for p in roots):
    print("agy-directive: unsafe root", file=sys.stderr)
    sys.exit(2)
if op == "preamble":
    print(f"""AGY FILE BOUNDARY (applies throughout this run)
One refused tool call ends the whole run as a failure.
Read and write only inside the workspace ({ws}), $TMPDIR ({tmp}/) or the Go build and module caches ({', '.join(caches) or 'none identified'}).
The shell is sandboxed too. Never try a shell read of an outside path.
Keep scratch and checkpoints in $TMPDIR or the workspace, never /tmp, /private/tmp or agy's own brain/scratch directory.
You may execute a binary by absolute path. Do not read or list outside paths.
Never request unsandboxed execution.
If a needed input is outside these roots, stop and report it in your final message without trying to access it.
One tool call with no agy stream output for about {idle_minutes} minutes fails the run.
Shell output and heartbeats do not count. Keep each shell call under 7 minutes.
Skip gates that may reach this budget. List them in your final message for the controller to run.""")
    sys.exit(0)

# Keep the spelling for diagnostics and exact acknowledgements. No shell expansion.
token = re.compile(r"""(?:^|:(?!//)|[\s`'"(<\[{;,=|>&])(\.\./[^\s`'"()<>\[\]{}:;,|&]*|(?:~|\$HOME|\$\{HOME\}|\$TMPDIR|\$\{TMPDIR\})?/[^\s`'"()<>\[\]{}:;,|&]+)""")
bad = False
with open(file, encoding="utf-8") as directive:
    for line in directive:
        for raw in token.findall(line):
            path = raw if raw.endswith(("/.", "/..")) else raw.rstrip(".!?")
            if path in allowed and ".." not in path.split("/"):
                continue
            expanded = re.sub(r"^\$(?:TMPDIR|\{TMPDIR\})(?=/)", lambda _: tmp, path)
            # agy's terminal starts in the workspace. Resolve parent-relative
            # paths physically, including symlinks followed by "..".
            if expanded.startswith("../") or (
                expanded.startswith("/") and ".." not in expanded.split("/")
            ):
                resolved = os.path.realpath(os.path.join(ws, expanded))
                if any(resolved == r or resolved.startswith(r + "/") for r in roots):
                    continue
            print("agy-outside: " + path)
            bad = True
sys.exit(3 if bad else 0)
PY
}

if [[ ${BASH_SOURCE[0]} = "$0" ]]; then
  mc_agy_directive "$@"
fi
