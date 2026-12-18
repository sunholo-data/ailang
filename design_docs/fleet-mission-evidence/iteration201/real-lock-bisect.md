# Real-state escape: who created ~/.ailang/state/mission-gocache.lock (fleet iteration 201)

Observation: the real lock file appeared at 2026-12-16T22:02:25 (0 bytes). It was absent at ~21:58 after the M2 suite run. Nothing was deleted: the real cache's count of entries 72 h or older was 61,214 at every check.

Timing: the judge's mutation scripts were written at 22:02:33, after the lock existed. The controller's own full `make test-launchd-drivers` at 4484e5eca ran from ~21:59:30 to 22:07:30 (4 parallel), so it covered 22:02:25.

Method:
1. The real lock was moved aside (mv to a backup).
2. `test_mission_fire_env.sh` ran alone: rc 0, lock still absent.
3. Each of the 34 suites whose text names `mission-control.sh` ran serially from exec-1 at 81c1ee812, with a lock check after each.

Bisect result (per suite, serial):
clean tools/launchd/test_transcript_secret_scan.sh rc=0 28s
clean tools/launchd/test_mission_workdir_sync.sh rc=0 66s
clean tools/launchd/test_pin_root.sh rc=0 71s
clean tools/launchd/test_mission_fire_env.sh rc=0 16s
clean tools/launchd/test_mission_slots.sh rc=0 58s
clean tools/launchd/test_quorum_artifacts.sh rc=0 3s
clean tools/launchd/test_codex_auth_profiles.sh rc=0 8s
clean tools/launchd/test_skill_sync.sh rc=0 62s
clean scripts/test_mission_gate0_self_notices.sh rc=0 18s
clean tools/launchd/test_pi_ext_args.sh rc=0 0s
clean tools/launchd/test_driver_notify.sh rc=0 243s
clean tools/launchd/test_agy_lane.sh rc=0 6s
clean tools/launchd/test_pi_controller_note.sh rc=0 6s
clean tools/launchd/test_mission_lane_check.sh rc=0 3s
clean tools/launchd/test_pi_probe_provider_error.sh rc=0 32s
LOCK-CREATED-BY tools/launchd/test_mission_routing.sh rc=1 22:30:52
clean tools/launchd/test_controller_chain.sh rc=0 1s
clean tools/launchd/test_mission_stall.sh rc=0 2s
clean tools/launchd/test_mission_memgate.sh rc=0 0s
clean tools/launchd/test_mission_iteration.sh rc=0 1s
clean tools/launchd/test_mission_registry_env.sh rc=0 0s
clean tools/launchd/test_mission_kill_tree.sh rc=0 6s
clean tools/launchd/test_controller_capacity.sh rc=0 11s
clean tools/launchd/test_codex_quota_admission.sh rc=0 0s
clean tools/launchd/test_codex_controller_env.sh rc=0 7s
clean tools/launchd/test_mission_heartbeat.sh rc=0 10s
clean tools/launchd/test_mission_triage_idle.sh rc=0 2s
clean tools/launchd/test_mission_prompt_role.sh rc=0 0s
clean tools/launchd/test_mission_scope_guard.sh rc=0 5s
clean tools/launchd/test_anthropic_quota_admission.sh rc=0 0s
clean tools/launchd/test_ollama_quota_admission.sh rc=0 1s
clean tools/launchd/test_evaluator_skill_lane.sh rc=0 0s
clean tools/launchd/test_mission_fleet_idle.sh rc=0 15s
clean tools/launchd/test_mission_idle_fingerprint.sh rc=0 19s
BISECT-DONE for 81c1ee812

Cause: `tools/launchd/test_mission_routing.sh` arm D2 extracted `# Layer 3 (M-SPAWN-PIN-ENFORCEMENT):` .. `unset _role _mv _rv` from the driver. That range encloses the slot fire-env block (now including the Go-cache trim) and the idle-snapshot block, and the arm sourced it under the caller's HOME. `make` passes the real HOME through `suite-env.sh`.
- In that subshell `_mc_bounded` is undefined, so `du` failed with rc 127 and no `find` could run. The only real-state write was the lock file.
- The D2 failure on a direct run (rc 1 above) predates this change. Base 0113d79f8 also fails D2 when run outside `suite-env`, because `set -u` aborts on the unset `STATE_DIR` in the idle-snapshot block whenever `MISSION_NAME` is set. Through `suite-env`, base and branch both passed 155/0.

Fix (e318e488c): strip both blocks from the extraction, run under a scratch HOME with MISSION_NAME/STATE_DIR unset, and assert both the extraction shape and that there are no writes.
- Direct and suite-env runs: 157/0.
- Controller mutants: full range restored is KILLED (2 asserts); idle block kept is KILLED (1); no scoped HOME SURVIVES (equivalent while the strip holds).
- Round-2 judge mutants: see judge-r2.md.

Full `make test-launchd-drivers` at e318e488c (judge-r2 non-blocking findings 4 and 5): rc 0, "run-suites: all 67 suites passed", wall 412 s. The real lock was absent before and after.
