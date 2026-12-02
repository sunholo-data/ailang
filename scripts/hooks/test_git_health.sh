#!/usr/bin/env bash
# Self-test for git_health.sh (bash 3.2): throwaway repo + bare origin, fake HOME, and a stub
# worktree_sweep.sh that records runs and received protection. Never touches a real repo.
set -u
suite_dir=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P) || exit 1
# shellcheck source=tools/launchd/lib/test-tmp.sh
. "$suite_dir/../../tools/launchd/lib/test-tmp.sh" || exit 1
HOOK="$suite_dir/git_health.sh"
T=$(mc_test_mktemp_d git-health) || exit 1
trap 'rm -rf "$T"' EXIT
export HOME="$T/home"; mkdir -p "$HOME"
unset AILANG_MISSION_STAGE AILANG_TASK_ID AILANG_WORKTREE_SWEEP AILANG_SWEEP_PROTECT
pass=0; fail=0
ck() { if [ "$2" = "$3" ]; then echo "  ok   — $1"; pass=$((pass+1)); else echo "  FAIL — $1 (got '$2' want '$3')"; fail=$((fail+1)); fi; }

git init -q --bare "$T/origin.git"
git clone -q "$T/origin.git" "$T/main" 2>/dev/null; cd "$T/main" || exit 1
git config user.email t@t; git config user.name t
git checkout -q -b dev; echo a > a
mkdir -p scripts/hooks; printf '#!/bin/sh\nexit 0\n' > scripts/hooks/pre-push; chmod +x scripts/hooks/pre-push
git add -A; git commit -qm init; git push -q origin dev
ln -s "$T/main/scripts/hooks/pre-push" .git/hooks/pre-push
mkdir -p scripts
printf '#!/bin/sh\nprintf "%%s\\n" "${AILANG_SWEEP_PROTECT:-}" > "%s/protect"\nprintf "%%s\\n" "$*" > "%s/args"\necho ran >> "%s/swept"\n' "$T" "$T" "$T" > scripts/worktree_sweep.sh
chmod +x scripts/worktree_sweep.sh
git worktree add -q --detach "$T/wt" origin/dev 2>/dev/null
run() { OUT=$(CLAUDE_PROJECT_DIR="$1" bash "$HOOK" 2>&1); RC=$?; sleep 1; }
swept() { [ -f "$T/swept" ] && wc -l < "$T/swept" | tr -d ' ' || echo 0; }

echo "git health:"
run "$T/main"
ck "healthy: silent, exit 0" "$RC:$OUT" "0:"
ck "first session: sweep launched in background" "$(swept)" "1"
ACCT=$(perl -e 'print((getpwuid($<))[7])')
ACCOUNT_PROTECT="$ACCT/.ailang-driver-pin/:$ACCT/.ailang-slots/:$ACCT/.ailang/world-ws/:$ACCT/.ailang-ab/:$ACCT/.ailang-nightly/:$ACCT/.ailang/state/worktrees/"
ck "A HOME_PREFIXES: fake HOME retains all account prefixes" "$(cat "$T/protect")" "$ACCOUNT_PROTECT"
run "$T/main"
ck "within 6h: sweep not relaunched" "$(swept)" "1"

# m-v1-release-gates §5: the 09-27 pre-push link into a removed worktree went unreported for six weeks.
PP="$T/main/.git/hooks/pre-push"
rm -f "$PP"; ln -s "$T/main/.claude/worktrees/gone/scripts/hooks/pre-push" "$PP"
run "$T/main"
ck "dangling pre-push: reported, exit 0" "$RC:$(echo "$OUT" | grep -c 'pre-push hook does not resolve')" "0:1"
run "$T/wt"
ck "dangling pre-push: reported from a worktree session (hooks are shared)" "$(echo "$OUT" | grep -c 'pre-push hook does not resolve')" "1"
OUT=$(AILANG_MISSION_STAGE=x CLAUDE_PROJECT_DIR="$T/main" bash "$HOOK" 2>&1)
ck "dangling pre-push: mission stage stays silent" "$OUT" ""
rm -f "$PP"; ln -s "$T/main/scripts/hooks/pre-push" "$PP"
run "$T/main"
ck "repaired pre-push: silent again" "$OUT" ""

mkdir "$T/main/.git/rebase-merge"
run "$T/wt"
ck "main checkout mid-rebase: reported from a worktree session" "$(echo "$OUT" | grep -c 'main checkout .* rebase-merge in progress')" "1"
rmdir "$T/main/.git/rebase-merge"

WT_GITDIR=$(git -C "$T/wt" rev-parse --path-format=absolute --git-dir); touch "$WT_GITDIR/MERGE_HEAD"
run "$T/wt"
ck "this worktree mid-merge: reported" "$(echo "$OUT" | grep -c 'this worktree has a MERGE_HEAD')" "1"
rm -f "$WT_GITDIR/MERGE_HEAD"

git clone -q "$T/origin.git" "$T/other" 2>/dev/null
(cd "$T/other" && git checkout -q dev && git config user.email t@t && git config user.name t && echo z > z && git add z && git commit -qm z && git push -q origin dev)
echo d > d; git add d; git commit -qm d; git fetch -q origin dev
run "$T/main"
ck "diverged dev: reported with counts" "$(echo "$OUT" | grep -c '1 unpushed commit(s) and is 1 behind')" "1"

OUT=$(AILANG_MISSION_STAGE=x CLAUDE_PROJECT_DIR="$T/main" bash "$HOOK" 2>&1)
ck "mission stage: silent" "$OUT" ""
OUT=$(AILANG_TASK_ID=x CLAUDE_PROJECT_DIR="$T/main" bash "$HOOK" 2>&1)
ck "coordinator task: silent" "$OUT" ""

rm -f "$HOME/.ailang/state/worktree-sweep.stamp"
AILANG_WORKTREE_SWEEP=0 CLAUDE_PROJECT_DIR="$T/main" bash "$HOOK" >/dev/null 2>&1; sleep 1
ck "AILANG_WORKTREE_SWEEP=0: no sweep" "$(swept)" "1"

rm -f "$HOME/.ailang/state/worktree-sweep.stamp"
AILANG_SWEEP_PROTECT="$T/caller-protect/" run "$T/main"
ck "B DROP_CALLER_PROTECT: caller suffix follows account prefixes" "$(cat "$T/protect")" "$ACCOUNT_PROTECT:$T/caller-protect/"

rm -f "$HOME/.ailang/state/worktree-sweep.stamp"
mkdir -p "$T/bin"; printf '#!/bin/sh\nexit 1\n' > "$T/bin/perl"; chmod +x "$T/bin/perl"
BEFORE=$(swept)
PATH="$T/bin:$PATH" run "$T/main"
ck "C LOOKUP_FAIL_OPEN: failed lookup skips sweep, exit 0" "$RC:$(swept)" "0:$BEFORE"

# M3 (m-mission-worktree-slots): one sweep over this clone plus every listed clone that exists,
# each distinct clone once, absent ones never named.
CL="$T/clones"; mkdir -p "$CL"
git clone -q "$T/origin.git" "$CL/ailang-world" 2>/dev/null
git clone -q "$T/origin.git" "$CL/ailang-docs" 2>/dev/null
ln -s "$T/main" "$CL/ailang"                  # the session's own clone, by another path
mkdir -p "$CL/ailang-motoko"                  # present but not a clone
rm -f "$HOME/.ailang/state/worktree-sweep.stamp" "$T/args"
AILANG_SWEEP_CLONES_DIR="$CL" run "$T/main"
ck "clones: one sweep, exit 0" "$RC:$(swept)" "0:$((BEFORE+1))"
ck "clones: this clone + each present clone once, absent never" "$(cat "$T/args" 2>/dev/null)" "--apply --quiet --repo $T/main --repo $CL/ailang-world --repo $CL/ailang-docs"
rm -f "$HOME/.ailang/state/worktree-sweep.stamp"
OUT=$(AILANG_MISSION_STAGE=x AILANG_SWEEP_CLONES_DIR="$CL" CLAUDE_PROJECT_DIR="$T/main" bash "$HOOK" 2>&1); sleep 1
ck "clones: a mission stage still sweeps nothing" "$OUT:$(swept)" ":$((BEFORE+1))"

echo "  ---- $pass passed, $fail failed"
[ "$fail" -eq 0 ] && [ "$pass" -eq 19 ]
