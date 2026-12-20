# Fleet 210 — keep agy role directives inside the file boundary

One executor pass for `soft-deny:agy-executor-read_file` and `soft-deny:agy-executor-write_file`. Base `80447e000` [E1]. Planning only. All after measurements used copies under `.fleet_i210/`. Run the implementation blocks in Bash 3.2 from the executor slot root. E1–E7 at the end pair each source observation with its command and output.

**Lint the raw directive, then prepend the boundary.** At 60 turns the 193 run lost the cascade on `history.ail` in the main clone. The literal in the directive was a pinned `AILANG=…/bin/ailang`, more specific than the PATH summary. Lint can surface that invitation but cannot predict the inferred cache read. At 32 turns the 194 run lost the cascade on the checkpoint after a successful status snapshot. Its directive explicitly allowed `/tmp` twice. A preamble alone would leave conflicting instructions [E2, fixture replay below].

**Correct the diagnosis.** A and E show shell reads failing inside otherwise successful runs. E even reports 0 for the `ls | head` pipeline despite the denial. B and C establish file tool write and read in the route temp directory. D shows a file read refusal banked as failure [E2]. The controller also observed execution of the pinned runtime. Distinguish ordinary shell sandbox errors from requests needing confirmation. The latter can cancel the cascade even though agy itself exits 0. See the command wildcard, explicit denials (including `rm -rf`), absolute writable rules and failed denied-actions verdict [E3]. No command allowlist expansion, shell retry or grant change.

**Call sites.** The search [E4] includes both skill trees and literal and variable providers. The raw `$(cat /tmp/agy_directive…)` launch at line 378 is the positive control. Apply the helper to every real agy role directive there. The second copy is controller-generated. Leave the fixed `reply with exactly: ok` probes at line 373 and `lane-probe.sh:212–213` alone. The scoped wrapper just dispatches argv. The configurable hierarchy test defaults to Claude and is outside this ticket's write scope [E4]. There is another real launch at `mission-control.sh:3082`. It consumes a separately constructed controller prompt or idle screen, with a possible home skill path and no operator-authored role directive file [E4]. Leave that launch alone. Applying this lint there could block controller startup before staging is possible. Correct the stale controller sentence as well as the stale chain sentence in this same bullet [E4, E5].

**Classification.** Harness input validation after lane selection. HD-2a covers routing, lane order, quota/ration thresholds and billing guards [E4]. Keep all those decisions intact, including the default executor fallback heads at `mission-stapledon.env:15` and `mission-world.env:153` [E4]. Return a dirty draft for correction on the same lane. Do not mark the lane dead.

**One day, two dependent steps.** M1 (~25 minutes) install two fixture copies and the 19-arm suite, witness red, then implement the helper (~185 lines plus 56 fixture lines). M2 (~25 minutes plus driver gate) wire registration, add the lane assertion before editing the canonical recipe, update that bullet and the fragment, run proofs. Budget the measured 417 s base gate [E7] plus retry margin. `registry_reuse` is `none` for both steps. Local Bash launch and test integration only [E5], with no AILANG package or module capability. Reuse `test-tmp.sh` and the suite runner. Use Python 3 standard library inline for physical path resolution and regex, following the inline interpreter precedent in [E5]. No new package, dependency download or Bash 4 features.

## Interface and path decisions

- Run `/bin/bash tools/launchd/lib/agy-directive.sh` or source it and call `mc_agy_directive`. Pass an absolute workspace and unprefixed provider model. Use the same environment as the launch. The child TMPDIR is the physical path of `${AILANG_AGY_HOME_ROOT:-$HOME/.ailang/state/agy}/<route>/tmp/`. Only the case-sensitive `api/` prefix selects `apikey`. Otherwise use `subscription`. Ignore the controller TMPDIR. Match the join, symlink resolution and trailing slash in [E3] without creating directories. Reject relative roots. For a missing leaf use the resolved existing prefix.
- Use separate `go env GOCACHE` and `go env GOMODCACHE` when Go exists, otherwise the environment, counting only absolute roots. An installed but failing Go aborts. The executor reads raw env and computes defaults [E3]. A Go config file can differ. Keep both absolute cache variables exported consistently if using custom caches. Treat an unidentified cache as outside.
- `lint` prints one `agy-outside: <original token>` on stdout per unacknowledged occurrence, in text order including duplicates. 0 means no findings and empty stdout, 3 means findings, 2 means usage or detected setup error. Any other nonzero status (e.g. Python I/O failure) also blocks launch. Lint before adding the preamble because it names the forbidden examples. Keep the per-run directive stable between lint and read.
- The exact `token = re.compile(...)` below defines the grammar, line by line. Start at line start, whitespace, the listed Markdown/shell delimiters (including `=`), or a colon except before `//`. Consume an optional named home/temp prefix, slash and at least one non-delimiter. Split PATH at colons. Drop final `.!?` except terminal `/.` or `/..`. Match full roots or slash descendants after physical resolution. Flag parent components conservatively. Thus a sibling with a common string prefix fails.
- `/tmp` aliases `/private/tmp` on this host [E1]. Neither spelling grants access. Flag both outside the actual roots, while allowing a workspace under either alias. Preserve the spelling for diagnosis. Treat `~/`, `$HOME/` and `${HOME}/` as suspect because the operator and isolated homes differ [E3, E4]. Map literal `$TMPDIR/` and `${TMPDIR}/` to the child temp. Never evaluate directive text.
- No implicit exception for assignments. `--allow-exec` accepts one exact absolute spelling per flag after controller review of **every** use. No descendants, sibling prefixes or other paths. A read of the identical acknowledged spelling would also be hidden. Stage it and remove the exception in that case. No permissions are added.
- Negative examples and non-path prose shaped like tokens can trigger findings. Split or dynamically constructed names, embedded whitespace even in quotes, escaped punctuation, shell substitutions, relative paths and paths supplied only by another document can evade lint or be truncated. Standalone `/` is ignored to avoid the division-like separators in 193. URL `://` is skipped. Use simple absolute tokens for review and workspace-relative paths for staged inputs. A clean lint cannot guarantee success.

## M1 — tests first

Install the two raw files under `tools/launchd/testdata/agy-directive/` beside the other fixture families [E5]. The blocks below are inert fixture data. Do not execute their contents. They reproduce the controller copies byte for byte, so this also works in a slot that cannot read the evidence directory.

```bash
mkdir -p tools/launchd/testdata/agy-directive
cat > tools/launchd/testdata/agy-directive/agy_directive_iter193_runA.txt <<'DATA210'
MISSION-ROLE: executor

You are the SPRINT EXECUTOR for Stapledon's Voyage mission iteration 193 (unattended; no human present). Work test-first.

Workspace: /Users/voightkampff/dev/sunholo-data/stapledons-godot-iter193 (branch mission/stapledon-iter193-ll18). Read CLAUDE.md first.
Design: design_docs/planned/r3/loop-dish-physics-reach.md (checks DR-1..DR-14; the [Q193]/[C193] revisions bind). Plan: design_docs/planned/r3/loop-dish-physics-reach-sprint.md (its Plan-time verification P12-P16 and "Decisions made in planning" are binding) and .ailang/state/sprints/sprint_R3-LOOP-DISH-PHYSICS-REACH.json.

THIS RUN: implement slices D1a, D1b, D4a — in that order, exactly as the plan's milestone entries specify (files, DR checks, mutations, acceptance). Earlier slices are already in the tree (none: this is the first run; HEAD is the plan commit 53822aed). Do not start any later slice.

Per slice:
1. Write the slice's named checks in sim/loop/chart_test.ail first (they must fail or not compile), then the code.
2. Run the slice's gate commands from the sprint JSON exactly (pinned runtime AILANG=/Users/voightkampff/dev/sunholo-data/stapledons-godot/runtime/bin/ailang; perl alarms; the chart-test command prints a heartbeat every 60 s so the run is never silent for 10 minutes). Always: `make loop-firewall` and `git diff --exit-code c9073554 -- tests/fixtures/loop/` (must be empty).
3. For each DR check the slice adds, run the plan's named mutation once by hand (edit, run the single check or chart-test, confirm it FAILS, revert the edit exactly) and record killed/survived.
4. Save a snapshot: `mkdir -p .godot/tmp/snap && git diff HEAD > .godot/tmp/snap/<slice-id>.patch && git status --porcelain > .godot/tmp/snap/<slice-id>.status` (read-only git; the patch is cumulative from the run's start).

Hard rules:
- NO git write operations at all: no add, commit, stash, checkout, reset, branch, push, rebase. The controller commits.
- Never run `make loop-test`, `make loop-parity`, `make loop-chart-parity`, `make play-quick`, `make loop-real-chart`, `make test`, `make golden` or anything with LONG=1 (they are slow and silent; the controller runs them).
- D-224 binds: this is a rule REPLACEMENT, no new catalogue id, Setup field or header flag. In every selected and dial universe (short list) the game must stay byte-identical: the parent's memo, records and fixtures. Never edit a golden or fixture to make a check pass; never weaken a test or delete a control (CC-13 memoKept120 and every existing chart check must stay green). A number that differs from the design (a list radius, a pool size, a cost) is a FINDING to report, not a pin to edit.
- Do not run `make loop-far-beacons` or any 3,000 ly sphere draw yourself (they take minutes); the controller runs them.
- AILANG string concatenation is `++` for lists only; for strings use concat([..]) / join(sep, [..]) / "${expr}".
- Keep the kernel pure; only sim/loop/truth.ail reads histories (D-68). Do not touch files outside the slice's list.
- If a gate fails and you cannot fix it within the slice, stop and report precisely (command, output tail).

Final message: per slice — files changed, checks added, gate results (chart-test N/N and wall time, firewall PASS/FAIL, fixtures diff empty?), mutations run and killed/survived, deviations from the plan with reasons, and any finding.
DATA210
cat > tools/launchd/testdata/agy-directive/agy_directive_iter194_runA.txt <<'DATA210'
MISSION-ROLE: executor

You are the SPRINT EXECUTOR for Stapledon's Voyage mission iteration 194 (unattended; no human present). Work test-first.

Workspace: /Users/voightkampff/dev/sunholo-data/stapledons-godot-iter194 (branch mission/stapledon-iter194-ll21). Read CLAUDE.md first.
Design: design_docs/planned/r3/loop-one-rule-set.md (checks OR-1..OR-17; its §4a, §4b and the Quorum verification log bind).
Plan: design_docs/planned/r3/loop-one-rule-set-sprint.md (the "Eight executor runs" table, the Test protocol, your run's section, Plan-time verification and Questions for the controller are binding) and .ailang/state/sprints/sprint_R3-LOOP-ONE-RULE-SET.json (`runs[]` lists each run's gates).

THIS RUN: run A (S0: parent fixtures, OR-10 canon golden, the old-kernel prefix capture) — exactly as the plan's section for run A specifies (files, checks, order, gates). Already in the tree: the design and plan commits only (no code yet). Do not start any later run's work.

Steps:
1. Write the run's named checks first where the plan says so (they must fail or not compile), then the code.
2. Run the run's gate commands from the sprint JSON `runs[]` entry for A, exactly, with the pinned runtime
   (`export PATH=/Users/voightkampff/dev/sunholo-data/stapledons-godot/runtime/bin:$PATH`; `ailang --version` must say v1.0.0),
   each under its perl alarm, and wrap any gate longer than a minute in the plan's `gate194` heartbeat so you are never silent
   for 10 minutes. Also always run `make loop-firewall` (1 s).
3. For each new named check this run adds, run its mutation once by hand (edit, run, confirm it FAILS, revert exactly) and
   record killed/survived.
4. Save a snapshot at the end (read-only git):
   `mkdir -p .godot/tmp/snap && git diff HEAD > .godot/tmp/snap/runA.patch && git status --porcelain > .godot/tmp/snap/runA.status && git ls-files --others --exclude-standard > .godot/tmp/snap/runA.untracked`

Hard rules:
- NO git write operations at all: no add, commit, stash, checkout, reset, restore, branch, push, rebase, rm. Delete files with plain `rm`. The controller commits.
- Never run `make loop-test`, `make loop-parity`, `make loop-chart-parity`, `make loop-real-chart`, `make test`, `make golden`, or anything with LONG=1.
- D-224 binds: current games stay byte-identical except the version line (AC-3). Never edit a golden or fixture to make a check pass unless the plan's step for this run says to re-record it, and then only with the command the plan gives. Never weaken a test or delete a control except a check the design's §7 says to delete. A number that differs from the design or plan is a FINDING to report, not a pin to edit.
- Keep the kernel pure; only sim/loop/truth.ail reads histories (D-68). Do not touch files outside the plan's list for this run.
- AILANG: string concatenation is "${a}${b}" or concat/join; `++` is for lists.
- If a gate fails and you cannot fix it within the run, stop and report precisely (command, output tail). A result that looks like a sandbox or permission denial is UNINFORMATIVE, not a pass or fail.
- Stay inside the workspace and /tmp (scratch names containing i194). Read files only inside the workspace or /tmp; the runtime path above is for executing `ailang` only.

Final message: files changed, checks added, each gate's command and result (with counts and wall time), mutations run and killed/survived, deviations from the plan with reasons, and any finding.
DATA210
shasum -a 256 tools/launchd/testdata/agy-directive/*.txt
```

Expected `shasum -a 256` output for the two copies

```text
7a453f46928fd576c58b302e6a75b42296f7631a6a3ee306add16deb7bac5fbb  tools/launchd/testdata/agy-directive/agy_directive_iter193_runA.txt
f3fc9e769fd74fcbee09ae9fb48d25e47f7c2c17c775748b1ebb5efc275d994f  tools/launchd/testdata/agy-directive/agy_directive_iter194_runA.txt
```

### New `tools/launchd/test_agy_directive.sh`

Use the whole file. Run the clean-env directive gate once before adding the helper. Require red on the missing helper, then green after the next block.

```bash
cat > tools/launchd/test_agy_directive.sh <<'I210'
#!/bin/bash
# Offline. Only python3 and, in D13/D14, a fake go on the helper's PATH.
set -eu
HERE=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)
. "$HERE/lib/test-tmp.sh"
T=$(mc_test_mktemp_d agy-directive)
trap 'rm -rf "$T"' EXIT
helper=$HERE/lib/agy-directive.sh
fx=$HERE/testdata/agy-directive
mkdir -p "$T/only" "$T/home" "$T/ws" "$T/out"
ln -s "$(command -v python3)" "$T/only/python3"
ln -s "$T/out" "$T/ws/link"
ln -s "$T/out" "$T/alias"
unset AILANG_AGY_HOME_ROOT
export HOME=$T/home GOCACHE=$T/build GOMODCACHE=$T/mod
m=gemini-4-neon-high
sub=$HOME/.ailang/state/agy/subscription/tmp
api=$HOME/.ailang/state/agy/apikey/tmp
base=/Users/voightkampff/dev/sunholo-data/stapledons-godot
bin=$base/runtime/bin
f=$T/directive
opts=(--workspace "$T/ws" --model "$m")
passed=0 failed=0
check() {
  local id=$1 want=$2 expected=$3 rc=0 got
  shift 3
  local -a run=(/bin/bash "$helper")
  if [ "$id" = D17 ]; then
    run=(/bin/bash -uc '. "$1" || exit $?; shift; mc_agy_directive "$@"' test "$helper")
  fi
  got=$(PATH="$T/only" "${run[@]}" "$@" 2>"$T/err") || rc=$?
  if [ "$rc" = "$want" ] && [ "$got" = "$expected" ]; then
    echo "PASS $id"
    passed=$((passed + 1))
  else
    printf 'FAIL %s rc=%s expected=%s\n%s\n' "$id" "$rc" "$want" "$got"
    cat "$T/err"
    failed=$((failed + 1))
  fi
}
check D01 3 "agy-outside: $bin/ailang" lint --workspace "$base-iter193" --model "$m" "$fx/agy_directive_iter193_runA.txt"
check D02 3 "agy-outside: $bin
agy-outside: /tmp
agy-outside: /tmp" lint --workspace "$base-iter194" --model "$m" "$fx/agy_directive_iter194_runA.txt"
printf '%s\n' 'Read docs/a.md and ./notes. Save .godot/tmp/snap/a. Use a / b. See https://example.org/a.' > "$f"
check D03 0 '' lint "${opts[@]}" "$f"
printf '%s\n' "$T/ws $T/ws/a $sub/x $GOCACHE/x $GOMODCACHE/y" '$TMPDIR/c ${TMPDIR}/d' > "$f"
check D04 0 '' lint "${opts[@]}" "$f"
echo '(/tmp/x), `/private/tmp/i194-ll21/A/checkpoint.md`.' > "$f"
check D05 3 'agy-outside: /tmp/x
agy-outside: /private/tmp/i194-ll21/A/checkpoint.md' lint "${opts[@]}" "$f"
echo "$api/y $sub/x" > "$f"
check D06 3 "agy-outside: $sub/x" lint --workspace "$T/ws" --model "api/$m" "$f"
echo "$T/out/subscription/tmp/x $sub/y" > "$f"
AILANG_AGY_HOME_ROOT="$T/alias" check D07 3 "agy-outside: $sub/y" lint "${opts[@]}" "$f"
check D08 0 "AGY FILE BOUNDARY (applies throughout this run)
One refused tool call ends the whole run as a failure.
Read and write only inside the workspace ($T/ws), \$TMPDIR ($sub/) or the Go build and module caches ($GOCACHE, $GOMODCACHE).
The shell is sandboxed too. Never try a shell read of an outside path.
Keep scratch and checkpoints in \$TMPDIR or the workspace, never /tmp, /private/tmp or agy's own brain/scratch directory.
You may execute a binary by absolute path. Do not read or list outside paths.
Never request unsandboxed execution.
If a needed input is outside these roots, stop and report it in your final message without trying to access it." preamble "${opts[@]}"
echo "PATH=$bin:\$PATH $bin/helper $bin/child $bin-old /tmp" > "$f"
check D09 3 "agy-outside: $bin/child
agy-outside: $bin-old
agy-outside: /tmp" lint "${opts[@]}" --allow-exec "$bin" --allow-exec "$bin/helper" "$f"
check D10 0 '' lint --workspace "$base-iter193" --model "$m" --allow-exec "$bin/ailang" "$fx/agy_directive_iter193_runA.txt"
echo '~/cache/a, $HOME/x. ${HOME}/.gemini/brain/id/scratch/y!' > "$f"
check D11 3 'agy-outside: ~/cache/a
agy-outside: $HOME/x
agy-outside: ${HOME}/.gemini/brain/id/scratch/y' lint "${opts[@]}" "$f"
echo "$T/ws-other/z $T/ws/link/x $T/ws/../ws/a" > "$f"
check D12 3 "agy-outside: $T/ws-other/z
agy-outside: $T/ws/link/x
agy-outside: $T/ws/../ws/a" lint "${opts[@]}" "$f"
cat > "$T/only/go" <<'STUB'
#!/bin/bash
case "$*" in
  'env GOCACHE') echo "$HOME/gc" ;;
  'env GOMODCACHE') echo "$HOME/gm" ;;
  *) exit 9 ;;
esac
STUB
chmod +x "$T/only/go"
echo "$HOME/gc/a $HOME/gm/b $GOCACHE/y" > "$f"
check D13 3 "agy-outside: $GOCACHE/y" lint "${opts[@]}" "$f"
printf '#!/bin/bash\nexit 9\n' > "$T/only/go"
check D14 2 '' lint "${opts[@]}" "$f"
mv "$T/only/go" "$T/go.disabled"
check D15 2 '' lint --workspace "$T/ws" "$f"
check D16 2 '' lint "${opts[@]}" "$T/missing"
echo "$sub/ok /tmp/no" > "$f"
check D17 3 'agy-outside: /tmp/no' lint "${opts[@]}" "$f"
check D18 3 'agy-outside: /tmp
agy-outside: /tmp' lint --workspace "$base-iter194" --model "$m" --allow-exec "$bin" "$fx/agy_directive_iter194_runA.txt"
history=$base/runtime/cache/registry/sunholo/worlds/0.6.0/history.ail
echo "AILANG=$bin/ailang; read $history." > "$f"
check D19 3 "agy-outside: $history" lint "${opts[@]}" --allow-exec "$bin/ailang" "$f"
echo "agy directive: $passed passed, $failed failed"
[ "$failed" = 0 ] && [ "$passed" = 19 ]
I210
chmod +x tools/launchd/test_agy_directive.sh
```

### New `tools/launchd/lib/agy-directive.sh`

```bash
cat > tools/launchd/lib/agy-directive.sh <<'I210'
#!/bin/bash
# Bash 3.2. Source for mc_agy_directive or run this file. No agy call.
# Lint the raw role directive, never the preamble (it names forbidden roots).
mc_agy_directive() {
  local op=${1-} ws= model= file= route=subscription root gc gm
  local -a ack=()
  local usage='usage: agy-directive.sh preamble|lint --workspace ABS --model MODEL [--allow-exec ABS ...] [FILE for lint]'
  if [ "$#" -gt 0 ]; then shift; fi
  while [ "$#" -ge 2 ]; do
    case "$1" in
      --workspace) ws=$2 ;;
      --model) model=$2 ;;
      --allow-exec) [[ $op = lint && $2 = /* && $2 != / ]] || break; ack+=("$2") ;;
      *) break ;;
    esac
    shift 2
  done
  if [[ $op = lint && $# = 1 && $1 != -* ]]; then
    file=$1
    [[ -f $file && -r $file ]] || { echo "agy-directive: unreadable $file" >&2; return 2; }
  elif [[ $op != preamble || $# != 0 ]]; then
    echo "$usage" >&2; return 2
  fi
  root=${AILANG_AGY_HOME_ROOT:-${HOME-}/.ailang/state/agy}
  if [[ $ws != /* || $root != /* || -z $model || $model = -* || $model = agy:* ||
        ( -z ${HOME-} && -z ${AILANG_AGY_HOME_ROOT-} ) ]]; then
    echo "$usage (absolute home root required)" >&2; return 2
  fi
  case "$model" in api/*) route=apikey ;; esac
  if command -v go >/dev/null 2>&1; then
    gc=$(go env GOCACHE) && gm=$(go env GOMODCACHE) || {
      echo 'agy-directive: go env failed' >&2; return 2
    }
  else
    gc=${GOCACHE-}; gm=${GOMODCACHE-}
  fi
  # Resolve existing symlinks even for a not-yet-created tmp or checkpoint.
  python3 -I -B -S - "$op" "$ws" "$root/$route/tmp" "$gc" "$gm" "$file" ${ack[@]+"${ack[@]}"} <<'PY'
import os, re, sys

op, workspace, temp, gc, gm, file, *allowed = sys.argv[1:]
def physical(path):
    return os.path.realpath(os.path.normpath(path))

ws, tmp = physical(workspace), physical(temp)
caches = [physical(p) for p in (gc, gm) if p.startswith("/")]
roots = [ws, tmp] + caches
if "/" in roots or any("\n" in p for p in roots):
    print("agy-directive: unsafe root", file=sys.stderr)
    sys.exit(2)
if op == "preamble":
    print(f"""AGY FILE BOUNDARY (applies throughout this run)
One refused tool call ends the whole run as a failure.
Read and write only inside the workspace ({ws}), $TMPDIR ({tmp}/) or the Go build and module caches ({', '.join(caches) or 'none identified'}).
The shell is sandboxed too. Never try a shell read of an outside path.
Keep scratch and checkpoints in $TMPDIR or the workspace, never /tmp, /private/tmp or agy's own brain/scratch directory.
You may execute a binary by absolute path. Do not read or list outside paths.
Never request unsandboxed execution.
If a needed input is outside these roots, stop and report it in your final message without trying to access it.""")
    sys.exit(0)

# Keep the spelling for diagnostics and exact acknowledgements. No shell expansion.
token = re.compile(r"""(?:^|:(?!//)|[\s`'"(<\[{;,=|>&])((?:~|\$HOME|\$\{HOME\}|\$TMPDIR|\$\{TMPDIR\})?/[^\s`'"()<>\[\]{}:;,|&]+)""")
bad = False
with open(file, encoding="utf-8") as directive:
    for line in directive:
        for raw in token.findall(line):
            path = raw if raw.endswith(("/.", "/..")) else raw.rstrip(".!?")
            if path in allowed and ".." not in path.split("/"):
                continue
            expanded = re.sub(r"^\$(?:TMPDIR|\{TMPDIR\})(?=/)", lambda _: tmp, path)
            if expanded.startswith("/") and ".." not in expanded.split("/"):
                resolved = os.path.realpath(expanded)
                if any(resolved == r or resolved.startswith(r + "/") for r in roots):
                    continue
            print("agy-outside: " + path)
            bad = True
sys.exit(3 if bad else 0)
PY
}

if [[ ${BASH_SOURCE[0]} = "$0" ]]; then
  mc_agy_directive "$@"
fi
I210
chmod +x tools/launchd/lib/agy-directive.sh
```

### Fixture replay

From the prototype root I ran the equivalent of the following loop. Keep both occurrences in 194. The transcript-only paths are exercised separately in D05 and D19.

```bash
for i in 193 194; do
  rc=0
  /bin/bash tools/launchd/lib/agy-directive.sh lint \
    --workspace "/Users/voightkampff/dev/sunholo-data/stapledons-godot-iter$i" \
    --model gemini-4-neon-high "tools/launchd/testdata/agy-directive/agy_directive_iter${i}_runA.txt" || rc=$?
  echo "rc=$rc"
done
```

```text
agy-outside: /Users/voightkampff/dev/sunholo-data/stapledons-godot/runtime/bin/ailang
rc=3
agy-outside: /Users/voightkampff/dev/sunholo-data/stapledons-godot/runtime/bin
agy-outside: /tmp
agy-outside: /tmp
rc=3
```

## M2 — wire the role recipe and gate it

### Register in `make/test.mk`

One tab-indented entry in `LAUNCHD_SUITES` after the lane suite. Keep the final backslash. Leave the glob and `run-suites.sh` unchanged [E5]. Apply the three patches below once from the root.

```bash
patch -p1 <<'PATCH210'
--- a/make/test.mk
+++ b/make/test.mk
@@ -103,6 +103,7 @@
 	tools/launchd/test_pi_ext_args.sh \
 	tools/launchd/test_pi_probe_provider_error.sh \
 	tools/launchd/test_agy_lane.sh \
+	tools/launchd/test_agy_directive.sh \
 	tools/launchd/test_pi_controller_note.sh \
 	.claude/skills/sprint-evaluator/scripts/test_ci_gate.sh \
 	.claude/skills/sprint-evaluator/scripts/test_check_acceptance_criteria.sh \
PATCH210
```

### Add arm 6 in `tools/launchd/test_agy_lane.sh`

Yes. The lane suite ends with controller selection [E5, E6]. A green helper suite alone would miss a raw prompt sent to agy. Scope the assertion to step 2 of the canonical agy bullet. Before the recipe patch the clean-env lane gate must fail with `FAIL agy recipe must lint, prepend and launch in order`.

```bash
patch -p1 <<'PATCH210'
--- a/tools/launchd/test_agy_lane.sh
+++ b/tools/launchd/test_agy_lane.sh
@@ -117,4 +117,21 @@
 grep -q 'agy:\*)' "$DRIVER" && grep -q 'AILANG_SECRETS_LANE=agy-controller' "$DRIVER" && grep -q '_mc_probe_agy "${m#agy:}"' "$DRIVER" \
   || fail "controller selection missing agy probe or agy-controller secrets lane"
 echo "PASS controller selection supports agy via _mc_probe_agy and agy-controller"
+
+# 6. The real role recipe must guard the launch and send the prefixed prompt.
+route="$ROOT/.claude/skills/mission-control/resources/gate-3-route.md"
+awk '
+  /^- \*\*`PROVIDER=agy`/ { agy=1; next }
+  agy && /^- / { exit }
+  agy && /^  2\. / { real=1 }
+  real && /^  3\. / { exit }
+  real && /helper=.*tools\/launchd\/lib\/agy-directive\.sh/ { h=NR }
+  real && /"[$]helper" lint .*"[$]DIRECTIVE" \|\| exit [$]\?/ { l=NR }
+  real && /boundary=.*"[$]helper" preamble .* \|\| exit [$]\?/ { p=NR }
+  real && /PROMPT="[$]boundary".*"[$]body"/ { b=NR }
+  real && /agy-role -- ailang exec agy/ { a=NR }
+  real && /--json "[$]PROMPT"/ { j=NR }
+  END { exit !(h && h<l && l<p && p<b && b<a && a<j) }
+' "$route" || fail "agy recipe must lint, prepend and launch in order"
+echo "PASS agy role recipe guards and prepends the boundary"
 echo "ALL PASS test_agy_lane.sh"
PATCH210
```

### Edit `.claude/skills/mission-control/resources/gate-3-route.md`

Keep the probe, quota and ledger instructions unchanged. This is the complete replacement diff against [E4].

```bash
patch -p1 <<'PATCH210'
--- a/.claude/skills/mission-control/resources/gate-3-route.md
+++ b/.claude/skills/mission-control/resources/gate-3-route.md
@@ -361,8 +361,8 @@
     the text response). Do NOT pin `MISSION_EXECUTOR_MODEL=gemini:…` expecting worktree edits — that
     is a follow-up (bridge work), not this lane. generator≠judge: gemini (Google) is a distinct
     provider from any Anthropic/OpenAI executor, so it is a valid independent evaluator/reviewer.
-- **`PROVIDER=agy`** (added 2026-11-23, attended; **wired, not in any chain yet** — placing it is
-  Mark's D6 call after the agent smoke gate). Google's Antigravity CLI through the AILANG executor
+- **`PROVIDER=agy`** heads the default executor FALLBACK in `tools/launchd/mission-env/mission-stapledon.env`
+  and `tools/launchd/mission-env/mission-world.env`. Google's Antigravity CLI through the AILANG executor
   `internal/executor/agy`, reached ONLY via `ailang exec agy` — never bare `agy` (the executor owns
   the isolated HOME, the permission rules, and the exit-0 soft-denial verdict). Pin forms:
   `agy:gemini-4-neon-high` = Google AI **subscription** (flat rate, bucket `google`);
@@ -374,19 +374,55 @@
      `unknown provider "agy"` = the installed `ailang` predates the executor (reinstall, not a lane fault).
      `make agy-signin` in the error = the subscription is not signed in on this machine (attended fix).
   2. **Real run — reuse the codex recipe's guards BY REFERENCE** (per-iteration directive file,
-     `< /dev/null`, backgrounded bounded `date +%s` cap, NO git write operations in the directive):
-     `/bin/bash "$MISSION_DRIVER_ROOT/scripts/mission_scoped_run.sh" agy-role -- ailang exec agy --model "$M" --workspace "$WT" --timeout 30m --json "$(cat /tmp/agy_directive_iter<N>.txt)" > /tmp/agy_run_iter<N>.json`.
+     size check, NO git write operations in the directive, stdin closed, bounded background run).
+     In a Bash launch script set `$N` to the iteration. Use the model after `agy:` as `$M` and
+     the absolute workspace `$WT`. Stage every outside input the role must READ before launch.
+     Copy it into a gitignored directory under `$WT` or the route's `$TMPDIR` printed by
+     `preamble` and rewrite the directive. Keep role scratch there. The `/tmp` files below are
+     controller-only. Lint the raw directive. **Launch only on 0.** On 3 fix each
+     `agy-outside:` line and re-lint. For a pinned binary or PATH directory used ONLY to execute,
+     check every occurrence and add `--allow-exec "$bin"` before `"$DIRECTIVE"` (exact path,
+     repeatable). This grants no read/list access. Stop on any other error.
+     ```bash
+     DIRECTIVE="/tmp/agy_directive_iter${N}.txt"
+     helper="$MISSION_DRIVER_ROOT/tools/launchd/lib/agy-directive.sh"
+     [ -f "$DIRECTIVE" ] && [ "$(wc -c < "$DIRECTIVE")" -ge 200 ] || exit 64
+     /bin/bash "$helper" lint --workspace "$WT" --model "$M" "$DIRECTIVE" || exit $?
+     boundary=$(/bin/bash "$helper" preamble --workspace "$WT" --model "$M") || exit $?
+     body=$(cat "$DIRECTIVE") || exit $?
+     [ -n "$boundary" ] && [ -n "$body" ] || exit 64
+     PROMPT="$boundary"$'\n\n'"$body"
+     deadline=$(( $(date +%s) + 1800 ))
+     ( exec /bin/bash "$MISSION_DRIVER_ROOT/scripts/mission_scoped_run.sh" agy-role -- ailang exec agy \
+         --model "$M" --workspace "$WT" --timeout 30m --json "$PROMPT" < /dev/null ) > "/tmp/agy_run_iter${N}.json" &
+     pid=$!
+     while kill -0 "$pid" 2>/dev/null; do
+       if [ "$(date +%s)" -ge "$deadline" ]; then
+         kill "$pid" 2>/dev/null || :
+         sleep 2
+         kill -9 "$pid" 2>/dev/null || :
+         echo "agy 30-min cap — FLAG" >&2
+         break
+       fi
+       sleep 15
+     done
+     rc=0; wait "$pid" || rc=$?
+     echo "agy rc=$rc"
+     ```
      Read `.success`, `.error`, `.finish_reason`, `.cost_usd`, `.cost_provenance`. **`success:false`
-     with "soft-denied" is a lane failure** (agy refused a shell command its allowlist lacks —
-     `internal/executor/agy/route.go`); fall back and FLAG, never re-prompt in place.
+     with "soft-denied" is a lane failure.** One refused tool request can end the run. Check for
+     paths outside the workspace, route TMPDIR and Go caches (file tools OR shell). A sandboxed
+     shell may just print `Operation not permitted` and keep going. Inspect the worktree diff and
+     snapshot before fallback. The slice may already be complete. FLAG the failure and fall back
+     for remaining work. Never re-prompt in place.
   3. **Ration:** bucket `google` = `ailang mission quota --bucket google` (reads `agy -p /quota`,
      no model call): Gemini weekly paced at `AILANG_GOOGLE_DAILY_PACE` (15) %/calendar day, 2pp
      margin, unreadable = blocked. Attended agy use on the same account counts against it.
      **Ledger:** `cost_provenance: list-price-equivalent` (subscription) is NOT metered spend;
      `metered` (`api/`) IS — post it to the Gate-3 metered ledger like an OpenRouter run.
   4. **Not an evaluator yet:** `test_evaluator_skill_lane.sh` admits only `claude:*`/`pi:*` judges
-     (measured skill support); agy's skill loading is unmeasured. Not a controller either — the
-     driver skips `agy:` controller entries by name.
+     (measured skill support). The separate `agy:` controller launch is in
+     `tools/launchd/mission-control.sh`.
 - **`PROVIDER=pi`** (executor role — added 2026-08-06, Mark: codex-quota offload after the codex
   bucket dried; gate trial = agent smoke 23/23 + the #590 mission replay, 12/13 held-out landed
   tests at $0.076/12.6 min — memory `project_pi_deepseek_flash_mission_trial`). pi CLI at
PATCH210
```

### Add the release fragment [E5]

```bash
cat > changelogs/unreleased/2026-12-20-agy-directive-boundary.md <<'I210'
### Fixed — agy role directives could send work outside the sandbox (2026-12-20)

A refused registry read and a checkpoint write ended Stapledon agy runs 193 and 194.
The [Gate 3 recipe](https://github.com/sunholo-data/ailang/blob/dev/.claude/skills/mission-control/resources/gate-3-route.md)
now checks outside paths before launch, distinguishes execute-only pins and prepends the workspace
and route-specific scratch limits. Inspect the snapshot before retrying unfinished work.
Tracks `soft-deny:agy-executor-read_file` and `soft-deny:agy-executor-write_file`.
I210
```

## Executor gates and controller handoff

Restrict the executor diff to the eight files specified above (count the fixtures separately). No other edits. No changes to `internal/`, `cmd/`, `.agents/`, workflows, the driver, mission env files or serial runner. Keep scratch out of the change.

Run these from the root, in order. The expected focused results are 3 syntax exits 0 with no output, 19 PASS lines ending `agy directive: 19 passed, 0 failed`, then 7 PASS lines and `ALL PASS test_agy_lane.sh` (6 before [E6]). The existing runner supplies the clean environment [E5]. No live Go binary, agy, credentials or network needed by the new suite. Inspect the make log even on failure.

```bash
set -e
for f in tools/launchd/lib/agy-directive.sh tools/launchd/test_agy_directive.sh tools/launchd/test_agy_lane.sh; do
  /bin/bash -n "$f"
done
env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/test_agy_directive.sh
env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/test_agy_lane.sh
mkdir -p .fleet_i210
rc=0
make test-launchd-drivers >.fleet_i210/after.log 2>&1 || rc=$?
grep -E '^(──── (FAIL|PASS tools/launchd/test_agy_)|run-suites:|launchd drivers:)' .fleet_i210/after.log
echo "make rc=$rc"
```

**Expected denominator 68.** The syntax glob and explicit list are separate. The runner counts each argument across the two lists [E5]. Dry-run on the proposed makefile copy from the base root gave

```console
$ make -n -f .fleet_i210/test.mk test-launchd-drivers | awk '/^\/bin\/bash tools\/launchd\/lib\/run-suites.sh /{for(i=4;i<=NF;i++) if($i ~ /\.sh$/){n++;if($i ~ /test_agy_/)print n,$i} print "suites",n}'
30 tools/launchd/test_agy_lane.sh
31 tools/launchd/test_agy_directive.sh
suites 68
```

**Separate executor and controller results.** The base had 7 failures [E7]. The existing `test_agents_skills_sync.sh` checks canonical and generated content for equality [E5]. Expect it to report drift after the canonical edit until controller sync. In a clean host environment before sync that predicts `run-suites: 1 of 68 suites FAILED:`. With exactly the same seven inherited failures it predicts 8 of 68. Compare names and diagnostics, never accept a count alone. Report the actual make rc and all failures. Stop on any new failure beyond that expected mirror drift and investigate in scope. Never mask it by filtering the list or editing the mirror. Continue the independent proofs below even if the host gate is red.

The **controller alone** regenerates with `/bin/bash tools/launchd/sync-agents-skills.sh` after the executor, then reruns `make test-launchd-drivers` on a capable host. The clean target is exit 0 with `run-suites: all 68 suites passed` followed by `launchd drivers: tests + bash 3.2 syntax OK`. This is a target, not a measured green run. No mirror gate for the executor.

## Offline recipe proof

Run this block with `/bin/bash` from the root. It copies only the launch portion through PID capture, redirects the two host filenames into private scratch and substitutes an argv recorder for the scoped runner. It checks refusal before spawn and the byte order of the single prompt argument. The replacement strings in the clean control are synthetic. Do not send either fixture to a model.

```bash
set -eu
mkdir -p .fleet_i210
S=$(mktemp -d "$PWD/.fleet_i210/recipe.XXXXXX")
mkdir -p "$S/scripts" "$S/tools/launchd/lib"
cp tools/launchd/lib/agy-directive.sh "$S/tools/launchd/lib/"
cat > "$S/scripts/mission_scoped_run.sh" <<'STUB'
set -eu
[ "$1 $2 $3 $4 $5" = "agy-role -- ailang exec agy" ]
printf '%s' "${!#}" > "$MISSION_DRIVER_ROOT/seen"
STUB
export MISSION_DRIVER_ROOT=$S M=gemini-4-neon-high N=194
export WT=/Users/voightkampff/dev/sunholo-data/stapledons-godot-iter194
R=.claude/skills/mission-control/resources/gate-3-route.md
sed -n '/^     DIRECTIVE="\/tmp\/agy_directive_iter/,/^     pid=\$!/p' "$R" |
  sed 's@/tmp/agy_@$MISSION_DRIVER_ROOT/agy_@g' > "$S/run"
grep -q 'pid=\$!' "$S/run"
echo 'wait "$pid"' >> "$S/run"
f=$S/agy_directive_iter194.txt
cp tools/launchd/testdata/agy-directive/agy_directive_iter194_runA.txt "$f"
rc=0
/bin/bash "$S/run" || rc=$?
[ "$rc" = 3 ] && [ ! -e "$S/seen" ] || exit 1
echo "dirty rc=$rc, no launch"
sed 's@/Users/voightkampff/dev/sunholo-data/stapledons-godot/runtime/bin@./bin@g;s@/tmp\([; ]\)@$TMPDIR\1@g' "$f" > "$S/clean"
cp "$S/clean" "$f"
/bin/bash "$S/run"
boundary=$(/bin/bash "$S/tools/launchd/lib/agy-directive.sh" preamble --workspace "$WT" --model "$M")
printf '%s\n\n%s' "$boundary" "$(cat "$f")" > "$S/want"
cmp "$S/seen" "$S/want"
echo "clean rc=0, exact prompt"
```

Measured output on the scratch recipe

```text
agy-outside: /Users/voightkampff/dev/sunholo-data/stapledons-godot/runtime/bin
agy-outside: /tmp
agy-outside: /tmp
dirty rc=3, no launch
clean rc=0, exact prompt
```

## Mutation proofs

Execute the entire block. The numbered change list is the arm-to-mutation map. Each tuple names the exact old and new strings and its comment names the defect. Each run starts from the original helper. Assert a unique replacement, valid Bash syntax, suite rc 1 and the named failure line. If the reported helper statuses match, the failure was a stdout mismatch. Arm 6 kills sending the raw body even with both helper calls present. The final two runs target the executor's actual files. Preserve the output in the executor report.

The first D17 prototype let a CLI dispatch on source survive because the following call overwrote the source status. The version above checks the dot command immediately. The proof below killed all 20 mutants on scratch copies.

```bash
python3 - <<'PY210'
from pathlib import Path
import os, shutil, subprocess, tempfile
scratch = Path(".fleet_i210")
scratch.mkdir(exist_ok=True)
root = Path(tempfile.mkdtemp(dir=scratch)).resolve()
d = Path("tools/launchd")
h = d/"lib/agy-directive.sh"
r = Path(".claude/skills/mission-control/resources/gate-3-route.md")
for path in [h, r, d/"test_agy_directive.sh", d/"test_agy_lane.sh", d/"mission-control.sh",
             d/"lib/test-tmp.sh", d/"lib/lane-probe.sh", d/"lib/codex-auth-profile.sh",
             d/"lib/secrets-scope.sh", Path("scripts/mission_scoped_run.sh")]:
    (root/path).parent.mkdir(exist_ok=True, parents=True)
    shutil.copy2(path, root/path)
shutil.copytree(d/"testdata/agy-directive", root/d/"testdata/agy-directive")
env = dict(HOME=os.environ["HOME"], PATH=os.environ["PATH"], TMPDIR=str(root))
def run(base, suite, label=None):
    out = subprocess.run(["/bin/bash", str(base/d/("test_agy_"+suite+".sh"))],
                         env=env, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    if label:
        rows = [s for s in out.stdout.splitlines() if s.startswith("FAIL "+label+" ")]
        assert out.returncode == 1 and rows, (label, out.stdout)
        print("KILLED", rows[0], flush=True)
    else:
        assert out.returncode == 0, out.stdout
        print("GREEN", base, out.stdout.splitlines()[-1], flush=True)
run(root, "directive")
run(root, "lane")
src = h.read_text()
changes = [
    (";,=|>&", ";,|>&"),                                      # D01 drop assignment boundary
    ("{}:;,|&", "{};,|&"),                                    # D02 swallow :$PATH
    ("(?!//)", ""),                                           # D03 flag URL
    ("[ws, tmp] + caches", "[ws, tmp]"),                      # D04 lose Go roots
    ('if path in allowed', 'if path.startswith("/private/tmp/") or path in allowed'), # D05
    ("route=apikey", "route=subscription"),                    # D06
    ("AILANG_AGY_HOME_ROOT:-", "UNSET_ROOT:-"),               # D07
    ("Never request unsandboxed execution.", ""),               # D08
    ("path in allowed", "path.startswith(tuple(allowed))"),    # D09 prefix exemption
    ("path in allowed", "False"),                              # D10 ignore acknowledgement
    (r"~|\$HOME|", ""),                                       # D11 miss home forms
    ('resolved.startswith(r + "/")', 'resolved.startswith(r)'), # D12 sibling
    ("if command -v go", "if false && command -v go"),         # D13 skip go
    ("go env failed' >&2; return 2", "go env failed' >&2; return 0"), # D14 fail open
    ("-z $model || ", ""),                                    # D15 omit model check
    ("-f $file && -r $file", "-n $file"),                     # D16 lose file guard
    ('if [[ ${BASH_SOURCE[0]} = "$0" ]]', 'if true'),          # D17 run on source
    ("if path in allowed", "if allowed or path in allowed"),   # D18 blanket bypass
    ('if path in allowed', 'if "/registry/" in path or path in allowed'), # D19 exempt registry
]
for i, (old, new) in enumerate(changes, 1):
    assert src.count(old) == 1, old
    (root/h).write_text(src.replace(old,new))
    subprocess.run(["/bin/bash","-n",str(root/h)],check=True)
    run(root, "directive", "D%02d" % i)
(root/h).write_text(src)
route = r.read_text()
needle = '--json "$PROMPT" < /dev/null'
assert route.count(needle) == 1
(root/r).write_text(route.replace(needle, '--json "$body" < /dev/null'))
run(root, "lane", "agy recipe")
run(Path.cwd(), "directive")
run(Path.cwd(), "lane")
PY210
```

Measured proof log (`python3 mutate.py` in the prototype, paths shortened)

```text
GREEN <prototype>/.fleet_i210/tmpj63jztbd agy directive: 19 passed, 0 failed
GREEN <prototype>/.fleet_i210/tmpj63jztbd ALL PASS test_agy_lane.sh
KILLED FAIL D01 rc=0 expected=3
KILLED FAIL D02 rc=3 expected=3
KILLED FAIL D03 rc=3 expected=0
KILLED FAIL D04 rc=3 expected=0
KILLED FAIL D05 rc=3 expected=3
KILLED FAIL D06 rc=3 expected=3
KILLED FAIL D07 rc=3 expected=3
KILLED FAIL D08 rc=0 expected=0
KILLED FAIL D09 rc=3 expected=3
KILLED FAIL D10 rc=3 expected=0
KILLED FAIL D11 rc=3 expected=3
KILLED FAIL D12 rc=3 expected=3
KILLED FAIL D13 rc=3 expected=3
KILLED FAIL D14 rc=0 expected=2
KILLED FAIL D15 rc=3 expected=2
KILLED FAIL D16 rc=1 expected=2
KILLED FAIL D17 rc=2 expected=3
KILLED FAIL D18 rc=0 expected=3
KILLED FAIL D19 rc=0 expected=3
KILLED FAIL agy recipe must lint, prepend and launch in order
GREEN <prototype> agy directive: 19 passed, 0 failed
GREEN <prototype> ALL PASS test_agy_lane.sh
```

## Plan replay

I applied the fenced file writes and patches to another fresh scratch copy. The missing helper produced `agy directive: 0 passed, 19 failed`. Before the recipe patch the new lane arm reported `FAIL agy recipe must lint, prepend and launch in order`. All eight outputs then matched the tested copies byte for byte. The syntax checks, both focused suites and stub launch passed. The full make run below is the unmodified baseline only.

## Measurement record

Commands ran at the base slot root unless noted. These are evidence excerpts, not executor steps.

### E1 — Base and host

```console
$ git rev-parse --short=9 HEAD
/bin/bash --version | head -1
ls -ld /tmp
go env GOCACHE GOMODCACHE
command -v python3
80447e000
GNU bash, version 3.2.57(1)-release (arm64-apple-darwin25)
lrwxr-xr-x@ 1 root  wheel  11 Aug 13 04:51 /tmp -> private/tmp
/Users/voightkampff/.cache/ailang-mission-go
/Users/voightkampff/go/pkg/mod
/opt/homebrew/bin/python3
```

### E2 — Controller evidence, both banked results, transcripts, directives and five probes

```console
$ E="$HOME/.ailang/state/fleet-iter210"
for i in 193 194; do
  jq -r '[.num_turns,.cost_usd,.success,.error]|@tsv' "$E/agy_run_iter${i}_runA.json"
  tail -3 "$E/agy-iter$i-transcript.jsonl" | jq -r 'select(.error or .step_index==85) | [.step_index, (.error // .content)[0:220]]|@tsv'
  grep -nE 'AILANG=/|export PATH=|Stay inside' "$E/agy_directive_iter${i}_runA.txt" | cut -c1-195
done
grep -E '^###|^SUMMARY|Operation not permitted|soft-denied' "$E/agy-boundary-probes.md" | cut -c1-165
60	2.60632575	false	agy soft-denied 1 tool permission(s) [read_file(ReadFile)] — refused: "read_file"; the run did not get to do what it asked (permission posture: internal/executor/agy/route.go)
153	permission check failed for read_file "/Users/voightkampff/dev/sunholo-data/stapledons-godot/runtime/cache/registry/sunholo/worlds/0.6.0/history.ail": user denied permission for read_file(/Users/voightkampff/dev/sunholo-
12:2. Run the slice's gate commands from the sprint JSON exactly (pinned runtime AILANG=/Users/voightkampff/dev/sunholo-data/stapledons-godot/runtime/bin/ailang; perl alarms; the chart-test comma
32	1.65366525	false	agy soft-denied 1 tool permission(s) [write_file(Edit)] — refused: "write_file"; the run did not get to do what it asked (permission posture: internal/executor/agy/route.go)
85	Created At: 2026-12-19T22:22:35+01:00\nCompleted At: 2026-12-19T22:22:35+01:00\nCreated At: 2026-12-19T22:22:35+01:00\nCompleted At: 2026-12-19T22:22:35+01:00\nCommand exited with code 0.\n\nCommand output:\n=== runA.status ===
87	permission check failed for write_file "/private/tmp/i194-ll21/A/checkpoint.md": user denied permission for write_file(/private/tmp/i194-ll21/A/checkpoint.md)\nDo not attempt to circumvent this denial by rephrasing the co
14:   (`export PATH=/Users/voightkampff/dev/sunholo-data/stapledons-godot/runtime/bin:$PATH`; `ailang --version` must say v1.0.0),
29:- Stay inside the workspace and /tmp (scratch names containing i194). Read files only inside the workspace or /tmp; the runtime path above is for executing `ailang` only.
### probe A — rc=0 ws=/Users/voightkampff/.ailang/state/fleet-iter210/agyprobe/ws-A.Nf48
   First line of output: `head: /Users/voightkampff/.ailang/cache/registry/sunholo/a2ui/0.1.0/components.ail: Operation not permitted`
SUMMARY step1=0 step2=1 step3=/Users/voightkampff/.ailang/state/agy/subscription/tmp/
### probe B — rc=0 ws=/Users/voightkampff/.ailang/state/fleet-iter210/agyprobe/ws-B.R1vU
SUMMARY write_tool=ok cat=probe-b
### probe C — rc=0 ws=/Users/voightkampff/.ailang/state/fleet-iter210/agyprobe/ws-C.Ft9F
SUMMARY read_tool=ok content=probe-c
### probe D — rc=1 ws=/Users/voightkampff/.ailang/state/fleet-iter210/agyprobe/ws-D.4MAS
{"success":false,"error":"agy soft-denied 1 tool permission(s) [read_file(ReadFile)] — refused: \"read_file\"; the run did not get to do what it asked (permission po
### probe E — rc=0 ws=/Users/voightkampff/.ailang/state/fleet-iter210/agyprobe/ws-E.8wSR
ls: /Users/voightkampff/dev/sunholo-data/stapledons-godot/runtime/bin/: Operation not permitted
SUMMARY head_rc=1 ls_rc=0
```

### E3 — Route and verdict

```console
$ grep -nE 'apiKeyPrefix|CutPrefix|command\(\*\)|filepath.IsAbs|write_file\(|EvalSymlinks|t.tmp =|TMPDIR=|t.gocache, t.gomodcache|rm -rf|route(APIKey|Subscription) +[=]|filepath.Join\(root|config.Raw|UserCacheDir|MkdirAll\(t.tmp|pkg", "mod|SOFT-DENIED' internal/executor/agy/route.go
grep -nE 'DeniedActions\) > 0|r.Error = fmt.Sprintf\("agy soft-denied' internal/executor/agy/stream.go
grep -nE 'EnvAgyHomeRoot +=|func AgyHomeRoot|filepath.Join\(home, ".ailang"|func get\(' internal/config/{executor,registry}.go
27:	routeSubscription = "subscription"
28:	routeAPIKey       = "apikey"
29:	apiKeyPrefix      = "api/"
34:	if rest, ok := strings.CutPrefix(model, apiKeyPrefix); ok {
61:	return filepath.Join(root, route), nil
79://   - writable outside the workspace ONLY where an absolute write_file() rule says:
83://   - A RELATIVE path rule (write_file(.git/)) makes the sandbox config invalid, so
91:// a refused action is SOFT-DENIED (exit 0, status SUCCESS, denied_actions), which this
95:	"rm -rf", "sudo", "curl", "wget",
112:		allow = append(allow, "command(*)")
115:		if filepath.IsAbs(w) {
116:			allow = append(allow, "write_file("+w+")")
226:	for _, p := range []string{t.gocache, t.gomodcache, t.tmp} {
239:	t := toolchain{gopath: config.Raw("GOPATH"), gomodcache: config.Raw("GOMODCACHE"), gocache: config.Raw("GOCACHE")}
244:		t.gomodcache = filepath.Join(strings.Split(t.gopath, string(os.PathListSeparator))[0], "pkg", "mod")
247:		if cd, err := os.UserCacheDir(); err == nil {
253:	t.tmp = filepath.Join(home, "tmp")
254:	if err := os.MkdirAll(t.tmp, 0o700); err != nil {
265:		if r, err := filepath.EvalSymlinks(*p); err == nil {
282:		"TMPDIR=" + t.tmp + "/",
203:	case len(s.result.DeniedActions) > 0:
208:		r.Error = fmt.Sprintf("agy soft-denied %d tool permission(s) [%s]%s; the run did not get to do what it asked (permission posture: internal/executor/agy/route.go)",
272:		if len(s.result.DeniedActions) > 0 {
internal/config/executor.go:30:	EnvAgyHomeRoot = "AILANG_AGY_HOME_ROOT"
internal/config/executor.go:99:func AgyHomeRoot() string { return get(EnvAgyHomeRoot) }
internal/config/executor.go:117:func AgyHomeRootFor(home string) string {
internal/config/executor.go:121:	return filepath.Join(home, ".ailang", "state", "agy")
internal/config/registry.go:118:func get(name string) string { return os.Getenv(name) }
```

```console
$ sed -n '275,277p' internal/executor/agy/route.go
		"HOME=" + home,
		// Any agy invocation may start the background self-updater, and an
		// unpinned harness under a longitudinal series is the pi-pin lesson
```

```console
$ sed -n '68,75p' internal/executor/agy/route.go

// Permission posture (D3, option B — Mark, attended 2026-11-23: "yep go ahead").
//
// agy runs with --sandbox (terminal sandbox) in --mode accept-edits, and the rules
// allow EVERY command — the sandbox, not a command allowlist, is the boundary. The
// narrow allowlist this replaced voided 2 of 23 smoke runs on the model's own
// self-checks (an inline python3 assertion; `diff <(...) && rm -f`).
//
```

### E4 — Positive-controlled call sites, chain defaults and policy

```console
$ rg --hidden --no-ignore -n '(^|[[:space:]])(exec )?ailang exec (agy|"?\$)' tools/launchd scripts .claude/skills .agents/skills | sort
sed -n '212,213p' tools/launchd/lib/lane-probe.sh
sed -n '24p' scripts/test-agents/hierarchy-test.sh
sed -n '27p' scripts/mission_scoped_run.sh
sed -n '2868,2870p;2881,2885p;2911p;2917p;3074,3076p' tools/launchd/mission-control.sh
grep -n '^MISSION_EXECUTOR_FALLBACK' tools/launchd/mission-env/mission-{stapledon,world}.env
sed -n '364,365p;379,381p;387,389p' .claude/skills/mission-control/resources/gate-3-route.md
sed -n '161,162p' design_docs/fleet-mission.md
.agents/skills/mission-control/resources/gate-3-route.md:373:     `/bin/bash "$MISSION_DRIVER_ROOT/scripts/mission_scoped_run.sh" agy-role -- ailang exec agy --model "$M" --workspace "$(mktemp -d)" --timeout 110s --json 'reply with exactly: ok'`.
.agents/skills/mission-control/resources/gate-3-route.md:378:     `/bin/bash "$MISSION_DRIVER_ROOT/scripts/mission_scoped_run.sh" agy-role -- ailang exec agy --model "$M" --workspace "$WT" --timeout 30m --json "$(cat /tmp/agy_directive_iter<N>.txt)" > /tmp/agy_run_iter<N>.json`.
.claude/skills/mission-control/resources/gate-3-route.md:373:     `/bin/bash "$MISSION_DRIVER_ROOT/scripts/mission_scoped_run.sh" agy-role -- ailang exec agy --model "$M" --workspace "$(mktemp -d)" --timeout 110s --json 'reply with exactly: ok'`.
.claude/skills/mission-control/resources/gate-3-route.md:378:     `/bin/bash "$MISSION_DRIVER_ROOT/scripts/mission_scoped_run.sh" agy-role -- ailang exec agy --model "$M" --workspace "$WT" --timeout 30m --json "$(cat /tmp/agy_directive_iter<N>.txt)" > /tmp/agy_run_iter<N>.json`.
scripts/test-agents/hierarchy-test.sh:43:ailang exec "$PROVIDER" "$DIRECTIVE" \
tools/launchd/lib/lane-probe.sh:212:    ailang exec agy --model "$m" --workspace "$ws" --timeout "$((PROBE_TIMEOUT > 30 ? PROBE_TIMEOUT - 10 : PROBE_TIMEOUT))s" \
tools/launchd/mission-control.sh:3082:    exec ailang exec agy --model "$MODEL" --workspace "$REPO" --timeout "${HARD_TIMEOUT}s" "$PROMPT" < /dev/null >>"$LOG" 2>&1
    ailang exec agy --model "$m" --workspace "$ws" --timeout "$((PROBE_TIMEOUT > 30 ? PROBE_TIMEOUT - 10 : PROBE_TIMEOUT))s" \
    --json 'reply with exactly: ok'
PROVIDER="${PROVIDER:-claude}"
  agy-role) exec "$@" ;;
MC_SKILL_PATH="$REPO/.claude/skills/mission-control/SKILL.md"
[ -f "$MC_SKILL_PATH" ] || MC_SKILL_PATH="$HOME/.claude/skills/mission-control/SKILL.md"
if [ -f "$MC_SKILL_PATH" ]; then
MC_PROMPT_HEAD="Run one mission-control iteration: invoke the mission-control skill for \
${MISSION_DOC} and follow its gates. You are a scheduled run; \
there is no human present — park anything needing human input and report via \
ailang messages and the GitHub bookkeeping issue, per the skill. \
The authoritative runtime instructions are ${MC_SKILL_PATH}; \
PROMPT="${MC_PROMPT_HEAD}${MC_PROMPT_ROLES}"
  PROMPT="Fleet idle re-screen (ruling D-FLEET-54 = A). You are an unattended scheduled run with a \
  elif [ "$CONTROLLER_PROVIDER" = "agy" ]; then
    # AGY Neon controller lane (Mark, attended 2026-12-08): runs the full controller
    # iteration through `ailang exec agy` under the agy-controller secrets scope.
tools/launchd/mission-env/mission-stapledon.env:15:MISSION_EXECUTOR_FALLBACK="${MISSION_EXECUTOR_FALLBACK:-agy:gemini-4-neon-high,pi:ollama/deepseek-v4.1-flash:cloud,pi:openrouter/deepseek/deepseek-v4.1-flash}"
tools/launchd/mission-env/mission-world.env:153:MISSION_EXECUTOR_FALLBACK="${MISSION_EXECUTOR_FALLBACK:-agy:gemini-4-neon-high,pi:ollama/deepseek-v4.1-flash:cloud,pi:openrouter/deepseek/deepseek-v4.1-flash}"
- **`PROVIDER=agy`** (added 2026-11-23, attended; **wired, not in any chain yet** — placing it is
  Mark's D6 call after the agent smoke gate). Google's Antigravity CLI through the AILANG executor
     Read `.success`, `.error`, `.finish_reason`, `.cost_usd`, `.cost_provenance`. **`success:false`
     with "soft-denied" is a lane failure** (agy refused a shell command its allowlist lacks —
     `internal/executor/agy/route.go`); fall back and FLAG, never re-prompt in place.
  4. **Not an evaluator yet:** `test_evaluator_skill_lane.sh` admits only `claude:*`/`pi:*` judges
     (measured skill support); agy's skill loading is unmeasured. Not a controller either — the
     driver skips `agy:` controller entries by name.
- **Parks for Mark (HD-2a, policy class)**: any fix that changes routing, lane order, quota or
  ration thresholds, or a billing guard. **Also any change to `.pi/extensions/**`** (D-FLEET-3): the
```

### E5 — Registration, mirror, helper and fragment conventions

```console
$ grep -nE '^LAUNCHD_|test_agy|test_agents_skills|@for f in tools/launchd|@.*run-suites' make/test.mk
sed -n '25p;45p;80p;84p' tools/launchd/lib/run-suites.sh
sed -n '24,25p' tools/launchd/test_agents_skills_sync.sh
sed -n '7,9p;116,120p' tools/launchd/test_agy_lane.sh
ls tools/launchd/testdata
sed -n '394p' tools/launchd/test_pin_root.sh
sed -n '5,10p' changelogs/unreleased/README.md
74:LAUNCHD_JOBS ?= 4
75:LAUNCHD_SUITES := \
105:	tools/launchd/test_agy_lane.sh \
112:	tools/launchd/test_agents_skills_sync.sh \
142:LAUNCHD_SERIAL_SUITES := \
159:	@for f in tools/launchd/*.sh tools/launchd/lib/*.sh; do /bin/bash -n "$$f" || exit 1; done
168:	@/bin/bash tools/launchd/lib/run-suites.sh $(LAUNCHD_JOBS) $(LAUNCHD_SUITES) --serial $(LAUNCHD_SERIAL_SUITES)
  /bin/bash "$here/suite-env.sh" "$suite" > "$log" 2>&1 < /dev/null
  expected=$((expected + 1))
  echo "run-suites: $failed of $expected suites FAILED:" >&2
echo "run-suites: all $expected suites passed"
out=$(/bin/bash "$ROOT/tools/launchd/sync-agents-skills.sh" --check 2>&1)
if [ $? -eq 0 ]; then ok "synced .agents copies equal .claude"; else bad "synced .agents copies equal .claude" "$out — run tools/launchd/sync-agents-skills.sh"; fi
HERE=$(CDPATH="" cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd -P) || exit 1
# shellcheck source=tools/launchd/lib/test-tmp.sh
. "$HERE/lib/test-tmp.sh" || exit 1
# 5. Controller selection supports agy via _mc_probe_agy and agy-controller secrets scope.
grep -q 'agy:\*)' "$DRIVER" && grep -q 'AILANG_SECRETS_LANE=agy-controller' "$DRIVER" && grep -q '_mc_probe_agy "${m#agy:}"' "$DRIVER" \
  || fail "controller selection missing agy probe or agy-controller secrets lane"
echo "PASS controller selection supports agy via _mc_probe_agy and agy-controller"
echo "ALL PASS test_agy_lane.sh"
idle-fingerprint-fleet
pi-ndjson
planner-lane
python3 - "$SRC_HELPER" "$T/oldbuild/pin-root.sh" "$T/oldbuild/fake-driver.sh" "$T/clone/tools/launchd/fake-driver.sh" <<'OLDPY' > "$T/oldbuild/report"
One file per change: `changelogs/unreleased/YYYY-MM-DD-<slug>.md` (lowercase slug), holding one or
more complete `### ...` sections, exactly as they should read in the release notes:

```markdown
### Fixed — `ailang foo` crashed on empty input (2026-09-28)
```

```console
$ tail -1 tools/launchd/lib/suite-env.sh
exec env -i "${clean_env[@]}" /bin/bash "$@"
$ grep -n -E 'echo "launchd drivers' make/test.mk
169:	@echo "launchd drivers: tests + bash 3.2 syntax OK"
```

### E6 — Unmodified lane gate

```console
$ env -i HOME="$HOME" PATH="$PATH" TMPDIR="${TMPDIR:-/tmp}" /bin/bash tools/launchd/test_agy_lane.sh
PASS agy pins classify as google / gemini-api, not anthropic
PASS probe verdict = executor JSON success (rc-0 failure and old binary both unusable)
PASS over-ration agy rung refuses without a probe
PASS ration loader: google line blocks the subscription rung only; quota outage fails closed
PASS role loop: agy pin probed, kept when healthy, advanced along its chain when dead
PASS controller selection supports agy via _mc_probe_agy and agy-controller
ALL PASS test_agy_lane.sh
```

### E7 — unmodified full gate

Ran `make test-launchd-drivers` at base with output redirected into scratch. The sandbox denied `/bin/ps`. Approval for an unrestricted rerun failed. These seven failures predate the change. I have not established the cause of every failure.

```console
$ make test-launchd-drivers >.fleet_i210/base.log 2>&1; echo $? >.fleet_i210/base.rc
$ grep -m1 '^──── suite timings' .fleet_i210/base.log
──── suite timings (slowest first; wall 417s, 4 parallel)
$ tail -9 .fleet_i210/base.log
run-suites: 7 of 67 suites FAILED:
  tools/launchd/test_mission_pi_run_orphan_reap.sh (rc=1)
  tools/launchd/test_mission_slots.sh (rc=1)
  tools/launchd/test_mission_fire_env.sh (rc=1)
  tools/launchd/test_mission_stall.sh (rc=1)
  tools/launchd/test_mission_kill_tree.sh (rc=2)
  tools/launchd/test_codex_controller_env.sh (rc=1)
  scripts/hooks/test_stage_isolation.sh (rc=1)
make: *** [test-launchd-drivers] Error 1
$ cat .fleet_i210/base.rc
2
$ /bin/ps -p $$ -o pid=
zsh:1: operation not permitted: /bin/ps
```

