#!/bin/bash
# check_limitation_probes.sh — every documented limitation is MEASURED, not remembered.
#
# Why: docs/LIMITATIONS.md said "Live-verified at v0.64.1", but nothing re-verified it.
# On 2026-11-30 a row claimed `verify` never checks a caller against a callee's
# `requires` (fixed six days earlier by 5a56d4c58) and cited an unrelated issue.
# A stale limitation is worse than none: agents and humans route around a bug that
# is gone, or trust a fix that never shipped.
#
# How: each file in docs/limitation_probes/*.ail is a minimal program that EXHIBITS
# one limitation. Its header names the row it backs and what the binary must print:
#
#   -- limitation: <bold row title in docs/LIMITATIONS.md>
#   -- site: <bold row title in docs/docs/reference/limitations.md>   (optional)
#   -- cmd: <ailang arguments; the probe path is appended>
#   -- expect: <fixed substring of stdout+stderr>                     (1 or more)
#   -- absent: <fixed substring that must NOT appear>                  (optional, 0 or more)
#
# The gate FAILS when
#   1. a probe no longer reproduces: the limitation was lifted (update both pages and
#      delete the probe) or the probe itself broke (fix it);
#   2. a probe names a row that is not on its page (row renamed or removed);
#   3. a table row on either page has no probe and no line in UNPROBED.txt.
# With --issues (needs gh), it also WARNS on #N references on either page whose
# issue is closed: "tracked in #N" with N closed means nothing tracks it.
#
# Usage: check_limitation_probes.sh [--ailang PATH] [--github] [--issues]
# bash 3.2 compatible (the rig's /bin/bash): no associative arrays, no ${v,,}.
set -u

ROOT="${LIMITS_ROOT:-$(cd "$(dirname "$0")/.." && pwd)}"
cd "$ROOT" || exit 2
AILANG="ailang"
GITHUB=0
ISSUES=0
while [ $# -gt 0 ]; do
	case "$1" in
	--ailang) AILANG="$2"; shift 2 ;;
	--github) GITHUB=1; shift ;;
	--issues) ISSUES=1; shift ;;
	*) echo "unknown argument: $1" >&2; exit 2 ;;
	esac
done

ROOT_PAGE="docs/LIMITATIONS.md"
SITE_PAGE="docs/docs/reference/limitations.md"
PROBES="docs/limitation_probes"
UNPROBED="$PROBES/UNPROBED.txt"
fails=0

fail() { # file, message
	fails=$((fails + 1))
	if [ "$GITHUB" = 1 ]; then echo "::error file=$1::$2"; else echo "FAIL  $1: $2"; fi
}

# Bold first-column titles of every table row (`| **Title** | ...`) on a page.
row_titles() {
	grep -E '^\| \*\*' "$1" | awk -F' \\| ' '{ t=$1; sub(/^\| \*\*/, "", t); sub(/\*\*$/, "", t); print t }'
}

page_has_row() { # page, title
	row_titles "$1" | grep -qxF -- "$2"
}

probed_titles=$(mktemp)
trap 'rm -f "$probed_titles"' EXIT

count=0
for f in "$PROBES"/*.ail; do
	[ -e "$f" ] || continue
	count=$((count + 1))
	lim=$(sed -n 's/^-- limitation: //p' "$f" | head -1)
	site=$(sed -n 's/^-- site: //p' "$f" | head -1)
	cmd=$(sed -n 's/^-- cmd: //p' "$f" | head -1)
	if [ -z "$lim" ] || [ -z "$cmd" ] || ! grep -q '^-- expect: ' "$f"; then
		fail "$f" "probe header needs '-- limitation:', '-- cmd:' and at least one '-- expect:'"
		continue
	fi
	if page_has_row "$ROOT_PAGE" "$lim"; then echo "root|$lim" >>"$probed_titles"
	else fail "$f" "names row '$lim', which is not in $ROOT_PAGE (renamed or removed?)"; fi
	if [ -n "$site" ]; then
		if page_has_row "$SITE_PAGE" "$site"; then echo "site|$site" >>"$probed_titles"
		else fail "$f" "names site row '$site', which is not in $SITE_PAGE (renamed or removed?)"; fi
	fi

	# Word-split cmd on purpose (bash, not zsh). Strip ANSI colour codes.
	# shellcheck disable=SC2086
	out=$("$AILANG" $cmd "$f" 2>&1 | sed $'s/\x1b\\[[0-9;]*m//g')
	missing=""
	while IFS= read -r exp; do
		printf '%s' "$out" | grep -qF -- "$exp" || missing="$missing [$exp]"
	done <<EOF
$(sed -n 's/^-- expect: //p' "$f")
EOF
	# `-- absent:` lines must NOT appear: a limitation is often "X is not reported", and
	# a fix may keep printing the old line while adding the new behaviour beside it.
	while IFS= read -r ab; do
		[ -n "$ab" ] || continue
		printf '%s' "$out" | grep -qF -- "$ab" && missing="$missing [now prints: $ab]"
	done <<EOF
$(sed -n 's/^-- absent: //p' "$f")
EOF
	if [ -n "$missing" ]; then
		fail "$f" "limitation '$lim' NO LONGER REPRODUCES (missing:$missing). Lifted? Update $ROOT_PAGE and $SITE_PAGE, then delete this probe. Otherwise fix the probe."
	else
		echo "ok    $f"
	fi
done

# Every row on both pages is probed or explicitly listed as unprobed, with a reason.
check_page_rows() { # tag, page
	row_titles "$2" | while IFS= read -r t; do
		grep -qxF -- "$1|$t" "$probed_titles" && continue
		grep -qF -- "$1|$t|" "$UNPROBED" 2>/dev/null && continue
		echo "$t"
	done
}
for pair in "root|$ROOT_PAGE" "site|$SITE_PAGE"; do
	tag=${pair%%|*}; page=${pair#*|}
	unlisted=$(check_page_rows "$tag" "$page")
	if [ -n "$unlisted" ]; then
		while IFS= read -r t; do
			fail "$page" "row '$t' has no probe in $PROBES and no '$tag|$t|<reason>' line in $UNPROBED"
		done <<EOF
$unlisted
EOF
	fi
done

# UNPROBED lines must still name a real row (no silent rot of the exemption list).
# shellcheck disable=SC2094  # fail() only prints the path; it never writes the file
while IFS='|' read -r tag t reason; do
	case "$tag" in ''|'#'*) continue ;; esac
	page=$ROOT_PAGE; [ "$tag" = site ] && page=$SITE_PAGE
	page_has_row "$page" "$t" || fail "$UNPROBED" "lists '$tag|$t', which is not a row in $page"
	[ -n "$reason" ] || fail "$UNPROBED" "'$tag|$t' has no reason"
done <"$UNPROBED"

if [ "$ISSUES" = 1 ]; then
	if command -v gh >/dev/null 2>&1; then
		for n in $(grep -ohE '#[0-9]{2,5}\b' "$ROOT_PAGE" "$SITE_PAGE" | tr -d '#' | sort -un); do
			st=$(gh issue view "$n" --repo sunholo-data/ailang --json state -q .state 2>/dev/null || echo UNKNOWN)
			if [ "$st" != OPEN ]; then
				echo "warn  #$n is $st but cited on a limitations page: if it 'tracks' a limitation, nothing does now"
			fi
		done
	else
		echo "warn  --issues needs gh; skipped"
	fi
fi

echo "limitation probes: $count probe(s), $fails failure(s)"
[ "$fails" -eq 0 ]
