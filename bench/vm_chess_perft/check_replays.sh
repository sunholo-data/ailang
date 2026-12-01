#!/usr/bin/env bash
# TST-BITOP-09 and TST-BITOP-11
set -euo pipefail

mode="$1"
binary=$(realpath "$2")
source_root=$(realpath "$3")
repo="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
fixtures="$repo/.ailang/state/perf/m-first-class-bitwise-ops/expected"
case "$mode" in
    bank) mkdir -p "$fixtures" ;;
    check) test -d "$fixtures" ;;
    *) printf 'Usage: %s {bank|check} <ailang-binary> <source-root>\n' "$0" >&2; exit 64 ;;
esac

cd "$source_root"
export AILANG_NO_TRACE=1 GOMAXPROCS=2
work=$(mktemp -d)
trap 'rm -r "$work"' EXIT

compare() {
    local name="$1" source="$2" trials="$3" input="$4" trial engine
    if [[ "$mode" == bank ]]; then
        "$binary" run --quiet --caps IO --no-print "$source" < "$input" > "$fixtures/$name.txt"
        return
    fi
    for ((trial = 1; trial <= trials; trial++)); do
        for engine in evaluator strict; do
            local flags=()
            if [[ "$engine" == strict ]]; then flags=(--strict-bytecode); fi
            # ${flags[@]+...}: bash 3.2 (macOS) treats an empty array as unbound under set -u.
            "$binary" run --quiet ${flags[@]+"${flags[@]}"} --caps IO --no-print "$source" \
                < "$input" > "$work/$name.txt"
            diff -u "$fixtures/$name.txt" "$work/$name.txt"
        done
    done
}

for fixture in replay replay-eof replay-play replay-uci; do
    driver=cli
    if [[ "$fixture" == replay-uci ]]; then driver=uci; fi
    compare "$fixture" "examples/chess/$driver.ail" 2 "examples/chess/$fixture.txt"
done
compare integer_literals examples/integer_literals.ail 1 /dev/null
compare splitmix64 examples/runnable/splitmix64.ail 1 /dev/null
