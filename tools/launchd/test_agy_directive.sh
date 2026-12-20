#!/bin/bash
# Offline. Only python3 and, in D13/D14, a fake go on the helper's PATH.
set -eu
HERE=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)
. "$HERE/lib/test-tmp.sh"
T=$(mc_test_mktemp_d agy-directive) || exit 1
trap 'rm -rf "$T"' EXIT
helper=$HERE/lib/agy-directive.sh
fx=$HERE/testdata/agy-directive
mkdir -p "$T/only" "$T/home" "$T/ws" "$T/out"
ln -s "$(command -v python3)" "$T/only/python3"
ln -s "$T/out" "$T/ws/link"
ln -s "$T/out" "$T/alias"
unset AILANG_AGY_HOME_ROOT
export HOME=$T/home GOCACHE=$T/build GOMODCACHE=$T/mod
m=gemini-4-neon-high
sub=$HOME/.ailang/state/agy/subscription/tmp
api=$HOME/.ailang/state/agy/apikey/tmp
base=/Users/voightkampff/dev/sunholo-data/stapledons-godot
bin=$base/runtime/bin
f=$T/directive
opts=(--workspace "$T/ws" --model "$m")
passed=0 failed=0
check() {
  local id=$1 want=$2 expected=$3 rc=0 got
  shift 3
  local -a run=(/bin/bash "$helper")
  if [ "$id" = D17 ]; then
    run=(/bin/bash -uc '. "$1" || exit $?; shift; mc_agy_directive "$@"' test "$helper")
  fi
  got=$(PATH="$T/only" "${run[@]}" "$@" 2>"$T/err") || rc=$?
  if [ "$rc" = "$want" ] && [ "$got" = "$expected" ]; then
    echo "PASS $id"
    passed=$((passed + 1))
  else
    printf 'FAIL %s rc=%s expected=%s\n%s\n' "$id" "$rc" "$want" "$got"
    cat "$T/err"
    failed=$((failed + 1))
  fi
}
check D01 3 "agy-outside: $bin/ailang" lint --workspace "$base-iter193" --model "$m" "$fx/agy_directive_iter193_runA.txt"
check D02 3 "agy-outside: $bin
agy-outside: /tmp
agy-outside: /tmp" lint --workspace "$base-iter194" --model "$m" "$fx/agy_directive_iter194_runA.txt"
printf '%s\n' 'Read docs/a.md and ./notes. Save .godot/tmp/snap/a. Use a / b. See https://example.org/a.' > "$f"
check D03 0 '' lint "${opts[@]}" "$f"
printf '%s\n' "$T/ws $T/ws/a $sub/x $GOCACHE/x $GOMODCACHE/y" '$TMPDIR/c ${TMPDIR}/d' > "$f"
check D04 0 '' lint "${opts[@]}" "$f"
echo '(/tmp/x), `/private/tmp/i194-ll21/A/checkpoint.md`.' > "$f"
check D05 3 'agy-outside: /tmp/x
agy-outside: /private/tmp/i194-ll21/A/checkpoint.md' lint "${opts[@]}" "$f"
echo "$api/y $sub/x" > "$f"
check D06 3 "agy-outside: $sub/x" lint --workspace "$T/ws" --model "api/$m" "$f"
echo "$T/out/subscription/tmp/x $sub/y" > "$f"
AILANG_AGY_HOME_ROOT="$T/alias" check D07 3 "agy-outside: $sub/y" lint "${opts[@]}" "$f"
check D08 0 "AGY FILE BOUNDARY (applies throughout this run)
One refused tool call ends the whole run as a failure.
Read and write only inside the workspace ($T/ws), \$TMPDIR ($sub/) or the Go build and module caches ($GOCACHE, $GOMODCACHE).
The shell is sandboxed too. Never try a shell read of an outside path.
Keep scratch and checkpoints in \$TMPDIR or the workspace, never /tmp, /private/tmp or agy's own brain/scratch directory.
You may execute a binary by absolute path. Do not read or list outside paths.
Never request unsandboxed execution.
If a needed input is outside these roots, stop and report it in your final message without trying to access it." preamble "${opts[@]}"
echo "PATH=$bin:\$PATH $bin/helper $bin/child $bin-old /tmp" > "$f"
check D09 3 "agy-outside: $bin/child
agy-outside: $bin-old
agy-outside: /tmp" lint "${opts[@]}" --allow-exec "$bin" --allow-exec "$bin/helper" "$f"
check D10 0 '' lint --workspace "$base-iter193" --model "$m" --allow-exec "$bin/ailang" "$fx/agy_directive_iter193_runA.txt"
echo '~/cache/a, $HOME/x. ${HOME}/.gemini/brain/id/scratch/y!' > "$f"
check D11 3 'agy-outside: ~/cache/a
agy-outside: $HOME/x
agy-outside: ${HOME}/.gemini/brain/id/scratch/y' lint "${opts[@]}" "$f"
echo "$T/ws-other/z $T/ws/link/x $T/ws/../ws/a" > "$f"
check D12 3 "agy-outside: $T/ws-other/z
agy-outside: $T/ws/link/x
agy-outside: $T/ws/../ws/a" lint "${opts[@]}" "$f"
cat > "$T/only/go" <<'STUB'
#!/bin/bash
case "$*" in
  'env GOCACHE') echo "$HOME/gc" ;;
  'env GOMODCACHE') echo "$HOME/gm" ;;
  *) exit 9 ;;
esac
STUB
chmod +x "$T/only/go"
echo "$HOME/gc/a $HOME/gm/b $GOCACHE/y" > "$f"
check D13 3 "agy-outside: $GOCACHE/y" lint "${opts[@]}" "$f"
printf '#!/bin/bash\nexit 9\n' > "$T/only/go"
check D14 2 '' lint "${opts[@]}" "$f"
mv "$T/only/go" "$T/go.disabled"
check D15 2 '' lint --workspace "$T/ws" "$f"
check D16 2 '' lint "${opts[@]}" "$T/missing"
echo "$sub/ok /tmp/no" > "$f"
check D17 3 'agy-outside: /tmp/no' lint "${opts[@]}" "$f"
check D18 3 'agy-outside: /tmp
agy-outside: /tmp' lint --workspace "$base-iter194" --model "$m" --allow-exec "$bin" "$fx/agy_directive_iter194_runA.txt"
history=$base/runtime/cache/registry/sunholo/worlds/0.6.0/history.ail
echo "AILANG=$bin/ailang; read $history." > "$f"
check D19 3 "agy-outside: $history" lint "${opts[@]}" --allow-exec "$bin/ailang" "$f"
echo 'export PATH=/opt/x/bin:/etc/agyprobe/bin:$PATH' > "$f"
check D20 3 'agy-outside: /opt/x/bin
agy-outside: /etc/agyprobe/bin' lint "${opts[@]}" "$f"
echo "$T/ws/../etc/x" > "$f"
check D21 3 "agy-outside: $T/ws/../etc/x" lint "${opts[@]}" --allow-exec "$T/ws/../etc/x" "$f"
echo 'Read ../out/file; cat ../../etc/passwd; read ../ws/link/../file and ../' > "$f"
check D22 3 'agy-outside: ../out/file
agy-outside: ../../etc/passwd
agy-outside: ../ws/link/../file
agy-outside: ../' lint "${opts[@]}" "$f"
echo 'Read ../ws/file' > "$f"
check D23 0 '' lint "${opts[@]}" "$f"
echo "agy directive: $passed passed, $failed failed"
[ "$failed" = 0 ] && [ "$passed" = 23 ]
