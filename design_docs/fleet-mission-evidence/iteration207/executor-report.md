# i207 executor report — pi runner batched fingerprint
Applied /tmp/fleet_i207/full.patch unchanged. No deviation from the plan; no defect found on review (bash 3.2 clean: no assoc arrays/mapfile/${v,,}).

## Files (git status / diff --stat)
 M scripts/mission_pi_run.sh (+48/-14, mode 100755)
 M scripts/test_mission_pi_run.sh (+123, mode 100755)
?? changelogs/unreleased/2026-12-18-pi-run-batched-fingerprint.md
2 files changed, 171 insertions(+), 14 deletions(-)

## Verification (clean env, /bin/bash)
- bash -n both: OK
- Full suite (patched): rc=0, `passed=55 failed=0`
- Base (ORIGINAL SUT + NEW tests, scratch /tmp/fleet_i207/exec_base, with tools/launchd/lib + tools/pi-extensions copied): rc=1, `passed=51 failed=4`:
  9.1 "200 files -> 201 hash-object processes (want <= 3)"; 9.2 "mixed tree -> 58 (want 9)"; 9.9 "subdirectory: 51 (want <= 3)"; 9.10 "whole run: 402 (want <= 6)". Exactly the plan's four.

## Mutants (fast suite = full minus TEST 3-5b stall arms; control rc=0, 48/0)
| mutant | result | failing arms | killed |
|---|---|---|---|
| a drop line-count check | rc1 46/2 | 9.6 5-file short; 9.9 subdir short | yes |
| c2 drop fallback | rc1 43/5 | 9.6 5-file short, 9.6 1-file empty, 9.7 lie, 9.8 revoked, 9.9 short | yes |
| d drop newline case | rc1 46/2 | 9.2 mixed count (60 vs 9); 9.4 newline name | yes |
| e2 drop stand-in in fp_hash_entry (whole `|| {...}` -> `|| true`) | rc1 46/2 | 9.3 retargeted dangling symlink; 9.3 nested-repo commit | yes |
| g drop show-prefix (printf without $1) | rc1 47/1 | 9.9 subdir 52 procs | yes |
Note: my first e2 (only removing the `unhashable <name>` printf, leaving readlink/status output) SURVIVED (48/0) — a weaker mutation than the plan's; the full stand-in drop is killed.

## shellcheck (-s bash -f gcc), base -> new
- scripts/mission_pi_run.sh: SC1091 x3, SC2015 x1 -> identical (no new codes)
- scripts/test_mission_pi_run.sh: SC1091 x1, SC2015 x1, SC2016 x4 -> identical (6 -> 6)

## make (each unpiped, env -i)
check-changelog rc=0; check-referenced-paths rc=0; check-file-sizes rc=0; check-tmpfile-hygiene rc=0. (test-launchd-drivers not run, per instruction.)

## Process notes
Scratch suite copies need tools/launchd/lib and tools/pi-extensions (the SUT preflights the sandbox extension; without it arms read sandbox_unavailable). No git write ops used.
