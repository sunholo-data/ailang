#!/usr/bin/env bash
# TST-BITOP-10
set -euo pipefail

binary=$(command -v "${1:-ailang}")
case "$binary" in
    /*) ;;
    *) binary="$PWD/$binary" ;;
esac
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
export AILANG_NO_TRACE=1

perft=examples/chess/perft.ail
start=$("$binary" run --quiet --strict-bytecode --entry startCount --args-json 4 "$perft")
position3=$("$binary" run --quiet --strict-bytecode --entry count bench/vm_chess_perft/position3.ail)
if [[ "$start" != 'Ok(197281)' || "$position3" != 'Ok(43238)' ]]; then
    printf 'Unexpected depth-4 perft counts: start=%s Position 3=%s\n' "$start" "$position3" >&2
    exit 1
fi
printf '%s\n' "$start" "$position3"
