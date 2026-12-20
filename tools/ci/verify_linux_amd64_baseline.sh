#!/usr/bin/env bash
# Verify a Linux x86-64 release archive meets the baseline CPU and libc contract
# (GitHub #2660, M-LINUX-AMD64-RELEASE-BASELINE):
#   1. Valid ELF64 x86-64 executable with readable note & version tables.
#   2. GNU_PROPERTY_X86_ISA_1_NEEDED does not require x86-64-v2/v3/v4+.
#   3. No GLIBC symbol version requirement above 2.34.
#   4. Optional (--smoke): executes `ailang version` and a local SQLite
#      write/read round-trip in an isolated HOME to verify cgo SQLite works.
set -euo pipefail

SMOKE=0
ARCHIVE=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --smoke)
      SMOKE=1
      shift
      ;;
    -h|--help)
      echo "Usage: $0 [--smoke] <linux.x64.ailang.tar.gz>"
      exit 0
      ;;
    *)
      if [[ -n "$ARCHIVE" ]]; then
        echo "::error::unexpected extra argument: $1" >&2
        exit 1
      fi
      ARCHIVE="$1"
      shift
      ;;
  esac
done

if [[ -z "$ARCHIVE" || ! -f "$ARCHIVE" ]]; then
  echo "::error::archive not found: ${ARCHIVE:-<missing>}" >&2
  exit 1
fi

for tool in tar readelf awk; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "::error::required inspection tool missing: $tool" >&2
    exit 1
  fi
done

workdir="$(mktemp -d)"
trap 'rm -rf "$workdir"' EXIT

tar -xzf "$ARCHIVE" -C "$workdir"

bin="$workdir/ailang"
if [[ ! -f "$bin" ]]; then
  echo "::error::expected 'ailang' executable in archive $ARCHIVE" >&2
  exit 1
fi

# 1. Confirm ELF64 x86-64.
hdr="$(readelf -h "$bin")"
if ! grep -Eq 'Class:[[:space:]]+ELF64' <<<"$hdr"; then
  echo "::error::$bin is not ELF64" >&2
  exit 1
fi
if ! grep -Eq 'Machine:[[:space:]]+Advanced Micro Devices X86-64' <<<"$hdr"; then
  echo "::error::$bin is not x86-64" >&2
  exit 1
fi

# 2. Check GNU_PROPERTY_X86_ISA_1_NEEDED: reject any level above baseline (v2/v3/v4+).
notes="$(readelf -nW "$bin")"
isa_lines="$(grep -i 'x86 ISA needed' <<<"$notes" || true)"
if [[ -n "$isa_lines" ]]; then
  echo "Detected x86 ISA needed properties:"
  echo "$isa_lines"
  if grep -Eq 'x86-64-v([2-9]|[1-9][0-9]+)' <<<"$isa_lines"; then
    echo "::error::$bin requires an x86-64 ISA level above baseline: $isa_lines" >&2
    exit 1
  fi
else
  echo "No GNU_PROPERTY_X86_ISA_1_NEEDED property present (baseline ELF)."
fi

# 3. Check GLIBC version-needs floor (must not exceed GLIBC_2.34).
vers="$(readelf -VW "$bin")"
max_bad_glibc="$(awk '
  {
    line = $0
    while (match(line, /GLIBC_[0-9]+\.[0-9]+(\.[0-9]+)?/)) {
      tok = substr(line, RSTART, RLENGTH)
      ver = substr(tok, 7)
      split(ver, p, ".")
      maj = p[1] + 0
      min = p[2] + 0
      pat = (length(p) >= 3 ? p[3] + 0 : 0)
      if (maj > 2 || (maj == 2 && min > 34) || (maj == 2 && min == 34 && pat > 0)) {
        print tok
      }
      line = substr(line, RSTART + RLENGTH)
    }
  }
' <<<"$vers" | sort -u)"

if [[ -n "$max_bad_glibc" ]]; then
  echo "::error::$bin requires GLIBC newer than 2.34: $max_bad_glibc" >&2
  exit 1
fi

echo "ELF baseline checks passed for $ARCHIVE (x86-64 baseline, GLIBC <= 2.34)."

# 4. Optional execution & SQLite round-trip smoke test.
if [[ "$SMOKE" -eq 1 ]]; then
  if [[ -r /proc/cpuinfo ]]; then
    grep -m1 '^model name' /proc/cpuinfo || true
  fi
  chmod +x "$bin"
  "$bin" version

  smokehome="$(mktemp -d)"
  trap 'rm -rf "$workdir" "$smokehome"' EXIT

  HOME="$smokehome" AILANG_STORAGE_MESSAGING=local \
    "$bin" messages send user "linux-amd64-baseline-smoke" \
      --title "baseline-smoke" --from "ci-smoke" --no-envelope --force

  HOME="$smokehome" AILANG_STORAGE_MESSAGING=local \
    "$bin" messages list --inbox user | grep -q "baseline-smoke"

  echo "Baseline execution and local SQLite round-trip smoke passed."
fi
