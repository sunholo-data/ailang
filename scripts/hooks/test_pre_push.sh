#!/usr/bin/env bash
# Arms for scripts/hooks/pre-push. No network, no real repo, no ailang build:
# the selection logic runs via --needs-gate, and the ref filter via stdin against a
# throwaway repo whose pushes never reach the gate (or reach it and must refuse).
set -u
suite_dir=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P) || exit 1
# make shellcheck-autopush lints this file alone at every severity, so it cannot follow the helper
# (SC1091); /dev/null tells it not to try. The helper is linted by the launchd suites.
# shellcheck source=/dev/null
. "$suite_dir/../../tools/launchd/lib/test-tmp.sh" || exit 1
HOOK="$suite_dir/pre-push"
W=$(mc_test_mktemp_d pre-push) || exit 1
trap 'rm -rf "$W"' EXIT
cd "$W" || exit 1
pass=0; fail=0
ck() { if [ "$2" = "$3" ]; then echo "  PASS $1"; pass=$((pass+1)); else echo "  FAIL $1 (got '$2' want '$3')"; fail=$((fail+1)); fi; }

git init -q repo; cd repo || exit 1
git config user.email t@t; git config user.name t
mkdir -p std docs internal/types internal/pipeline tools
echo a > docs/a.md; echo x > std/list.ail; git add -A; git commit -qm init
BASE=$(git rev-parse HEAD)

commit() { mkdir -p "$(dirname "$1")"; echo "$RANDOM" >> "$1"; git add -A; git commit -qm "$1"; git rev-parse HEAD; }

H=$(commit docs/a.md);                 ck "docs-only change skips gate"          "$(bash "$HOOK" --needs-gate "$BASE" "$H")" no
H2=$(commit std/list.ail);             ck "std/ change needs gate"               "$(bash "$HOOK" --needs-gate "$H" "$H2")" yes
H3=$(commit internal/types/print.go);  ck "internal/types change needs gate"     "$(bash "$HOOK" --needs-gate "$H2" "$H3")" yes
H4=$(commit internal/pipeline/x.go);   ck "unrelated Go change skips gate"       "$(bash "$HOOK" --needs-gate "$H3" "$H4")" no
H5=$(commit .stdlib-golden/list.json); ck "golden change needs gate"             "$(bash "$HOOK" --needs-gate "$H4" "$H5")" yes
H6=$(commit tools/verify-stdlib.sh);   ck "gate script change needs gate"        "$(bash "$HOOK" --needs-gate "$H5" "$H6")" yes
ck "range spanning a std/ commit needs gate" "$(bash "$HOOK" --needs-gate "$BASE" "$H4")" yes
ck "unknown base with no origin/dev fails closed" "$(bash "$HOOK" --needs-gate "" "$H4")" yes

Z=0000000000000000000000000000000000000000
# Non-dev refs are never gated, even when std/ changed.
echo "refs/heads/x $H2 refs/heads/feature $BASE" | bash "$HOOK" origin url >/dev/null 2>&1
ck "push to a non-dev branch passes" "$?" 0
# Deleting dev is not gated.
echo "(delete) $Z refs/heads/dev $BASE" | bash "$HOOK" origin url >/dev/null 2>&1
ck "deleting dev passes" "$?" 0
# docs-only push to dev passes without building anything.
echo "refs/heads/dev $H refs/heads/dev $BASE" | bash "$HOOK" origin url >/dev/null 2>&1
ck "docs-only push to dev passes" "$?" 0
# A std/ push to dev reaches the gate; this repo has no cmd/ailang, so the build fails
# and the push must be REFUSED (setup failure is a refusal, not a pass).
out=$(echo "refs/heads/dev $H2 refs/heads/dev $H" | bash "$HOOK" origin url 2>&1); rc=$?
ck "std/ push to dev with unbuildable tree is refused" "$rc" 1
ck "refusal names the fix" "$(printf '%s' "$out" | grep -c 'make freeze-stdlib')" 1
ck "gate worktree cleaned up" "$(git worktree list | wc -l | tr -d ' ')" 1

# ci-quick gate selection (--needs-quick): Go, examples, changelogs, make files and the
# generated docs need it; docs, design docs and state files do not.
Q1=$(commit design_docs/x.md);          ck "design doc skips ci-quick"            "$(bash "$HOOK" --needs-quick "$H6" "$Q1")" no
Q2=$(commit .ailang/state/x.json);      ck "state file skips ci-quick"            "$(bash "$HOOK" --needs-quick "$Q1" "$Q2")" no
ck "docs-only change skips ci-quick"    "$(bash "$HOOK" --needs-quick "$BASE" "$H")" no
ck "std/ .ail change needs ci-quick (doc samples)" "$(bash "$HOOK" --needs-quick "$H" "$H2")" yes
ck "Go change needs ci-quick"           "$(bash "$HOOK" --needs-quick "$H3" "$H4")" yes
Q3=$(commit examples/manifest.json);    ck "examples change needs ci-quick"       "$(bash "$HOOK" --needs-quick "$Q2" "$Q3")" yes
Q4=$(commit changelogs/v1-current.md);  ck "changelog change needs ci-quick"      "$(bash "$HOOK" --needs-quick "$Q3" "$Q4")" yes
Q5=$(commit docs/docs/reference/cli.md); ck "cli reference change needs ci-quick" "$(bash "$HOOK" --needs-quick "$Q4" "$Q5")" yes
Q6=$(commit docs/docs/guides/x.md);    ck "docs page change needs ci-quick (doc samples)" "$(bash "$HOOK" --needs-quick "$Q5" "$Q6")" yes
Q7=$(commit README.md);                ck "README change needs ci-quick (doc samples)" "$(bash "$HOOK" --needs-quick "$Q6" "$Q7")" yes
Q8=$(commit scripts/doc_samples_baseline.txt); ck "doc-sample list change needs ci-quick" "$(bash "$HOOK" --needs-quick "$Q7" "$Q8")" yes
ck "unknown base with no origin/dev fails closed (ci-quick)" "$(bash "$HOOK" --needs-quick "" "$Q1")" yes
# A Go-only push to dev reaches the ci-quick gate; the unbuildable tree must be REFUSED
# with the ci-quick fix named (not the stdlib one).
out=$(echo "refs/heads/dev $H4 refs/heads/dev $H3" | bash "$HOOK" origin url 2>&1); rc=$?
ck "Go push to dev with unbuildable tree is refused" "$rc" 1
ck "ci-quick refusal names make ci-quick" "$(printf '%s' "$out" | grep -c 'Reproduce and fix:   make ci-quick')" 1
ck "ci-quick refusal does not blame the stdlib" "$(printf '%s' "$out" | grep -c 'make freeze-stdlib')" 0
ck "ci-quick gate worktree cleaned up" "$(git worktree list | wc -l | tr -d ' ')" 1
# A design-doc-only push to dev passes without building anything.
echo "refs/heads/dev $Q1 refs/heads/dev $H6" | bash "$HOOK" origin url >/dev/null 2>&1
ck "design-doc push to dev passes" "$?" 0

# A push killed mid-gate (the Stop hook's push timing out, a ^C — both signal the whole
# process group) must still remove its worktree. Without the trap, 53 half-checked-out
# copies piled up in $TMPDIR in one day (2026-11-30). A fake `go` holds the gate open.
mkdir -p "$W/bin" "$W/tmp"
printf '#!/bin/sh\nsleep 30\n' > "$W/bin/go"; chmod +x "$W/bin/go"
set -m
echo "refs/heads/dev $H4 refs/heads/dev $H3" | PATH="$W/bin:$PATH" TMPDIR="$W/tmp" bash "$HOOK" origin url > "$W/killed.log" 2>&1 &
kpid=$!
set +m
i=0; while ! grep -q 'building' "$W/killed.log" 2>/dev/null && [ $i -lt 100 ]; do sleep 0.1; i=$((i+1)); done
ck "killed-gate arm reached the build" "$(grep -c 'building' "$W/killed.log")" 1
kill -TERM -- "-$kpid" 2>/dev/null; wait "$kpid" 2>/dev/null
ck "killed gate leaves no worktree" "$(git worktree list | wc -l | tr -d ' ')" 1
ck "killed gate leaves no temp dir" "$(find "$W/tmp" -maxdepth 1 -name 'ailang-prepush*' | wc -l | tr -d ' ')" 0

# A gate left by a SIGKILLed push (no trap runs) is swept by the next push once it is
# older than 30 min; a fresh one may be a live gate and is kept.
mkdir -p "$W/tmp/ailang-prepush.stale" "$W/tmp/ailang-prepush.fresh"
git worktree add -q --detach "$W/tmp/ailang-prepush.stale/wt" "$H" && touch -t 202601010000 "$W/tmp/ailang-prepush.stale"
git worktree add -q --detach "$W/tmp/ailang-prepush.fresh/wt" "$H"
echo "refs/heads/x $H refs/heads/feature $BASE" | TMPDIR="$W/tmp" bash "$HOOK" origin url >/dev/null 2>&1
ck "stale gate swept" "$([ -e "$W/tmp/ailang-prepush.stale" ] && echo present || echo gone)" gone
ck "stale gate unregistered" "$(git worktree list | grep -c 'ailang-prepush.stale')" 0
ck "fresh gate kept" "$(git worktree list | grep -c 'ailang-prepush.fresh')" 1
git worktree remove --force "$W/tmp/ailang-prepush.fresh/wt"; rm -rf "$W/tmp/ailang-prepush.fresh"

echo "pre-push: $pass passed, $fail failed"
[ "$fail" -eq 0 ]
