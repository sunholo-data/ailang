#!/bin/bash
# Self-test for check_planned_status.sh (bash 3.2): each terminal form fails, each
# qualified form passes.
set -u
GATE="${PLANNED_STATUS_GATE:-$(cd "$(dirname "$0")" && pwd)/check_planned_status.sh}"
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
pass=0; failn=0
case_() { # name, want-exit, doc-header-line
	rm -rf "$T/r"; mkdir -p "$T/r/design_docs/planned/v9_9_9"
	printf '# Title\n\n%s\n\nbody\n' "$3" >"$T/r/design_docs/planned/v9_9_9/d.md"
	/bin/bash "$GATE" "$T/r" >/dev/null 2>&1; rc=$?
	if [ "$rc" = "$2" ]; then pass=$((pass+1)); echo "ok   $1"; else failn=$((failn+1)); echo "FAIL $1 (rc=$rc want $2)"; fi
}
case_ "Status Implemented fails"          1 '**Status**: Implemented (2026-11-24)'
case_ "list-item Status fails"            1 '- **Status**: Implemented 2026-10-09'
case_ "RESOLVED banner fails"             1 '> **RESOLVED in v0.61.0** by [X](x.md)'
case_ "RESOLVED banner naming a milestone fails" 1 '> **RESOLVED in v0.61.0** by [M-VERIFY-SOUNDNESS-COVERAGE](../v0_61_0/m-verify-soundness-coverage-program.md) M3 ([design](x.md))'
case_ "SUPERSEDED banner fails"           1 '> **SUPERSEDED (2026-10-08)** by [y](y.md)'
case_ "Planned passes"                    0 '**Status**: Planned'
case_ "superseded in part passes"         0 '> **Superseded in part:** the Go emitter was removed'
case_ "phase-qualified passes"            0 '**Status**: Phases 0, 1 and 3 IMPLEMENTED (2026-10-28)'
case_ "deferred remainder passes"         0 '**Status**: Implemented (M1, M2); Deferred to v1.1.0: M5b'
case_ "status word mid-sentence passes"   0 'We implemented nothing yet.'
echo "planned-status gate self-test: $pass passed, $failn failed"
[ "$failn" = 0 ]
