# Iteration 210: controller measurements and gates, run outside the codex sandbox

All runs are on darwin/arm64 under /bin/bash 3.2.57. Suites run under `env -i HOME PATH TMPDIR`.

## Diagnosis from agy's own transcripts (rig, `~/.ailang/state/agy/subscription/.gemini/antigravity-cli/brain/<conv>/.system_generated/logs/transcript.jsonl`)
- Stapledon 193, conversation `7f6db0e0`, step 153: `permission check failed for read_file ".../stapledons-godot/runtime/cache/registry/sunholo/worlds/0.6.0/history.ail"`. The workspace was `stapledons-godot-iter193`, so this read was in the MAIN clone.
- Stapledon 194, conversation `04874df2`, step 87: `permission check failed for write_file "/private/tmp/i194-ll21/A/checkpoint.md"`. Its directive said "Stay inside the workspace and /tmp".
- Both runs then logged `Print mode: soft-denying tool confirmation` and cancelled the cascade. The executor banked `success:false`.
- Historical survey of every agy transcript on the rig, counted by target: `write_file` to `/private/tmp` (4), `read_file` on `/private/tmp` (1), `read_file` under a registry cache (2), `write_file` into agy's own brain/scratch dir (1), requests for unsandboxed shell (5), and deny-listed `rm -rf` commands.

## Boundary probes (live lane `agy:gemini-4-neon-high`, five fresh workspaces; [verbatim](agy-boundary-probes.md))
| Probe | Tool | Target | Result |
|---|---|---|---|
| A | shell | write and cat in `$TMPDIR` | rc 0 |
| A | shell | `head -1 ~/.ailang/cache/registry/...` | `Operation not permitted` |
| B | file write | `$TMPDIR/fleet210_b.txt` | ok |
| C | file read | file in `$TMPDIR` | ok |
| D (control) | file read | registry file | soft-denied, `success:false` |
| E | shell | `ls .../stapledons-godot/runtime/bin/` | `Operation not permitted` |

So the shell is no workaround: reads outside the roots fail there too. `$TMPDIR` = `~/.ailang/state/agy/subscription/tmp/`. Total probe cost: $0.26, all list-price-equivalent on the Google subscription bucket.

## Baseline at 80447e000 (plan slot, outside the sandbox)
- `make test-launchd-drivers`: rc 0, `run-suites: all 67 suites passed`. The planner's "7 base failures" were all sandbox artifacts.

## After c1ce6e963 (exec slot; the controller ran `sync-agents-skills.sh` because the sandbox refuses `.agents` writes)
- `bash -n` clean on all 3 scripts. `test_agy_directive.sh` 19/0. `test_agy_lane.sh` ALL PASS (7). `test_agents_skills_sync.sh` 7/0.
- `make test-launchd-drivers`: 67/68. The one failure was `test_mission_kill_tree.sh` on "tree helper completed by deadline". Alone it ran 3/3 rc 0 (8 ok each). No changed file touches it, so the failure was load.
- Controller lint replay on the two real stapledon directives:
  - 193 flags the pinned `.../stapledons-godot/runtime/bin/ailang`.
  - 194 flags `.../runtime/bin` and `/tmp` (×2).
  - Both exit rc 3. `preamble` prints the real route `$TMPDIR` and the Go caches.

## After 46f91e973 (judge follow-up: D20–D23, `../` resolution, `GOTOOLCHAIN=local`)
- `test_agy_directive.sh` 23/0. Lane ALL PASS. Sync 7/0.
- `make test-launchd-drivers`: 66/68. The failures were `test_mission_kill_tree.sh` again and `tools/eval/test_motoko_connection_probe.sh`, which says itself: "fork rate 85/s … host too slow … instrument failure, not a verdict". Both ran while round-2 judge drills were going.
- Alone: kill_tree 2/2 rc 0; motoko probe 1 of 2 (the first alone run hit the same self-declared instrument floor).
- CI's `launchd drivers (bash 3.2)` job on `46f91e973`: success. That job runs all 68 suites, including the new one.

## Landing
- PR #2850: 6/6 required checks green on `46f91e973` ([poll](ci-pr2850.txt)). Squash-merged as `546751490`, with an empty diff against the judged head.
- Done-gate dry runs ([log](dry-runs.txt)): both rc 0 `DRY RUN ok`, under `MISSION_PROFILE=fleet` with a synthetic HOME, pinned to `546751490`. The triage profile idle-exited at its digest check before the dry-run point; symbiosis has no profile and fell to V1's kill switch.
  - In the healthy run the codex lanes fell to sonnet/opus because the synthetic `state/` has no quota cache. That is an artifact of the method; the change touches no driver code.
  - The degraded run (`codex:bogus`) was quota-refused and handed to `claude:claude-sonnet-5-5`.
- Both tickets resolved `--sha 546751490` (1 occurrence each; stapledon was sent a reply for each).
