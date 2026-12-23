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
  cat > "$case_dir/bin/mktemp" <<'SH' || return 1 # mktemp-guard: not-an-allocation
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
  chmod +x "$case_dir/bin/mktemp" # mktemp-guard: not-an-allocation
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
  real_allocation || { note "real mktemp did not return the expected physical directory and regular file"; return 1; } # mktemp-guard: not-an-allocation
  reject f status guard-file 'mktemp failed (rc=1)' && # mktemp-guard: not-an-allocation
    reject f directory guard-file 'not an existing regular file'
}

e2e() {
  local suite="$1" label="$2" expected
  inject status /bin/bash "$target/$suite" || return 1
  expected="FATAL: mc_test_mktemp_d $label: mktemp failed (rc=1)" # mktemp-guard: not-an-allocation
  if [ ! -s "$case_dir/invocations" ]; then note "mktemp shim was never invoked"; fi # mktemp-guard: not-an-allocation
  if [ "$injected_rc" -eq 0 ]; then note "suite exited 0"; fi
  if ! grep -Fxq "$expected" "$case_dir/stderr"; then note "missing helper diagnostic '$expected'"; fi
  [ -z "$failure" ]
}

lint_file() {
  local word=mk
  word="${word}temp"
  LC_ALL=C awk -v word="$word" '
    BEGIN {
      raw = "(^|[^A-Za-z0-9_-])" word "($|[^A-Za-z0-9_-])"
      direct = "[$]\\(" word "([[:blank:]][^()]*)?\\)"
      name = "[A-Za-z_][A-Za-z0-9_]*"
      assignment = "^[[:blank:]]*" name "="
      status = "([1-9][0-9]?|1[0-9][0-9]|2[0-4][0-9]|25[0-5])"
      guard = "[[:blank:]]*\\|\\|[[:blank:]]*(exit|return)[[:blank:]]+" status "[[:blank:]]*$"
      block_guard = "[[:blank:]]*\\|\\|[[:blank:]]*[{][^{}]*;[[:blank:]]*(exit|return)[[:blank:]]+" status "[[:blank:]]*;[[:blank:]]*[}][[:blank:]]*$"
      allowed = assignment "(" direct "|\"" direct "\")" guard
      helper = "[$]\\(mc_test_mktemp_"
      local_helper = "^[[:blank:]]*local[[:blank:]]+" name "=\"?" helper
    }
    function violation(reason) {
      printf "%s:%d: %s\n", FILENAME, FNR, reason
      bad = 1
    }
    function has_helper_guard(line,    i, depth, ch) {
      match(line, helper)
      depth = 1
      for (i = RSTART + RLENGTH; i <= length(line); i++) {
        ch = substr(line, i, 1)
        if (ch == "(") depth++
        if (ch == ")") depth--
        if (depth == 0) return substr(line, i + 1) ~ ("^\"?(" guard "|" block_guard ")")
      }
      return 0
    }
    index($0, "# mktemp-guard: not-an-allocation") || /^[[:blank:]]*#/ { next }
    {
      sub(/ #.*/, "")
      if ($0 ~ raw && $0 !~ allowed)
        violation("raw " word " requires a direct assignment with an explicit nonzero exit or return")
      if ($0 ~ local_helper)
        violation("declare the allocator result separately from its assignment")
      else if ($0 ~ helper && !has_helper_guard($0))
        violation("guarded allocator assignment needs a same-line || exit N or || return N (N 1-255)")
    }
    END { exit bad + 0 }
  ' "$1"
}

lint_in_scope() {
  local file
  while IFS= read -r file; do
    case "$file" in
      ''|tools/ci/*|tools/eval/*|tools/attended/*|scripts/test_worktree_sweep.sh|scripts/check_*) ;;
      *) printf '%s\n' "$file" ;;
    esac
  done
}

lint_files() (
  CDPATH="" cd -- "$target/../.." || exit 1
  local listed in_scope file
  listed=$(awk '
    /^LAUNCHD_(SERIAL_)?SUITES[[:blank:]]*:=[[:blank:]]*/ {
      active = 1
      sub(/^[^=]*=[[:blank:]]*/, "")
    }
    active {
      sub(/#.*/, "")
      active = sub(/\\[[:blank:]]*$/, "")
      for (i = 1; i <= NF; i++) if ($i ~ /[.]sh$/) print $i
    }
  ' make/test.mk) || exit 1
  [ -n "$listed" ] || { echo "make/test.mk: empty launchd suite declarations" >&2; exit 1; }
  in_scope=$(lint_in_scope <<< "$listed") || exit 1
  [ -n "$in_scope" ] || { echo "make/test.mk: empty in-scope launchd suite list" >&2; exit 1; }
  {
    printf '%s\n' "$in_scope"
    printf '%s\n' tools/launchd/test_*.sh
  } | LC_ALL=C sort -u | while IFS= read -r file; do
    if [ -f "$file" ] && [ -r "$file" ]; then printf '%s\n' "$file"; fi
  done
)

lint_require_files() {
  if [ -z "$1" ]; then echo "empty in-scope suite file list" >&2; return 1; fi
}

lint_scan() (
  lint_require_files "$1" || exit 1
  CDPATH="" cd -- "$target/../.." || exit 1
  local file count=0 rc=0
  while IFS= read -r file; do
    lint_file "$file" || rc=1
    count=$((count + 1))
  done <<< "$1"
  printf 'Lint scanned %s suite files\n' "$count"
  exit "$rc"
)

lint_bad() {
  local word=mk allocator file line out n=0
  word="${word}temp"
  allocator="mc_test_${word}_d"
  while IFS= read -r line; do
    n=$((n + 1))
    file="$lab/bad-$n.sh"
    printf '# fixture\n%s\n' "$line" > "$file" || return 1
    if out=$(lint_file "$file"); then
      note "bad fixture $n passed"
    elif [[ "$out" != "$file:2: "* || "$out" = *$'\n'* ]]; then
      note "bad fixture $n reported the wrong location: $out"
    fi
  done < <(printf '%s\n' \
    "T=\$($word -d)" \
    "T=\$(cd \"\$($word -d)\" && pwd -P)" \
    "local d=\$($word -d) || return 1" \
    "T=\$(cd \"\$($word -d)\" && pwd -P) || exit 1" \
    "T=\$($allocator x)" \
    "T=\$($word -d) # || exit 1" \
    "local d=\$($allocator x) || return 1" \
    "T=\$($allocator \"\$(echo label) || true\")" \
    "T=\$($allocator x) || true" \
    "T=\$($allocator x) || exit 0" \
    "T=\$($allocator x) || echo hi" \
    "T=\$($allocator x) || { echo hi; true; }")
  [ -z "$failure" ]
}

lint_good() {
  local word=mk allocator file="$lab/good.sh" out
  word="${word}temp"
  allocator="mc_test_${word}_d"
  printf '%s\n' \
    "T=\$($word -d) || exit 1" \
    "T=\"\$($word -d \"\$P/x.XXXXXX\")\" || return 2" \
    "T=\$($allocator x) || exit 1" \
    "T=\$($allocator \"\$(echo label)\") || exit 1" \
    "T=\$($allocator x) || { echo \"no dir\" >&2; return 1; }" \
    "# comment mentions $word" \
    "for b in git $word date; do :; done # mktemp-guard: not-an-allocation" \
    > "$file" || return 1
  if ! out=$(lint_file "$file") || [ -n "$out" ]; then
    note "valid fixture produced a violation: $out"
    return 1
  fi
}

lint_list() {
  local files out
  files=$(lint_files) || { note "could not enumerate suite files"; return 1; }
  if ! out=$(lint_require_files "$files" 2>&1); then note "$out"; return 1; fi
  if ! grep -Fxq 'tools/launchd/test_suite_env.sh' <<< "$files" ||
     ! grep -Fxq 'scripts/hooks/test_pre_push.sh' <<< "$files" ||
     grep -Fxq 'tools/ci/test_require_checks.sh' <<< "$files"; then
    note "suite list is missing an in-scope control or includes an excluded control"
  fi
  if out=$(lint_scan '' 2>&1) || [ "$out" != 'empty in-scope suite file list' ]; then
    note "empty scan did not fail with the expected diagnostic: $out"
  fi
  [ -z "$failure" ]
}

lint_live() {
  local files
  files=$(lint_files) || { note "could not enumerate suite files"; return 1; }
  lint_scan "$files" || { note "suite lint failed"; return 1; }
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

run_arm GUARD-STATUS reject d status guard-dir 'mktemp failed (rc=1)' # mktemp-guard: not-an-allocation
run_arm GUARD-EMPTY reject d empty guard-dir 'empty mktemp output' # mktemp-guard: not-an-allocation
run_arm GUARD-MISSING reject d missing guard-dir 'not an existing directory'
run_arm GUARD-CWD reject d cwd guard-dir 'resolves to the caller directory'
run_arm GUARD-OK guard_ok
run_arm SUITE-ENV-E2E e2e test_suite_env.sh suite-env
run_arm WATCHDOG-E2E e2e test_rig_watchdog_bypass.sh rig-watchdog-bypass
run_arm LINT-BAD lint_bad
run_arm LINT-GOOD lint_good
run_arm LINT-LIST lint_list
run_arm LINT-LIVE lint_live

if [ "$((passed + failed))" -eq 0 ]; then
  printf 'Unknown guard arm: %s\n' "$selected" >&2
  exit 2
fi
printf 'passed=%s failed=%s\n' "$passed" "$failed"
[ "$failed" -eq 0 ]
