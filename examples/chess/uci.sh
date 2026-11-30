#!/bin/bash
# Start the AILANG chess engine as a UCI engine. Point a chess GUI at this file.
# GUIs started from the Dock do not get your shell's PATH; if ailang is not
# found, set AILANG_BIN to the ailang binary in the GUI's engine settings.
set -euo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ailang_bin="${AILANG_BIN:-$(command -v ailang || true)}"
if [ -z "$ailang_bin" ] || [ ! -x "$ailang_bin" ]; then
  echo "uci.sh: ailang not found on PATH; set AILANG_BIN to the ailang binary" >&2
  exit 1
fi
cd "$here/../.."
exec "$ailang_bin" run --strict-bytecode --caps IO --no-print examples/chess/uci.ail
