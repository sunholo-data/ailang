#!/bin/bash
# check_planned_status.sh — a design doc that says it is DONE must not sit in planned/.
#
# Why: docs/docs/roadmap/index.md is generated from design_docs/planned/, so a finished
# doc left there is published as open work. On 2026-11-30, 18 docs in planned/ were
# marked Implemented / RESOLVED / SUPERSEDED in their own header (or were the sprint
# plans of such docs); one of them made a fixed verifier bug look open on the roadmap.
#
# Rule: within its first 20 lines, a doc under design_docs/planned/ may not carry an
# unambiguous terminal status:
#   **Status**: Implemented|Complete(d)|Done|Shipped|Resolved|Superseded|Obsolete|Withdrawn
#   > **RESOLVED ...** / > **SUPERSEDED ...** / > **IMPLEMENTED ...**   (banner form)
# A qualified status (in part, partial, Phase N, Sprint N, M1..., remaining, deferred,
# except, not started) is NOT terminal and passes: the doc still describes open work.
# Fix: git mv it to design_docs/implemented/<version>/ (or design_docs/archive/<yyyy-mm>/
# when superseded) and update links; or correct the status if work remains.
#
# Usage: check_planned_status.sh [--github] [ROOT]     bash 3.2 compatible, BSD grep safe.
set -u
GITHUB=0
[ "${1:-}" = "--github" ] && { GITHUB=1; shift; }
ROOT="${1:-$(cd "$(dirname "$0")/.." && pwd)}"
cd "$ROOT" || exit 2

W='(Implemented|IMPLEMENTED|Complete|COMPLETE|Completed|COMPLETED|Done|DONE|Shipped|SHIPPED|Resolved|RESOLVED|Superseded|SUPERSEDED|Obsolete|OBSOLETE|Withdrawn|WITHDRAWN)([^A-Za-z]|$)'
STATUS="^([-*] *)?(\*\*Status\*\*:?(\*\*)?|Status:) *\**${W}"
BANNER="^> *\*\*${W}"
QUALIFIED='in part|[Pp]artial|Phase|Sprint [0-9]|M[0-9]|[Rr]emaining|[Dd]eferred|[Ee]xcept|not started|in detail|scope superseded|as the '

fails=0
while IFS= read -r f; do
	[ -n "$f" ] || continue
	line=$(head -20 "$f" | grep -m1 -E "$STATUS|$BANNER" || true)
	[ -n "$line" ] || continue
	# Qualifiers count only near the status word: "RESOLVED in v0.61.0 by [doc] M3" names
	# the fixing milestone, it does not make the resolution partial.
	printf '%s' "$line" | cut -c1-60 | grep -qE "$QUALIFIED" && continue
	fails=$((fails + 1))
	msg="design doc says it is done but sits in planned/: '$(printf '%s' "$line" | cut -c1-90)'. git mv it to design_docs/implemented/<version>/ (archive/<yyyy-mm>/ if superseded), or fix the status."
	if [ "$GITHUB" = 1 ]; then echo "::error file=$f::$msg"; else echo "FAIL  $f: $msg"; fi
done < <(find design_docs/planned -name '*.md' 2>/dev/null | sort)

echo "planned-status: $fails finished doc(s) still in design_docs/planned/"
[ "$fails" -eq 0 ]
