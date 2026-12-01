#!/usr/bin/env bash
# Arms for push_dev_on_stop.sh, against a real bare origin. No network, no real repo.
set -u
HOOK="$1"
W=$(mktemp -d "$PWD/.tmp-iter327.harness.XXXXXX") || exit 1
# The caller's log is READ ONLY here. An earlier draft of this arm SEEDED a sentinel into it
# (`printf ... > "$CALLER_LOG"`) and then asserted the sentinel was unchanged. That destroyed the
# real fleet log the first time it ran outside a sandbox: 92 lines of cross-clone push evidence
# replaced by one line. A test written to prove this harness never touches the caller's log must
# not be the thing that touches it. Observe, never write; ABSENT is a legitimate reading.
CALLER_HOME="$HOME"
CALLER_LOG="$CALLER_HOME/.ailang/state/autopush.log"
if [ -f "$CALLER_LOG" ]; then
    CALLER_LOG_SHA_BEFORE=$(shasum "$CALLER_LOG" | awk '{print $1}')
    CALLER_LOG_LINES_BEFORE=$(wc -l < "$CALLER_LOG" | tr -d ' ')
else
    CALLER_LOG_SHA_BEFORE=absent
    CALLER_LOG_LINES_BEFORE=absent
fi
mkdir -p "$W/home" || exit 1
export HOME="$W/home"
cd "$W" || exit 1
pass=0; fail=0
ck() { if [ "$2" = "$3" ]; then echo "  PASS $1"; pass=$((pass+1)); else echo "  FAIL $1 (got '$2' want '$3')"; fail=$((fail+1)); fi; }

git init -q --bare origin.git
git clone -q origin.git local; cd local || exit 1
git config user.email t@t; git config user.name t
git checkout -q -b dev; echo a > a; git add a; git commit -qm init; git push -q origin dev
export CLAUDE_PROJECT_DIR="$W/local"
ORIGIN_SHA() { git -C "$W/origin.git" rev-parse dev; }

# Q/R. The earliest precondition exits are quiet but leave distinct evidence.
PRIVATE_LOG="$W/home/.ailang/state/autopush.log"
q_before=$(grep -c 'SKIP_ROOT' "$PRIVATE_LOG" 2>/dev/null || true)
out=$(CLAUDE_PROJECT_DIR="$W/absent-root" bash "$HOOK" 2>&1); q_rc=$?
q_after=$(grep -c 'SKIP_ROOT' "$PRIVATE_LOG" 2>/dev/null || true)
ck "Q missing root: logged, stdout quiet" "$((q_after - q_before)):${q_rc}:$([ -z "$out" ] && echo quiet || echo noisy)" "1:0:quiet"

mkdir -p "$W/not-git" || exit 1
r_before=$(grep -c 'SKIP_NOT_GIT' "$PRIVATE_LOG" 2>/dev/null || true)
out=$(GIT_CEILING_DIRECTORIES="$W" CLAUDE_PROJECT_DIR="$W/not-git" bash "$HOOK" 2>&1); r_rc=$?
r_after=$(grep -c 'SKIP_NOT_GIT' "$PRIVATE_LOG" 2>/dev/null || true)
ck "R non-Git root: logged, stdout quiet" "$((r_after - r_before)):${r_rc}:$([ -z "$out" ] && echo quiet || echo noisy)" "1:0:quiet"
qr_rows=$(tail -2 "$PRIVATE_LOG" | sed -n 's/.*\(SKIP_[A-Z_]*\):.*/\1/p' | tr '\n' ' ')
ck "Q/R distinction assertion" "$qr_rows" "SKIP_ROOT SKIP_NOT_GIT "

# A. clean — nothing ahead
out=$(bash "$HOOK" 2>&1); ck "A clean: no output" "$out" ""
ck "A clean: exit 0" "$?" "0"

# B. 2 ahead, 0 behind -> pushes
before=$(ORIGIN_SHA)
echo b > b; git add b; git commit -qm b; echo c > c; git add c; git commit -qm c
out=$(bash "$HOOK" 2>&1)
after=$(ORIGIN_SHA)
ck "B ahead-only: pushed (origin moved)" "$([ "$before" != "$after" ] && echo yes || echo no)" "yes"
ck "B ahead-only: reports 2" "$(echo "$out" | grep -c '2 unpushed')" "1"

# C. 1 ahead AND 1 behind, no conflict -> rebased onto origin and pushed (was: refused, which
# is what stranded work on 2026-09-28).
git clone -q "$W/origin.git" "$W/other"; cd "$W/other" || exit 1; git config user.email t@t; git config user.name t
git checkout -q dev; echo z > z; git add z; git commit -qm z; git push -q origin dev; cd "$W/local" || exit 1
echo d > d; git add d; git commit -qm d
git fetch -q origin dev
ck "C setup: really diverged (behind ahead)" "$(git rev-list --left-right --count origin/dev...dev | tr -d '\t' )" "11"
before=$(ORIGIN_SHA)
out=$(bash "$HOOK" 2>&1)
after=$(ORIGIN_SHA)
ck "C diverged: rebased and pushed" "$([ "$before" != "$after" ] && [ "$(git rev-parse dev)" = "$after" ] && echo yes || echo no)" "yes"
ck "C diverged: says rebased" "$(echo "$out" | grep -c 'rebased 1 local commit')" "1"
ck "C diverged: upstream commit kept" "$(git log --format=%s dev | grep -c '^z$')" "1"
# leftovers NAMES...: how many of these exist in the git dir (a glob-free count, SC2010).
leftovers() { d=$(git rev-parse --git-dir); n=0; for x in "$@"; do [ -e "$d/$x" ] && n=$((n+1)); done; echo "$n"; }
ck "C diverged: no rebase left, no lock left" "$(leftovers rebase-merge rebase-apply ailang-autorebase.lock)" "0"

# Helpers for the divergence arms: a fresh clone at current origin, and a push from "other".
mkclone() { git clone -q "$W/origin.git" "$W/$1"; cd "$W/$1" || exit 1; git config user.email t@t; git config user.name t; git checkout -q dev; export CLAUDE_PROJECT_DIR="$W/$1"; }
pushother() { (cd "$W/other" && git pull -q --rebase origin dev && printf '%s\n' "$2" > "$1" && git add "$1" && git commit -qm "other $1" && git push -q origin dev); }

# C2. Conflicting divergence -> rebase aborted cleanly: never left mid-rebase, nothing pushed,
# local commits untouched, and the conflicting file named.
mkclone c2
pushother a "upstream-a"
printf 'local-a\n' > a; git commit -qam 'local a'
local_before=$(git rev-parse dev); before=$(ORIGIN_SHA)
out=$(bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "C2 conflict: nothing pushed" "$after" "$before"
ck "C2 conflict: local dev untouched" "$(git rev-parse dev)" "$local_before"
ck "C2 conflict: not left mid-rebase" "$(leftovers rebase-merge rebase-apply)" "0"
ck "C2 conflict: on dev, clean tree" "$(git branch --show-current):$(git status --porcelain | wc -l | tr -d ' ')" "dev:0"
ck "C2 conflict: aborted and names the file" "$(echo "$out" | grep -c 'conflicted in a .*aborted cleanly')" "1"

# C3. A dirty tracked file the rebase would rewrite -> refused BEFORE touching the tree, so a
# sibling session's unsaved edit is never stashed or rewritten.
pushother shared "v1"; mkclone c3
pushother shared "v2"
printf 'mine\n' > mine; git add mine; git commit -qm mine
printf 'wip\n' > shared
before=$(ORIGIN_SHA); out=$(bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "C3 dirty overlap: nothing pushed" "$after" "$before"
ck "C3 dirty overlap: names the file" "$(echo "$out" | grep -c 'uncommitted edits touch files the rebase would change: shared')" "1"
ck "C3 dirty overlap: wip untouched, no stash" "$(cat shared):$(git stash list | wc -l | tr -d ' ')" "wip:0"

# C4. A dirty tracked file the rebase does NOT touch -> rebased, pushed, edit preserved in place.
mkclone c4
pushother up4 "u"
printf 'mine4\n' > mine4; git add mine4; git commit -qm mine4
printf 'wip4\n' > a
before=$(ORIGIN_SHA); out=$(bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "C4 dirty elsewhere: pushed" "$([ "$before" != "$after" ] && echo yes || echo no)" "yes"
ck "C4 dirty elsewhere: edit preserved, no stash left" "$(cat a):$(git stash list | wc -l | tr -d ' ')" "wip4:0"

# C5. Opt-out keeps the old refuse-only behaviour.
mkclone c5
pushother up5 "u"
printf 'mine5\n' > mine5; git add mine5; git commit -qm mine5
before=$(ORIGIN_SHA); out=$(AILANG_AUTOREBASE=0 bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "C5 AILANG_AUTOREBASE=0: refused" "$([ "$before" = "$after" ] && echo stayed):$(echo "$out" | grep -c 'Not auto-pushing')" "stayed:1"

cd "$W/local" || exit 1; export CLAUDE_PROJECT_DIR="$W/local"

# D. non-dev branch with commits ahead -> no-op
git checkout -q -b sprint/x; echo e > e; git add e; git commit -qm e
out=$(bash "$HOOK" 2>&1); ck "D non-dev branch: silent" "$out" ""
git checkout -q dev

# E. merge in flight -> nothing pushed, but LOUD (it used to be a log line nobody read).
touch "$(git rev-parse --git-dir)/MERGE_HEAD"
out=$(bash "$HOOK" 2>&1); ck "E merge in flight: loud, names the fix" "$(echo "$out" | grep -c 'merge --continue')" "1"
rm -f "$(git rev-parse --git-dir)/MERGE_HEAD"

# E2. A rebase stopped mid-way leaves HEAD DETACHED. The old hook checked the branch first and
# exited silently as "not on dev" — the exact 2026-09-28 overnight stuck rebase.
git checkout -q --detach; mkdir "$(git rev-parse --git-dir)/rebase-merge"
out=$(bash "$HOOK" 2>&1); ck "E2 detached mid-rebase: loud" "$(echo "$out" | grep -c 'rebase --abort')" "1"
rmdir "$(git rev-parse --git-dir)/rebase-merge"; git checkout -q dev

# G. origin unreachable -> LOUD, never silent (regression pin: a silent skip here
# re-opens the stranding hole; found live 2026-09-02 when a 10s fetch bound timed out).
git remote set-url origin "$W/does-not-exist.git"
out=$(bash "$HOOK" 2>&1)
ck "G unreachable origin: warns loudly" "$(echo "$out" | grep -c 'fetch failed twice')" "1"
ck "G unreachable origin: not silent" "$([ -n "$out" ] && echo nonempty || echo empty)" "nonempty"
git remote set-url origin "$W/origin.git"

# F. opt-out
out=$(AILANG_AUTOPUSH=0 bash "$HOOK" 2>&1); ck "F opt-out: silent" "$out" ""

# Use a fresh checkout for formatting arms; C intentionally left the original diverged.
git clone -q "$W/origin.git" "$W/fmtlocal"; cd "$W/fmtlocal" || exit 1
git config user.email t@t; git config user.name t; git checkout -q dev
export CLAUDE_PROJECT_DIR="$W/fmtlocal"

# H. an unformatted committed Go blob refuses the push.
before=$(ORIGIN_SHA)
printf 'package bad\nfunc x( ){ }\n' > bad.go
git add bad.go; git commit -qm 'unformatted go'
out=$(bash "$HOOK" 2>&1)
after=$(ORIGIN_SHA)
ck "H unformatted commit: refused with guidance" "$([ "$before" = "$after" ] && echo stayed):$(echo "$out" | grep -c 'run make fmt')" "stayed:1"

# I. formatting that same ahead-only commit allows it to move origin.
gofmt -w bad.go; git add bad.go; git commit --amend -qm 'formatted go'
before=$(ORIGIN_SHA); out=$(bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "I formatted commit: pushed" "$([ "$before" != "$after" ] && echo yes || echo no)" "yes"

# J. an uncommitted unformatted Go file is outside the committed-content gate.
echo clean > clean.txt; git add clean.txt; git commit -qm 'clean non-go commit'
printf 'package dirty\nfunc y( ){ }\n' > dirty.go
before=$(ORIGIN_SHA); out=$(bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "J uncommitted unformatted Go: pushed" "$([ "$before" != "$after" ] && echo yes || echo no)" "yes"
rm -f dirty.go

# K. deleting an unformatted Go file is allowed: seed it directly, then test the hook.
git clone -q "$W/origin.git" "$W/seed"; cd "$W/seed" || exit 1
git config user.email t@t; git config user.name t; git checkout -q dev
printf 'package old\nfunc z( ){ }\n' > old.go
git add old.go; git commit -qm 'seed unformatted go'; git push -q origin dev
cd "$W/fmtlocal" || exit 1; git pull -q --ff-only origin dev
git rm -q old.go; git commit -qm 'delete unformatted go'
before=$(ORIGIN_SHA); out=$(bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "K deleted unformatted Go: pushed" "$([ "$before" != "$after" ] && echo yes || echo no)" "yes"

# L. a committed Go blob with no trailing newline is not gofmt-clean.
git clone -q "$W/origin.git" "$W/no-newline"; cd "$W/no-newline" || exit 1
git config user.email t@t; git config user.name t; git checkout -q dev
export CLAUDE_PROJECT_DIR="$W/no-newline"
printf 'package nonewline' > no_newline.go
git add no_newline.go; git commit -qm 'go file without trailing newline'
before=$(ORIGIN_SHA); out=$(bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "L no trailing newline: refused" "$([ "$before" = "$after" ] && echo stayed || echo moved)" "stayed"

# M. a committed Go blob with trailing blank lines is not gofmt-clean.
git clone -q "$W/origin.git" "$W/trailing-blank"; cd "$W/trailing-blank" || exit 1
git config user.email t@t; git config user.name t; git checkout -q dev
export CLAUDE_PROJECT_DIR="$W/trailing-blank"
printf 'package trailing\n\n\n' > trailing_blank.go
git add trailing_blank.go; git commit -qm 'go file with trailing blank lines'
before=$(ORIGIN_SHA); out=$(bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "M trailing blank lines: refused" "$([ "$before" = "$after" ] && echo stayed || echo moved)" "stayed"

# O. a committed empty Go blob is a formatter error, not a clean file.
git clone -q "$W/origin.git" "$W/empty-go"; cd "$W/empty-go" || exit 1
git config user.email t@t; git config user.name t; git checkout -q dev
export CLAUDE_PROJECT_DIR="$W/empty-go"
: > empty.go
git add empty.go; git commit -qm 'empty go file'
before=$(ORIGIN_SHA); out=$(bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "O empty committed Go: refused" "$([ "$before" = "$after" ] && echo stayed):$(echo "$out" | grep -c 'run make fmt')" "stayed:1"

# P. Git's quoted presentation of a non-ASCII pathname must not become a literal path.
git clone -q "$W/origin.git" "$W/non-ascii"; cd "$W/non-ascii" || exit 1
git config user.email t@t; git config user.name t; git checkout -q dev
export CLAUDE_PROJECT_DIR="$W/non-ascii"
non_ascii_file="nonascii_$(printf '\303\245').go"
printf 'package nonascii\n' > "$non_ascii_file"
git add "$non_ascii_file"; git commit -qm 'non-ASCII Go pathname'
quoted_path=$(git -c core.quotepath=true diff --name-only HEAD^..HEAD)
ck "P setup: human Git output is quoted" "$([ "${quoted_path#\"}" != "$quoted_path" ] && echo quoted || echo literal)" "quoted"
before=$(ORIGIN_SHA); out=$(bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "P non-ASCII Go pathname: pushed" "$([ "$before" != "$after" ] && echo yes || echo no)" "yes"

# S/T/U. The push runs the pre-push hook, whose gates take far longer than a bare push. The
# bound must cover them, and a timeout, a gate refusal and a plain failure must read differently:
# on 2026-11-10 a 25 s bound killed twelve auto-pushes mid-gate and logged each as "auth,
# network, or a race". Own clone, so the [fmtlocal] log count asserted below is untouched.
git clone -q "$W/origin.git" "$W/slowhook"; cd "$W/slowhook" || exit 1
git config user.email t@t; git config user.name t; git checkout -q dev
export CLAUDE_PROJECT_DIR="$W/slowhook"
SLOW_LOG="$W/home/.ailang/state/autopush.log"
mkhook() { printf '%s\n' '#!/bin/sh' "$@" > .git/hooks/pre-push; chmod +x .git/hooks/pre-push; }

# S. a hook slower than the old 25 s would be is fine under the default bound (scaled: 3 s hook).
mkhook 'cat >/dev/null' 'sleep 3' 'exit 0'
echo s > s.txt; git add s.txt; git commit -qm 'slow hook, passes'
before=$(ORIGIN_SHA); out=$(bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "S slow passing pre-push hook: pushed" "$([ "$before" != "$after" ] && echo yes || echo no):$(echo "$out" | grep -c 'pushed 1 unpushed')" "yes:1"

# T. the bound firing is reported AS a timeout, with the manual command — not as auth/network.
mkhook 'cat >/dev/null' 'sleep 6' 'exit 0'
echo t > t.txt; git add t.txt; git commit -qm 'hook outlives the bound'
before=$(ORIGIN_SHA); out=$(AILANG_AUTOPUSH_TIMEOUT=1 bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "T bound fires: not pushed, says timed out, names the fix" \
   "$([ "$before" = "$after" ] && echo stayed):$(echo "$out" | grep -c 'timed out after 1s'):$(echo "$out" | grep -c 'git push origin dev'):$(echo "$out" | grep -c 'auth, network')" "stayed:1:1:0"
ck "T bound fires: logged as TIMED OUT" "$(grep -c '\[slowhook\] push TIMED OUT after 1s' "$SLOW_LOG")" "1"
sleep 6   # let the orphaned hook finish before the next arm reuses the repo

# U. a gate REFUSAL shows the gate's own words, and is not called a timeout or an outage.
mkhook 'cat >/dev/null' 'echo "✗ pre-push: refusing to push to dev — make ci-quick fails on the pushed commit." >&2' 'echo "  Reproduce and fix:   make ci-quick" >&2' 'exit 1'
before=$(ORIGIN_SHA); out=$(bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "U gate refusal: not pushed, shows the gate's message" \
   "$([ "$before" = "$after" ] && echo stayed):$(echo "$out" | grep -c 'REFUSED the push'):$(echo "$out" | grep -c 'make ci-quick fails'):$(echo "$out" | grep -c 'timed out')" "stayed:1:1:0"
ck "U gate refusal: logged as REFUSED" "$(grep -c '\[slowhook\] push REFUSED by the pre-push gate' "$SLOW_LOG")" "1"

# V. a non-numeric bound falls back to the default instead of disabling the bound or crashing.
mkhook 'cat >/dev/null' 'exit 0'
before=$(ORIGIN_SHA); out=$(AILANG_AUTOPUSH_TIMEOUT=soon bash "$HOOK" 2>&1); after=$(ORIGIN_SHA)
ck "V junk bound: default used, pushed" "$([ "$before" != "$after" ] && echo yes || echo no)" "yes"

# W/X/Y. The push runs DETACHED: Claude Code kills a Stop hook at 70 s, shorter than the
# ci-quick gate, so every code push used to die mid-gate with no outcome (2026-12-01). A push
# still running at AILANG_AUTOPUSH_WAIT carries on in its own session; the next Stop reports it.
PSTATE="$W/slowhook/.git/ailang-autopush"
wait_rc() { i=0; while [ ! -f "$PSTATE/rc" ] && [ $i -lt 60 ]; do sleep 0.25; i=$((i+1)); done; }

# W. Slow gate, short wait: the hook returns before the push ends, and the push still lands.
pushed_before=$(grep -c "\[slowhook\] pushed 1 commit" "$SLOW_LOG")
mkhook 'cat >/dev/null' 'sleep 3' 'exit 0'
echo w > w.txt; git add w.txt; git commit -qm 'detached push'
before=$(ORIGIN_SHA); out=$(AILANG_AUTOPUSH_WAIT=0 bash "$HOOK" 2>&1); mid=$(ORIGIN_SHA)
ck "W detach: hook returns before the push, says background" \
   "$([ "$before" = "$mid" ] && echo stayed):$(echo "$out" | grep -c 'in the background')" "stayed:1"
# X. A Stop during the running push does nothing (no fetch, no rebase under it).
echo x > x.txt; git add x.txt; git commit -qm 'during push'
out=$(bash "$HOOK" 2>&1)
ck "X push running: next Stop waits it out" "$(echo "$out" | grep -c 'still running')" "1"
wait_rc
ck "W detach: worker pushed and logged" \
   "$([ "$(ORIGIN_SHA)" != "$before" ] && echo moved):$(grep -c '\[slowhook\] push of 1 commit(s) DETACHED' "$SLOW_LOG"):$(($(grep -c "\[slowhook\] pushed 1 commit" "$SLOW_LOG") - pushed_before))" "moved:1:1"
mkhook 'cat >/dev/null' 'exit 0'
out=$(bash "$HOOK" 2>&1)
ck "W next Stop reports the detached result, then pushes the rest" \
   "$(echo "$out" | grep -c 'pushed 1 unpushed'):$([ "$(ORIGIN_SHA)" = "$(git rev-parse dev)" ] && echo synced):$([ -e "$PSTATE" ] && echo left || echo clean)" "2:synced:clean"

# X2. The Stop hook's own process group is SIGKILLed mid-gate (what the 70 s timeout does):
# the worker is in another session and still pushes.
mkhook 'cat >/dev/null' 'sleep 2' 'exit 0'
echo k > k.txt; git add k.txt; git commit -qm 'hook killed'
before=$(ORIGIN_SHA)
set -m; bash "$HOOK" >/dev/null 2>&1 & hpid=$!; set +m
i=0; while [ ! -f "$PSTATE/pid" ] && [ $i -lt 40 ]; do sleep 0.25; i=$((i+1)); done
kill -KILL -- "-$hpid" 2>/dev/null; wait "$hpid" 2>/dev/null
wait_rc
ck "X2 hook group SIGKILLed: push still lands" "$([ "$(ORIGIN_SHA)" != "$before" ] && echo moved)" "moved"
mkhook 'cat >/dev/null' 'exit 0'
bash "$HOOK" >/dev/null 2>&1

# Y. A worker that died with no result (a reboot) is reported once and the push retried.
echo y > y.txt; git add y.txt; git commit -qm 'after dead worker'
mkdir "$PSTATE"; printf '1 %s\n' "$(date +%s)" > "$PSTATE/info"
sh -c 'exit 0' & dead=$!; wait "$dead"; echo "$dead" > "$PSTATE/pid"
before=$(ORIGIN_SHA); out=$(bash "$HOOK" 2>&1)
ck "Y dead worker: reported, retried, pushed" \
   "$(echo "$out" | grep -c 'died without a result'):$([ "$(ORIGIN_SHA)" != "$before" ] && echo moved):$([ -e "$PSTATE" ] && echo left || echo clean)" "1:moved:clean"

ck "N harness HOME: private log populated" "$([ -s "$PRIVATE_LOG" ] && grep -c '\[fmtlocal\]' "$PRIVATE_LOG" || echo 0)" "4"
if [ -f "$CALLER_LOG" ]; then
    CALLER_LOG_SHA_AFTER=$(shasum "$CALLER_LOG" | awk '{print $1}')
    CALLER_LOG_LINES_AFTER=$(wc -l < "$CALLER_LOG" | tr -d ' ')
else
    CALLER_LOG_SHA_AFTER=absent
    CALLER_LOG_LINES_AFTER=absent
fi
ck "N harness HOME: caller log unchanged" "${CALLER_LOG_SHA_AFTER}:${CALLER_LOG_LINES_AFTER}" "${CALLER_LOG_SHA_BEFORE}:${CALLER_LOG_LINES_BEFORE}"

echo "  ---- $pass passed, $fail failed"
rm -rf "$W"
[ "$fail" -eq 0 ]
