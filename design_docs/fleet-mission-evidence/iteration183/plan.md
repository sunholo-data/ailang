# Fleet iteration 183 — repair the executor rung admission test

## Scope

On detached `origin/dev` at `6868b3ece`, the `launchd drivers (bash 3.2)` CI job reports one failing suite out of 65 under `make test-launchd-drivers`. Attended commit `4a0668a1e` changed the Codex executor’s Anthropic fallback from `claude:claude-haiku-5-5` to `claude:claude-sonnet-5-5`. The admission test still expects Haiku. The preceding commit, `96283538f`, was green in CI. D-FLEET-50 = A and fleet queue row 38 cover this Gate-1 harness fix without a ticket. See `design_docs/fleet-mission.md:204,318`.

HD-2a limits the implementation to test expectations, comments, and the changelog fragment. Preserve the `_ex_rung` assignment at `tools/launchd/mission-control.sh:2024` and every executable driver and mission environment line. The attended routing decision, lane order, quota and ration thresholds, and billing guards remain in force.

The executor will also see the inherited required `test` red in `TestDriverPiOpenRouterRungsAreHeld` for `pi:openrouter/z-ai/glm-5.4` and `pi:openrouter/moonshotai/kimi-k3.1-pro`. The controller parks it for the human.

## Implementation

Line numbers refer to `6868b3ece`.

### `tools/launchd/test_codex_quota_admission.sh`

- Replace lines 37–38 with the following comment.

  ```bash
  # Anthropic is dry in this case, so the driver's default executor rung is probed
  # and refused, and the executor walks to pi.
  ```

- Replace lines 60–64 with the following comment.

  ```bash
  # OPUS BEFORE PI (2026-09-26): With the knob on, opus is eligible before pi
  # after Codex fails, subject to the Anthropic probe.
  # EXECUTOR RUNG 2 (2026-09-29): The executor tries the driver's default Anthropic
  # rung before opus and pi with either knob setting. An explicitly empty
  # MISSION_EXECUTOR_ANTHROPIC_RUNG disables the executor rung.
  ```

- Insert `expected_executor_rung='claude:claude-sonnet-5-5'` immediately before `_opb_run 1 0` at line 75. At lines 76 and 86, compare `"$MISSION_EXECUTOR_MODEL"` to `"$expected_executor_rung"`. Keep the planner expectations (`opus` and `pi:ollama/test`, respectively), probe counts (two and one), and failure diagnostics.
- Keep the `opus` ledger assertion at line 78. Replace the executor ledger assertion at line 79 with the following, including the literal backticks around the model in the ledger.

  ```bash
  case "$_lane_degraded" in
    *"handed to \`$expected_executor_rung\`"*) ;;
    *) echo "FAIL ledger does not name executor rung $expected_executor_rung"; exit 1 ;;
  esac
  ```

- At line 81, use `FAIL executor rung $expected_executor_rung dropped the pi head from the remaining chain: [$MISSION_EXECUTOR_CHAIN_REMAINING]`. Keep the assertion against `pi:ollama/test` at line 80.
- Replace line 91 with the following PASS message.

  ```bash
  echo "PASS opus-before-pi + executor rung 2: $expected_executor_rung takes the executor. Opus takes the planner with the knob on. Anthropic drought or both controls off sends both roles to pi."
  ```

Pin one literal independently in the test. `_opb_run` already unsets `MISSION_EXECUTOR_ANTHROPIC_RUNG` when the third argument is omitted, then evaluates the actual driver loop. That exercises the current driver default and fails on a disagreement with the pin. Preserve the rc `75` drought arm at lines 82–84 and the explicit empty override at lines 88–90. They cover both roles walking to pi with two probes and zero probes, respectively.

### `tools/launchd/mission-control.sh`

Replace only the comment at lines 2010–2023. Keep the date of the original decision, the historical Haiku trial, the shared ration gate, the family collision, and the per-mission disable behavior. Remove the obsolete instruction to set Sonnet to restore it.

```bash
      # EXECUTOR RUNG 2 (Mark attended 2026-09-29): when Codex is dry, the executor
      # tries the Anthropic rung before the pi chain on missions using this default.
      # The default is claude:claude-sonnet-5-5 as of 2026-12-08 (4a0668a1e).
      # The original Sonnet lane had anchored standard ELO 2295.8 vs gpt6-sol's
      # 2288.7 at the same $2/$10 and 41/42 agent smoke+core on the Claude CLI subscription.
      # On 2026-10-08 Mark switched the rung to claude-haiku-5-5 after 32/32 agent
      # core+frontier+long-frontier at ~1/17 of Sonnet's list cost per solved benchmark.
      # The executor rung uses the shared Anthropic ration gate in _mc_probe. A
      # drought or an over-ration week can still fall through to the pi chain.
      # The generator != judge check compares model families (resolve-role-spawn.sh).
      # When the executor takes Sonnet, a `sonnet` evaluator reroutes to its configured
      # fallback or refuses if none is configured. The pi head stays in the executor's
      # remaining chain. Disable the rung per mission with
      # MISSION_EXECUTOR_ANTHROPIC_RUNG=''.
```

### Other default references

Scanned all 55 `tools/launchd/test_*.sh`, both mission-control skill trees (`.claude` and `.agents`), the spawn hook and resolver, and all seven `tools/launchd/mission-env/*.env`. The audit includes explicit usages and historical examples so the executor can distinguish them from stale descriptions of the live default.

| Location | Verdict |
| --- | --- |
| `tools/launchd/mission-env/mission-triage.env:41–42` | **(a) Change.** Triage inherits the rung and the comment states the live default is Haiku. Use `# The driver-default Anthropic rung is claude:claude-sonnet-5-5 when Codex is dry.` and `# A Sonnet verifier and judge share a model family, so the resolver reroutes the judge.` Keep the different-model rule immediately below at lines 44–45. |
| `tools/launchd/mission-env/mission-world.env:150–152` | **(a) Change.** The current routing description names Haiku. At line 151 replace `haiku rung` with `Sonnet rung`, preserving the existing order and all assignments. |
| `tools/launchd/test_anthropic_quota_admission.sh:101–102,126–127,138–140` | **(b) Leave.** The comments describe observed 2026-10-15 behavior. The resolver fixture explicitly sets the executor model to Haiku. |
| `tools/launchd/test_spawn_pin_hook.sh:44–54` | **(b) Leave.** Arm 1b pins Haiku to exercise same-family allow and different-family deny. |
| `tools/launchd/test_mission_routing.sh:275–281,544–546,580–587` | **(b) Leave.** Historical evaluator chain, explicit evaluator fallback inputs, and an explicit Haiku designer fixture. |
| `tools/launchd/test_evaluator_skill_lane.sh:29,38` | **(b) Leave.** The recognized alias list includes Haiku. |
| Both `.claude/skills/mission-control/` and `.agents/skills/mission-control/`, `resources/gate-3-triage.md:123–127` | **(b) Leave.** A Haiku verifier with a Sonnet judge is an example of a valid different-model pair. |
| Both skill trees, `resources/gate-3-route.md:96,303` and `resources/role-spawn-routing.md:14,19` | **(b) Leave.** Examples and Agent-tool alias inventories. |
| `tools/launchd/spawn-pin-hook.sh:153–159,187–191` | **(b) Leave.** The alias normalization and the dated triage incident remain accurate. |
| `tools/launchd/resolve-role-spawn.sh:60–73` | **(b) Leave.** Sonnet alias/full-ID example and Haiku family mapping. |

There are no other Haiku default descriptions in the scanned paths. The executable mission environment assignments are outside this patch.

### Generator and judge

`resolve-role-spawn.sh:65–73,155–165` normalizes the Sonnet CLI model ID and the `sonnet` evaluator alias to the same family. If Sonnet wins the executor rung, a Sonnet evaluator takes its configured fallback head, or refuses if no fallback is configured. `test_mission_routing.sh:448–453` already asserts the Sonnet cross-spelling collision in R4c, using an explicit executor pin and expecting `reroute pi:ollama/minimax-m3:cloud generator-equals-judge`. R4 and R4b cover alias collision and refusal when no fallback is configured. The spawn hook’s arm 4 (`test_spawn_pin_hook.sh:85–91`) explicitly sets both roles to Sonnet and expects denial. The scan found no reroute assertion keyed to Haiku as the executor default. These tests need no edits.

### Changelog

Create `changelogs/unreleased/2026-12-08-fleet-i183-executor-rung-test.md` with this content.

```markdown
### Fixed — Launchd admission test follows the executor’s Sonnet rung

The Codex quota admission test now expects the configured default Sonnet rung and verifies the handoff ledger. Driver and mission comments describe the same default.
```

## Controller acceptance gates

Run from the worktree root outside the sandbox. Report an inherited red with its baseline and current output. Acceptance for this patch is a passing admission test, syntax checks, and changelog check, plus a passing R4c and no new routing or ShellCheck failures relative to a comparable base run. For each of the four edited shell files, invoke the syntax and lint commands separately. Compare ShellCheck diagnostics by rule and source statement, allowing for shifted line numbers.

| Command | Baseline at `6868b3ece` and expected result |
| --- | --- |
| `/bin/bash tools/launchd/test_codex_quota_admission.sh` | Bash 3.2.57, rc 1, `FAIL opus-before-pi positive: opus claude:claude-sonnet-5-5 probes=2`. Expect rc 0 with the Sonnet ledger, pi-tail, drought, knob-off, and disabled-rung assertions exercised. The proposed test text also passed in memory against the real driver block, and changing only the extracted default to Haiku returned rc 1 at the positive arm. |
| `/bin/bash tools/launchd/test_mission_routing.sh` | **UNINFORMATIVE UNDER SANDBOX** for the overall verdict. With the suite’s temp files under the worktree, rc 1, 144 passed and 2 failed. R4c passed. The planner assertion expected `codex:gpt-5.6-sol` and inherited `MISSION_PLANNER_ANTHROPIC_FALLBACK=codex:gpt-6.2-sol` from the fleet session. D2 returned empty output after the extracted Layer-3 block reached the external Go-cache path and macOS `log` emitted `Cannot run while sandboxed`. It also reported missing `_mc_bounded` and unbound `STATE_DIR` and `MC_DRIVER_ROOT`. Record the controller’s outside-sandbox result against the same environment at base and patched HEAD. These observations are outside this repair. |
| `/bin/bash -n "$file"` | rc 0 individually for `tools/launchd/test_codex_quota_admission.sh`, `tools/launchd/mission-control.sh`, `tools/launchd/mission-env/mission-triage.env`, and `tools/launchd/mission-env/mission-world.env`. Expect rc 0 on all four. |
| `shellcheck -x "$file"` | ShellCheck 0.11.0 from the repo root, rc 1 on each file. The test emits 22 diagnostics (`SC1091`, `SC2016`, `SC2034`, `SC2329`). The driver emits 26, including dynamic or missing source diagnostics `SC1090`/`SC1091`. The missing optional `secrets.env` source is reported under the worktree as `./.config/ailang/secrets.env` by this invocation. Each sourced `.env` file reports `SC2148` for the undeclared shell and three `SC2034` findings on mission identity variables. Also run `shellcheck -x -s bash "$file"` on both `.env` files to select Bash explicitly. That invocation has rc 1 with the same three `SC2034` findings per file. Report any inherited findings and require zero new diagnostics. |
| `make check-changelog` | rc 0 with three fragments. Expect rc 0 with the new fragment accepted. |

Before handing back, inspect the diff for exactly the five implementation paths above and confirm the three driver/environment diffs touch comments only. The launchd CI context ultimately reports the suite alongside the other launchd tests.

## Mutation check

From the patched root, the controller can run this on a scratch copy inside the worktree. The first run establishes the positive control. The mutation changes exactly one driver assignment in the copy and keeps the test’s Sonnet literal intact.

```bash
(
  set -eu
  scratch=$(mktemp -d "$PWD/.iter183-mutation.XXXXXX")
  trap 'rm -rf -- "$scratch"' EXIT
  mkdir "$scratch/lib"
  cp tools/launchd/mission-control.sh tools/launchd/test_codex_quota_admission.sh "$scratch/"
  cp tools/launchd/lib/codex-auth-profile.sh tools/launchd/lib/lane-probe.sh "$scratch/lib/"
  /bin/bash "$scratch/test_codex_quota_admission.sh"

  awk '
    /^[[:space:]]*_ex_rung=/ { changed += sub(/claude:claude-sonnet-5-5/, "claude:claude-haiku-5-5") }
    { print }
    END { if (changed != 1) exit 1 }
  ' "$scratch/mission-control.sh" > "$scratch/mission-control.mutant"
  mv "$scratch/mission-control.mutant" "$scratch/mission-control.sh"

  mutation_rc=0
  mutation_output=$(/bin/bash "$scratch/test_codex_quota_admission.sh" 2>&1) || mutation_rc=$?
  printf '%s\n' "$mutation_output"
  [ "$mutation_rc" -eq 1 ]
  printf '%s\n' "$mutation_output" \
    | grep -Fxq 'FAIL opus-before-pi positive: opus claude:claude-haiku-5-5 probes=2'
)
```
