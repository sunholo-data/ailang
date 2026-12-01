#!/bin/bash
# Exercise the allocator and the suites that used its returned path for Git or cleanup.
# Usage: test_mktemp_guard.sh [ARM [candidate tools/launchd dir for a mutation drill]]
set -uo pipefail

here=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P) || exit 1
# shellcheck source=tools/launchd/lib/test-tmp.sh
. "$here/lib/test-tmp.sh" || exit 1
repo=$(CDPATH="" cd -- "$here/../.." && pwd -P) || exit 1
selected=${1:-}
target=$(CDPATH="" cd -- "${2:-$here}" && pwd -P) || exit 1

tmp_root=$(CDPATH="" cd -- /tmp && pwd -P) || exit 1
lab=$(mc_test_mktemp_d mktemp-guard "$tmp_root") || exit 1
case "$lab" in
  "$repo"|"$repo"/*) echo "FATAL: guard lab is inside the checkout: $lab" >&2; exit 1 ;;
  "$tmp_root"/*) ;;
  *) echo "FATAL: guard lab is outside physical /tmp: $lab" >&2; exit 1 ;;
esac
trap 'rm -rf "${lab:?}"' EXIT

note() { failure="${failure:+$failure, }$1"; }

clean_env() {
  local child_path="$1"
  shift
  /usr/bin/env -i PATH="$child_path" HOME="$case_dir/home" TMPDIR="$case_dir/tmp" LC_ALL=C "$@"
}

write_shim() {
  cat > "$case_dir/bin/mktemp" <<'SH' || return 1
#!/bin/bash
case "$GUARD_MODE" in
  status) printf 'invoked\n' >> "$GUARD_COUNTER" || exit 2; exit 1 ;;
  empty) printf '\n' ;;
  missing) printf '%s\n' "$GUARD_SENTINEL/missing" ;;
  cwd) printf '%s/.\n' "$GUARD_SENTINEL" ;;
  directory) printf '%s\n' "$GUARD_SENTINEL" ;;
  *) exit 2 ;;
esac
SH
  chmod +x "$case_dir/bin/mktemp"
}

record_git() {
  local dest="$1" name="$2" rc=0
  shift 2
  clean_env "$PATH" git -C "$repo" "$@" > "$dest/$name.out" 2> "$dest/$name.err" || rc=$?
  printf '%s\n' "$rc" > "$dest/$name.rc" || return 1
  case "$name:$rc" in
    head:0|origin-dev:0)
      [ -s "$dest/$name.out" ] && [ ! -s "$dest/$name.err" ] && return 0 ;;
    email:0)
      [ ! -s "$dest/$name.err" ] && return 0 ;;
    email:1)
      [ ! -s "$dest/$name.out" ] && [ ! -s "$dest/$name.err" ] && return 0 ;;
    origin-dev:128)
      [ ! -s "$dest/$name.out" ] &&
        [ "$(cat "$dest/$name.err")" = 'fatal: Needed a single revision' ] && return 0 ;;
  esac
  note "git observation $name failed (rc=$rc) $(head -n 1 "$dest/$name.err")"
  return 1
}

snapshot() {
  local dest="$1"
  mkdir -p "$dest/git" || return 1
  if [ -d "$sentinel" ] && [ ! -L "$sentinel" ]; then
    printf 'directory\n' > "$dest/sentinel" || return 1
    find "$sentinel" -print | LC_ALL=C sort >> "$dest/sentinel" || return 1
  elif [ -e "$sentinel" ] || [ -L "$sentinel" ]; then
    printf 'replaced\n' > "$dest/sentinel" || return 1
  else
    printf 'missing\n' > "$dest/sentinel" || return 1
  fi
  record_git "$dest/git" head rev-parse --verify HEAD &&
    record_git "$dest/git" email config --local --get user.email &&
    record_git "$dest/git" origin-dev rev-parse --verify refs/remotes/origin/dev
}

inject() {
  local mode="$1" git_rc=0
  shift
  case_dir=$(mc_test_mktemp_d injection "$lab") || { note "could not allocate injection directory"; return 1; }
  case "$case_dir" in
    "$lab"/*) ;;
    *) note "injection directory is outside the lab"; return 1 ;;
  esac
  sentinel=$(mc_test_mktemp_d sentinel "$case_dir") || { note "could not allocate sentinel"; return 1; }
  case "$sentinel" in
    "$case_dir"/*) ;;
    *) note "sentinel is outside the injection directory"; return 1 ;;
  esac
  if ! mkdir "$case_dir/bin" "$case_dir/home" "$case_dir/tmp" || ! write_shim; then
    note "could not prepare injection fixture"
    return 1
  fi
  clean_env "$PATH" git -C "$sentinel" rev-parse --show-toplevel \
    > "$case_dir/discovery.out" 2> "$case_dir/discovery.err" || git_rc=$?
  if [ "$git_rc" -ne 128 ] || [ -s "$case_dir/discovery.out" ] ||
     ! grep -q '^fatal: not a git repository' "$case_dir/discovery.err"; then
    note "sentinel Git discovery did not report an isolated directory (rc=$git_rc)"
    return 1
  fi
  snapshot "$case_dir/before" || { note "before snapshot failed"; return 1; }

  injected_rc=0
  (
    CDPATH="" cd -- "$sentinel" || exit 125
    physical=$(pwd -P) || exit 125
    [ "$physical" = "$sentinel" ] || exit 125
    clean_env "$case_dir/bin:$PATH" \
      GUARD_MODE="$mode" GUARD_COUNTER="$case_dir/invocations" GUARD_SENTINEL="$sentinel" \
      "$@"
  ) > "$case_dir/stdout" 2> "$case_dir/stderr" || injected_rc=$?

  snapshot "$case_dir/after" || { note "after snapshot failed"; return 1; }
  if ! cmp -s "$case_dir/before/sentinel" "$case_dir/after/sentinel"; then
    if [ ! -e "$sentinel" ] && [ ! -L "$sentinel" ]; then
      note "sentinel disappeared"
    else
      note "sentinel listing changed"
    fi
  fi
  if ! diff -qr "$case_dir/before/git" "$case_dir/after/git" >/dev/null; then
    note "checkout Git observations changed"
  fi
}

reject() {
  local kind="$1" mode="$2" label="$3" reason="$4" expected
  inject "$mode" /bin/bash -c ". \"\$1\" || exit 125; shift; \"\$@\"" guard \
    "$target/lib/test-tmp.sh" "mc_test_mktemp_$kind" "$label" || return 1
  case "$mode" in
    missing) reason="$reason: $sentinel/missing" ;;
    cwd) reason="$reason: $sentinel/." ;;
    directory) reason="$reason: $sentinel" ;;
  esac
  expected="FATAL: mc_test_mktemp_$kind $label: $reason"
  printf '%s\n' "$expected" > "$case_dir/expected" || { note "could not record expected stderr"; return 1; }
  if [ "$injected_rc" -eq 0 ]; then note "allocator accepted $mode output"; fi
  if [ -s "$case_dir/stdout" ]; then note "allocator printed to stdout"; fi
  if ! cmp -s "$case_dir/expected" "$case_dir/stderr"; then
    note "expected '$expected', got '$(head -n 1 "$case_dir/stderr")'"
  fi
  [ -z "$failure" ]
}

real_allocation() (
  # Use the candidate for the assertions and leave the parent's lab allocator pristine.
  # shellcheck source=tools/launchd/lib/test-tmp.sh
  . "$target/lib/test-tmp.sh" || exit 1
  ln -s . "$lab/alias" || exit 1
  d=$(mc_test_mktemp_d guard-dir "$lab/alias") || exit 1
  f=$(TMPDIR="$lab" mc_test_mktemp_f guard-file) || exit 1
  cwd=$(pwd -P) || exit 1
  [ -d "$d" ] && [ "${d%/*}" = "$lab" ] && [ "$d" != "$cwd" ] &&
    [ -f "$f" ] && [ "${f%/*}" = "$lab" ]
)

guard_ok() {
  real_allocation || { note "real mktemp did not return the expected physical directory and regular file"; return 1; }
  reject f status guard-file 'mktemp failed (rc=1)' &&
    reject f directory guard-file 'not an existing regular file'
}

e2e() {
  local suite="$1" label="$2" expected
  inject status /bin/bash "$target/$suite" || return 1
  expected="FATAL: mc_test_mktemp_d $label: mktemp failed (rc=1)"
  if [ ! -s "$case_dir/invocations" ]; then note "mktemp shim was never invoked"; fi
  if [ "$injected_rc" -eq 0 ]; then note "suite exited 0"; fi
  if ! grep -Fxq "$expected" "$case_dir/stderr"; then note "missing helper diagnostic '$expected'"; fi
  [ -z "$failure" ]
}

passed=0
failed=0
run_arm() {
  local arm="$1"
  shift
  if [ -n "$selected" ] && [ "$selected" != "$arm" ]; then return 0; fi
  failure=
  if "$@"; then
    printf 'PASS: %s\n' "$arm"
    passed=$((passed + 1))
  else
    printf 'FAIL: %s: %s\n' "$arm" "$failure"
    failed=$((failed + 1))
  fi
}

run_arm GUARD-STATUS reject d status guard-dir 'mktemp failed (rc=1)'
run_arm GUARD-EMPTY reject d empty guard-dir 'empty mktemp output'
run_arm GUARD-MISSING reject d missing guard-dir 'not an existing directory'
run_arm GUARD-CWD reject d cwd guard-dir 'resolves to the caller directory'
run_arm GUARD-OK guard_ok
run_arm BASE-E2E e2e test_mission_base.sh mission-base
run_arm FIRE-E2E e2e test_mission_fire_env.sh mission-fire-env

if [ "$((passed + failed))" -eq 0 ]; then
  printf 'Unknown guard arm: %s\n' "$selected" >&2
  exit 2
fi
printf 'passed=%s failed=%s\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
