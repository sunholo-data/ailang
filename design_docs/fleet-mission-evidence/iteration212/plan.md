# Fleet i211 · Gate 3 agy command duration

`stall:gate-3:agy-executor-no-output-watchdog` · Stapledon i198 · base `530b763f0`
One mechanical slice, two steps in one executor run. Change only the four files below.
Bash 3.2 and the existing Python 3 dependency suffice. No package work.

## Decision

Keep each shell tool call **under 7 minutes**, including everything chained or wrapped in it.
The ticket reports ~3 min for `make loop-chart-test` and ~8 min under load for `make play-quick`.
Run the former alone if still expected under budget. Reserve the latter for the controller.
These are incident measurements. The 3-minute margin covers load variation and other silence
around a call. It cannot guarantee completion.

Local exec sets only the hard timeout. The cloud idle setting does not reach that task.
After initialization only agy stdout lines refresh activity, even before event decoding.
Child output confined to the shell supplies no such line. At the 10-minute default, a poll
every 2.5 minutes tests strict `>`, so detection normally falls just after 10 through ~12.5
minutes of silence. The reported 11m19s fits. Never budget against polling slack.
The 30-minute cap in i195 is a separate total runtime limit.

## M1 · Tests first (~55 lines)

In `tools/launchd/test_agy_directive.sh`, keep D01–D23 and extend D08's full golden
with the three literal lines in M2, substituting `$go_minutes` for 10. Preserve all old bytes
before the addition. Append D24–D26 before the summary and change the final count to 26.
Use the existing pass/fail counters, one increment per arm. Suppress the raw prompt dump
on D08 failure and report only IDs, status and failed checks for the new arms.

Before D08, set `root=$HERE/../..`. Read `$root/internal/executor/agy/agy.go` once in a
test-only function taking a filename via `python3 -I -B -S - "$1"` with a quoted heredoc.
Strip blank and full-line // comments. Require exactly one stripped `if idleTimeout == 0 {`
immediately following `idleTimeout := task.IdleTimeout`. Require its next line to full-match
`idleTimeout\s*=\s*([1-9][0-9]*)\s*\*\s*time\.Minute` and the following line to be `}`.
Reject multiple assignments. Print only the capture. Missing/unreadable file, changed form,
ambiguous match or empty/nonpositive output must emit `INSTRUMENT FAILURE D24: cannot read unique agy idle default`
to stderr and exit the **suite** with 2. Check both capture status and content before D08
even under `set -eu`. Never substitute a constant, skip, or compare two empty strings.

Run `/bin/bash tools/launchd/test_agy_directive.sh` after adding tests and again after M2.
The following commands are inside that suite. Restrict PATH only on helper invocations.
Capture status before inspection. Use exact whole lines and require a unique match.

| Arm | Command and assertion | Red on old implementation → green |
|---|---|---|
| D08 | Existing `check D08 0` with expanded golden | Missing suffix → exact complete subscription prompt |
| D24 | `PATH="$T/only" /bin/bash "$helper" preamble "${opts[@]}"` · require rc 0 and line 1 of the addition using the independently parsed minutes. Require 7 < default. | Missing ceiling → PASS D24. A numeric mismatch is a normal failure |
| D25 | `PATH="$T/only" /bin/bash "$helper" preamble --workspace "$T/ws" --model "api/$m"` · require rc 0 and the same three contiguous final lines including heartbeat, budget and handoff | Missing instructions → PASS D25 |
| D26 | `python3 -I -B -S - "$root/.claude/skills/mission-control/resources/gate-3-route.md"` · read via argv, isolate the single PROVIDER=agy item 2 up to item 3, normalize whitespace. Require the budget and controller sentences before the launch fence and the idle paragraph after it, using the Go minutes for the ceiling. | Both absent → PASS D26 |

Expect 22 passed, 4 failed and nonzero on the tests-only revision, then 26 passed, 0 failed.
Use the existing lane suite unchanged to guard ordering, routing and the prefixed launch.

### Mutation checks

Repeat the directive suite with each mutation separately in a disposable copy under the
workspace preserving relative paths. For Go input mutations use a test fixture copy only.
Each must exit nonzero. Restore the unmutated input between checks.

| Mutation | Required detection |
|---|---|
| Remove the first added prompt line | D08, D24 and D25 fail |
| Set helper minutes to 11, or change only fixture default to 11 | D24 detects drift even if the helper golden were edited to agree |
| Rename the Go assignment, duplicate it or express it in seconds | D24 instrument failure, stderr and exit 2 before D08 |
| Remove the shell heartbeat warning or the final handoff | D08 and D25 fail |
| Remove the prelaunch exclusion or the error-string disposition | D26 fails |

## M2 · Prompt, recipe and fragment (~20 lines)

### `tools/launchd/lib/agy-directive.sh`

In `mc_agy_directive` define `local idle_minutes=10` as the sole production Bash copy of
the Go default. Pass `"$idle_minutes"` after `"$file"` before the optional acknowledgements
and unpack `file, idle_minutes, *allowed` at the corresponding Python positions. Keep the
heredoc quoted. Append exactly these three lines inside the existing preamble f-string,
after the outside-input sentence, rendering 10 via `{idle_minutes}`. No runtime Go read.

```text
One tool call with no agy stream output for about 10 minutes fails the run.
Shell output and heartbeats do not count. Keep each shell call under 7 minutes.
Skip gates that may reach this budget. List them in your final message for the controller to run.
```

Leave `lint` path-only. A command name or timeout argument gives no reliable duration.
Matching them would reject fast calls and miss long wrappers.

### `.claude/skills/mission-control/resources/gate-3-route.md`

In `PROVIDER=agy` item 2, after the sentence ending “the absolute workspace `$WT`.”
and before “Stage every outside input”, insert this text with the existing indentation.

```md
Keep each shell call under 7 minutes, including chained commands. Leave any gate that
may take 7 minutes or more out of the agy directive. The controller runs it after
the role returns, along with any gates the role reports skipping. About 10 minutes
without agy stream output can fail the run even with `--timeout 30m`. Shell heartbeats
do not reset the watchdog.
```

Replace only the “Read” sentence at the start of the post-launch instructions with the
following. Base single-object JSON omits both optional fields. Preserve soft-denial handling.

```md
Read `.success`, `.error` and `.cost_usd`, plus `.finish_reason` and `.cost_provenance` when present.
```

After the soft-denial paragraph and before item 3, add this paragraph.

```md
On `success:false` with `agy produced no output for …` in `.error` or
`finish_reason: idle_killed`, FLAG the idle kill. During gates, suspect one long tool
call before assuming the model hung. Inspect the worktree diff and snapshot first.
The slice may already be complete. The controller runs the long gate and falls back
only for remaining work. Never re-prompt in place.
```

Leave probe, launch code, lane order, routing, quota, ration and billing unchanged.
The controller runs `tools/launchd/sync-agents-skills.sh` afterwards. Executor leaves
`.agents/skills/**` untouched.

### Create `changelogs/unreleased/2026-12-20-agy-idle-ceiling.md`

```md
### Fixed — Gate 3 agy directives now reserve long gates for the controller

The agy prompt and Gate 3 recipe now keep individual shell calls under 7 minutes.
Shell heartbeats cannot reset the 10-minute idle watchdog. The controller runs
deferred gates and checks the worktree for completed edits after an idle kill.
Tracks `stall:gate-3:agy-executor-no-output-watchdog`.
```

## Executor gates and base measurements

Run separately from the repository root outside the sandbox for acceptance. All commands
below ran on the untouched base here. No socket or ps dependency in these offline gates.
Treat any such dependency as **UNINFORMATIVE UNDER SANDBOX**. Report any base red as a finding.

| Command | Base result | Required after |
|---|---|---|
| `/bin/bash -n tools/launchd/lib/agy-directive.sh` | 0, silent | same |
| `/bin/bash -n tools/launchd/test_agy_directive.sh` | 0, silent | same |
| `/bin/bash tools/launchd/test_agy_directive.sh` | 0, PASS D01–D23, `agy directive: 23 passed, 0 failed` | 0, 26 passed, 0 failed |
| `/bin/bash tools/launchd/test_agy_lane.sh` | 0, `ALL PASS test_agy_lane.sh` | same |
| `/bin/bash scripts/check_changelog.sh` | 0, 9 fragments valid, index links active file | 0, 10 valid on this base |
| `git --no-optional-locks diff --check` | 0, silent | same |

## Residual for the language-core owner

The watchdog still observes only agy stdout. Hand off child progress or a heartbeat file
as activity in `internal/executor/agy`, or a local `ailang exec --idle-timeout` option in
`cmd/ailang/exec*.go`. Both paths are outside fleet authority. This slice changes guidance only.

## Evidence appendix · base commands and output

```text
$ git rev-parse --short=9 HEAD; git --no-optional-locks status --short; /bin/bash --version | head -1
530b763f0
GNU bash, version 3.2.57(1)-release (arm64-apple-darwin25)

$ rg -n 'NewLineReader|lastActivity|lr.Scan|st.observe|hard :=|idleTimeout|FinishIdleKilled|agy produced no output' internal/executor/agy/agy.go
261:	var lastActivity atomic.Int64
262:	lastActivity.Store(time.Now().UnixNano())
267:		sr := executor.NewLineReader(stderr)
275:		lr := executor.NewLineReader(stdout)
276:		for lr.Scan() {
277:			lastActivity.Store(time.Now().UnixNano())
278:			if st.observe(lr.Bytes(), task, handler) {
286:	hard := time.NewTimer(timeout)
288:	idleTimeout := task.IdleTimeout
289:	if idleTimeout == 0 {
293:		idleTimeout = 10 * time.Minute
295:	idle := time.NewTicker(idleTimeout / 4)
332:			if since := time.Since(time.Unix(0, lastActivity.Load())); since > idleTimeout {
334:				return finish(&executor.Result{Success: false, FinishReason: executor.FinishIdleKilled,
335:					Error: fmt.Sprintf("agy produced no output for %v", since.Round(time.Second))}), joinErr

$ rg -n 'case "(step_update|result)"' internal/executor/agy/stream.go; rg -n 'Finish(Timeout|IdleKilled) =' internal/executor/executor.go
62:	case "step_update":
134:	case "result":
412:	FinishTimeout = "timeout"
419:	FinishIdleKilled = "idle_killed"

$ rg -ni 'idle|fs.Duration|executor.Task\{|Timeout:|finish_reason' cmd/ailang/exec.go; sed -n '298,308p' cmd/ailang/exec.go | awk -F'"' 'NF>2 {print $2}' | paste -sd ' ' -
69:	timeout := fs.Duration("timeout", 10*time.Minute, "Execution timeout")
396:	task := &executor.Task{
401:		Timeout:        timeout,
success output error input_tokens output_tokens cost_usd duration_ms num_turns

$ rg -n 'config\.IdleTimeout\(' cmd/ailang -g '*.go'; rg -n 'EnvIdleTimeout +=|func IdleTimeout\(' internal/config/job.go
cmd/ailang/coordinator_cloud.go:271:	idleStr := config.IdleTimeout()
cmd/ailang/coordinator_cloud_executor.go:73:		IdleTimeout: resolveIdleTimeout(config.IdleTimeout()),
34:	EnvIdleTimeout             = "AILANG_IDLE_TIMEOUT"
153:func IdleTimeout() string { return get(EnvIdleTimeout) }

$ rg -n 'python3 -I|sys.argv|if op ==|AGY FILE|If a needed' tools/launchd/lib/agy-directive.sh
38:  python3 -I -B -S - "$op" "$ws" "$root/$route/tmp" "$gc" "$gm" "$file" ${ack[@]+"${ack[@]}"} <<'PY'
41:op, workspace, temp, gc, gm, file, *allowed = sys.argv[1:]
51:if op == "preamble":
52:    print(f"""AGY FILE BOUNDARY (applies throughout this run)
59:If a needed input is outside these roots, stop and report it in your final message without trying to access it.""")

$ rg -n 'set -eu|PATH=.*only|D08|api=|opts=|helper=|go.disabled|D23|passed.*23' tools/launchd/test_agy_directive.sh
3:set -eu
8:helper=$HERE/lib/agy-directive.sh
18:api=$HOME/.ailang/state/agy/apikey/tmp
22:opts=(--workspace "$T/ws" --model "$m")
31:  got=$(PATH="$T/only" "${run[@]}" "$@" 2>"$T/err") || rc=$?
56:check D08 0 "AGY FILE BOUNDARY (applies throughout this run)
90:mv "$T/only/go" "$T/go.disabled"
111:check D23 0 '' lint "${opts[@]}" "$f"
113:[ "$failed" = 0 ] && [ "$passed" = 23 ]

$ rg -n 'PROVIDER=agy|the absolute workspace|boundary=|PROMPT="\$boundary|--timeout 30m --json "\$PROMPT"|finish_reason|Never re-prompt in place|^  3\. \*\*Ration' .claude/skills/mission-control/resources/gate-3-route.md | awk -F: '$1>=364 && $1<=420'
364:- **`PROVIDER=agy`** heads the default executor FALLBACK in `tools/launchd/mission-env/mission-stapledon.env`
379:     the absolute workspace `$WT`. Stage every outside input the role must READ before launch.
392:     boundary=$(/bin/bash "$helper" preamble --workspace "$WT" --model "$M") || exit $?
395:     PROMPT="$boundary"$'\n\n'"$body"
398:         --model "$M" --workspace "$WT" --timeout 30m --json "$PROMPT" < /dev/null ) > "/tmp/agy_run_iter${N}.json" &
413:     Read `.success`, `.error`, `.finish_reason`, `.cost_usd`, `.cost_provenance`. **`success:false`
418:     for remaining work. Never re-prompt in place.
419:  3. **Ration:** bucket `google` = `ailang mission quota --bucket google` (reads `agy -p /quota`,

$ rg -n 'real role recipe|h && h<l|ALL PASS' tools/launchd/test_agy_lane.sh; head -3 tools/launchd/sync-agents-skills.sh
121:# 6. The real role recipe must guard the launch and send the prefixed prompt.
134:  END { exit !(h && h<l && l<p && p<b && b<a && a<j) }
137:echo "ALL PASS test_agy_lane.sh"
#!/bin/bash
# Copy the mission-loop skills from .claude/skills (the source of truth) to
# .agents/skills, verbatim. pi and codex read .agents (AGENTS.md: "Skills live in

$ /bin/bash -c 'MISSION_SCOPE_LIB=1; . tools/launchd/githooks/pre-push; for p in internal/executor/agy/agy.go cmd/ailang/exec.go tools/launchd/lib/agy-directive.sh tools/launchd/test_agy_directive.sh .claude/skills/mission-control/resources/gate-3-route.md changelogs/unreleased/2026-12-20-agy-idle-ceiling.md; do v=$(_scope_verdict fleet "$p"); echo "$p ${v:-allow}"; done'
internal/executor/agy/agy.go refuse path outside the fleet allowlist (design_docs/fleet-mission.md, Authority)
cmd/ailang/exec.go refuse path outside the fleet allowlist (design_docs/fleet-mission.md, Authority)
tools/launchd/lib/agy-directive.sh allow
tools/launchd/test_agy_directive.sh allow
.claude/skills/mission-control/resources/gate-3-route.md allow
changelogs/unreleased/2026-12-20-agy-idle-ceiling.md allow

$ sed -n '105p' scripts/check_changelog.sh; sed -n '44,45p' scripts/changelog_fold.sh
/bin/bash "$(dirname "$0")/changelog_fold.sh" --check || exit 1
	echo "$first" | grep -qE '^### [^[:space:]]' \
		|| BAD="$BAD\n    $f: must start with a '### ' section heading (got: ${first:-<empty file>})"
```
