#!/bin/bash
# Allocate a validated temporary path through PATH-resolved mktemp.
# Use T=$(mc_test_mktemp_d label) || exit 1 (or || return 1), including for files.
# Never use local T=$(…): it masks the status. An exit inside $(…) leaves only the subshell.

mc_test_mktemp_d() {
  _mc_test_mktemp d "$@"
}

mc_test_mktemp_f() {
  _mc_test_mktemp f "$@"
}

_mc_test_mktemp() {
  local kind="$1" label="$2" parent="${3:-${TMPDIR:-/tmp}}"
  local path rc=0 reason physical caller
  set -- "${parent%/}/$label.XXXXXX"
  if [ "$kind" = d ]; then set -- -d "$@"; fi
  path=$(mktemp "$@" 2>/dev/null) || rc=$?

  if [ "$rc" -ne 0 ]; then
    reason="mktemp failed (rc=$rc)"
  elif [ -z "$path" ]; then
    reason="empty mktemp output"
  elif [ "$kind" = d ]; then
    if [ ! -d "$path" ] ||
       ! physical=$(CDPATH="" cd -- "$path" 2>/dev/null && pwd -P 2>/dev/null) ||
       ! caller=$(pwd -P 2>/dev/null); then
      reason="not an existing directory: $path"
    elif [ "$physical" = "$caller" ]; then
      reason="resolves to the caller directory: $path"
    else
      printf '%s\n' "$physical"
      return 0
    fi
  elif [ ! -f "$path" ]; then
    reason="not an existing regular file: $path"
  else
    printf '%s\n' "$path"
    return 0
  fi

  # Keep the diagnostic on one line even if mktemp prints a malformed multiline path.
  printf 'FATAL: mc_test_mktemp_%s %s: %s\n' "$kind" "${label//$'\n'/\\n}" "${reason//$'\n'/\\n}" >&2
  return 1
}
